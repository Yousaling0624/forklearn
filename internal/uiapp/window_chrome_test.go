package uiapp_test

import (
	"sync"
	"testing"

	"forklearn/internal/uiapp"

	"github.com/egoist/mygo/ui"
)

type stubWindowControls struct {
	mu        sync.Mutex
	minimizes int
	toggles   int
	closes    int
	maximized bool
}

func (s *stubWindowControls) Minimize() {
	s.mu.Lock()
	s.minimizes++
	s.mu.Unlock()
}

func (s *stubWindowControls) ToggleMaximize() {
	s.mu.Lock()
	s.toggles++
	s.mu.Unlock()
}

func (s *stubWindowControls) Close() {
	s.mu.Lock()
	s.closes++
	s.mu.Unlock()
}

func (s *stubWindowControls) IsMaximized() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maximized
}

func (s *stubWindowControls) counts() (minimize, toggle, close int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.minimizes, s.toggles, s.closes
}

func TestWindowChromeControlsAttached(t *testing.T) {
	controls := &stubWindowControls{}
	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{WindowControls: controls})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	for _, label := range []string{"最小化", "最大化", "关闭"} {
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.H <= 0 {
			t.Fatalf("expected window control %q to render, rect=%+v ok=%v texts=%q", label, rect, ok, tt.Texts())
		}
	}
	if info, ok := tt.AccessNamed("最大化"); !ok || info.Role != ui.RoleButton || info.Description != "最大化" {
		t.Fatalf("maximize accessible info = %+v, ok=%v", info, ok)
	}
	if got := tt.MaximizeButton(); got.W <= 0 || got.H <= 0 {
		t.Fatalf("expected maximize button rect for snap layouts, got %+v", got)
	}

	if err := tt.Click("最小化"); err != nil {
		t.Fatalf("click minimize: %v", err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatalf("click maximize: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	minimize, toggle, close := controls.counts()
	if minimize != 1 || toggle != 1 || close != 1 {
		t.Fatalf("control calls = minimize:%d toggle:%d close:%d, want 1/1/1", minimize, toggle, close)
	}

	app.WindowMaximized.Set(true)
	tt.Frame()
	if _, ok := tt.Find("最大化"); ok {
		t.Fatal("expected maximize label to switch to restore when maximized")
	}
	restoreRect, ok := tt.Find("向下还原")
	if !ok || restoreRect.W <= 0 || restoreRect.H <= 0 {
		t.Fatalf("expected restore button when maximized, rect=%+v ok=%v", restoreRect, ok)
	}
	if info, ok := tt.AccessNamed("向下还原"); !ok || info.Description != "向下还原" {
		t.Fatalf("restore accessible info = %+v, ok=%v", info, ok)
	}
	if err := tt.Click("向下还原"); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	if _, toggle, _ = controls.counts(); toggle != 2 {
		t.Fatalf("toggle calls = %d, want 2", toggle)
	}

	app.WindowMaximized.Set(false)
	tt.Frame()
	if _, ok := tt.Find("向下还原"); ok {
		t.Fatal("expected restore label to switch back to maximize")
	}
	if _, ok := tt.Find("最大化"); !ok {
		t.Fatal("expected maximize button after unmaximizing")
	}

	// Empty top bar area drags the window and double-click restores/maximizes.
	if !tt.DragRegionAt(ui.Point{X: 6, Y: 26}) {
		t.Fatal("expected empty top bar area to be a drag region")
	}
	settingsRect, ok := tt.Find("设置")
	if !ok {
		t.Fatal("expected settings button in top bar")
	}
	if tt.DragRegionAt(settingsRect.Center()) {
		t.Fatal("expected top bar buttons not to be drag regions")
	}
	tt.ClickAt(ui.Point{X: 6, Y: 26})
	if tt.WindowDrags() != 1 {
		t.Fatalf("window drags = %d, want 1", tt.WindowDrags())
	}
	tt.ClickCount(ui.Point{X: 6, Y: 26}, 2)
	if tt.TitleBarDoubleClicks() != 1 {
		t.Fatalf("title bar double clicks = %d, want 1", tt.TitleBarDoubleClicks())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestWindowChromeControlsHiddenWithoutAttachment(t *testing.T) {
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	for _, label := range []string{"最小化", "最大化", "向下还原"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("did not expect %q without attached window controls", label)
		}
	}
	if rect := tt.MaximizeButton(); rect != (ui.Rect{}) {
		t.Fatalf("expected no maximize button rect, got %+v", rect)
	}
	for _, label := range []string{"切换课程", "+ 新建", "导入资料", "学习树拓扑", "沉浸分屏研读", "全局搜索", "切换 AI 引擎", "设置"} {
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.H <= 0 {
			t.Fatalf("expected top bar action %q to render, rect=%+v ok=%v", label, rect, ok)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestWindowChromeControlsNarrowLayout(t *testing.T) {
	controls := &stubWindowControls{}
	app, _, _ := newTestApp(t, &stubDialogs{}, uiapp.Options{WindowControls: controls})
	tt := ui.NewTester(app.View, 960, 640)
	defer tt.Close()

	waitUntil(t, tt, "narrow layout", func() bool {
		return app.LayoutNarrow.Peek()
	})
	tt.Frame()
	if _, ok := tt.Find("ForkLearn"); ok {
		t.Fatal("expected compact top bar to hide the wordmark in narrow layout")
	}
	for _, label := range []string{"切换课程", "+ 新建", "导入资料", "学习树拓扑", "沉浸分屏研读", "全局搜索", "切换 AI 引擎", "设置", "最小化", "最大化", "关闭"} {
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.H <= 0 {
			t.Fatalf("expected %q to render in narrow top bar, rect=%+v ok=%v", label, rect, ok)
		}
		if rect.X < 0 || rect.X+rect.W > 960.5 {
			t.Fatalf("%q overflows narrow top bar: %+v", label, rect)
		}
	}
	if err := tt.Click("最小化"); err != nil {
		t.Fatalf("click minimize in narrow layout: %v", err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatalf("click maximize in narrow layout: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close in narrow layout: %v", err)
	}
	minimize, toggle, close := controls.counts()
	if minimize != 1 || toggle != 1 || close != 1 {
		t.Fatalf("control calls = minimize:%d toggle:%d close:%d, want 1/1/1", minimize, toggle, close)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}
