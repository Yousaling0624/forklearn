package uiapp_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

func TestStartupResetsLanguageAndPersistsSelection(t *testing.T) {
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	i18n.Set(string(i18n.LanguageEn))
	app, _, st := newTestApp(t, &stubDialogs{})
	if i18n.Current() != i18n.LanguageZhCN {
		t.Fatalf("expected startup without saved setting to reset language to zh-CN, got %q", i18n.Current())
	}
	if app.Language.Peek() != string(i18n.LanguageZhCN) {
		t.Fatalf("expected app language signal to reset to zh-CN, got %q", app.Language.Peek())
	}

	app.SetLanguage("en")
	if i18n.Current() != i18n.LanguageEn {
		t.Fatalf("expected process language en, got %q", i18n.Current())
	}
	if app.Language.Peek() != string(i18n.LanguageEn) {
		t.Fatalf("expected app language signal en, got %q", app.Language.Peek())
	}
	raw, ok, err := st.GetSetting(context.Background(), i18n.SettingKey)
	if err != nil || !ok {
		t.Fatalf("expected persisted language setting, ok=%v err=%v", ok, err)
	}
	var persisted string
	if err := json.Unmarshal([]byte(raw), &persisted); err != nil {
		t.Fatalf("decode persisted language setting %q: %v", raw, err)
	}
	if persisted != string(i18n.LanguageEn) {
		t.Fatalf("expected persisted language en, got %q (raw %q)", persisted, raw)
	}

	// Simulate a fresh process startup against the same data directory.
	i18n.Set(string(i18n.LanguageZhCN))
	dataDir := app.DataDir.Peek()
	if err := st.Close(); err != nil {
		t.Fatalf("close initial store: %v", err)
	}
	reopened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	emptyScanner := &ai.CLIScanner{
		RuntimeDir:   reopened.RuntimeDir(),
		LookPathFn:   func(string) (string, error) { return "", os.ErrNotExist },
		StatFn:       func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		GetenvFn:     func(string) string { return "" },
		RunVersionFn: func(context.Context, string) string { return "" },
	}
	restarted, err := uiapp.New(nil, reopened, uiapp.Options{
		Dialogs: &stubDialogs{},
		AIMgr:   ai.NewManager(reopened, reopened.RuntimeDir(), ai.ManagerOptions{Scanner: emptyScanner}),
	})
	if err != nil {
		_ = reopened.Close()
		t.Fatalf("restart app: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })

	if i18n.Current() != i18n.LanguageEn {
		t.Fatalf("expected restarted app to restore language en, got %q", i18n.Current())
	}
	if restarted.Language.Peek() != string(i18n.LanguageEn) {
		t.Fatalf("expected restarted app language signal en, got %q", restarted.Language.Peek())
	}
}

func TestLanguageSwitchRerendersSettingsModal(t *testing.T) {
	t.Cleanup(func() { i18n.Set(string(i18n.LanguageZhCN)) })

	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click settings button: %v", err)
	}
	tt.Frame()
	if !app.SettingsOpen.Peek() {
		t.Fatal("expected settings modal to open")
	}
	if !tt.HasText("界面语言") {
		t.Fatalf("expected language card in settings modal, got %q", tt.Texts())
	}
	if !tt.HasText("简体中文") {
		t.Fatalf("expected zh-CN language button label, got %q", tt.Texts())
	}

	app.SetLanguage("en")
	tt.Frame()
	if !tt.HasText("English") {
		t.Fatalf("expected language button to re-render as English, got %q", tt.Texts())
	}
	if tt.HasText("简体中文") {
		t.Fatalf("expected zh-CN button label to disappear after switching to English, got %q", tt.Texts())
	}

	app.SetLanguage("zh-CN")
	tt.Frame()
	if !tt.HasText("简体中文") {
		t.Fatalf("expected language button to re-render as 简体中文, got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func waitForCondition(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestChooseDataDirRollsBackWhenTargetStoreFailsToOpen(t *testing.T) {
	newDataDir := filepath.Join(t.TempDir(), "target-data")
	targetErr := errors.New("injected target open failure")
	openStoreFn := func(ctx context.Context, dir string) (*store.Store, error) {
		if strings.EqualFold(filepath.Clean(dir), filepath.Clean(newDataDir)) {
			return nil, targetErr
		}
		return store.Open(ctx, dir)
	}
	app, cfgMgr, _ := newTestApp(t, &stubDialogs{pickDir: newDataDir}, uiapp.Options{OpenStoreFn: openStoreFn})
	originalDir := cfgMgr.DataDir()

	app.ChooseDataDir()
	waitForCondition(t, "target open failure rollback", func() bool {
		return app.ErrorMessage.Peek() != "" && app.Store() != nil && cfgMgr.DataDir() == originalDir
	})

	msg := app.ErrorMessage.Peek()
	if !strings.Contains(msg, "打开新数据目录数据库失败") || !strings.Contains(msg, targetErr.Error()) {
		t.Fatalf("expected target open failure details, got %q", msg)
	}
	if app.DataDir.Peek() != originalDir {
		t.Fatalf("expected displayed data dir to remain %q, got %q", originalDir, app.DataDir.Peek())
	}
	cur := app.Store()
	courses, err := cur.ListCourses(context.Background())
	if err != nil {
		t.Fatalf("expected rolled-back store to be usable: %v", err)
	}
	if len(courses) == 0 {
		t.Fatal("expected rolled-back store to retain seed courses")
	}
}

func TestChooseDataDirClearsStoreWhenRollbackReopenFails(t *testing.T) {
	newDataDir := filepath.Join(t.TempDir(), "target-data")
	openStoreFn := func(context.Context, string) (*store.Store, error) {
		return nil, errors.New("injected open failure")
	}
	app, cfgMgr, _ := newTestApp(t, &stubDialogs{pickDir: newDataDir}, uiapp.Options{OpenStoreFn: openStoreFn})
	originalDir := cfgMgr.DataDir()

	app.ChooseDataDir()
	waitForCondition(t, "failed rollback cleared store", func() bool {
		return app.ErrorMessage.Peek() != "" && app.Store() == nil && cfgMgr.DataDir() == originalDir
	})

	msg := app.ErrorMessage.Peek()
	if !strings.Contains(msg, "打开新数据目录数据库失败") {
		t.Fatalf("expected original target open failure, got %q", msg)
	}
	if !strings.Contains(msg, "重新打开原数据目录") {
		t.Fatalf("expected rollback reopen failure detail, got %q", msg)
	}
	if app.DataDir.Peek() != originalDir {
		t.Fatalf("expected displayed data dir to remain %q, got %q", originalDir, app.DataDir.Peek())
	}
}

func TestChooseDataDirRestoresStoreWhenSwitchMigrationFails(t *testing.T) {
	newDataDir := filepath.Join(t.TempDir(), "existing-target")
	if err := os.MkdirAll(newDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDataDir, "stale.txt"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, cfgMgr, _ := newTestApp(t, &stubDialogs{pickDir: newDataDir})
	originalDir := cfgMgr.DataDir()

	app.ChooseDataDir()
	waitForCondition(t, "migration failure rollback", func() bool {
		return app.ErrorMessage.Peek() != "" && app.Store() != nil && cfgMgr.DataDir() == originalDir
	})

	msg := app.ErrorMessage.Peek()
	if !strings.Contains(msg, "切换数据目录失败") {
		t.Fatalf("expected migration switch failure detail, got %q", msg)
	}
	if app.DataDir.Peek() != originalDir {
		t.Fatalf("expected displayed data dir to remain %q, got %q", originalDir, app.DataDir.Peek())
	}
	if _, err := app.Store().ListCourses(context.Background()); err != nil {
		t.Fatalf("expected store reopened after migration failure: %v", err)
	}
}
