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
// are copied to newDir before updating bootstrap.json. Callers should close any open SQLite
// handle before migrating so the database file is consistent.
func (m *Manager) SwitchDataDir(newDir string, migrateExisting bool) (string, error) {
	if strings.TrimSpace(newDir) == "" {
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
	if err := EnsureDataLayout(absNew); err != nil {
		return "", err
	}

	if migrateExisting {
		if err := migrateDataContents(m.dataDir, absNew); err != nil {
			return "", fmt.Errorf("migrate data dir: %w", err)
		}
	}

	if err := m.saveBootstrap(BootstrapConfig{DataDir: absNew}); err != nil {
		return "", err
	}
	m.dataDir = absNew
	return m.dataDir, nil
}

func migrateDataContents(srcDir, dstDir string) error {
	for _, name := range []string{dbFileName, dbFileName + "-wal", dbFileName + "-shm"} {
		srcFile := filepath.Join(srcDir, name)
		if _, err := os.Stat(srcFile); err == nil {
			if err := copyFile(srcFile, filepath.Join(dstDir, name)); err != nil {
				return err
			}
		}
	}
	for _, sub := range []string{"courses", "runtime"} {
		srcSub := filepath.Join(srcDir, sub)
		if info, err := os.Stat(srcSub); err == nil && info.IsDir() {
			if err := copyDir(srcSub, filepath.Join(dstDir, sub)); err != nil {
				return err
			}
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
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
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
