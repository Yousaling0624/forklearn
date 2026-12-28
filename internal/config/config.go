package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

const (
	bootstrapFileName = "bootstrap.json"
	dbFileName        = "forklearn.db"
)

// BootstrapConfig is stored in <PathUserData>/bootstrap.json and points to the active data directory.
type BootstrapConfig struct {
	DataDir string `json:"data_dir"`
}

// Manager manages the bootstrap configuration and standard ForkLearn data directory layout.
type Manager struct {
	bootstrapDir string
	dataDir      string
}

// NewDefaultManager resolves the OS-standard application user data directory via mygo.App.Path(mygo.PathUserData).
func NewDefaultManager() (*Manager, error) {
	userDataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, fmt.Errorf("resolve PathUserData: %w", err)
	}
	return NewManager(userDataDir)
}

// NewManager creates a Manager anchored to bootstrapDir (useful for testing with t.TempDir()).
func NewManager(bootstrapDir string) (*Manager, error) {
	if strings.TrimSpace(bootstrapDir) == "" {
		return nil, errors.New("bootstrap directory cannot be empty")
	}
	absBootstrap, err := filepath.Abs(bootstrapDir)
	if err != nil {
		return nil, fmt.Errorf("abs bootstrap dir: %w", err)
	}
	if err := os.MkdirAll(absBootstrap, 0o755); err != nil {
		return nil, fmt.Errorf("create bootstrap dir: %w", err)
	}

	m := &Manager{bootstrapDir: absBootstrap}
	if err := m.loadOrInit(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) BootstrapPath() string {
	return filepath.Join(m.bootstrapDir, bootstrapFileName)
}

func (m *Manager) BootstrapDir() string {
	return m.bootstrapDir
}

func (m *Manager) DataDir() string {
	return m.dataDir
}

func (m *Manager) DBPath() string {
	return filepath.Join(m.dataDir, dbFileName)
}

func (m *Manager) CoursesDir() string {
	return filepath.Join(m.dataDir, "courses")
}

func (m *Manager) RuntimeDir() string {
	return filepath.Join(m.dataDir, "runtime")
}

func (m *Manager) CourseDir(dirName string) string {
	return filepath.Join(m.CoursesDir(), dirName)
}

func (m *Manager) CourseRawDir(dirName string) string {
	return filepath.Join(m.CourseDir(dirName), "raw")
}

func (m *Manager) CourseMaterialsDir(dirName string) string {
	return filepath.Join(m.CourseDir(dirName), "materials")
}

func (m *Manager) CourseAssetsDir(dirName string) string {
	return filepath.Join(m.CourseDir(dirName), "assets")
}

func (m *Manager) loadOrInit() error {
	bPath := m.BootstrapPath()
	raw, err := os.ReadFile(bPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			m.dataDir = m.bootstrapDir
			if err := EnsureDataLayout(m.dataDir); err != nil {
				return err
			}
			return m.saveBootstrap(BootstrapConfig{DataDir: m.dataDir})
		}
		return fmt.Errorf("read bootstrap.json: %w", err)
	}

	var cfg BootstrapConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("parse bootstrap.json: %w", err)
	}
	target := strings.TrimSpace(cfg.DataDir)
	if target == "" {
		target = m.bootstrapDir
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("abs data_dir: %w", err)
	}
	if err := EnsureDataLayout(absTarget); err != nil {
		return err
	}
	m.dataDir = absTarget
	return nil
}

func (m *Manager) saveBootstrap(cfg BootstrapConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal bootstrap.json: %w", err)
	}
	data = append(data, '\n')

	bPath := m.BootstrapPath()
	tmpPath := bPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return fmt.Errorf("write bootstrap temp: %w", err)
	}
	if err := os.Rename(tmpPath, bPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace bootstrap.json: %w", err)
	}
	return nil
}

// EnsureDataLayout ensures the root data directory and its standard subdirectories exist.
func EnsureDataLayout(dataDir string) error {
	dirs := []string{
		dataDir,
		filepath.Join(dataDir, "courses"),
		filepath.Join(dataDir, "runtime"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create data subdir %s: %w", d, err)
		}
	}
	return nil
}

// SwitchDataDir switches the active data directory to newDir and updates bootstrap.json.
// When migrateExisting is true, forklearn.db (and WAL/SHM if present), courses/, and runtime/
// are copied to a same-volume staging directory and published to newDir only after the full
// copy succeeds. Existing target content is rejected rather than overwritten, and the source
// directory is retained as a backup. Callers should close any open SQLite handle before
// migrating so the database file is consistent.
func (m *Manager) SwitchDataDir(newDir string, migrateExisting bool) (string, error) {
	newDir = strings.TrimSpace(newDir)
	if newDir == "" {
		return "", errors.New("target data directory cannot be empty")
	}
	absNew, err := filepath.Abs(newDir)
	if err != nil {
		return "", fmt.Errorf("abs target data dir: %w", err)
	}
	if samePath(m.dataDir, absNew) {
		return m.dataDir, nil
	}
	if isSubPath(m.dataDir, absNew) {
		return "", errors.New("target data directory cannot be inside the current data directory")
	}

	if migrateExisting {
		if isSubPath(absNew, m.dataDir) {
			return "", errors.New("current data directory cannot be inside the target data directory during migration")
		}
		if err := m.switchDataDirWithMigration(absNew); err != nil {
			return "", err
		}
		return m.dataDir, nil
	}

	if err := EnsureDataLayout(absNew); err != nil {
		return "", err
	}

	if err := m.saveBootstrap(BootstrapConfig{DataDir: absNew}); err != nil {
		return "", err
	}
	m.dataDir = absNew
	return m.dataDir, nil
}

func (m *Manager) switchDataDirWithMigration(absNew string) error {
	preflight, err := inspectMigrationTarget(absNew)
	if err != nil {
		return fmt.Errorf("validate target data dir: %w", err)
	}

	stageDir, err := stageMigration(m.dataDir, absNew)
	if err != nil {
		return fmt.Errorf("stage data dir migration: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	pub, err := publishStagedMigration(stageDir, absNew, preflight.emptyDirs)
	if err != nil {
		return fmt.Errorf("publish migrated data dir: %w", err)
	}

	if err := m.saveBootstrap(BootstrapConfig{DataDir: absNew}); err != nil {
		if rollbackErr := pub.rollback(); rollbackErr != nil {
			return fmt.Errorf("%w; rollback target data dir: %v", err, rollbackErr)
		}
		return err
	}
	m.dataDir = absNew
	return nil
}

type migrationTargetState struct {
	emptyDirs []string
}

func inspectMigrationTarget(dstDir string) (migrationTargetState, error) {
	var state migrationTargetState
	info, err := os.Lstat(dstDir)
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, fmt.Errorf("inspect %s: %w", dstDir, err)
	}
	if !info.IsDir() {
		return state, fmt.Errorf("destination %s is not a directory", dstDir)
	}

	entries, err := os.ReadDir(dstDir)
	if err != nil {
		return state, fmt.Errorf("read destination %s: %w", dstDir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name != "courses" && name != "runtime" {
			return state, fmt.Errorf("destination already contains %q; refusing to overwrite existing data", name)
		}
		if !entry.IsDir() {
			return state, fmt.Errorf("destination already contains %q; refusing to overwrite existing data", name)
		}
		children, err := os.ReadDir(filepath.Join(dstDir, name))
		if err != nil {
			return state, fmt.Errorf("read destination %s: %w", filepath.Join(dstDir, name), err)
		}
		if len(children) > 0 {
			return state, fmt.Errorf("destination %q is not empty; refusing to overwrite existing data", name)
		}
		state.emptyDirs = append(state.emptyDirs, name)
	}
	return state, nil
}

func stageMigration(srcDir, dstDir string) (string, error) {
	parent := filepath.Dir(dstDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("create target parent %s: %w", parent, err)
	}
	stageDir, err := os.MkdirTemp(parent, "."+filepath.Base(dstDir)+".migration-")
	if err != nil {
		return "", fmt.Errorf("create staging directory: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(stageDir)
		}
	}()

	if err := EnsureDataLayout(stageDir); err != nil {
		return "", err
	}
	if err := migrateDataContents(srcDir, stageDir); err != nil {
		return "", err
	}
	cleanup = false
	return stageDir, nil
}

type stagedMigrationPublication struct {
	stageDir        string
	targetDir       string
	targetCreated   bool
	removedEmptyDir []string
	published       []string
}

func publishStagedMigration(stageDir, targetDir string, preexistingEmptyDirs []string) (*stagedMigrationPublication, error) {
	pub := &stagedMigrationPublication{
		stageDir:  stageDir,
		targetDir: targetDir,
	}

	if _, err := os.Stat(targetDir); errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(targetDir, 0o755); err != nil {
			return nil, fmt.Errorf("create target directory %s: %w", targetDir, err)
		}
		pub.targetCreated = true
	} else if err != nil {
		return nil, fmt.Errorf("inspect target directory %s: %w", targetDir, err)
	}

	for _, name := range preexistingEmptyDirs {
		path := filepath.Join(targetDir, name)
		if err := os.Remove(path); err != nil {
			rollbackErr := pub.rollback()
			if rollbackErr != nil {
				return nil, fmt.Errorf("remove empty target subdir %s: %w; rollback: %v", path, err, rollbackErr)
			}
			return nil, fmt.Errorf("remove empty target subdir %s: %w", path, err)
		}
		pub.removedEmptyDir = append(pub.removedEmptyDir, name)
	}

	entries, err := os.ReadDir(stageDir)
	if err != nil {
		rollbackErr := pub.rollback()
		if rollbackErr != nil {
			return nil, fmt.Errorf("read staging directory: %w; rollback: %v", err, rollbackErr)
		}
		return nil, fmt.Errorf("read staging directory: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		dstPath := filepath.Join(targetDir, name)
		if _, statErr := os.Lstat(dstPath); statErr == nil {
			rollbackErr := pub.rollback()
			if rollbackErr != nil {
				return nil, fmt.Errorf("target entry %s appeared during migration; rollback: %v", dstPath, rollbackErr)
			}
			return nil, fmt.Errorf("target entry %s appeared during migration", dstPath)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			rollbackErr := pub.rollback()
			if rollbackErr != nil {
				return nil, fmt.Errorf("inspect target entry %s: %w; rollback: %v", dstPath, statErr, rollbackErr)
			}
			return nil, fmt.Errorf("inspect target entry %s: %w", dstPath, statErr)
		}
		if err := os.Rename(filepath.Join(stageDir, name), dstPath); err != nil {
			rollbackErr := pub.rollback()
			if rollbackErr != nil {
				return nil, fmt.Errorf("publish target entry %s: %w; rollback: %v", dstPath, err, rollbackErr)
			}
			return nil, fmt.Errorf("publish target entry %s: %w", dstPath, err)
		}
		pub.published = append(pub.published, name)
	}
	return pub, nil
}

func (p *stagedMigrationPublication) rollback() error {
	var errs []error
	for i := len(p.published) - 1; i >= 0; i-- {
		name := p.published[i]
		from := filepath.Join(p.targetDir, name)
		to := filepath.Join(p.stageDir, name)
		if err := os.Rename(from, to); err != nil {
			errs = append(errs, fmt.Errorf("move %s back to staging: %w", name, err))
		}
	}
	for _, name := range p.removedEmptyDir {
		path := filepath.Join(p.targetDir, name)
		if err := os.Mkdir(path, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			errs = append(errs, fmt.Errorf("restore target subdir %s: %w", path, err))
		}
	}
	if p.targetCreated {
		if err := os.Remove(p.targetDir); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("remove created target directory %s: %w", p.targetDir, err))
		}
	}
	return errors.Join(errs...)
}

func migrateDataContents(srcDir, dstDir string) error {
	for _, name := range []string{dbFileName, dbFileName + "-wal", dbFileName + "-shm"} {
		srcFile := filepath.Join(srcDir, name)
		info, err := os.Stat(srcFile)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect source file %s: %w", srcFile, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("source database entry %s is not a regular file", srcFile)
		}
		if err := copyFile(srcFile, filepath.Join(dstDir, name)); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	}
	for _, sub := range []string{"courses", "runtime"} {
		srcSub := filepath.Join(srcDir, sub)
		info, err := os.Stat(srcSub)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect source directory %s: %w", srcSub, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("source path %s is not a directory", srcSub)
		}
		if err := copyDir(srcSub, filepath.Join(dstDir, sub)); err != nil {
			return fmt.Errorf("copy %s: %w", sub, err)
		}
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, in)
	if copyErr != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return copyErr
	}
	if written != info.Size() {
		_ = out.Close()
		_ = os.Remove(dst)
		return fmt.Errorf("short copy for %s: wrote %d of %d bytes", src, written, info.Size())
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	return strings.EqualFold(ca, cb)
}

func isSubPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	return !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}
