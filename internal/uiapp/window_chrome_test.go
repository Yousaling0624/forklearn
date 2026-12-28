package uiapp_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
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

func saveWindowChromeScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("FORKLEARN_VERIFY_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create screenshot dir %s: %v", dir, err)
	}
	tt.Frame()
	img := tt.Image()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create screenshot %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode screenshot %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close screenshot %s: %v", path, err)
	}
	t.Logf("saved screenshot %s (%dx%d)", path, img.Rect.Dx(), img.Rect.Dy())
}

func assertWindowControlInBounds(t *testing.T, tt *ui.Tester, width, height float32, labels ...string) {
	t.Helper()
	for _, label := range labels {
		rect, ok := tt.Find(label)
		if !ok || rect.W <= 0 || rect.H <= 0 {
			t.Fatalf("expected window control %q to render, rect=%+v ok=%v texts=%q", label, rect, ok, tt.Texts())
		}
		if rect.X < 0 || rect.Y < 0 || rect.X+rect.W > width+0.5 || rect.Y+rect.H > height+0.5 {
			t.Fatalf("window control %q overflows %gx%g viewport: %+v", label, width, height, rect)
		}
		if rect.W < 32 || rect.H < 32 {
			t.Fatalf("window control %q was squeezed: rect=%+v", label, rect)
		}
	}
}

// TestWindowChromeControlsAttachAfterMount reproduces main.go's lifecycle:
// mygo.NewWindow mounts the view (via SetIcon's settleShow on Windows) before
// app.AttachWindow provides the native window controls. The controls must
// appear reactively, stay in the top-right of the viewport, and drive the
// attached window.
func TestWindowChromeControlsAttachAfterMount(t *testing.T) {
	controls := &stubWindowControls{}
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()

	for _, label := range []string{"最小化", "最大化"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("did not expect %q before window controls are attached", label)
		}
	}
	if rect := tt.MaximizeButton(); rect != (ui.Rect{}) {
		t.Fatalf("expected no maximize button before attachment, got %+v", rect)
	}

	app.SetWindowControls(controls)
	tt.Frame()

	assertWindowControlInBounds(t, tt, 1280, 820, "最小化", "最大化", "关闭")
	closeRect, _ := tt.Find("关闭")
	if rightGap := 1280 - (closeRect.X + closeRect.W); rightGap > 40 {
		t.Fatalf("expected close button at the top-right edge, rect=%+v rightGap=%g", closeRect, rightGap)
	}
	settingsRect, ok := tt.Find("设置")
	if !ok {
		t.Fatal("expected settings button in top bar")
	}
	if settingsRect.X+settingsRect.W > closeRect.X {
		t.Fatalf("expected window controls to the right of settings: settings=%+v close=%+v", settingsRect, closeRect)
	}
	for _, label := range []string{"最小化", "最大化", "关闭"} {
		rect, _ := tt.Find(label)
		t.Logf("%s rect: %+v", label, rect)
	}
	saveWindowChromeScreenshot(t, tt, "desktop_topbar_controls.png")

	if err := tt.Click("最小化"); err != nil {
		t.Fatalf("click minimize: %v", err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatalf("click maximize: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	minimize, toggle, closeCount := controls.counts()
	if minimize != 1 || toggle != 1 || closeCount != 1 {
		t.Fatalf("control calls = minimize:%d toggle:%d close:%d, want 1/1/1", minimize, toggle, closeCount)
	}

	app.WindowMaximized.Set(true)
	tt.Frame()
	assertWindowControlInBounds(t, tt, 1280, 820, "向下还原")
	if _, ok := tt.Find("最大化"); ok {
		t.Fatal("expected maximize label to switch to restore when maximized")
	}
	app.WindowMaximized.Set(false)
	tt.Frame()
	assertWindowControlInBounds(t, tt, 1280, 820, "最大化")

	tt.Resize(960, 640)
	waitUntil(t, tt, "narrow layout after controls attached", func() bool {
		return app.LayoutNarrow.Peek()
	})
	tt.Frame()
	assertWindowControlInBounds(t, tt, 960, 640, "设置", "最小化", "最大化", "关闭")
	saveWindowChromeScreenshot(t, tt, "desktop_topbar_controls_960.png")

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestWindowChromeControlsAttachedBeforeMount(t *testing.T) {
	controls := &stubWindowControls{}
	app, _, _ := newTestApp(t, &stubDialogs{})
	app.SetWindowControls(controls)

	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()

	assertWindowControlInBounds(t, tt, 1280, 820, "最小化", "最大化", "关闭")
	if err := tt.Click("最小化"); err != nil {
		t.Fatalf("click minimize: %v", err)
	}
	if err := tt.Click("最大化"); err != nil {
		t.Fatalf("click maximize: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	minimize, toggle, closeCount := controls.counts()
	if minimize != 1 || toggle != 1 || closeCount != 1 {
		t.Fatalf("control calls = minimize:%d toggle:%d close:%d, want 1/1/1", minimize, toggle, closeCount)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func countWindowChromePixels(img *image.RGBA, r ui.Rect, match func(color.RGBA) bool) int {
	x0, x1 := int(r.X), int(r.X+r.W)
	y0, y1 := int(r.Y), int(r.Y+r.H)
	if x0 < img.Rect.Min.X {
		x0 = img.Rect.Min.X
	}
	if y0 < img.Rect.Min.Y {
		y0 = img.Rect.Min.Y
	}
	if x1 > img.Rect.Max.X {
		x1 = img.Rect.Max.X
	}
	if y1 > img.Rect.Max.Y {
		y1 = img.Rect.Max.Y
	}
	count := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if match(img.RGBAAt(x, y)) {
				count++
			}
		}
	}
	return count
}

func TestWindowChromeControlsThemesAndHover(t *testing.T) {
	controls := &stubWindowControls{}
	app, _, _ := newTestApp(t, &stubDialogs{})
	tt := ui.NewTester(app.View, 1280, 820)
	defer tt.Close()
	tt.Frame()
	app.SetWindowControls(controls)
	tt.Frame()

	labels := []string{"最小化", "最大化", "关闭"}
	rects := make(map[string]ui.Rect, len(labels))
	img := tt.Image()
	for _, label := range labels {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("expected %q to render", label)
		}
		rects[label] = rect
		darkPixels := countWindowChromePixels(img, rect, func(c color.RGBA) bool {
			return c.R < 180 && c.G < 180 && c.B < 180
		})
		if darkPixels == 0 {
			t.Fatalf("expected visible %q icon pixels in light theme, rect=%+v", label, rect)
		}
	}

	// Hovering Close fills the button with Windows red and paints a white ×.
	if err := tt.Hover("关闭"); err != nil {
		t.Fatalf("hover close: %v", err)
	}
	tt.Frame()
	img = tt.Image()
	closeRect := rects["关闭"]
	cx := int(closeRect.X + closeRect.W/2)
	topY := int(closeRect.Y) + 4
	if bg := img.RGBAAt(cx, topY); bg.R < 220 || bg.G > 40 || bg.B > 60 {
		t.Fatalf("expected close hover background near #E81123, got #%02X%02X%02X", bg.R, bg.G, bg.B)
	}
	centerY := int(closeRect.Y + closeRect.H/2)
	if icon := img.RGBAAt(cx, centerY); icon.R < 230 || icon.G < 230 || icon.B < 230 {
		t.Fatalf("expected white close hover ×, got #%02X%02X%02X", icon.R, icon.G, icon.B)
	}

	// Hovering Minimize brightens its stroke from secondary to primary ink.
	if err := tt.Hover("最小化"); err != nil {
		t.Fatalf("hover minimize: %v", err)
	}
	tt.Frame()
	img = tt.Image()
	minRect := rects["最小化"]
	primaryPixels := countWindowChromePixels(img, minRect, func(c color.RGBA) bool {
		return c.R < 40 && c.G < 40 && c.B < 40
	})
	if primaryPixels == 0 {
		t.Fatalf("expected minimize hover icon to use primary ink, rect=%+v", minRect)
	}

	// Dark theme keeps all three icons visible in the secondary text color.
	tt.SetDark(true)
	tt.Frame()
	img = tt.Image()
	for _, label := range labels {
		rect := rects[label]
		lightPixels := countWindowChromePixels(img, rect, func(c color.RGBA) bool {
			return c.R > 130 && c.G > 130 && c.B > 130
		})
		if lightPixels == 0 {
			t.Fatalf("expected visible %q icon pixels in dark theme, rect=%+v", label, rect)
		}
	}
	saveWindowChromeScreenshot(t, tt, "desktop_topbar_controls_dark.png")

	// Maximized state swaps the maximize square for the restore glyph and
	// keeps it visible.
	app.WindowMaximized.Set(true)
	tt.Frame()
	restoreRect, ok := tt.Find("向下还原")
	if !ok {
		t.Fatal("expected restore button when maximized")
	}
	if lightPixels := countWindowChromePixels(tt.Image(), restoreRect, func(c color.RGBA) bool {
		return c.R > 130 && c.G > 130 && c.B > 130
	}); lightPixels == 0 {
		t.Fatalf("expected visible restore icon pixels in dark theme, rect=%+v", restoreRect)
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
