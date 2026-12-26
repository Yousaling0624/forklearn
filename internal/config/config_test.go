package config

import (
	"os"
	"path/filepath"
	"testing"
)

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

	// Re-open Manager from the same bootstrapDir and confirm it points to customDir.
	reloaded, err := NewManager(bootstrapDir)
	if err != nil {
		t.Fatalf("reload NewManager: %v", err)
	}
	if reloaded.DataDir() != customDir {
		t.Fatalf("expected reloaded DataDir=%q, got %q", customDir, reloaded.DataDir())
	}
}
