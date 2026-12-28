package uiapp

import (
	"fmt"
	"math"
	"strings"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/tree"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 3D exploration tuning constants.
const (
	tree3DOrbitSpeed     float32 = 0.14 // radians per second: slow, dignified auto-orbit
	tree3DAppearSeconds  float32 = 0.36
	tree3DOrbitYawGain   float32 = 0.0062
	tree3DOrbitPitchGain float32 = 0.0048
	tree3DOrbitMaxYawVel float32 = 3.2
	tree3DOrbitMaxPitVel float32 = 2.4
	tree3DFromDamp       float32 = 7.5
	tree3DInertiaDamp    float32 = 4.2
)

// 3D-specific neutral tokens (kept free of purple / neon accents).
var (
	tree3DDotMastered = s.LightDark(s.Hex("#10B981"), s.Hex("#34D399"))
	tree3DDotLearning = s.LightDark(s.Hex("#2563EB"), s.Hex("#3B82F6"))
	tree3DDotTodo     = s.LightDark(s.Hex("#D4D4D8"), s.Hex("#3E3E44"))
	tree3DEdge        = s.LightDark(s.Hex("#D9D9DE"), s.Hex("#34343C"))
	tree3DForkEdge    = s.LightDark(s.Hex("#B4B4BE"), s.Hex("#4A4A55"))
)

const tree3DHoverCardWidth float32 = 268

// tree3DHoverCardStyle is the compact 3D hover / detail card surface.
var tree3DHoverCardStyle = s.Of(
	s.Position(s.Absolute),
	s.Width(tree3DHoverCardWidth),
	s.Padding(12),
	s.Gap(6),
	s.Radius(10),
	s.Background(macElevatedBg),
	s.BorderWidth(1),
	s.BorderColor(macSeparator),
	s.Shadow(hoverCardShadow),
	s.ZIndex(20),
)

type tree3DAppear struct {
	from  tree.Vec3
	start time.Time
}

// tree3DViewState holds non-signal 3D view state owned by the App (UI thread only).
type tree3DViewState struct {
	cur      tree.Camera3D
	curInit  bool
	fitDist  float32
	velYaw   float32
	velPitch float32

	lastFrame time.Time
	courseID  string
	autoFit   bool

	prevVisible map[string]bool
	appearing   map[string]tree3DAppear

	lastProj  tree.Projection3D
	projValid bool
	lastRect  ui.Rect

	anchorOn                      bool
	anchorX, anchorTop, anchorBot float32

	// Pointer drag state lives on the App (not the canvas closure) so it survives view
	// remounts and is shared by the canvas and the interactive detail card overlay.
	dragging    bool
	dragPan     bool
	dragMoved   bool
	pressX      float32
	pressY      float32
	lastX       float32
	lastY       float32
	startYaw    float32
	startPitch  float32
	lastMoveAt  time.Time
	lastMoveYaw float32
	lastMovePit float32
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func abs32f(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// wrapRad normalizes an angle in radians to [-π, π].
func wrapRad(a float32) float32 {
	const twoPi = 2 * math.Pi
	x := math.Mod(float64(a)+math.Pi, twoPi)
	if x < 0 {
		x += twoPi
	}
	return float32(x - math.Pi)
}

func tree3DNow() time.Time {
	if c := ui.Current(); c != nil {
		return c.Now()
	}
	return time.Now()
}

// ComputeTree3DLayout computes the current 3D layout from Peeked signals (safe for Draw & handlers).
func (a *App) ComputeTree3DLayout() tree.Layout3D {
	return tree.ComputeLayout3D(a.Nodes.Peek(), tree.LayoutOptions{
		ActiveNodeID:   a.ActiveNodeID.Peek(),
		Collapsed:      a.TreeCollapsed.Peek(),
		ExerciseCounts: a.ExerciseCounts.Peek(),
	})
}

func (a *App) tree3DGoalCamera() tree.Camera3D {
	return tree.NormalizeCamera3D(tree.Camera3D{
		Yaw:   a.Tree3DYaw.Peek(),
		Pitch: a.Tree3DPitch.Peek(),
		Dist:  a.Tree3DDist.Peek(),
		Target: tree.Vec3{
			X: a.Tree3DTargetX.Peek(),
			Y: a.Tree3DTargetY.Peek(),
			Z: a.Tree3DTargetZ.Peek(),
		},
		FOV:  tree.DefaultFOV3D,
		Near: tree.NearPlane3D,
	})
}

func (a *App) tree3DCurrentCamera() tree.Camera3D {
	if a.tree3D.curInit {
		return tree.NormalizeCamera3D(a.tree3D.cur)
	}
	return a.tree3DGoalCamera()
}

// Tree3DCamera returns the currently rendered 3D camera (for diagnostics and tests).
func (a *App) Tree3DCamera() tree.Camera3D {
	return a.tree3DCurrentCamera()
}

// Tree3DProjection recomputes the current projection at the last canvas size.
func (a *App) Tree3DProjection() tree.Projection3D {
	layout := a.ComputeTree3DLayout()
	w, h := a.canvasSize()
	return tree.ProjectLayout3D(layout, a.tree3DCurrentCamera(), w, h)
}

// Tree3DProjectedNode returns the projected card of nodeID under the current camera.
func (a *App) Tree3DProjectedNode(nodeID string) (tree.ProjectedNode, bool) {
	pn, ok := a.Tree3DProjection().ByID[nodeID]
	return pn, ok
}

// Tree3DCanvasBounds returns the window-space bounds of the 3D canvas as last painted.
func (a *App) Tree3DCanvasBounds() ui.Rect {
	return a.tree3D.lastRect
}

func (a *App) applyTree3DFit(yaw, pitch float32, snap bool) tree.Camera3D {
	layout := a.ComputeTree3DLayout()
	w, h := a.canvasSize()
	cam := tree.FitCamera3D(layout, w, h, yaw, pitch)
	st := &a.tree3D
	st.fitDist = cam.Dist
	st.velYaw, st.velPitch = 0, 0
	a.Tree3DYaw.Set(cam.Yaw)
	a.Tree3DPitch.Set(cam.Pitch)
	a.Tree3DDist.Set(cam.Dist)
	a.Tree3DTargetX.Set(cam.Target.X)
	a.Tree3DTargetY.Set(cam.Target.Y)
	a.Tree3DTargetZ.Set(cam.Target.Z)
	if snap || !st.curInit {
		st.cur = cam
		st.curInit = true
	}
	return cam
}

// fitTree3DCamera refits the camera distance and target around the whole scene while keeping
// the user's current viewing orientation (unless the camera has not been initialized yet).
func (a *App) fitTree3DCamera() {
	if len(a.Nodes.Peek()) == 0 {
		return
	}
	yaw, pitch := float32(tree.DefaultCameraYaw3D), float32(tree.DefaultCameraPitch3D)
	if st := &a.tree3D; st.curInit {
		yaw, pitch = st.cur.Yaw, st.cur.Pitch
	}
	a.applyTree3DFit(yaw, pitch, false)
}

// SetTree3DMode switches between the 2D learning tree canvas and the 3D exploration mode.
func (a *App) SetTree3DMode(on bool) {
	if a.Tree3DMode.Peek() == on {
		return
	}
	a.TreeHoverNodeID.Set("")
	a.Tree3DDetailID.Set("")
	a.Tree3DCardAnchorOn.Set(false)
	st := &a.tree3D
	st.velYaw, st.velPitch = 0, 0
	st.appearing = nil
	st.prevVisible = nil
	st.anchorOn = false
	a.Tree3DOrbit.Set(false)
	if on {
		st.curInit = false
		st.courseID = a.ActiveCourseID.Peek()
		st.autoFit = false
		st.fitDist = 1200
		if len(a.Nodes.Peek()) > 0 {
			a.applyTree3DFit(float32(tree.DefaultCameraYaw3D), float32(tree.DefaultCameraPitch3D), true)
		} else {
			a.Tree3DYaw.Set(float32(tree.DefaultCameraYaw3D))
			a.Tree3DPitch.Set(float32(tree.DefaultCameraPitch3D))
			a.Tree3DDist.Set(1200)
			a.Tree3DTargetX.Set(0)
			a.Tree3DTargetY.Set(0)
			a.Tree3DTargetZ.Set(0)
		}
		a.Tree3DMode.Set(true)
		a.StatusMessage.Set(i18n.T("已切换至 3D 探索模式"))
		return
	}
	st.curInit = false
	a.Tree3DMode.Set(false)
	a.StatusMessage.Set(i18n.T("已切换回 2D 学习树"))
}

// SetTree3DOrbit toggles the slow auto-orbit of the 3D camera.
func (a *App) SetTree3DOrbit(on bool) {
	if a.Tree3DOrbit.Peek() == on {
		return
	}
	st := &a.tree3D
	st.velYaw, st.velPitch = 0, 0
	if st.curInit {
		st.cur.Yaw = wrapRad(st.cur.Yaw)
		if on {
			a.Tree3DYaw.Set(st.cur.Yaw)
			a.Tree3DPitch.Set(st.cur.Pitch)
		} else {
			a.Tree3DYaw.Set(st.cur.Yaw)
		}
	}
	if on {
		a.TreeHoverNodeID.Set("")
	}
	a.Tree3DOrbit.Set(on)
}

// ResetTree3DView returns the camera to the default orientation and fits the whole scene.
func (a *App) ResetTree3DView() {
	st := &a.tree3D
	st.velYaw, st.velPitch = 0, 0
	a.Tree3DOrbit.Set(false)
	if len(a.Nodes.Peek()) == 0 {
		a.Tree3DYaw.Set(float32(tree.DefaultCameraYaw3D))
		a.Tree3DPitch.Set(float32(tree.DefaultCameraPitch3D))
		return
	}
	if st.curInit {
		st.cur.Yaw = wrapRad(st.cur.Yaw)
	}
	layout := a.ComputeTree3DLayout()
	w, h := a.canvasSize()
	cam := tree.FitCamera3D(layout, w, h, float32(tree.DefaultCameraYaw3D), float32(tree.DefaultCameraPitch3D))
	st.fitDist = cam.Dist
	a.Tree3DYaw.Set(cam.Yaw)
	a.Tree3DPitch.Set(cam.Pitch)
	a.Tree3DDist.Set(cam.Dist)
	a.Tree3DTargetX.Set(cam.Target.X)
	a.Tree3DTargetY.Set(cam.Target.Y)
	a.Tree3DTargetZ.Set(cam.Target.Z)
	// Snap the rendered camera so "重置视角" lands exactly on the fitted view.
	st.cur = cam
	st.curInit = true
	st.velYaw, st.velPitch = 0, 0
	st.dragging, st.dragPan, st.dragMoved = false, false, false
	a.StatusMessage.Set(i18n.T("已重置 3D 视角"))
}

// zoomTree3DBy changes the camera distance by factor (>1 zooms in), clamped to the
// 40%–220% relative zoom range around the fitted view.
func (a *App) zoomTree3DBy(factor float32) {
	if factor <= 0 {
		return
	}
	dist := tree.ClampZoomDist3D(a.Tree3DDist.Peek()/factor, a.tree3DFitDist())
	a.Tree3DDist.Set(dist)
}

func (a *App) tree3DFitDist() float32 {
	if base := a.tree3D.fitDist; base > 0 {
		return base
	}
	return 1200
}

func (a *App) tree3DZoomPercentFor(dist float32) int {
	return tree.ZoomPercent3D(dist, a.tree3DFitDist())
}

func (a *App) tree3DPanByPixels(dx, dy float32) {
	st := &a.tree3D
	cam := st.cur
	if !st.curInit {
		cam = a.tree3DGoalCamera()
	}
	_, h := a.canvasSize()
	focal := tree.FocalLength3D(cam, h)
	if focal <= 1 {
		return
	}
	right, up, _ := tree.CameraBasis3D(cam)
	units := cam.Dist / focal
	delta := right.Scale(-dx * units).Add(up.Scale(dy * units))
	t := cam.Target.Add(delta)
	a.Tree3DTargetX.Set(t.X)
	a.Tree3DTargetY.Set(t.Y)
	a.Tree3DTargetZ.Set(t.Z)
	if st.curInit {
		st.cur.Target = t
	}
}

// tree3DFlyTo smoothly moves the camera target onto nodeID and pulls the camera closer to a
// comfortable reading distance (~135% of the fitted view) without ever jumping past the
// relative zoom limits.
func (a *App) tree3DFlyTo(nodeID string) {
	layout := a.ComputeTree3DLayout()
	box, ok := layout.ByID[nodeID]
	if !ok {
		return
	}
	a.Tree3DTargetX.Set(box.Pos.X)
	a.Tree3DTargetY.Set(box.Pos.Y)
	a.Tree3DTargetZ.Set(box.Pos.Z)
	fit := a.tree3DFitDist()
	cur := a.Tree3DDist.Peek()
	next := cur
	if comfort := fit / 1.35; cur > comfort*1.05 {
		next = comfort
	}
	a.Tree3DDist.Set(tree.ClampZoomDist3D(next, fit))
	a.tree3D.velYaw, a.tree3D.velPitch = 0, 0
}

func (a *App) centerActiveNode3D() {
	layout := a.ComputeTree3DLayout()
	activeID := a.ActiveNodeID.Peek()
	box, ok := layout.ByID[activeID]
	if !ok {
		box, ok = layout.ByID[layout.RootID]
	}
	if !ok {
		return
	}
	a.Tree3DTargetX.Set(box.Pos.X)
	a.Tree3DTargetY.Set(box.Pos.Y)
	a.Tree3DTargetZ.Set(box.Pos.Z)
	a.StatusMessage.Set(i18n.Tf("已居中定位：%s", cleanDisplayTitle(box.Node.Title)))
}

// handleTree3DPointer implements orbit / pan / zoom-click pointer interaction for the 3D
// canvas. The same handler is attached to the interactive detail card (with allowClick=false)
// so dragging anywhere over the 3D view rotates the camera instead of being swallowed by the
// overlay card.
func (a *App) handleTree3DPointer(ev ui.PointerEvent, allowClick bool) {
	st := &a.tree3D
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 && ev.Button != 1 {
			return
		}
		if a.TreeHoverNodeID.Peek() != "" {
			a.TreeHoverNodeID.Set("")
		}
		st.dragPan = ev.Button == 1 || ev.Mods&ui.Shift != 0
		st.dragging = true
		st.dragMoved = false
		// Track drag motion in window coordinates rather than element-local ones: a drag
		// may start on the interactive detail card, which follows the projected node while
		// the camera orbits, so its local coordinate frame itself moves mid-drag.
		st.pressX, st.pressY = ev.Window.X, ev.Window.Y
		st.lastX, st.lastY = ev.Window.X, ev.Window.Y
		st.velYaw, st.velPitch = 0, 0
		st.lastMoveAt = time.Time{}
		if st.dragPan {
			if st.curInit {
				a.Tree3DTargetX.Set(st.cur.Target.X)
				a.Tree3DTargetY.Set(st.cur.Target.Y)
				a.Tree3DTargetZ.Set(st.cur.Target.Z)
			}
		} else {
			if st.curInit {
				if a.Tree3DOrbit.Peek() {
					// Bake the orbiting yaw into the goal so the drag edits from here and
					// auto-orbit pauses immediately while the pointer is held.
					st.cur.Yaw = wrapRad(st.cur.Yaw)
					a.Tree3DYaw.Set(st.cur.Yaw)
					a.Tree3DPitch.Set(st.cur.Pitch)
				}
				st.startYaw, st.startPitch = st.cur.Yaw, st.cur.Pitch
			} else {
				goal := a.tree3DGoalCamera()
				st.startYaw, st.startPitch = goal.Yaw, goal.Pitch
			}
			st.lastMoveYaw, st.lastMovePit = st.startYaw, st.startPitch
		}

	case ui.PointerMove:
		if !st.dragging {
			return
		}
		dx := ev.Window.X - st.pressX
		dy := ev.Window.Y - st.pressY
		if !st.dragMoved && dx*dx+dy*dy > 16 {
			st.dragMoved = true
			if a.TreeHoverNodeID.Peek() != "" {
				a.TreeHoverNodeID.Set("")
			}
		}
		if !st.dragMoved {
			return
		}
		if st.dragPan {
			a.tree3DPanByPixels(ev.Window.X-st.lastX, ev.Window.Y-st.lastY)
			st.lastX, st.lastY = ev.Window.X, ev.Window.Y
			return
		}
		yaw := st.startYaw - dx*tree3DOrbitYawGain
		pitch := tree.ClampPitch3D(st.startPitch + dy*tree3DOrbitPitchGain)
		a.Tree3DYaw.Set(yaw)
		a.Tree3DPitch.Set(pitch)
		if st.curInit {
			st.cur.Yaw = yaw
			st.cur.Pitch = pitch
		}
		now := tree3DNow()
		if !st.lastMoveAt.IsZero() {
			if dtS := float32(now.Sub(st.lastMoveAt).Seconds()); dtS > 0.0005 && dtS < 0.25 {
				st.velYaw = clampFloat32((yaw-st.lastMoveYaw)/dtS, -tree3DOrbitMaxYawVel, tree3DOrbitMaxYawVel)
				st.velPitch = clampFloat32((pitch-st.lastMovePit)/dtS, -tree3DOrbitMaxPitVel, tree3DOrbitMaxPitVel)
			}
		}
		st.lastMoveAt = now
		st.lastMoveYaw, st.lastMovePit = yaw, pitch

	case ui.PointerRelease:
		if !st.dragging {
			return
		}
		moved := st.dragMoved
		wasPan := st.dragPan
		st.dragging = false
		st.dragMoved = false
		st.dragPan = false
		if moved {
			if wasPan || a.Tree3DOrbit.Peek() || st.lastMoveAt.IsZero() {
				st.velYaw, st.velPitch = 0, 0
			}
			return
		}
		if wasPan || !allowClick {
			return
		}
		st.velYaw, st.velPitch = 0, 0
		a.tree3DHandleClick(ev.X, ev.Y, ev.Clicks)

	case ui.PointerCancel:
		st.dragging = false
		st.dragMoved = false
		st.dragPan = false
		st.velYaw, st.velPitch = 0, 0
	}
}

func (a *App) tree3DHandleClick(x, y float32, clicks int) {
	w, h := a.canvasSize()
	if w <= 0 || h <= 0 {
		return
	}
	layout := a.ComputeTree3DLayout()
	proj := tree.ProjectLayout3D(layout, a.tree3DCurrentCamera(), w, h)
	if hit, ok := tree.HitTestToggle3D(proj, x, y); ok {
		a.ToggleTreeNodeCollapse(hit.Box.Node.ID)
		return
	}
	if hit, ok := tree.HitTest3D(proj, x, y); ok {
		id := hit.Box.Node.ID
		a.SelectNode(id)
		a.Tree3DDetailID.Set(id)
		a.tree3DFlyTo(id)
		if clicks >= 2 {
			a.ViewMode.Set(ViewModeStudy)
		}
		return
	}
	a.Tree3DDetailID.Set("")
}

// renderTree3DToolbarControls renders the 3D-only toolbar buttons (orbit toggle and view reset).
func (a *App) renderTree3DToolbarControls() {
	ui.Button(i18n.T("环绕")).Style(btnTextStyle, s.When(func() bool { return a.Tree3DOrbit.Get() },
		s.Background(macSelectionBg), s.TextColor(macAccent))).OnClick(func() {
		a.SetTree3DOrbit(!a.Tree3DOrbit.Peek())
	})
	ui.Button(i18n.T("重置视角")).Style(btnTextStyle).OnClick(func() {
		a.ResetTree3DView()
	})
}

func tree3DBoxMetaLabel(box tree.NodeBox3D) string {
	switch box.Node.Kind {
	case model.NodeKindRoot:
		return i18n.T("课程总纲")
	case model.NodeKindChapter:
		if titleHasChapterNumber(box.Node.Title) {
			return i18n.T("章")
		}
		return i18n.Tf("第 %d 章", box.ChapterOrdinal)
	case model.NodeKindFork:
		return i18n.T("⎇ 追问分支")
	default:
		return i18n.T("小节")
	}
}

type tree3DCardAnchor struct {
	on             bool
	x, top, bottom float32
	detail         bool
}

// renderTree3DCard renders the hover / selected-node detail card anchored to the projected node.
func (a *App) renderTree3DCard() {
	ui.DynamicOn(func() string {
		if hover := a.TreeHoverNodeID.Get(); hover != "" {
			return hover
		}
		return a.Tree3DDetailID.Get()
	}, func(id string) {
		if id == "" {
			return
		}
		ui.DynamicOn(func() tree3DCardAnchor {
			return tree3DCardAnchor{
				on:     a.Tree3DCardAnchorOn.Get(),
				x:      a.Tree3DCardAnchorX.Get(),
				top:    a.Tree3DCardAnchorTop.Get(),
				bottom: a.Tree3DCardAnchorBot.Get(),
				detail: a.Tree3DDetailID.Get() == id,
			}
		}, func(anc tree3DCardAnchor) {
			if !anc.on {
				return
			}
			nodes := a.Nodes.Peek()
			var node model.Node
			found := false
			for _, n := range nodes {
				if n.ID == id {
					node = n
					found = true
					break
				}
			}
			if !found {
				return
			}
			layout := tree.ComputeLayout3D(nodes, tree.LayoutOptions{
				ActiveNodeID:   a.ActiveNodeID.Peek(),
				Collapsed:      a.TreeCollapsed.Peek(),
				ExerciseCounts: a.ExerciseCounts.Peek(),
			})
			box, ok := layout.ByID[id]
			if !ok {
				return
			}

			w, h := a.canvasSize()
			const gap float32 = 8
			x := anc.x - tree3DHoverCardWidth/2
			if w > 0 && x+tree3DHoverCardWidth > w-16 {
				x = w - tree3DHoverCardWidth - 16
			}
			if x < 16 {
				x = 16
			}
			var verticalAttr s.Attr
			if anc.top >= 156 || h <= 0 {
				verticalAttr = s.Bottom(h - anc.top + gap)
			} else {
				verticalAttr = s.Top(anc.bottom + gap)
			}

			isPending := node.IsFallbackNode || node.GenStatus == model.GenStatusFailed
			dotColor := learnStatusDotColor(node.LearnStatus)
			if isPending {
				dotColor = macFallbackDot
			}

			card := ui.Column().Style(tree3DHoverCardStyle, s.Left(x), verticalAttr)
			if anc.detail {
				// Dragging on the card body orbits/pans the 3D camera; nested buttons still
				// receive their own presses because they are separate click targets.
				card.OnPointer(func(ev ui.PointerEvent) {
					a.handleTree3DPointer(ev, false)
				})
			} else {
				card.IgnoreInput(true)
			}
			card.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Box().Style(statusDotBaseStyle, s.Background(dotColor))
					ui.Text(tree3DBoxMetaLabel(box)).Style(
						s.FontSize(11),
						s.FontWeight(s.Weight(400)),
						s.TextColor(macTextSecondary),
						s.Grow(1),
						s.SingleLine(true),
					)
					if status := nodeGenStatusLabel(node); status != "" && node.Kind != model.NodeKindFork && !isPending {
						ui.Text(status).Style(s.FontSize(10.5), s.FontWeight(s.Weight(400)), s.TextColor(macTextTertiary), s.NoShrink(true))
					}
				})

				ui.Text(cleanDisplayTitle(node.Title)).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Semibold),
					s.TextColor(macTextPrimary),
					s.LineHeight(1.35),
					s.MaxLines(2),
				)

				if summary := effectiveNodeSummary(nodes, node); strings.TrimSpace(summary) != "" {
					ui.Text(summary).Style(
						s.FontSize(12),
						s.TextColor(macTextSecondary),
						s.LineHeight(1.5),
						s.MaxLines(3),
					)
				} else if strings.TrimSpace(node.QuoteText) != "" {
					ui.Text(i18n.Tf("引用：%s", truncateRunes(node.QuoteText, 80))).Style(
						s.FontSize(12),
						s.TextColor(macTextSecondary),
						s.LineHeight(1.5),
						s.MaxLines(2),
					)
				}

				ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(learnStatusLabel(node.LearnStatus)).Style(s.FontSize(11), s.TextColor(macTextTertiary), s.NoShrink(true))
					if box.ForkCount > 0 {
						ui.Text(i18n.Tf("分支 %d", box.ForkCount)).Style(s.FontSize(11), s.TextColor(macTextTertiary), s.NoShrink(true))
					}
					if box.ExerciseCount > 0 {
						ui.Text(i18n.Tf("习题 %d", box.ExerciseCount)).Style(s.FontSize(11), s.TextColor(macTextTertiary), s.NoShrink(true))
					}
				})

				if anc.detail {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Button(i18n.T("进入研读")).Style(btnSecondaryStyle).OnClick(func() {
							a.ViewMode.Set(ViewModeStudy)
						})
						ui.Button(i18n.T("新建分支")).Style(btnTextStyle).OnClick(func() {
							a.OpenNewForkModal(id, "node", id, "")
						})
					})
				}
			})
		})
	})
}

func (a *App) updateTree3DCardAnchor(proj tree.Projection3D, hoverID, detailID string) {
	st := &a.tree3D
	id := hoverID
	if id == "" {
		id = detailID
	}
	on := false
	var x, top, bottom float32
	if id != "" {
		if pn, ok := proj.ByID[id]; ok {
			on = true
			x = pn.X
			top = pn.Y - pn.H/2
			bottom = pn.Y + pn.H/2
		}
	}
	changed := on != st.anchorOn || abs32f(x-st.anchorX) > 0.4 || abs32f(top-st.anchorTop) > 0.4 || abs32f(bottom-st.anchorBot) > 0.4
	if !changed {
		return
	}
	st.anchorOn, st.anchorX, st.anchorTop, st.anchorBot = on, x, top, bottom
	a.Post(func() {
		a.Tree3DCardAnchorOn.Set(on)
		if on {
			a.Tree3DCardAnchorX.Set(x)
			a.Tree3DCardAnchorTop.Set(top)
			a.Tree3DCardAnchorBot.Set(bottom)
		}
	})
}

// tree3DPalette holds theme colors resolved to concrete RGB values for one painted frame,
// so fog/alpha blending never allocates new theme pairs.
type tree3DPalette struct {
	bg, card                                                 s.Color
	rootBg, rootText, rootMeta, rootBorder, rootShadow       s.Color
	textPrimary, textSecondary, textTertiary                 s.Color
	separator, hoverBorder                                   s.Color
	accent, accentBorder, accentGlow, selectionBg, controlBg s.Color
	dotMastered, dotLearning, dotTodo, dotPending            s.Color
	edge, forkEdge, grid                                     s.Color
	cardShadow, hoverShadow                                  s.Color
	toggleOpenBg, toggleClosedBg                             s.Color
	toggleOpenBorder, toggleClosedBorder                     s.Color
}

func resolveTree3DPalette(p *ui.Painter) tree3DPalette {
	th := p.Theme()
	r := th.Resolve
	return tree3DPalette{
		bg:                 r(macCanvasBg),
		card:               r(macCardBg),
		rootBg:             r(macPrimaryBg),
		rootText:           r(macPrimaryText),
		rootMeta:           r(macPrimaryText.Alpha(0.64)),
		rootBorder:         r(treeRootBorder),
		rootShadow:         r(treeRootShadow),
		textPrimary:        r(macTextPrimary),
		textSecondary:      r(macTextSecondary),
		textTertiary:       r(macTextTertiary),
		separator:          r(macSeparator),
		hoverBorder:        r(treeHoverBorder),
		accent:             r(macAccent),
		accentBorder:       r(macAccentBorder),
		accentGlow:         r(canvasActiveGlow),
		selectionBg:        r(macSelectionBg),
		controlBg:          r(macControlBg),
		dotMastered:        r(tree3DDotMastered),
		dotLearning:        r(tree3DDotLearning),
		dotTodo:            r(tree3DDotTodo),
		dotPending:         r(macFallbackDot),
		edge:               r(tree3DEdge),
		forkEdge:           r(tree3DForkEdge),
		grid:               r(canvasDotColor),
		cardShadow:         r(canvasCardShadow),
		hoverShadow:        r(treeHoverShadow),
		toggleOpenBg:       r(treeToggleOpenBg),
		toggleClosedBg:     r(treeToggleClosedBg),
		toggleOpenBorder:   r(macSeparator),
		toggleClosedBorder: r(macAccentBorder),
	}
}

func tree3DFade(c, bg s.Color, fog, alpha float32) s.Color {
	if fog > 0 {
		// Keep atmospheric attenuation gentle so distant cards stay crisp and readable.
		f := fog * 0.36
		if f > 0.36 {
			f = 0.36
		}
		c = c.Mix(bg, f)
	}
	if alpha < 0.999 {
		c = c.Alpha(alpha)
	}
	return c
}

func drawTree3DFloorGrid(p *ui.Painter, pal tree3DPalette, layout tree.Layout3D, cam tree.Camera3D, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	cam = tree.NormalizeCamera3D(cam)
	minY := float32(0)
	for _, b := range layout.Nodes {
		if y := b.Pos.Y - b.H/2; y < minY {
			minY = y
		}
	}
	floorY := minY - 110
	radius := layout.Radius
	if radius < 320 {
		radius = 320
	}
	step := float32(180)
	cells := int(math.Ceil(float64(radius / step * 1.18)))
	if cells < 3 {
		cells = 3
	}
	if cells > 8 {
		cells = 8
	}
	extent := step * float32(cells)
	cx, cz := layout.Center.X, layout.Center.Z
	lineCol := pal.grid.Alpha(0.62)
	dotCol := pal.grid.Alpha(0.95)
	fogNear := cam.Dist - layout.Radius*0.55
	fogFar := cam.Dist + layout.Radius*0.85
	project := func(x, z float32) (float32, float32, float32, float32, bool) {
		return tree.ProjectPoint3D(cam, r.W, r.H, tree.Vec3{X: x, Y: floorY, Z: z})
	}

	// Delicate perspective floor reference lines.
	for i := -cells; i <= cells; i++ {
		off := float32(i) * step
		if ax, ay, _, _, okA := project(cx-extent, cz+off); okA {
			if bx, by, _, _, okB := project(cx+extent, cz+off); okB {
				p.Line(r.X+ax, r.Y+ay, r.X+bx, r.Y+by, 1, lineCol)
			}
		}
		if ax, ay, _, _, okA := project(cx+off, cz-extent); okA {
			if bx, by, _, _, okB := project(cx+off, cz+extent); okB {
				p.Line(r.X+ax, r.Y+ay, r.X+bx, r.Y+by, 1, lineCol)
			}
		}
	}
	// Spatial dots at grid intersections, fading softly with distance.
	for i := -cells; i <= cells; i++ {
		gx := cx + float32(i)*step
		for j := -cells; j <= cells; j++ {
			gz := cz + float32(j)*step
			sx, sy, depth, scale, ok := project(gx, gz)
			if !ok {
				continue
			}
			if sx < -24 || sx > r.W+24 || sy < -24 || sy > r.H+24 {
				continue
			}
			col := dotCol
			if fogFar > fogNear {
				t := clampFloat32((depth-fogNear)/(fogFar-fogNear), 0, 1)
				col = dotCol.Mix(pal.bg, t*0.72)
			}
			d := clampFloat32(1.9*scale, 1.1, 2.2)
			p.Fill(ui.Rect{X: r.X + sx - d/2, Y: r.Y + sy - d/2, W: d, H: d}, col, d/2)
		}
	}
}

func drawTree3DEdge(p *ui.Painter, pe tree.ProjectedEdge, ox, oy float32, pal tree3DPalette) {
	col := pal.edge
	width := float32(1.5)
	if pe.Edge.IsFork {
		col = pal.forkEdge
		width = 1.3
	}
	if pe.Edge.OnActivePath {
		col = pal.accent
		width = 2.2
	}
	col = tree3DFade(col, pal.bg, pe.Fog, 1)

	var path ui.Path
	path.MoveTo(ox+pe.FromX, oy+pe.FromY)
	path.CubeTo(ox+pe.Ctrl1X, oy+pe.Ctrl1Y, ox+pe.Ctrl2X, oy+pe.Ctrl2Y, ox+pe.ToX, oy+pe.ToY)
	path.Cap(ui.RoundCap)
	path.Join(ui.RoundJoin)
	if pe.Edge.IsFork && !pe.Edge.OnActivePath {
		path.Dash(0, 6, 5)
	}
	p.StrokePath(&path, width, col)

	dot := float32(2.4)
	if pe.Edge.OnActivePath {
		dot = 3.0
	}
	p.Fill(ui.Rect{X: ox + pe.FromX - dot/2, Y: oy + pe.FromY - dot/2, W: dot, H: dot}, col, dot/2)
	p.Fill(ui.Rect{X: ox + pe.ToX - dot/2, Y: oy + pe.ToY - dot/2, W: dot, H: dot}, col, dot/2)
}

func drawTree3DCard(p *ui.Painter, pn tree.ProjectedNode, ox, oy float32, pal tree3DPalette, hovered bool, alpha float32) {
	box := pn.Box
	kind := box.Node.Kind
	sc := pn.Scale
	if sc <= 0 || alpha <= 0.01 {
		return
	}
	pr := pn.Rect()
	rect := ui.Rect{X: ox + pr.X, Y: oy + pr.Y, W: pr.W, H: pr.H}
	if rect.W < 3 || rect.H < 2 {
		return
	}
	fog := pn.Fog
	fade := func(c s.Color, a float32) s.Color { return tree3DFade(c, pal.bg, fog, a) }

	isPending := box.Node.IsFallbackNode || box.Node.GenStatus == model.GenStatusFailed
	radius := 8 * sc
	if kind == model.NodeKindRoot {
		radius = 10 * sc
	}
	if radius < 2.2 {
		radius = 2.2
	}
	if maxR := rect.H * 0.34; radius > maxR {
		radius = maxR
	}

	// Soft elevation: active glow, hover lift, root anchor, quiet default.
	switch {
	case box.IsActive:
		p.Shadow(rect, radius, 0, 2.2*sc, 11*sc, 0, fade(pal.accentGlow, alpha))
		p.Shadow(rect, radius, 0, 2.4*sc, 10*sc, 0, fade(pal.cardShadow, alpha))
	case hovered:
		p.Shadow(rect, radius, 0, 2.4*sc, 10*sc, 0, fade(pal.hoverShadow, alpha))
	case kind == model.NodeKindRoot:
		p.Shadow(rect, radius, 0, 2.4*sc, 10*sc, 0, fade(pal.rootShadow, alpha))
	default:
		p.Shadow(rect, radius, 0, 1.2*sc, 5.5*sc, 0, fade(pal.cardShadow, alpha))
	}

	fill := pal.card
	if kind == model.NodeKindRoot {
		fill = pal.rootBg
	}
	p.Fill(rect, fade(fill, alpha), radius)

	border := pal.separator
	bw := float32(1)
	if kind == model.NodeKindRoot {
		border = pal.rootBorder
	}
	if box.OnActivePath {
		border = pal.accentBorder
		bw = 1.4
	}
	if hovered && !box.IsActive {
		border = pal.hoverBorder
		bw = 1.25
	}
	if box.IsActive {
		border = pal.accent
		bw = 1.8
	}
	p.Border(rect, fade(border, alpha), bw, radius)

	if sc < 0.2 {
		return
	}

	// Compact card padding scales with the card, with a readable pixel floor.
	padL := clampFloat32(10*sc, 5, 12)
	padR := clampFloat32(10*sc, 5, 12)
	if box.HasChildren {
		padR = clampFloat32((tree.ToggleSize3D+5)*sc, 10.5, 23)
	}
	contentW := rect.W - padL - padR
	if contentW < 10 {
		drawTree3DToggle(p, pn, ox, oy, pal, fade, alpha)
		return
	}
	vPad := clampFloat32(2.4*sc, 1.2, 4)
	innerH := rect.H - 2*vPad

	dotD := clampFontSize(6*sc, 3.6, 6.2)
	dotColor := pal.dotTodo
	switch box.Node.LearnStatus {
	case model.LearnStatusMastered:
		dotColor = pal.dotMastered
	case model.LearnStatusLearning:
		dotColor = pal.dotLearning
	}
	if isPending {
		dotColor = pal.dotPending
	}
	fadeDot := fade(dotColor, alpha)

	titleText := cleanDisplayTitle(box.Node.Title)
	titleColor := pal.textPrimary
	if box.IsActive {
		titleColor = pal.accent
	}

	fitTitle := func(size, maxW float32, semibold bool) *ui.TextLayout {
		weight := s.Medium
		if semibold {
			weight = s.Semibold
		}
		attr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(size),
			s.FontWeight(weight),
			s.SingleLine(true),
		)
		return p.ShapeText(titleText, attr, maxW)
	}

	switch kind {
	case model.NodeKindRoot:
		metaSize := clampFontSize(10.5*sc, 7, 10.5)
		titleSize := clampFontSize(15*sc, 8.8, 15.5)
		metaAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(metaSize),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		metaText := i18n.T("课程总纲")
		metaL := p.ShapeText(metaText, metaAttr, contentW)
		titleL := fitTitle(titleSize, contentW, true)
		gap := clampFloat32(3*sc, 1, 4.5)
		if metaL.Height+gap+titleL.Height <= innerH {
			statsText := ""
			if box.ChapterCount > 0 || box.TotalLeafCount > 0 {
				statsText = i18n.Tf("%d 章 · %d/%d 已掌握", box.ChapterCount, box.MasteredCount, box.TotalLeafCount)
			}
			var statsL *ui.TextLayout
			if statsText != "" && contentW > 110*sc {
				statsL = p.ShapeText(statsText, metaAttr, contentW*0.62)
				if metaL.Width+statsL.Width+8*sc > contentW {
					statsL = nil
				}
			}
			blockH := metaL.Height + gap + titleL.Height
			top := rect.Y + vPad + (innerH-blockH)/2
			p.Text(metaL, rect.X+padL, top, fade(pal.rootMeta, alpha))
			if statsL != nil {
				p.Text(statsL, rect.X+rect.W-padR-statsL.Width, top+(metaL.Height-statsL.Height)/2, fade(pal.rootMeta, alpha))
			}
			p.Text(titleL, rect.X+padL, top+metaL.Height+gap, fade(pal.rootText, alpha))
		} else {
			// Short card: keep a crisp single-line title.
			p.Text(titleL, rect.X+padL, rect.Y+(rect.H-titleL.Height)/2, fade(pal.rootText, alpha))
		}

	case model.NodeKindChapter:
		accCol := pal.dotTodo
		if isPending {
			accCol = pal.dotPending
		} else if box.IsActive {
			accCol = pal.accent
		} else {
			switch box.Node.LearnStatus {
			case model.LearnStatusMastered:
				accCol = pal.dotMastered
			case model.LearnStatusLearning:
				accCol = pal.dotLearning
			}
		}
		fadeAcc := fade(accCol, alpha)
		barW := clampFontSize(3*sc, 1.6, 3)
		barInset := clampFloat32(8*sc, 3, 9)
		if barH := rect.H - 2*barInset; barH > 2 {
			p.Fill(
				ui.Rect{X: rect.X + 0.8*sc, Y: rect.Y + barInset, W: barW, H: barH},
				fadeAcc,
				barW/2,
			)
		}

		metaSize := clampFontSize(10*sc, 6.6, 10)
		titleSize := clampFontSize(13.5*sc, 8.4, 13.5)
		metaAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(metaSize),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		pillText := ""
		if box.DirectChildren > 0 {
			pillText = i18n.Tf("%d 节", box.DirectChildren)
		}
		var pillL *ui.TextLayout
		pillW := float32(0)
		pillPadX := clampFloat32(5*sc, 2.5, 5)
		pillH := clampFloat32(16*sc, 9, 16)
		pillAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(9.5*sc, 6.4, 9.5)),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		if pillText != "" {
			pillL = p.ShapeText(pillText, pillAttr, 64*sc)
			pillW = pillL.Width + 2*pillPadX
		}
		dotGap := clampFloat32(4*sc, 2, 5)
		metaMaxW := contentW - dotD - dotGap
		if pillL != nil {
			metaMaxW -= pillW + 4
		}
		if metaMaxW < 12 {
			metaMaxW = 12
		}
		metaL := p.ShapeText(tree3DBoxMetaLabel(box), metaAttr, metaMaxW)
		titleL := fitTitle(titleSize, contentW, true)
		gap := clampFloat32(2.5*sc, 0.8, 4)
		blockH := metaL.Height + gap + titleL.Height
		hasProgress := box.DirectChildren > 0 && box.TotalLeafCount > 0
		trackH := clampFontSize(2.4*sc, 1.4, 2.4)
		if blockH <= innerH {
			progressRoom := float32(0)
			drawProgress := false
			if hasProgress {
				progressRoom = trackH + clampFloat32(5*sc, 2, 5)
				drawProgress = blockH+progressRoom <= innerH
			}
			if !drawProgress {
				progressRoom = 0
			}
			top := rect.Y + vPad + (innerH-blockH-progressRoom)/2
			metaX := rect.X + padL
			p.Fill(
				ui.Rect{X: metaX, Y: top + metaL.Height/2 - dotD/2, W: dotD, H: dotD},
				fadeDot,
				dotD/2,
			)
			p.Text(metaL, metaX+dotD+dotGap, top, fade(pal.textSecondary, alpha))
			if pillL != nil {
				pillY := top + (metaL.Height-pillH)/2
				pillRect := ui.Rect{X: rect.X + rect.W - padR - pillW, Y: pillY, W: pillW, H: pillH}
				p.Fill(pillRect, fade(pal.controlBg, alpha), clampFloat32(5*sc, 2.5, 5))
				p.Text(pillL, pillRect.X+pillPadX, pillRect.Y+(pillH-pillL.Height)/2, fade(pal.textSecondary, alpha))
			}
			p.Text(titleL, rect.X+padL, top+metaL.Height+gap, fade(titleColor, alpha))
			if drawProgress {
				ratio := clampFloat32(float32(box.MasteredCount)/float32(box.TotalLeafCount), 0, 1)
				trackW := contentW
				trackY := rect.Y + rect.H - vPad - trackH
				p.Fill(ui.Rect{X: rect.X + padL, Y: trackY, W: trackW, H: trackH}, fade(pal.controlBg, alpha), trackH/2)
				if ratio > 0 {
					p.Fill(ui.Rect{X: rect.X + padL, Y: trackY, W: trackW * ratio, H: trackH}, fadeAcc, trackH/2)
				}
			}
		} else {
			// Compact single row: status dot + title.
			dotGap := clampFloat32(4*sc, 2, 5)
			titleL = fitTitle(titleSize, contentW-dotD-dotGap, true)
			top := rect.Y + (rect.H-titleL.Height)/2
			p.Fill(
				ui.Rect{X: rect.X + padL, Y: rect.Y + rect.H/2 - dotD/2, W: dotD, H: dotD},
				fadeDot,
				dotD/2,
			)
			p.Text(titleL, rect.X+padL+dotD+dotGap, top, fade(titleColor, alpha))
		}

	case model.NodeKindSection:
		titleSize := clampFontSize(12.5*sc, 8.0, 12.5)
		dotGap := clampFloat32(4*sc, 2, 5)
		maxW := contentW - dotD - dotGap
		// Optional right-aligned meta tails (fork/exercise counts) when there is room.
		var tailL *ui.TextLayout
		if rect.W >= 96 {
			var parts []string
			if box.ForkCount > 0 {
				parts = append(parts, fmt.Sprintf("⎇%d", box.ForkCount))
			}
			if box.ExerciseCount > 0 {
				parts = append(parts, fmt.Sprintf("✎%d", box.ExerciseCount))
			}
			if len(parts) > 0 {
				tailAttr := s.Of(
					s.Font(uiFontFamily),
					s.FontSize(clampFontSize(9.5*sc, 7, 9.5)),
					s.FontWeight(s.Medium),
					s.SingleLine(true),
				)
				cand := p.ShapeText(strings.Join(parts, " "), tailAttr, contentW*0.45)
				if maxW-cand.Width-5 >= 34*sc {
					tailL = cand
					maxW -= cand.Width + 5
				}
			}
		}
		titleL := fitTitle(titleSize, maxW, false)
		top := rect.Y + (rect.H-titleL.Height)/2
		p.Fill(
			ui.Rect{X: rect.X + padL, Y: rect.Y + rect.H/2 - dotD/2, W: dotD, H: dotD},
			fadeDot,
			dotD/2,
		)
		p.Text(titleL, rect.X+padL+dotD+dotGap, top, fade(titleColor, alpha))
		if tailL != nil {
			p.Text(tailL, rect.X+rect.W-padR-tailL.Width, rect.Y+(rect.H-tailL.Height)/2, fade(pal.textTertiary, alpha))
		}

	default: // Fork branch: clean solid surface with neutral dot.
		titleSize := clampFontSize(12*sc, 8.0, 12)
		dotGap := clampFloat32(4*sc, 2, 5)
		titleL := fitTitle(titleSize, contentW-dotD-dotGap, false)
		top := rect.Y + (rect.H-titleL.Height)/2
		p.Fill(
			ui.Rect{X: rect.X + padL, Y: rect.Y + rect.H/2 - dotD/2, W: dotD, H: dotD},
			fadeDot,
			dotD/2,
		)
		p.Text(titleL, rect.X+padL+dotD+dotGap, top, fade(titleColor, alpha))
	}

	drawTree3DToggle(p, pn, ox, oy, pal, fade, alpha)
}

func drawTree3DToggle(p *ui.Painter, pn tree.ProjectedNode, ox, oy float32, pal tree3DPalette, fade func(s.Color, float32) s.Color, alpha float32) {
	box := pn.Box
	if !box.HasChildren {
		return
	}
	sc := pn.Scale
	tr := pn.ToggleRect()
	if tr.W < 5 || tr.H < 5 {
		return
	}
	rect := ui.Rect{X: ox + tr.X, Y: oy + tr.Y, W: tr.W, H: tr.H}
	rad := clampFontSize(6*sc, 2.2, 6.5)
	if rad > rect.H*0.5 {
		rad = rect.H * 0.5
	}
	bg := pal.toggleOpenBg
	fg := pal.textSecondary
	border := pal.toggleOpenBorder
	shapeGlyph := func(glyph string, fontSize float32) *ui.TextLayout {
		attr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(fontSize),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		return p.ShapeText(glyph, attr, rect.W)
	}
	var gl *ui.TextLayout
	if box.Collapsed {
		bg = pal.toggleClosedBg
		fg = pal.accent
		border = pal.toggleClosedBorder
		glyph := fmt.Sprintf("+%d", box.DirectChildren)
		if box.DirectChildren > 99 {
			glyph = "+99"
		}
		fontSize := clampFontSize(9.5*sc, 6.2, 10)
		gl = shapeGlyph(glyph, fontSize)
		if gl.Width > rect.W-2 {
			// Tiny projected badges show a crisp "+" instead of overflowing digits.
			gl = shapeGlyph("+", clampFontSize(11*sc, 7.5, 12.5))
		}
	} else {
		gl = shapeGlyph("−", clampFontSize(11.5*sc, 8, 12.5))
	}
	p.Fill(rect, fade(bg, alpha), rad)
	p.Border(rect, fade(border, alpha), 1, rad)
	p.Text(gl, rect.X+(rect.W-gl.Width)/2, rect.Y+(rect.H-gl.Height)/2, fade(fg, alpha))
}

type tree3DWatchKey struct {
	nodeCount     int
	activeID      string
	hoverID       string
	detailID      string
	collapsedHash uint64
	versionHash   uint64
	exSum         int
	yaw           float32
	pitch         float32
	dist          float32
	tx, ty, tz    float32
	orbit         bool
}

// mountTree3DCanvas mounts the GPU canvas that draws the perspective 3D exploration scene
// and wires orbit / pan / zoom / click / hover interactions.
func (a *App) mountTree3DCanvas() {
	canvasEl := ui.Box().Style(treeCanvasBoxStyle)

	canvasEl.Draw(func(p *ui.Painter, r ui.Rect) {
		a.setCanvasSize(r.W, r.H)
		if r.W <= 0 || r.H <= 0 {
			return
		}
		st := &a.tree3D
		now := p.Now()
		if !st.curInit {
			st.cur = a.tree3DGoalCamera()
			st.curInit = true
			st.lastFrame = now
			if st.courseID == "" {
				st.courseID = a.ActiveCourseID.Peek()
			}
		}
		dt := float32(now.Sub(st.lastFrame).Seconds())
		if dt < 0 {
			dt = 0
		}
		if dt > 0.05 {
			dt = 0.05
		}
		st.lastFrame = now

		if cid := a.ActiveCourseID.Peek(); cid != st.courseID {
			st.courseID = cid
			st.appearing = nil
			st.prevVisible = nil
			st.autoFit = true
		}

		goal := a.tree3DGoalCamera()
		orbitOn := a.Tree3DOrbit.Peek()
		orbiting := orbitOn && !st.dragging
		animate := false

		// Slow, dignified auto-orbit.
		if orbiting {
			st.cur.Yaw += dt * tree3DOrbitSpeed
			animate = true
		}

		// Damped inertia after an orbit drag.
		inertia := !st.dragging && !orbitOn && (st.velYaw != 0 || st.velPitch != 0)
		if inertia {
			if dt > 0 {
				st.cur.Yaw += st.velYaw * dt
				st.cur.Pitch = tree.ClampPitch3D(st.cur.Pitch + st.velPitch*dt)
				decay := float32(math.Exp(-float64(dt) * float64(tree3DInertiaDamp)))
				st.velYaw *= decay
				st.velPitch *= decay
			}
			if abs32f(st.velYaw) < 0.015 && abs32f(st.velPitch) < 0.015 {
				st.velYaw, st.velPitch = 0, 0
				inertia = false
			}
			yawNow, pitchNow := st.cur.Yaw, st.cur.Pitch
			animate = true
			a.Post(func() {
				a.Tree3DYaw.Set(yawNow)
				a.Tree3DPitch.Set(pitchNow)
			})
		}

		// Drag edits the camera directly for a 1:1 response.
		if st.dragging {
			if st.dragPan {
				st.cur.Target = goal.Target
			} else {
				st.cur.Yaw = goal.Yaw
				st.cur.Pitch = goal.Pitch
			}
		}

		// Ease toward the goal camera.
		if !st.dragging && !inertia {
			k := float32(1 - math.Exp(-float64(dt)*float64(tree3DFromDamp)))
			if k > 0.6 {
				k = 0.6
			}
			if orbiting {
				st.cur.Pitch += (goal.Pitch - st.cur.Pitch) * k
				st.cur.Dist += (goal.Dist - st.cur.Dist) * k
				st.cur.Target = st.cur.Target.Add(goal.Target.Sub(st.cur.Target).Scale(k))
				if abs32f(goal.Pitch-st.cur.Pitch) > 0.0005 || abs32f(goal.Dist-st.cur.Dist) > 0.05 || goal.Target.Sub(st.cur.Target).Len() > 0.03 {
					animate = true
				}
			} else {
				dyaw := wrapRad(goal.Yaw - st.cur.Yaw)
				dpitch := goal.Pitch - st.cur.Pitch
				ddist := goal.Dist - st.cur.Dist
				dtg := goal.Target.Sub(st.cur.Target)
				converged := abs32f(dyaw) < 0.0004 && abs32f(dpitch) < 0.0004 && abs32f(ddist) < 0.05 && dtg.Len() < 0.03
				if converged {
					st.cur.Yaw = goal.Yaw
					st.cur.Pitch = goal.Pitch
					st.cur.Dist = goal.Dist
					st.cur.Target = goal.Target
				} else {
					st.cur.Yaw += dyaw * k
					st.cur.Pitch += dpitch * k
					st.cur.Dist += ddist * k
					st.cur.Target = st.cur.Target.Add(dtg.Scale(k))
					animate = true
				}
			}
		}
		st.cur = tree.NormalizeCamera3D(st.cur)
		cam := st.cur

		layout := a.ComputeTree3DLayout()
		if st.autoFit && len(layout.Nodes) > 0 {
			st.autoFit = false
			a.Post(func() {
				if a.Tree3DMode.Peek() {
					a.ResetTree3DView()
				}
			})
		}

		w, h := r.W, r.H
		proj := tree.ProjectLayout3D(layout, cam, w, h)
		st.lastProj = proj
		st.projValid = true
		st.lastRect = r

		// Track newly visible nodes for a gentle sprout animation.
		if st.appearing == nil {
			st.appearing = map[string]tree3DAppear{}
		}
		firstLayout := st.prevVisible == nil
		if firstLayout {
			st.prevVisible = make(map[string]bool, len(layout.Nodes))
		}
		visibleNow := make(map[string]bool, len(layout.Nodes))
		for _, box := range layout.Nodes {
			id := box.Node.ID
			visibleNow[id] = true
			if firstLayout || st.prevVisible[id] {
				continue
			}
			if box.Node.ParentID == "" {
				continue
			}
			from := box.Pos
			if parentBox, ok := layout.ByID[box.Node.ParentID]; ok {
				from = parentBox.Pos
			}
			st.appearing[id] = tree3DAppear{from: from, start: now}
			animate = true
		}
		for id := range st.appearing {
			if !visibleNow[id] {
				delete(st.appearing, id)
			}
		}
		st.prevVisible = visibleNow

		pal := resolveTree3DPalette(p)
		hoverID := a.TreeHoverNodeID.Peek()
		detailID := a.Tree3DDetailID.Peek()

		p.Clip(r, 0, func() {
			p.Fill(r, pal.bg, 0)
			drawTree3DFloorGrid(p, pal, layout, cam, r)

			// Painter's algorithm: merge far-to-near edges and node cards by view depth.
			ei, ni := 0, 0
			for ei < len(proj.Edges) || ni < len(proj.Nodes) {
				if ni >= len(proj.Nodes) || (ei < len(proj.Edges) && proj.Edges[ei].Depth >= proj.Nodes[ni].Depth) {
					drawTree3DEdge(p, proj.Edges[ei], r.X, r.Y, pal)
					ei++
					continue
				}
				pn := proj.Nodes[ni]
				ni++
				alpha := float32(1)
				if anim, ok := st.appearing[pn.Box.Node.ID]; ok {
					t := float32(now.Sub(anim.start).Seconds()) / tree3DAppearSeconds
					if t >= 1 {
						delete(st.appearing, pn.Box.Node.ID)
					} else {
						if t < 0 {
							t = 0
						}
						e := 1 - (1-t)*(1-t)*(1-t)
						fx, fy := pn.X, pn.Y
						px, py := fx, fy
						if sx, sy, _, _, okP := tree.ProjectPoint3D(cam, w, h, anim.from); okP {
							px, py = sx, sy
						}
						pn.X = px + (fx-px)*e
						pn.Y = py + (fy-py)*e
						k := 0.55 + 0.45*e
						pn.W *= k
						pn.H *= k
						pn.Scale *= k
						alpha = 0.12 + 0.88*e
						animate = true
					}
				}
				pr := pn.Rect()
				if r.X+pr.X+pr.W < -40 || r.X+pr.X > r.X+r.W+40 || r.Y+pr.Y+pr.H < -40 || r.Y+pr.Y > r.Y+r.H+40 {
					continue
				}
				id := pn.Box.Node.ID
				drawTree3DCard(p, pn, r.X, r.Y, pal, id == hoverID || id == detailID, alpha)
			}
		})

		a.updateTree3DCardAnchor(proj, hoverID, detailID)

		if len(st.appearing) > 0 {
			animate = true
		}
		if animate {
			p.RepaintAfter(16 * time.Millisecond)
		}
	})

	canvasEl.OnPointer(func(ev ui.PointerEvent) {
		a.handleTree3DPointer(ev, true)
	})

	canvasEl.OnPointerMove(func(x, y float32) {
		st := &a.tree3D
		if st.dragging || a.Tree3DOrbit.Peek() {
			return
		}
		if !st.projValid {
			return
		}
		proj := st.lastProj
		if _, isToggle := tree.HitTestToggle3D(proj, x, y); isToggle {
			if a.TreeHoverNodeID.Peek() != "" {
				a.TreeHoverNodeID.Set("")
			}
			return
		}
		if hit, ok := tree.HitTest3D(proj, x, y); ok {
			if a.TreeHoverNodeID.Peek() != hit.Box.Node.ID {
				a.TreeHoverNodeID.Set(hit.Box.Node.ID)
			}
		} else if a.TreeHoverNodeID.Peek() != "" {
			a.TreeHoverNodeID.Set("")
		}
	})

	canvasEl.OnHover(func(in bool) {
		if !in {
			a.TreeHoverNodeID.Set("")
		}
	})

	canvasEl.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.DY == 0 {
			return false
		}
		a.TreeHoverNodeID.Set("")
		factor := float32(math.Exp(float64(ev.DY) * 0.0012))
		fit := a.tree3DFitDist()
		a.Tree3DDist.Set(tree.ClampZoomDist3D(a.Tree3DDist.Peek()*factor, fit))
		return true
	})

	canvasEl.OnPinch(func(ev ui.Pinch) {
		if ev.Scale <= 0 {
			return
		}
		a.TreeHoverNodeID.Set("")
		fit := a.tree3DFitDist()
		a.Tree3DDist.Set(tree.ClampZoomDist3D(a.Tree3DDist.Peek()/ev.Scale, fit))
	})

	ui.Watch(func() tree3DWatchKey {
		nodes := a.Nodes.Get()
		collapsed := a.TreeCollapsed.Get()
		exCounts := a.ExerciseCounts.Get()
		var h uint64
		for _, n := range nodes {
			h = h*31 + uint64(len(n.ID)) + uint64(len(n.Title)) + uint64(n.UpdatedAt) + uint64(len(n.LearnStatus)) + uint64(len(n.GenStatus))
		}
		var ch uint64
		for k, v := range collapsed {
			if v {
				ch = ch*31 + uint64(len(k)) + 7
			}
		}
		exSum := 0
		for _, c := range exCounts {
			exSum += c
		}
		return tree3DWatchKey{
			nodeCount:     len(nodes),
			activeID:      a.ActiveNodeID.Get(),
			hoverID:       a.TreeHoverNodeID.Get(),
			detailID:      a.Tree3DDetailID.Get(),
			collapsedHash: ch,
			versionHash:   h,
			exSum:         exSum,
			yaw:           a.Tree3DYaw.Get(),
			pitch:         a.Tree3DPitch.Get(),
			dist:          a.Tree3DDist.Get(),
			tx:            a.Tree3DTargetX.Get(),
			ty:            a.Tree3DTargetY.Get(),
			tz:            a.Tree3DTargetZ.Get(),
			orbit:         a.Tree3DOrbit.Get(),
		}
	}, func(_, _ tree3DWatchKey) {
		canvasEl.Repaint()
	})
}
