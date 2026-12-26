package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreSeedSearchAndCascadeDelete(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	// Verify WAL and foreign_keys pragmas are active.
	var journalMode string
	if err := st.DB().QueryRowContext(ctx, `PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("check journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("expected WAL journal_mode, got %q", journalMode)
	}
	var fkEnabled int
	if err := st.DB().QueryRowContext(ctx, `PRAGMA foreign_keys;`).Scan(&fkEnabled); err != nil {
		t.Fatalf("check foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fkEnabled)
	}

	// 1. First launch on empty DB imports built-in seed course and disk materials/source.md.
	seeded, err := st.EnsureBuiltinSeed(ctx)
	if err != nil {
		t.Fatalf("EnsureBuiltinSeed: %v", err)
	}
	if !seeded {
		t.Fatal("expected EnsureBuiltinSeed to return seeded=true on empty db")
	}

	// Idempotent second call must be a no-op.
	seededAgain, err := st.EnsureBuiltinSeed(ctx)
	if err != nil {
		t.Fatalf("EnsureBuiltinSeed second call: %v", err)
	}
	if seededAgain {
		t.Fatal("expected EnsureBuiltinSeed to return seeded=false when courses already exist")
	}

	courses, err := st.ListCourses(ctx)
	if err != nil {
		t.Fatalf("ListCourses: %v", err)
	}
	if len(courses) != 1 {
		t.Fatalf("expected 1 seed course, got %d", len(courses))
	}
	course := courses[0]
	if course.Title != "Transformer 与注意力机制精读" {
		t.Fatalf("unexpected seed course title: %q", course.Title)
	}

	// Verify materials/source.md and outline.json exist on disk with non-empty content.
	sourcePath := filepath.Join(st.CourseMaterialsDir(course.DirName), "source.md")
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read materials/source.md: %v", err)
	}
	if !strings.Contains(string(sourceBytes), "缩放点积注意力") {
		t.Fatalf("materials/source.md missing expected textbook content")
	}
	outlinePath := filepath.Join(st.CourseMaterialsDir(course.DirName), "outline.json")
	if _, err := os.Stat(outlinePath); err != nil {
		t.Fatalf("expected materials/outline.json to exist: %v", err)
	}

	nodes, err := st.ListNodes(ctx, course.ID)
	if err != nil {
		t.Fatalf("ListNodes: %v", err)
	}
	if len(nodes) < 8 {
		t.Fatalf("expected >= 8 seed nodes (root + chapters + sections + fork), got %d", len(nodes))
	}

	msgs, err := st.ListMessages(ctx, "node-fork-softmax")
	if err != nil || len(msgs) != 2 {
		t.Fatalf("expected 2 seed messages on fork node, got %d (err=%v)", len(msgs), err)
	}
	qas, err := st.ListQuickAsks(ctx, "node-ch2-s1")
	if err != nil || len(qas) != 1 {
		t.Fatalf("expected 1 seed quick_ask on node-ch2-s1, got %d (err=%v)", len(qas), err)
	}
	exs, err := st.ListExercises(ctx, course.ID, "")
	if err != nil || len(exs) != 3 {
		t.Fatalf("expected 3 seed exercises, got %d (err=%v)", len(exs), err)
	}

	// 2. Hybrid FTS5 + LIKE cross-field search for "注意力", "Softmax", "残差".
	for _, kw := range []string{"注意力", "Softmax", "残差"} {
		hits, err := st.SearchNodes(ctx, course.ID, kw, 20)
		if err != nil {
			t.Fatalf("SearchNodes(%q): %v", kw, err)
		}
		if len(hits) == 0 {
			t.Fatalf("expected SearchNodes(%q) to return at least 1 match, got 0", kw)
		}
		// Global search (empty courseID) should also match.
		globalHits, err := st.SearchNodes(ctx, "", kw, 20)
		if err != nil || len(globalHits) == 0 {
			t.Fatalf("expected global SearchNodes(%q) to match, got %d (err=%v)", kw, len(globalHits), err)
		}
	}

	// 3. Cascade delete course: nodes, messages, quick_asks, exercises, nodes_fts & disk dir all cleared.
	courseDiskDir := st.CourseDir(course.DirName)
	if err := st.DeleteCourse(ctx, course.ID); err != nil {
		t.Fatalf("DeleteCourse: %v", err)
	}

	for _, table := range []string{"courses", "nodes", "messages", "quick_asks", "exercises", "nodes_fts"} {
		var cnt int
		if err := st.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&cnt); err != nil {
			t.Fatalf("count %s after delete: %v", table, err)
		}
		if cnt != 0 {
			t.Fatalf("expected %s to be empty after cascade delete, got %d rows", table, cnt)
		}
	}

	if _, err := os.Stat(courseDiskDir); !os.IsNotExist(err) {
		t.Fatalf("expected course directory %s to be removed, stat err=%v", courseDiskDir, err)
	}
}
