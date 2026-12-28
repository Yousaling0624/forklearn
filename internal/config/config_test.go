package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfigTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readConfigTestFile(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(got)
}

func TestManagerBootstrapAndSwitchDataDir(t *testing.T) {
	bootstrapDir := t.TempDir()
	mgr, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	if mgr.DataDir() != bootstrapDir {
		t.Fatalf("expected default DataDir=%q, got %q", bootstrapDir, mgr.DataDir())
	}
	if _, err := os.Stat(mgr.BootstrapPath()); err != nil {
		t.Fatalf("expected bootstrap.json to exist: %v", err)
	}
	if _, err := os.Stat(mgr.CoursesDir()); err != nil {
		t.Fatalf("expected courses dir to exist: %v", err)
	}
	if _, err := os.Stat(mgr.RuntimeDir()); err != nil {
		t.Fatalf("expected runtime dir to exist: %v", err)
	}

	// Write sample files in the initial data directory to verify migration.
	sampleDB := mgr.DBPath()
	if err := os.WriteFile(sampleDB, []byte("sqlite-placeholder"), 0o644); err != nil {
		t.Fatalf("write sample db: %v", err)
	}
	sampleCourseFile := filepath.Join(mgr.CourseMaterialsDir("course-1"), "source.md")
	if err := os.MkdirAll(filepath.Dir(sampleCourseFile), 0o755); err != nil {
		t.Fatalf("mkdir sample course: %v", err)
	}
	if err := os.WriteFile(sampleCourseFile, []byte("# Hello ForkLearn\n"), 0o644); err != nil {
		t.Fatalf("write sample course file: %v", err)
	}

	// Switch to a custom data directory with migration enabled.
	customDir := filepath.Join(t.TempDir(), "custom-forklearn-data")
	switched, err := mgr.SwitchDataDir(customDir, true)
	if err != nil {
		t.Fatalf("SwitchDataDir: %v", err)
	}
	if switched != customDir {
		t.Fatalf("expected switched=%q, got %q", customDir, switched)
	}

	// Verify migrated files exist in the new directory.
	gotDB, err := os.ReadFile(filepath.Join(customDir, "forklearn.db"))
	if err != nil || string(gotDB) != "sqlite-placeholder" {
		t.Fatalf("expected migrated db, got %q (err=%v)", string(gotDB), err)
	}
	gotSource, err := os.ReadFile(filepath.Join(customDir, "courses", "course-1", "materials", "source.md"))
	if err != nil || string(gotSource) != "# Hello ForkLearn\n" {
		t.Fatalf("expected migrated course source.md, got %q (err=%v)", string(gotSource), err)
	}
	if got := readConfigTestFile(t, sampleDB); got != "sqlite-placeholder" {
		t.Fatalf("expected source db to remain intact, got %q", got)
	}
	if got := readConfigTestFile(t, sampleCourseFile); got != "# Hello ForkLearn\n" {
		t.Fatalf("expected source course file to remain intact, got %q", got)
	}

	// Re-open Manager from the same bootstrapDir and confirm it points to customDir.
	reloaded, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	if reloaded.DataDir() != customDir {
		t.Fatalf("expected reloaded DataDir=%q, got %q", customDir, reloaded.DataDir())
	}
}

func TestSwitchDataDirRejectsMigrationConflicts(t *testing.T) {
	tests := []struct {
		name       string
		conflict   string
		sentinel   string
		checkAfter func(*testing.T, string)
	}{
		{name: "existing database", conflict: "forklearn.db", sentinel: "existing-db"},
		{name: "existing course content", conflict: filepath.Join("courses", "existing.txt"), sentinel: "existing-course"},
		{name: "existing runtime content", conflict: filepath.Join("runtime", "tool", "state.txt"), sentinel: "existing-runtime"},
		{name: "unrelated file", conflict: "notes.txt", sentinel: "existing-note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bootstrapDir := filepath.Join(root, "bootstrap")
			mgr, err := NewManager(bootstrapDir)
			if err != nil {
				t.Fatalf("NewManager: %v", err)
			}
			sourceDB := mgr.DBPath()
			writeConfigTestFile(t, sourceDB, "source-db")

			targetDir := filepath.Join(root, "target")
			conflictPath := filepath.Join(targetDir, tt.conflict)
			writeConfigTestFile(t, conflictPath, tt.sentinel)

			if _, err := mgr.SwitchDataDir(targetDir, true); err == nil {
				t.Fatal("expected conflicting migration target to be rejected")
			}
			if mgr.DataDir() != bootstrapDir {
				t.Fatalf("manager data dir changed on failed migration: got %q", mgr.DataDir())
			}
			if got := readConfigTestFile(t, conflictPath); got != tt.sentinel {
				t.Fatalf("existing target content was changed: got %q", got)
			}
			if got := readConfigTestFile(t, sourceDB); got != "source-db" {
				t.Fatalf("source data was changed: got %q", got)
			}
			reloaded, err := NewManager(bootstrapDir)
			if err != nil {
				t.Fatalf("reload manager: %v", err)
			}
			if reloaded.DataDir() != bootstrapDir {
				t.Fatalf("bootstrap changed on failed migration: got %q", reloaded.DataDir())
			}
			matches, err := filepath.Glob(filepath.Join(root, ".target.migration-*"))
			if err != nil {
				t.Fatalf("glob staging directories: %v", err)
			}
			if len(matches) != 0 {
				t.Fatalf("staging directories were left behind: %v", matches)
			}
		})
	}
}

func TestSwitchDataDirRollsBackTargetWhenBootstrapSaveFails(t *testing.T) {
	root := t.TempDir()
	bootstrapDir := filepath.Join(root, "bootstrap")
	mgr, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	sourceDB := mgr.DBPath()
	writeConfigTestFile(t, sourceDB, "source-db")
	sourceCourse := filepath.Join(mgr.CourseMaterialsDir("course-1"), "source.md")
	writeConfigTestFile(t, sourceCourse, "course-content")

	targetDir := filepath.Join(root, "target")
	if err := os.Mkdir(mgr.BootstrapPath()+".tmp", 0o755); err != nil {
		t.Fatalf("create failing bootstrap temp path: %v", err)
	}

	if _, err := mgr.SwitchDataDir(targetDir, true); err == nil {
		t.Fatal("expected bootstrap save failure")
	}
	if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
		t.Fatalf("target directory should be rolled back, stat err=%v", err)
	}
	if mgr.DataDir() != bootstrapDir {
		t.Fatalf("manager data dir changed after failed bootstrap: got %q", mgr.DataDir())
	}
	if got := readConfigTestFile(t, sourceDB); got != "source-db" {
		t.Fatalf("source db changed: got %q", got)
	}
	if got := readConfigTestFile(t, sourceCourse); got != "course-content" {
		t.Fatalf("source course changed: got %q", got)
	}
	matches, err := filepath.Glob(filepath.Join(root, ".target.migration-*"))
	if err != nil {
		t.Fatalf("glob staging directories: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("staging directories were left behind: %v", matches)
	}
}

func TestSwitchDataDirAllowsEmptyStandardTargetDirs(t *testing.T) {
	root := t.TempDir()
	bootstrapDir := filepath.Join(root, "bootstrap")
	mgr, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	writeConfigTestFile(t, mgr.DBPath(), "source-db")
	sourceCourse := filepath.Join(mgr.CourseMaterialsDir("course-1"), "source.md")
	writeConfigTestFile(t, sourceCourse, "course-content")

	targetDir := filepath.Join(root, "target")
	if err := os.MkdirAll(filepath.Join(targetDir, "courses"), 0o755); err != nil {
		t.Fatalf("create empty target courses dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(targetDir, "runtime"), 0o755); err != nil {
		t.Fatalf("create empty target runtime dir: %v", err)
	}

	if _, err := mgr.SwitchDataDir(targetDir, true); err != nil {
		t.Fatalf("SwitchDataDir: %v", err)
	}
	if got := readConfigTestFile(t, filepath.Join(targetDir, "forklearn.db")); got != "source-db" {
		t.Fatalf("expected migrated db, got %q", got)
	}
	if got := readConfigTestFile(t, filepath.Join(targetDir, "courses", "course-1", "materials", "source.md")); got != "course-content" {
		t.Fatalf("expected migrated course, got %q", got)
	}
}

func TestSwitchDataDirRejectsOverlappingPaths(t *testing.T) {
	t.Run("target inside source", func(t *testing.T) {
		bootstrapDir := t.TempDir()
		mgr, err := NewManager(bootstrapDir)
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		targetDir := filepath.Join(mgr.DataDir(), "nested-target")
		if _, err := mgr.SwitchDataDir(targetDir, true); err == nil {
			t.Fatal("expected nested target to be rejected")
		}
		if mgr.DataDir() != bootstrapDir {
			t.Fatalf("data dir changed: got %q", mgr.DataDir())
		}
	})

	t.Run("source inside target", func(t *testing.T) {
		parent := t.TempDir()
		bootstrapDir := filepath.Join(parent, "source")
		mgr, err := NewManager(bootstrapDir)
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		_, err = mgr.SwitchDataDir(parent, true)
		if err == nil {
			t.Fatal("expected target containing current data dir to be rejected")
		}
		if !strings.Contains(err.Error(), "inside") {
			t.Fatalf("expected clear overlap error, got %v", err)
		}
		if mgr.DataDir() != bootstrapDir {
			t.Fatalf("data dir changed: got %q", mgr.DataDir())
		}
	})
}

func TestSwitchDataDirWithoutMigrationAllowsExistingContent(t *testing.T) {
	root := t.TempDir()
	bootstrapDir := filepath.Join(root, "bootstrap")
	mgr, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	targetDir := filepath.Join(root, "existing-target")
	sentinel := filepath.Join(targetDir, "notes.txt")
	writeConfigTestFile(t, sentinel, "keep-me")

	if _, err := mgr.SwitchDataDir(targetDir, false); err != nil {
		t.Fatalf("SwitchDataDir without migration: %v", err)
	}
	if mgr.DataDir() != targetDir {
		t.Fatalf("expected data dir %q, got %q", targetDir, mgr.DataDir())
	}
	if got := readConfigTestFile(t, sentinel); got != "keep-me" {
		t.Fatalf("existing target content changed: got %q", got)
	}
}

func TestSwitchDataDirCleansStageOnCopyFailure(t *testing.T) {
	root := t.TempDir()
	bootstrapDir := filepath.Join(root, "bootstrap")
	mgr, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if err := os.Mkdir(mgr.DBPath(), 0o755); err != nil {
		t.Fatalf("create invalid source db directory: %v", err)
	}
	targetDir := filepath.Join(root, "target")
	if _, err := mgr.SwitchDataDir(targetDir, true); err == nil {
		t.Fatal("expected migration to fail for non-file source database")
	}
	if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
		t.Fatalf("target should not be published on copy failure, stat err=%v", err)
	}
	matches, err := filepath.Glob(filepath.Join(root, ".target.migration-*"))
	if err != nil {
		t.Fatalf("glob staging directories: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("staging directories were left behind: %v", matches)
	}
}

func TestPublishStagedMigrationRollsBackPartialPublish(t *testing.T) {
	root := t.TempDir()
	stageDir := filepath.Join(root, "stage")
	targetDir := filepath.Join(root, "target")
	writeConfigTestFile(t, filepath.Join(stageDir, "a.txt"), "from-stage")
	writeConfigTestFile(t, filepath.Join(stageDir, "b.txt"), "from-stage")
	writeConfigTestFile(t, filepath.Join(targetDir, "b.txt"), "existing-target")

	if _, err := publishStagedMigration(stageDir, targetDir, nil); err == nil {
		t.Fatal("expected publication to fail on an existing target entry")
	}
	if got := readConfigTestFile(t, filepath.Join(stageDir, "a.txt")); got != "from-stage" {
		t.Fatalf("already-published entry was not rolled back to staging: got %q", got)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("rolled-back entry remains in target, stat err=%v", err)
	}
	if got := readConfigTestFile(t, filepath.Join(targetDir, "b.txt")); got != "existing-target" {
		t.Fatalf("existing target entry was modified: got %q", got)
	}
}
