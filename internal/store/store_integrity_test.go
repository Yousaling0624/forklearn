package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"forklearn/internal/model"
)

func TestEnsureBuiltinSeedDoesNotReimportAfterAllCoursesDeleted(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	seeded, err := st.EnsureBuiltinSeed(ctx)
	if err != nil || !seeded {
		t.Fatalf("first EnsureBuiltinSeed: seeded=%v err=%v", seeded, err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) != 1 {
		t.Fatalf("ListCourses after seed: len=%d err=%v", len(courses), err)
	}
	if err := st.DeleteCourse(ctx, courses[0].ID); err != nil {
		t.Fatalf("DeleteCourse: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close store: %v", err)
	}

	st, err = Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()

	seeded, err = st.EnsureBuiltinSeed(ctx)
	if err != nil {
		t.Fatalf("EnsureBuiltinSeed after delete: %v", err)
	}
	if seeded {
		t.Fatal("seed must not be reimported after the user deleted every course")
	}
	courses, err = st.ListCourses(ctx)
	if err != nil || len(courses) != 0 {
		t.Fatalf("expected no courses after delete and reopen, got len=%d err=%v", len(courses), err)
	}
}

func TestEnsureBuiltinSeedRecordsExistingDatabase(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	legacy := model.Course{ID: "legacy-course", Title: "Legacy", DirName: "legacy-course"}
	if err := st.CreateCourse(ctx, legacy); err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	seeded, err := st.EnsureBuiltinSeed(ctx)
	if err != nil {
		t.Fatalf("EnsureBuiltinSeed on existing database: %v", err)
	}
	if seeded {
		t.Fatal("populated legacy database must not receive the seed course")
	}
	if _, ok, err := st.GetSetting(ctx, builtinSeedSettingKey); err != nil || !ok {
		t.Fatalf("expected persisted seed marker, ok=%v err=%v", ok, err)
	}

	seeded, err = st.EnsureBuiltinSeed(ctx)
	if err != nil || seeded {
		t.Fatalf("second EnsureBuiltinSeed: seeded=%v err=%v", seeded, err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) != 1 || courses[0].ID != legacy.ID {
		t.Fatalf("unexpected courses after legacy seed check: %+v err=%v", courses, err)
	}
}

func TestEnsureBuiltinSeedConcurrentCallsImportOnce(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	type result struct {
		seeded bool
		err    error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seeded, err := st.EnsureBuiltinSeed(ctx)
			results <- result{seeded: seeded, err: err}
		}()
	}
	wg.Wait()
	close(results)

	imported := 0
	for res := range results {
		if res.err != nil {
			t.Fatalf("EnsureBuiltinSeed: %v", res.err)
		}
		if res.seeded {
			imported++
		}
	}
	if imported != 1 {
		t.Fatalf("expected exactly one concurrent seed import, got %d", imported)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) != 1 {
		t.Fatalf("expected one course after concurrent seed, len=%d err=%v", len(courses), err)
	}
}

func TestEnsureBuiltinSeedRollsBackMarkerOnFailure(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	if _, err := st.DB().ExecContext(ctx, `
		CREATE TRIGGER fail_seed_nodes
		BEFORE INSERT ON nodes
		BEGIN
			SELECT RAISE(ABORT, 'forced seed failure');
		END;
	`); err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}

	seeded, err := st.EnsureBuiltinSeed(ctx)
	if err == nil || seeded {
		t.Fatalf("expected seed failure, seeded=%v err=%v", seeded, err)
	}
	if _, ok, getErr := st.GetSetting(ctx, builtinSeedSettingKey); getErr != nil || ok {
		t.Fatalf("failed seed must not persist marker, ok=%v err=%v", ok, getErr)
	}
	var courseCount int
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM courses`).Scan(&courseCount); err != nil {
		t.Fatalf("count courses after rollback: %v", err)
	}
	if courseCount != 0 {
		t.Fatalf("failed seed left %d course rows", courseCount)
	}

	if _, err := st.DB().ExecContext(ctx, `DROP TRIGGER fail_seed_nodes`); err != nil {
		t.Fatalf("drop failure trigger: %v", err)
	}
	seeded, err = st.EnsureBuiltinSeed(ctx)
	if err != nil || !seeded {
		t.Fatalf("retry EnsureBuiltinSeed: seeded=%v err=%v", seeded, err)
	}
}

func TestDeleteCourseRestoresDirectoryWhenDatabaseDeleteFails(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("EnsureBuiltinSeed: %v", err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) != 1 {
		t.Fatalf("ListCourses: len=%d err=%v", len(courses), err)
	}
	course := courses[0]
	markerPath := filepath.Join(st.CourseDir(course.DirName), "raw", "keep-me.txt")
	if err := os.MkdirAll(filepath.Dir(markerPath), 0o755); err != nil {
		t.Fatalf("create marker parent: %v", err)
	}
	if err := os.WriteFile(markerPath, []byte("keep"), 0o644); err != nil {
		t.Fatalf("create marker file: %v", err)
	}
	if _, err := st.DB().ExecContext(ctx, `
		CREATE TRIGGER fail_course_delete
		BEFORE DELETE ON courses
		BEGIN
			SELECT RAISE(ABORT, 'forced delete failure');
		END;
	`); err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}

	if err := st.DeleteCourse(ctx, course.ID); err == nil {
		t.Fatal("expected DeleteCourse to fail when the database delete fails")
	}
	if _, err := st.GetCourse(ctx, course.ID); err != nil {
		t.Fatalf("course row must remain after failed delete: %v", err)
	}
	if got, err := os.ReadFile(markerPath); err != nil || string(got) != "keep" {
		t.Fatalf("course directory was not restored, content=%q err=%v", got, err)
	}
	if entries, err := os.ReadDir(filepath.Join(st.DataDir(), "courses", ".trash")); err == nil && len(entries) != 0 {
		t.Fatalf("expected no staged directories after restore, got %d", len(entries))
	}

	if _, err := st.DB().ExecContext(ctx, `DROP TRIGGER fail_course_delete`); err != nil {
		t.Fatalf("drop failure trigger: %v", err)
	}
	if err := st.DeleteCourse(ctx, course.ID); err != nil {
		t.Fatalf("DeleteCourse after removing failure trigger: %v", err)
	}
}

func TestDeleteCourseRejectsUnsafeDirectoryNames(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		t.Fatalf("EnsureBuiltinSeed: %v", err)
	}
	courses, err := st.ListCourses(ctx)
	if err != nil || len(courses) != 1 {
		t.Fatalf("ListCourses: len=%d err=%v", len(courses), err)
	}
	outsideDir := filepath.Join(dataDir, "outside")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatalf("create outside dir: %v", err)
	}
	outsideFile := filepath.Join(outsideDir, "keep.txt")
	if err := os.WriteFile(outsideFile, []byte("keep"), 0o644); err != nil {
		t.Fatalf("create outside file: %v", err)
	}

	for _, unsafeDir := range []string{"../outside", "nested/course", ".trash", ".."} {
		if _, err := st.DB().ExecContext(ctx, `UPDATE courses SET dir_name = ? WHERE id = ?`, unsafeDir, courses[0].ID); err != nil {
			t.Fatalf("set unsafe dir_name %q: %v", unsafeDir, err)
		}
		err := st.DeleteCourse(ctx, courses[0].ID)
		if err == nil || !strings.Contains(err.Error(), "unsafe course dir_name") {
			t.Fatalf("DeleteCourse(%q) error = %v, want unsafe path error", unsafeDir, err)
		}
	}
	var count int
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM courses WHERE id = ?`, courses[0].ID).Scan(&count); err != nil {
		t.Fatalf("count course: %v", err)
	}
	if count != 1 {
		t.Fatal("unsafe delete must leave the course row intact")
	}
	if got, err := os.ReadFile(outsideFile); err != nil || string(got) != "keep" {
		t.Fatalf("unsafe delete touched outside data, content=%q err=%v", got, err)
	}
}

func TestOpenCleansStaleCourseDeleteStaging(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	staleDir := filepath.Join(dataDir, "courses", ".trash", "stale")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatalf("create stale staging dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "file"), []byte("stale"), 0o644); err != nil {
		t.Fatalf("create stale staging file: %v", err)
	}

	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()
	if _, err := os.Stat(filepath.Join(dataDir, "courses", ".trash")); !os.IsNotExist(err) {
		t.Fatalf("expected stale delete staging directory to be cleaned, stat err=%v", err)
	}
}

func TestOpenRestoresStagedCourseReferencedByDatabase(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	course := model.Course{ID: "course-recovery", Title: "Recovery", DirName: "course-recovery"}
	if err := st.CreateCourse(ctx, course); err != nil {
		t.Fatalf("CreateCourse: %v", err)
	}
	courseDir := st.CourseDir(course.DirName)
	markerPath := filepath.Join(courseDir, "raw", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(markerPath), 0o755); err != nil {
		t.Fatalf("create marker parent: %v", err)
	}
	if err := os.WriteFile(markerPath, []byte("keep"), 0o644); err != nil {
		t.Fatalf("create marker file: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close store: %v", err)
	}

	// Simulate a crash after staging the directory but before the delete transaction commits.
	slotDir := filepath.Join(dataDir, "courses", ".trash", course.DirName)
	if err := os.MkdirAll(slotDir, 0o755); err != nil {
		t.Fatalf("create staging slot: %v", err)
	}
	if err := os.Rename(courseDir, filepath.Join(slotDir, "pending-delete")); err != nil {
		t.Fatalf("stage course directory: %v", err)
	}

	st, err = Open(ctx, dataDir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()
	if got, err := os.ReadFile(markerPath); err != nil || string(got) != "keep" {
		t.Fatalf("expected staged directory to be restored, content=%q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "courses", ".trash")); !os.IsNotExist(err) {
		t.Fatalf("expected staging directory to be removed after recovery, stat err=%v", err)
	}
}
