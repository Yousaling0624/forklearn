package uiapp_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/config"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

type stubDialogs struct {
	confirmDelete bool
	deleteErr     error
	pickDir       string
	pickErr       error
	pickFiles     []string
	pickFilesErr  error
	deleteCalls   int
	pickCalls     int
	pickFileCalls int
}

func (d *stubDialogs) ConfirmDeleteCourse(_ model.Course) (bool, error) {
	d.deleteCalls++
	return d.confirmDelete, d.deleteErr
}

func (d *stubDialogs) PickDirectory(_ string) (string, error) {
	d.pickCalls++
	return d.pickDir, d.pickErr
}

func (d *stubDialogs) PickImportFiles() ([]string, error) {
	d.pickFileCalls++
	return d.pickFiles, d.pickFilesErr
}

func newTestApp(t *testing.T, dialogs uiapp.DialogHost, extra ...uiapp.Options) (*uiapp.App, *config.Manager, *store.Store) {
	t.Helper()
	ctx := context.Background()
	cfgMgr, err := config.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("new config manager: %v", err)
	}
	st, err := store.Open(ctx, cfgMgr.DataDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if _, err := st.EnsureBuiltinSeed(ctx); err != nil {
		_ = st.Close()
		t.Fatalf("ensure builtin seed: %v", err)
	}
	hasAIMgr := false
	for _, opt := range extra {
		if opt.AIMgr != nil {
			hasAIMgr = true
			break
		}
	}
	if !hasAIMgr {
		emptyScanner := &ai.CLIScanner{
			RuntimeDir:   st.RuntimeDir(),
			LookPathFn:   func(string) (string, error) { return "", os.ErrNotExist },
			StatFn:       func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
			GetenvFn:     func(string) string { return "" },
			RunVersionFn: func(context.Context, string) string { return "" },
		}
		extra = append(extra, uiapp.Options{
			AIMgr: ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{Scanner: emptyScanner}),
		})
	}
	opts := append([]uiapp.Options{{Dialogs: dialogs}}, extra...)
	app, err := uiapp.New(cfgMgr, st, opts...)
	if err != nil {
		_ = st.Close()
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(func() {
		if active := app.Store(); active != nil {
			_ = active.Close()
		}
	})
	return app, cfgMgr, st
}

func waitUntil(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
}

func TestDefaultMountAndDualViewSwitch(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	if !tt.HasText("Transformer 与注意力机制精读") {
		t.Fatalf("expected default seed course title, got %q", tt.Texts())
	}
	if app.ViewMode.Peek() != uiapp.ViewModeTree {
		t.Fatalf("expected default view mode to be tree, got %d", app.ViewMode.Peek())
	}

	if err := tt.Click("沉浸分屏研读"); err != nil {
		t.Fatalf("click study mode: %v", err)
	}
	tt.Frame()
	if app.ViewMode.Peek() != uiapp.ViewModeStudy {
		t.Fatalf("expected study view mode, got %d", app.ViewMode.Peek())
	}
	if !tt.HasText("课程目录") {
		t.Fatalf("expected outline pane in study split view, got %q", tt.Texts())
	}

	if err := tt.Click("学习树拓扑"); err != nil {
		t.Fatalf("click tree mode: %v", err)
	}
	tt.Frame()
	if app.ViewMode.Peek() != uiapp.ViewModeTree {
		t.Fatalf("expected tree view mode, got %d", app.ViewMode.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestGlobalSearchAndJumpToNode(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	initialNodeID := app.ActiveNodeID.Peek()

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.SearchOpen.Peek() {
		t.Fatal("expected Ctrl/Cmd+K to open global search modal")
	}

	tt.Type("Softmax")
	waitUntil(t, tt, "search results for Softmax", func() bool {
		return len(app.SearchHits.Peek()) > 0
	})

	hits := app.SearchHits.Peek()
	var targetHit model.SearchHit
	for _, h := range hits {
		if h.NodeID != initialNodeID {
			targetHit = h
			break
		}
	}
	if targetHit.NodeID == "" {
		targetHit = hits[0]
	}

	if err := tt.Click(targetHit.Title); err != nil {
		t.Fatalf("click search hit %q: %v", targetHit.Title, err)
	}
	tt.Frame()

	if app.SearchOpen.Peek() {
		t.Fatal("expected search modal to close after clicking hit")
	}
	if app.ActiveNodeID.Peek() != targetHit.NodeID {
		t.Fatalf("expected active node %q, got %q", targetHit.NodeID, app.ActiveNodeID.Peek())
	}
	if app.ViewMode.Peek() != uiapp.ViewModeStudy {
		t.Fatalf("expected jump from search to open study view, got %d", app.ViewMode.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestCreateSwitchAndDeleteCourse(t *testing.T) {
	dialogs := &stubDialogs{confirmDelete: true}
	app, _, _ := newTestApp(t, dialogs)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	seedCourseID := app.ActiveCourseID.Peek()

	if err := tt.Click("新建课程"); err != nil {
		t.Fatalf("click new course: %v", err)
	}
	tt.Frame()
	if !app.NewCourseOpen.Peek() {
		t.Fatal("expected new course modal to open")
	}

	tt.Type("编译原理精读")
	if err := tt.Click("创建课程"); err != nil {
		t.Fatalf("click submit new course: %v", err)
	}

	waitUntil(t, tt, "new course created and activated", func() bool {
		return len(app.Courses.Peek()) == 2 && app.ActiveCourse.Peek().Title == "编译原理精读"
	})

	newCourseID := app.ActiveCourseID.Peek()
	if newCourseID == seedCourseID {
		t.Fatal("expected active course to switch to newly created course")
	}
	if len(app.Nodes.Peek()) != 1 || app.Nodes.Peek()[0].Title != "编译原理精读" {
		t.Fatalf("expected newly created course to have 1 root node, got %+v", app.Nodes.Peek())
	}

	if err := tt.Click("切换课程"); err != nil {
		t.Fatalf("open course switcher menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Transformer 与注意力机制精读"); err != nil {
		t.Fatalf("choose seed course from popover menu: %v", err)
	}

	waitUntil(t, tt, "switched back to seed course", func() bool {
		return app.ActiveCourseID.Peek() == seedCourseID && len(app.Nodes.Peek()) > 1
	})

	app.SelectCourse(newCourseID, "")
	waitUntil(t, tt, "selected new course before delete", func() bool {
		return app.ActiveCourseID.Peek() == newCourseID && len(app.Nodes.Peek()) == 1
	})

	if err := tt.Click("切换课程"); err != nil {
		t.Fatalf("open course switcher menu for delete: %v", err)
	}
	tt.Frame()
	if err := tt.Click("删除当前课程…"); err != nil {
		t.Fatalf("click delete course menu item: %v", err)
	}
	waitUntil(t, tt, "course deleted and refreshed", func() bool {
		return len(app.Courses.Peek()) == 1 && app.ActiveCourseID.Peek() == seedCourseID
	})
	if dialogs.deleteCalls != 1 {
		t.Fatalf("expected 1 delete confirmation call, got %d", dialogs.deleteCalls)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestChooseCustomDataDir(t *testing.T) {
	newDataDir := filepath.Join(t.TempDir(), "custom-forklearn-data")
	dialogs := &stubDialogs{pickDir: newDataDir}
	app, cfgMgr, _ := newTestApp(t, dialogs)
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	if err := tt.Click("数据目录"); err != nil {
		t.Fatalf("click data dir button: %v", err)
	}

	waitUntil(t, tt, "data directory switched", func() bool {
		return app.DataDir.Peek() == newDataDir
	})

	if dialogs.pickCalls != 1 {
		t.Fatalf("expected 1 directory picker call, got %d", dialogs.pickCalls)
	}
	if cfgMgr.DataDir() != newDataDir {
		t.Fatalf("expected config manager data dir %q, got %q", newDataDir, cfgMgr.DataDir())
	}
	if _, err := os.Stat(filepath.Join(newDataDir, "forklearn.db")); err != nil {
		t.Fatalf("expected migrated forklearn.db in new data dir: %v", err)
	}
	if len(app.Courses.Peek()) == 0 || app.Courses.Peek()[0].Title != "Transformer 与注意力机制精读" {
		t.Fatalf("expected migrated courses available in new store, got %+v", app.Courses.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestDragDropMultipleMarkdownFilesImportsAsync(t *testing.T) {
	// Keep auto outline planning idle so background AI work doesn't race TempDir cleanup.
	app, _, st := newTestApp(t, &stubDialogs{}, uiapp.Options{LectureEngine: func() ai.Engine { return nil }})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	beforeNodes := len(app.Nodes.Peek())

	dropDir := t.TempDir()
	f10 := filepath.Join(dropDir, "第10章 总结.md")
	f1 := filepath.Join(dropDir, "第1章 拖放导论.md")
	f2 := filepath.Join(dropDir, "第2章 异步管线.md")

	if err := os.WriteFile(f10, []byte("# 第十章 总结\n\n全书回顾。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f1, []byte("# 第一章 拖放导论\n\n## 1.1 拖放入口\n\n支持拖入多份 Markdown。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("# 第二章 异步管线\n\n自然排序合并。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if ok := tt.DropFiles(ui.Point{X: 640, Y: 400}, f10, f1, f2); !ok {
		t.Fatal("expected DropFiles to hit root file-drop handler")
	}

	waitUntil(t, tt, "async drag-and-drop import completed and refreshed nodes", func() bool {
		return !app.ImportBusy.Peek() && len(app.Nodes.Peek()) >= beforeNodes+4
	})

	// Verify natural sort order among newly added chapters rendered in the GPU tree layout.
	layout := app.ComputeTreeLayout()
	var foundCh1, foundCh10 bool
	for _, box := range layout.Nodes {
		if box.Node.Title == "第一章 拖放导论" {
			foundCh1 = true
		}
		if box.Node.Title == "第十章 总结" {
			foundCh10 = true
		}
	}
	if !foundCh1 || !foundCh10 {
		t.Fatalf("expected imported chapter titles present in GPU tree layout (foundCh1=%v foundCh10=%v)", foundCh1, foundCh10)
	}

	course := app.ActiveCourse.Peek()
	sourcePath := filepath.Join(st.CourseMaterialsDir(course.DirName), "source.md")
	rawSource, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("expected merged materials/source.md: %v", err)
	}
	srcStr := string(rawSource)
	idx1 := strings.Index(srcStr, "# 第一章 拖放导论")
	idx2 := strings.Index(srcStr, "# 第二章 异步管线")
	idx10 := strings.Index(srcStr, "# 第十章 总结")
	if idx1 < 0 || idx2 < 0 || idx10 < 0 || !(idx1 < idx2 && idx2 < idx10) {
		t.Fatalf("expected natural sort order in merged source.md (idx1=%d idx2=%d idx10=%d)", idx1, idx2, idx10)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestPasteMarkdownImportModal(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{LectureEngine: func() ai.Engine { return nil }})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	beforeNodes := len(app.Nodes.Peek())

	if err := tt.Click("导入资料"); err != nil {
		t.Fatalf("click import button: %v", err)
	}
	tt.Frame()
	if !app.ImportModalOpen.Peek() {
		t.Fatal("expected import modal to open")
	}

	if err := tt.Click("粘贴文本建课"); err != nil {
		t.Fatalf("switch to paste tab: %v", err)
	}
	tt.Frame()

	app.ImportPasteTitle.Set("线性代数速览")
	app.ImportPasteContent.Set("# 特征值与特征向量\n\n## 几何意义\n\n线性变换下的伸缩方向。\n")
	tt.Frame()

	if err := tt.Click("开始导入"); err != nil {
		t.Fatalf("click start import: %v", err)
	}

	waitUntil(t, tt, "pasted markdown imported", func() bool {
		return !app.ImportBusy.Peek() && len(app.Nodes.Peek()) >= beforeNodes+2
	})

	if !tt.HasText("特征值与特征向量") {
		t.Fatalf("expected pasted chapter in UI, got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestSettingsModalOneClickInstallerUI(t *testing.T) {
	rtDir := t.TempDir()
	rtMgr := runtimeenv.NewManager(rtDir)
	rtMgr.DiskFreeFn = func(string) (uint64, error) { return 20 * 1024 * 1024 * 1024, nil }
	// Pre-place stub uv binary so installer goes straight to CmdRunner without network access.
	if err := os.MkdirAll(rtMgr.BinDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rtMgr.UVPath(), []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	rtMgr.CmdRunner = func(ctx context.Context, _ string, _ []string, _ []string, _ string, onLine func(string)) error {
		return runtimeenv.SplitProgressLines(strings.NewReader("Fetching 35%\rInstalling markitdown 90%\rInstalled markitdown\n"), onLine)
	}

	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{RuntimeMgr: rtMgr})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click settings button: %v", err)
	}
	tt.Frame()
	if !app.SettingsOpen.Peek() {
		t.Fatal("expected settings modal to open")
	}

	if err := tt.Click("一键安装 MarkItDown"); err != nil {
		t.Fatalf("click install markitdown: %v", err)
	}

	waitUntil(t, tt, "one-click installer finished", func() bool {
		return !app.InstallBusy.Peek() && app.InstallStage.Peek() == runtimeenv.StageDone
	})

	if !strings.Contains(app.InstallLogs.Peek(), "Installing markitdown 90%") {
		t.Fatalf("expected carriage-return split progress in install logs, got %q", app.InstallLogs.Peek())
	}
	if app.InstallPercent.Peek() != 1.0 {
		t.Fatalf("expected 100%% progress on completion, got %v", app.InstallPercent.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}
