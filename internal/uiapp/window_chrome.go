package uiapp

import (
	"forklearn/internal/i18n"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WindowControls is the subset of a native window that ForkLearn's custom
// title bar drives. main.go attaches a real *mygo.Window through AttachWindow;
// headless tests can inject a stub through Options.WindowControls.
type WindowControls interface {
	Minimize()
	ToggleMaximize()
	Close()
	IsMaximized() bool
}

// mygoWindowControls adapts *mygo.Window to WindowControls.
type mygoWindowControls struct {
	win *mygo.Window
}

func (c mygoWindowControls) Minimize()         { c.win.Minimize() }
func (c mygoWindowControls) ToggleMaximize()   { c.win.ToggleMaximize() }
func (c mygoWindowControls) Close()            { c.win.Close() }
func (c mygoWindowControls) IsMaximized() bool { return c.win.IsMaximized() }

// AttachWindow wires the native window into the custom title bar: the custom
// controls drive win, and maximize/restore changes sync back into
// WindowMaximized on the UI thread. Call it on the main thread right after
// creating the window.
func (a *App) AttachWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	a.chromeMu.Lock()
	for _, off := range a.windowHooksOff {
		if off != nil {
			off()
		}
	}
	a.windowControls = mygoWindowControls{win: win}
	offMax := win.OnMaximize(func() { a.setWindowMaximized(true) })
	offUnmax := win.OnUnmaximize(func() { a.setWindowMaximized(false) })
	a.windowHooksOff = []func(){offMax, offUnmax}
	a.chromeMu.Unlock()

	a.setWindowMaximized(win.IsMaximized())
}

func (a *App) setWindowMaximized(maximized bool) {
	if a.WindowMaximized == nil {
		return
	}
	a.WindowMaximized.Set(maximized)
}

func (a *App) currentWindowControls() WindowControls {
	a.chromeMu.RLock()
	defer a.chromeMu.RUnlock()
	return a.windowControls
}

var (
	windowMinimizeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round"><path d="M4 8h8"/></svg>`))
	windowMaximizeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round"><rect x="4" y="4" width="8" height="8" rx="1.2"/></svg>`))
	windowRestoreIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round" stroke-linecap="round"><rect x="5.5" y="3.5" width="7" height="7" rx="1.1"/><path d="M3.5 6v5.4a1.1 1.1 0 0 0 1.1 1.1H10"/></svg>`))
	windowCloseIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round"><path d="M4.2 4.2l7.6 7.6M11.8 4.2l-7.6 7.6"/></svg>`))

	windowControlsSeparatorStyle = s.Of(
		s.Width(1),
		s.Height(16),
		s.Background(macSeparator),
		s.NoShrink(true),
	)
	windowControlsRowStyle = s.Of(
		s.Align(s.Center),
		s.Gap(2),
		s.NoShrink(true),
	)
	windowControlIconStyle = s.Of(
		s.Width(14),
		s.Height(14),
	)
	windowControlBtnStyle = s.Of(
		s.Width(32),
		s.Height(32),
		s.Padding(0),
		s.Radius(6),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.TextColor(macTextSecondary),
		s.Hover(s.Background(macHoverBg), s.TextColor(macTextPrimary)),
		s.Pressed(s.Background(macControlHover), s.TextColor(macTextPrimary)),
	)
	windowCloseBtnStyle = s.Of(
		s.Width(32),
		s.Height(32),
		s.Padding(0),
		s.Radius(6),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.TextColor(macTextSecondary),
		s.Hover(s.Background(s.Hex("#E81123")), s.TextColor(s.Hex("#FFFFFF"))),
		s.Pressed(s.Background(s.Hex("#C50F1F")), s.TextColor(s.Hex("#FFFFFF"))),
	)
)

// renderWindowControls draws the right-aligned hairline separator and the
// custom minimize / maximize-restore / close buttons.
func (a *App) renderWindowControls(controls WindowControls) {
	ui.Box().Style(windowControlsSeparatorStyle)
	ui.Row().Style(windowControlsRowStyle).Children(func() {
		ui.Button("").
			Label(i18n.T("最小化")).
			Tooltip(i18n.T("最小化")).
			Style(windowControlBtnStyle).
			OnClick(controls.Minimize).
			Children(func() {
				ui.Icon(windowMinimizeIcon).Style(windowControlIconStyle)
			})

		maxLabel := func() string {
			if a.WindowMaximized.Get() {
				return i18n.T("向下还原")
			}
			return i18n.T("最大化")
		}
		ui.Button("").
			Label(maxLabel).
			Tooltip(maxLabel).
			Style(windowControlBtnStyle).
			MaximizeButton().
			OnClick(controls.ToggleMaximize).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.WindowMaximized.Get() {
						return windowRestoreIcon
					}
					return windowMaximizeIcon
				}).Style(windowControlIconStyle)
			})

		ui.Button("").
			Label(i18n.T("关闭")).
			Tooltip(i18n.T("关闭")).
			Style(windowCloseBtnStyle).
			OnClick(controls.Close).
			Children(func() {
				ui.Icon(windowCloseIcon).Style(windowControlIconStyle)
			})
	})
}
