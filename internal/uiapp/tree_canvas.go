package uiapp

import (
	"fmt"
	"math"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/tree"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	treeMinZoom float32 = 0.35
	treeMaxZoom float32 = 2.0
)

var (
	treeContainerStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Position(s.Relative),
		s.Background(macCanvasBg),
	)
	floatingToolbarStyle = s.Of(
		s.Position(s.Absolute),
		s.Bottom(16),
		s.Left(16),
		s.Right(16),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Align(s.Center),
		s.Radius(8),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(floatingHUDShadow),
		s.ZIndex(10),
	)
	treeCanvasBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(macCanvasBg),
	)
	treeHoverCardStyle = s.Of(
		s.Position(s.Absolute),
		s.Width(296),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(hoverCardShadow),
		s.ZIndex(20),
	)
	treeCardBgRoot    = macCardBg
	treeCardBgChapter = macCardBg
	treeCardBgSection = macCardBg
	treeCardBgFork    = macCardBg
	treeEdgeColor     = s.LightDark(s.Hex("#D4D4D8"), s.Hex("#36363E"))
	treeForkEdgeColor = s.LightDark(s.Hex("#C8C8D0"), s.Hex("#42424C"))
)

type treeWatchKey struct {
	nodeCount      int
	activeID       string
	collapsedCount int
	panX           float32
	panY           float32
	zoom           float32
	exCountSum     int
	versionHash    uint64
}

func (a *App) setCanvasSize(w, h float32) {
	a.canvasSizeMu.Lock()
	a.canvasLastW = w
	a.canvasLastH = h
	a.canvasSizeMu.Unlock()
}

func (a *App) canvasSize() (float32, float32) {
	a.canvasSizeMu.Lock()
	defer a.canvasSizeMu.Unlock()
	w, h := a.canvasLastW, a.canvasLastH
	if w <= 0 {
		w = 960
	}
	if h <= 0 {
		h = 540
	}
	return w, h
}

// autoFitCamera decides whether the canvas should auto-fit and, if so, records the fitted
// camera. It fits when a course is shown for the first time, when a new branch clears the
// auto-fit marker, or when the window was resized while the camera still sits at the last
// auto-fit position (so a narrowed window never leaves the tree overflowing off-screen).
func (a *App) autoFitCamera(layout tree.Layout, w, h, panX, panY, zoom float32, courseID string) (float32, float32, float32, bool) {
	a.canvasSizeMu.Lock()
	defer a.canvasSizeMu.Unlock()
	need := false
	if courseID != "" && a.treeAutoFitCourse != courseID {
		a.treeAutoFitCourse = courseID
		need = true
	} else if a.treeHasFit && (a.treeFitW != w || a.treeFitH != h) &&
		nearlyEqualFloat(panX, a.treeFitPanX) && nearlyEqualFloat(panY, a.treeFitPanY) && nearlyEqualFloat(zoom, a.treeFitZoom) {
		need = true
	}
	if !need {
		return 0, 0, 0, false
	}
	fx, fy, fz := computeFitTransform(layout, w, h)
	a.treeHasFit = true
	a.treeFitW, a.treeFitH = w, h
	a.treeFitPanX, a.treeFitPanY, a.treeFitZoom = fx, fy, fz
	return fx, fy, fz, true
}

// recordTreeFit remembers the camera produced by an explicit fit so later resizes keep it fitted.
func (a *App) recordTreeFit(w, h, panX, panY, zoom float32) {
	a.canvasSizeMu.Lock()
	defer a.canvasSizeMu.Unlock()
	a.treeHasFit = true
	a.treeFitW, a.treeFitH = w, h
	a.treeFitPanX, a.treeFitPanY, a.treeFitZoom = panX, panY, zoom
}

func nearlyEqualFloat(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 0.01
}

func computeFitTransform(layout tree.Layout, w, h float32) (panX, panY, zoom float32) {
	if len(layout.Nodes) == 0 || w <= 0 || h <= 0 {
		return 0, 0, 1.0
	}
	bw := layout.Bounds.Width()
	bh := layout.Bounds.Height()
	if bw <= 0 {
		bw = tree.RootWidth
	}
	if bh <= 0 {
		bh = tree.RootHeight
	}

	const (
		padX      float32 = 48
		padTop    float32 = 32
		padBottom float32 = 96 // reserve room for the unified bottom floating toolbar
	)
	availW := w - padX*2
	availH := h - padTop - padBottom
	if availW < 120 {
		availW = w * 0.85
	}
	if availH < 120 {
		availH = h * 0.75
	}

	zx := availW / bw
	zy := availH / bh
	zoom = zx
	if zy < zoom {
		zoom = zy
	}
	if zoom > 1.0 {
		zoom = 1.0
	}
	zoom = clampZoom(zoom)

	midX := (layout.Bounds.MinX + layout.Bounds.MaxX) / 2
	midY := (layout.Bounds.MinY + layout.Bounds.MaxY) / 2
	targetCenterY := padTop + availH/2
	panX = -midX * zoom
	panY = (targetCenterY - h/2) - midY*zoom
	return panX, panY, zoom
}

// FitTreeToView scales and centers the entire visible tree inside the canvas viewport.
func (a *App) FitTreeToView() {
	layout := a.ComputeTreeLayout()
	w, h := a.canvasSize()
	panX, panY, zoom := computeFitTransform(layout, w, h)
	a.TreeZoom.Set(zoom)
	a.TreePanX.Set(panX)
	a.TreePanY.Set(panY)
	a.recordTreeFit(w, h, panX, panY, zoom)
	a.StatusMessage.Set(i18n.T("已自适应视图"))
}

// ComputeTreeLayout computes the current tree layout from Peeked signals (safe for Draw & event handlers).
func (a *App) ComputeTreeLayout() tree.Layout {
	return tree.ComputeLayout(a.Nodes.Peek(), tree.LayoutOptions{
		ActiveNodeID:   a.ActiveNodeID.Peek(),
		Collapsed:      a.TreeCollapsed.Peek(),
		ExerciseCounts: a.ExerciseCounts.Peek(),
	})
}

// ToggleTreeNodeCollapse toggles the expand/collapse state for nodeID.
func (a *App) ToggleTreeNodeCollapse(nodeID string) {
	if strings.TrimSpace(nodeID) == "" {
		return
	}
	next := cloneBoolMap(a.TreeCollapsed.Peek())
	if next[nodeID] {
		delete(next, nodeID)
	} else {
		next[nodeID] = true
	}
	a.TreeCollapsed.Set(next)
}

// ExpandAllTreeNodes expands every chapter, section, and fork branch on the canvas.
func (a *App) ExpandAllTreeNodes() {
	a.TreeCollapsed.Set(map[string]bool{})
	a.StatusMessage.Set(i18n.T("已展开全部学习树节点"))
}

// CollapseAllChapters collapses every chapter node so only the root and chapter row remain visible.
func (a *App) CollapseAllChapters() {
	next := make(map[string]bool)
	hasChild := make(map[string]bool)
	for _, n := range a.Nodes.Peek() {
		if n.ParentID != "" {
			hasChild[n.ParentID] = true
		}
	}
	collapsed := 0
	for _, n := range a.Nodes.Peek() {
		if n.Kind == model.NodeKindChapter && hasChild[n.ID] {
			next[n.ID] = true
			collapsed++
		}
	}
	if collapsed == 0 {
		a.StatusMessage.Set(i18n.T("当前章节没有下级小节，无需收起"))
		return
	}
	a.TreeCollapsed.Set(next)
	a.StatusMessage.Set(i18n.Tf("已收起 %d 个章节（点击节点上的 + 可展开）", collapsed))
}

// CenterActiveNode pans the canvas so the currently active node sits at the viewport center.
func (a *App) CenterActiveNode() {
	layout := a.ComputeTreeLayout()
	activeID := a.ActiveNodeID.Peek()
	box, ok := layout.ByID[activeID]
	if !ok {
		box, ok = layout.ByID[layout.RootID]
	}
	if !ok {
		a.TreePanX.Set(0)
		a.TreePanY.Set(0)
		return
	}
	zoom := clampZoom(a.TreeZoom.Peek())
	cx, cy := box.Center()
	a.TreePanX.Set(-cx * zoom)
	a.TreePanY.Set(-cy * zoom)
	a.StatusMessage.Set(i18n.Tf("已居中定位：%s", cleanDisplayTitle(box.Node.Title)))
}

// ZoomTreeBy adjusts the tree canvas zoom by factor around the viewport center.
func (a *App) ZoomTreeBy(factor float32) {
	w, h := a.canvasSize()
	a.zoomTreeAt(factor, w/2, h/2)
}

func (a *App) zoomTreeAt(factor, localX, localY float32) {
	oldZoom := clampZoom(a.TreeZoom.Peek())
	newZoom := clampZoom(oldZoom * factor)
	if math.Abs(float64(newZoom-oldZoom)) < 1e-4 {
		return
	}
	w, h := a.canvasSize()
	panX := a.TreePanX.Peek()
	panY := a.TreePanY.Peek()

	// Keep the world point under (localX, localY) anchored during zoom.
	wx := (localX - w/2 - panX) / oldZoom
	wy := (localY - h/2 - panY) / oldZoom
	a.TreeZoom.Set(newZoom)
	a.TreePanX.Set(localX - w/2 - wx*newZoom)
	a.TreePanY.Set(localY - h/2 - wy*newZoom)
}

func clampZoom(z float32) float32 {
	if z < treeMinZoom {
		return treeMinZoom
	}
	if z > treeMaxZoom {
		return treeMaxZoom
	}
	return z
}

// renderTreeCanvas renders a full-bleed spatial GPU canvas with a single unified floating toolbar.
func (a *App) renderTreeCanvas() {
	ui.Box().Style(treeContainerStyle).Children(func() {
		ui.Show(func() bool {
			return a.ActiveCourse.Get().ID != ""
		}, func() {
			// Full-bleed GPU ui.Painter Interactive Tree Canvas.
			a.mountPainterCanvas()

			// Unified floating toolbar at the bottom.
			a.renderUnifiedTreeToolbar()

			// Node hover detail card anchored cleanly above the hovered node.
			a.renderTreeHoverCard()
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("当前没有课程")).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))
				ui.Text(i18n.T("点击顶栏「+ 新建」或「导入资料」创建第一门学习树。")).Style(s.FontSize(13), s.TextColor(macTextSecondary))
				primaryButton(i18n.T("新建课程")).OnClick(func() {
					a.OpenNewCourseModal()
				})
			})
		})
	})
}

func (a *App) renderUnifiedTreeToolbar() {
	ui.Row().Style(floatingToolbarStyle).Children(func() {
		// Left section: Active node context & actions.
		ui.Show(func() bool {
			return a.ActiveNode.Get().ID != ""
		}, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
				ui.Box().Style(statusDotBaseStyle, s.Background(func() s.Color {
					n := a.ActiveNode.Get()
					if n.IsFallbackNode || n.GenStatus == model.GenStatusFailed {
						return macFallbackDot
					}
					return learnStatusDotColor(n.LearnStatus)
				}))

				ui.Text(func() string {
					return cleanDisplayTitle(a.ActiveNode.Get().Title)
				}).Style(
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.TextColor(macTextPrimary),
					s.MaxWidth(200),
					s.SingleLine(true),
				)

				ui.Button(i18n.T("新建分支")).Style(btnSecondaryStyle).OnClick(func() {
					a.OpenNewForkModal(a.ActiveNodeID.Peek(), "node", a.ActiveNodeID.Peek(), "")
				})

				ui.Show(func() bool {
					return a.ActiveNode.Get().Kind == model.NodeKindFork
				}, func() {
					ui.Button(i18n.T("更多")).Label(i18n.T("更多")).Style(btnTextStyle).PopoverMenuButton(func(m *ui.Menu) {
						m.Item(i18n.T("回溯主干")).OnClick(func() {
							a.JumpToTrunkAncestor(a.ActiveNodeID.Peek())
						})
						m.Item(i18n.T("删除分支")).Danger().OnClick(func() {
							a.DeleteActiveForkSubtree()
						})
					})
				})

				ui.Button(i18n.T("进入研读")).Style(btnTextStyle).OnClick(func() {
					a.ViewMode.Set(ViewModeStudy)
				})
			})
		})

		ui.Box().Style(s.Grow(1))

		// Center/Right section: Course actions.
		primaryButton(i18n.T("生成精讲")).
			Disabled(func() bool { return a.ActiveCourseID.Get() == "" }).
			OnClick(func() {
				a.GenerateAllLectures()
			})

		ui.Show(func() bool {
			return countFailedCourseNodes(a.Nodes.Get()) > 0
		}, func() {
			warningActionButton(func() string {
				return i18n.Tf("重解析 (%d)", countFailedCourseNodes(a.Nodes.Get()))
			}, func() {
				a.RescanActiveCourseRawFiles(true)
			}).Disabled(func() bool { return a.ImportBusy.Get() })
		})

		ui.Button(func() string {
			if a.OutlinePlanning.Get() {
				return i18n.T("规划中…")
			}
			return i18n.T("重排大纲")
		}).Style(btnTextStyle).
			Disabled(func() bool { return a.ActiveCourseID.Get() == "" || a.OutlinePlanning.Get() }).
			OnClick(func() {
				a.ShowConfirm(i18n.T("重排课程大纲"),
					i18n.T("AI 将根据原始教材重新规划整门课程的大纲，并覆盖现有章节结构与精讲进度（原始教材仍保留在课程资料中）。确定继续吗？"),
					i18n.T("重排大纲"), true, func() {
						a.PlanCourseOutlineAsync()
					})
			})

		ui.Box().Style(s.Width(1), s.Height(16), s.Background(macSeparator), s.NoShrink(true))

		// View / tree layout controls.
		ui.Button(i18n.T("全量展开")).Style(btnTextStyle).OnClick(func() {
			a.ExpandAllTreeNodes()
		})
		ui.Button(i18n.T("收起章")).Style(btnTextStyle).OnClick(func() {
			a.CollapseAllChapters()
		})
		ui.Button(i18n.T("居中当前")).Style(btnTextStyle).OnClick(func() {
			a.CenterActiveNode()
		})
		ui.Button(i18n.T("适应视图")).Style(btnTextStyle).OnClick(func() {
			a.FitTreeToView()
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.Background(macSeparator), s.NoShrink(true))

		// Zoom controls.
		ui.Button("−").Style(btnTextStyle).OnClick(func() {
			a.ZoomTreeBy(1.0 / 1.15)
		})
		ui.Text(func() string {
			return fmt.Sprintf("%d%%", int(math.Round(float64(a.TreeZoom.Get()*100))))
		}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary), s.Width(40), s.TextAlign(s.Center), s.NoShrink(true))
		ui.Button("+").Style(btnTextStyle).OnClick(func() {
			a.ZoomTreeBy(1.15)
		})
	})
}

func (a *App) mountPainterCanvas() {
	var (
		dragging  bool
		moved     bool
		pressX    float32
		pressY    float32
		startPanX float32
		startPanY float32
	)

	canvasEl := ui.Box().Style(treeCanvasBoxStyle)

	canvasEl.Draw(func(p *ui.Painter, r ui.Rect) {
		a.setCanvasSize(r.W, r.H)
		layout := a.ComputeTreeLayout()

		panX := a.TreePanX.Peek()
		panY := a.TreePanY.Peek()
		zoom := clampZoom(a.TreeZoom.Peek())

		// Auto-fit the tree into the viewport on initial paint for each course and after resizes.
		if r.W > 0 && r.H > 0 && len(layout.Nodes) > 0 {
			if fitPanX, fitPanY, fitZoom, ok := a.autoFitCamera(layout, r.W, r.H, panX, panY, zoom, a.ActiveCourseID.Peek()); ok {
				panX, panY, zoom = fitPanX, fitPanY, fitZoom
				a.Post(func() {
					a.TreeZoom.Set(fitZoom)
					a.TreePanX.Set(fitPanX)
					a.TreePanY.Set(fitPanY)
				})
			}
		}

		cx := r.X + r.W/2 + panX
		cy := r.Y + r.H/2 + panY

		toScreenX := func(wx float32) float32 { return cx + wx*zoom }
		toScreenY := func(wy float32) float32 { return cy + wy*zoom }

		p.Clip(r, 0, func() {
			// Subtle spatial dot-grid background.
			gridStep := float32(24) * zoom
			for gridStep < 16 {
				gridStep *= 2
			}
			startX := cx - float32(math.Ceil(float64((cx-r.X)/gridStep)))*gridStep
			startY := cy - float32(math.Ceil(float64((cy-r.Y)/gridStep)))*gridStep
			dotSize := float32(1.5)
			for gx := startX; gx <= r.X+r.W; gx += gridStep {
				for gy := startY; gy <= r.Y+r.H; gy += gridStep {
					p.Fill(ui.Rect{X: gx - dotSize/2, Y: gy - dotSize/2, W: dotSize, H: dotSize}, canvasDotColor, dotSize/2)
				}
			}

			// Draw thin, delicate branching tree edges from parent to children
			// (inactive edges first, active path edges on top).
			for _, passActive := range []bool{false, true} {
				for _, e := range layout.Edges {
					if e.OnActivePath != passActive {
						continue
					}
					parentBox, okP := layout.ByID[e.FromID]
					childBox, okC := layout.ByID[e.ToID]
					if !okP || !okC {
						continue
					}
					strokeTreeBranchEdge(p, e, parentBox, childBox, toScreenX, toScreenY, zoom)
				}
			}

			// Draw restrained node cards: 8px radius, hairline border, faint dot for pending-organize.
			for _, box := range layout.Nodes {
				sx := toScreenX(box.X)
				sy := toScreenY(box.Y)
				sw := box.W * zoom
				sh := box.H * zoom
				cardRect := ui.Rect{X: sx, Y: sy, W: sw, H: sh}

				if sx+sw < r.X-30 || sx > r.X+r.W+30 || sy+sh < r.Y-30 || sy > r.Y+r.H+30 {
					continue
				}

				isPendingOrganize := box.Node.IsFallbackNode || box.Node.GenStatus == model.GenStatusFailed
				radius := float32(8) * zoom
				if radius < 4 {
					radius = 4
				}

				// Keep resting cards flat and crisp; add subtle glow only to the active selected node.
				if box.IsActive {
					p.Shadow(cardRect, radius, 0, 2*zoom, 10*zoom, 0, canvasActiveGlow)
				}

				p.Fill(cardRect, treeCardBackground(box.Node.Kind), radius)

				borderColor := macSeparator
				borderW := float32(1)
				if box.OnActivePath {
					borderColor = macAccentBorder
					borderW = 1
				}
				if box.IsActive {
					borderColor = macAccent
					borderW = 1.5
				}
				p.Border(cardRect, borderColor, borderW, radius)

				// Title + small status dot.
				if zoom >= 0.35 {
					dotD := clampFontSize(6*zoom, 3.5, 7)
					dotColor := learnStatusDotColor(box.Node.LearnStatus)
					if isPendingOrganize {
						dotColor = macFallbackDot
					}
					dotRect := ui.Rect{
						X: sx + 12*zoom,
						Y: sy + sh/2 - dotD/2,
						W: dotD,
						H: dotD,
					}
					p.Fill(dotRect, dotColor, dotD/2)

					padL := 12*zoom + dotD + 8*zoom
					padR := float32(12) * zoom
					if box.HasChildren {
						padR = (tree.ToggleSize + 12) * zoom
					}
					textW := sw - padL - padR
					if textW > 18 {
						titleFS := clampFontSize(13.5*zoom, 8, 17)
						weight := s.Medium
						if box.Node.Kind == model.NodeKindRoot || box.IsActive {
							weight = s.Semibold
						}
						if box.Node.Kind == model.NodeKindRoot {
							titleFS = clampFontSize(14.5*zoom, 8.5, 18)
						}
						titleText := cleanDisplayTitle(box.Node.Title)
						titleLayout := p.ShapeText(titleText, s.Of(s.Font(uiFontFamily), s.FontSize(titleFS), s.FontWeight(weight), s.SingleLine(true)), textW)
						titleY := sy + (sh-titleLayout.Height)/2
						textCol := macTextPrimary
						if box.IsActive {
							textCol = macAccent
						}
						p.Text(titleLayout, sx+padL, titleY, textCol)
					}
				}

				// Expand / Collapse toggle badge on nodes with children.
				if box.HasChildren {
					tr := box.ToggleRect()
					tRect := ui.Rect{
						X: toScreenX(tr.X),
						Y: toScreenY(tr.Y),
						W: tr.W * zoom,
						H: tr.H * zoom,
					}
					tRad := tRect.W / 2
					p.Fill(tRect, macControlBg, tRad)
					glyph := "−"
					if box.Collapsed {
						glyph = "+"
					}
					gFS := clampFontSize(11*zoom, 7.5, 13)
					gl := p.ShapeText(glyph, s.Of(s.Font(uiFontFamily), s.FontSize(gFS), s.FontWeight(s.Medium), s.SingleLine(true)), tRect.W)
					p.Text(gl, tRect.X+(tRect.W-gl.Width)/2, tRect.Y+(tRect.H-gl.Height)/2, macTextSecondary)
				}
			}
		})
	})

	canvasEl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			a.TreeHoverNodeID.Set("")
			dragging = true
			moved = false
			pressX = ev.X
			pressY = ev.Y
			startPanX = a.TreePanX.Peek()
			startPanY = a.TreePanY.Peek()

		case ui.PointerMove:
			if !dragging {
				return
			}
			dx := ev.X - pressX
			dy := ev.Y - pressY
			if !moved && (dx*dx+dy*dy) > 16 {
				moved = true
			}
			if moved {
				a.TreePanX.Set(startPanX + dx)
				a.TreePanY.Set(startPanY + dy)
			}

		case ui.PointerRelease:
			if !dragging {
				return
			}
			wasMoved := moved
			dragging = false
			moved = false
			if wasMoved {
				return
			}
			w, h := a.canvasSize()
			zoom := clampZoom(a.TreeZoom.Peek())
			wx := (ev.X - w/2 - a.TreePanX.Peek()) / zoom
			wy := (ev.Y - h/2 - a.TreePanY.Peek()) / zoom
			layout := a.ComputeTreeLayout()

			if hitBox, ok := tree.HitTest(layout, wx, wy); ok {
				if tree.HitTestToggle(hitBox, wx, wy) {
					a.ToggleTreeNodeCollapse(hitBox.Node.ID)
					return
				}
				a.SelectNode(hitBox.Node.ID)
				if ev.Clicks >= 2 {
					a.ViewMode.Set(ViewModeStudy)
				}
			}

		case ui.PointerCancel:
			dragging = false
			moved = false
		}
	})

	canvasEl.OnPointerMove(func(x, y float32) {
		if dragging {
			return
		}
		w, h := a.canvasSize()
		if w <= 0 || h <= 0 {
			return
		}
		zoom := clampZoom(a.TreeZoom.Peek())
		wx := (x - w/2 - a.TreePanX.Peek()) / zoom
		wy := (y - h/2 - a.TreePanY.Peek()) / zoom
		layout := a.ComputeTreeLayout()
		if hit, ok := tree.HitTest(layout, wx, wy); ok {
			if a.TreeHoverNodeID.Peek() != hit.Node.ID {
				a.TreeHoverX.Set(x)
				a.TreeHoverY.Set(y)
				a.TreeHoverNodeID.Set(hit.Node.ID)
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
		factor := float32(1.08)
		if ev.DY > 0 {
			factor = 1.0 / 1.08
		}
		a.zoomTreeAt(factor, ev.X, ev.Y)
		return true
	})

	canvasEl.OnPinch(func(ev ui.Pinch) {
		if ev.Scale <= 0 {
			return
		}
		a.TreeHoverNodeID.Set("")
		a.zoomTreeAt(ev.Scale, ev.X, ev.Y)
	})

	// Reactive watcher: triggers GPU repaint whenever nodes, active node, collapse map, pan, zoom, or counts change.
	ui.Watch(func() treeWatchKey {
		nodes := a.Nodes.Get()
		collapsed := a.TreeCollapsed.Get()
		exCounts := a.ExerciseCounts.Get()
		var h uint64
		for _, n := range nodes {
			h = h*31 + uint64(len(n.ID)) + uint64(len(n.Title)) + uint64(n.UpdatedAt) + uint64(len(n.LearnStatus)) + uint64(len(n.GenStatus))
		}
		for k, v := range collapsed {
			if v {
				h = h*31 + uint64(len(k)) + 7
			}
		}
		exSum := 0
		for _, c := range exCounts {
			exSum += c
		}
		return treeWatchKey{
			nodeCount:      len(nodes),
			activeID:       a.ActiveNodeID.Get(),
			collapsedCount: len(collapsed),
			panX:           a.TreePanX.Get(),
			panY:           a.TreePanY.Get(),
			zoom:           a.TreeZoom.Get(),
			exCountSum:     exSum,
			versionHash:    h,
		}
	}, func(_, _ treeWatchKey) {
		canvasEl.Repaint()
	})
}

// strokeTreeBranchEdge draws a thin, faint orthogonal tree branch with rounded elbows
// stemming cleanly from the parent node and forking to its children.
func strokeTreeBranchEdge(
	p *ui.Painter,
	e tree.Edge,
	parentBox, childBox tree.NodeBox,
	toScreenX, toScreenY func(float32) float32,
	zoom float32,
) {
	fx := toScreenX(e.FromX)
	fy := toScreenY(e.FromY)
	tx := toScreenX(e.ToX)
	ty := toScreenY(e.ToY)

	var path ui.Path
	path.MoveTo(fx, fy)

	if parentBox.Wing == 0 {
		// Root -> direct chapter: horizontal trunk stem right from root, then rounded 90-degree branch up/down.
		dx := tx - fx
		dy := ty - fy
		r := float32(10) * zoom
		if absDX := float32(math.Abs(float64(dx))); absDX < r*2 {
			r = absDX / 2
		}
		if absDY := float32(math.Abs(float64(dy))); absDY < r*2 {
			r = absDY / 2
		}
		if r < 1 || math.Abs(float64(dx)) < 2 || math.Abs(float64(dy)) < 2 {
			path.LineTo(tx, fy)
			path.LineTo(tx, ty)
		} else {
			signX := float32(1)
			if dx < 0 {
				signX = -1
			}
			signY := float32(1)
			if dy < 0 {
				signY = -1
			}
			path.LineTo(tx-signX*r, fy)
			path.QuadTo(tx, fy, tx, fy+signY*r)
			path.LineTo(tx, ty)
		}
	} else {
		// Parent -> child in upper or lower wing: vertical stem out of parent, shared horizontal rail, vertical drop into child.
		midY := (fy + ty) / 2
		dx := tx - fx
		halfDY := midY - fy
		if math.Abs(float64(dx)) < 2 {
			path.LineTo(tx, ty)
		} else {
			r := float32(8) * zoom
			if absDX := float32(math.Abs(float64(dx))); absDX/2 < r {
				r = absDX / 2
			}
			if absHalf := float32(math.Abs(float64(halfDY))); absHalf < r {
				r = absHalf
			}
			signX := float32(1)
			if dx < 0 {
				signX = -1
			}
			signY := float32(1)
			if halfDY < 0 {
				signY = -1
			}
			if r < 1 {
				path.LineTo(fx, midY)
				path.LineTo(tx, midY)
				path.LineTo(tx, ty)
			} else {
				path.LineTo(fx, midY-signY*r)
				path.QuadTo(fx, midY, fx+signX*r, midY)
				path.LineTo(tx-signX*r, midY)
				path.QuadTo(tx, midY, tx, midY+signY*r)
				path.LineTo(tx, ty)
			}
		}
	}

	col := treeEdgeColor
	strokeW := float32(1.0)
	if e.IsFork {
		col = treeForkEdgeColor
		path.Dash(0, 4, 3)
	}
	if e.OnActivePath {
		col = macAccent
		strokeW = 1.5
	}
	p.StrokePath(&path, strokeW, col)
}

func (a *App) renderTreeHoverCard() {
	ui.DynamicOn(func() string {
		return a.TreeHoverNodeID.Get()
	}, func(id string) {
		if id == "" {
			return
		}
		var node model.Node
		found := false
		for _, n := range a.Nodes.Peek() {
			if n.ID == id {
				node = n
				found = true
				break
			}
		}
		if !found {
			return
		}
		layout := a.ComputeTreeLayout()
		box, ok := layout.ByID[id]
		if !ok {
			return
		}

		// Anchor the hover card cleanly ABOVE the hovered node so it never obscures the node.
		w, h := a.canvasSize()
		zoom := clampZoom(a.TreeZoom.Peek())
		panX := a.TreePanX.Peek()
		panY := a.TreePanY.Peek()

		sx := w/2 + panX + box.X*zoom
		sy := h/2 + panY + box.Y*zoom
		sw := box.W * zoom
		sh := box.H * zoom

		const cardW float32 = 296
		const gap float32 = 8
		x := sx + sw/2 - cardW/2
		if w > 0 && x+cardW > w-16 {
			x = w - cardW - 16
		}
		if x < 16 {
			x = 16
		}

		var verticalAttr s.Attr
		if sy >= 156 || h <= 0 {
			// Place above the node using Bottom so dynamic card height never overlaps the node.
			verticalAttr = s.Bottom(h - sy + gap)
		} else {
			// Near the top viewport edge: place cleanly below the node.
			verticalAttr = s.Top(sy + sh + gap)
		}

		isPendingOrganize := node.IsFallbackNode || node.GenStatus == model.GenStatusFailed
		dotColor := learnStatusDotColor(node.LearnStatus)
		if isPendingOrganize {
			dotColor = macFallbackDot
		}

		ui.Column().Style(treeHoverCardStyle, s.Left(x), verticalAttr).IgnoreInput(true).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Box().Style(statusDotBaseStyle, s.Background(dotColor))
				ui.Text(treeCardMetaLabel(box)).Style(
					s.FontSize(12),
					s.FontWeight(s.Weight(400)),
					s.TextColor(macTextSecondary),
					s.Grow(1),
					s.SingleLine(true),
				)
				if status := nodeGenStatusLabel(node); status != "" && node.Kind != model.NodeKindFork && !isPendingOrganize {
					ui.Text(status).Style(s.FontSize(11), s.FontWeight(s.Weight(400)), s.TextColor(macTextTertiary), s.NoShrink(true))
				}
			})

			ui.Text(cleanDisplayTitle(node.Title)).Style(
				s.FontSize(14),
				s.FontWeight(s.Semibold),
				s.TextColor(macTextPrimary),
				s.LineHeight(1.4),
				s.MaxLines(2),
			)

			if summary := effectiveNodeSummary(a.Nodes.Peek(), node); strings.TrimSpace(summary) != "" {
				ui.Text(summary).Style(
					s.FontSize(13),
					s.TextColor(macTextSecondary),
					s.LineHeight(1.6),
					s.MaxLines(4),
				)
			} else if strings.TrimSpace(node.QuoteText) != "" {
				ui.Text(i18n.Tf("引用：%s", truncateRunes(node.QuoteText, 80))).Style(
					s.FontSize(13),
					s.TextColor(macTextSecondary),
					s.LineHeight(1.6),
					s.MaxLines(3),
				)
			}

			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(learnStatusLabel(node.LearnStatus)).Style(
					s.FontSize(12),
					s.TextColor(macTextTertiary),
					s.NoShrink(true),
				)
				if box.ForkCount > 0 {
					ui.Text(i18n.Tf("分支 %d", box.ForkCount)).Style(
						s.FontSize(12),
						s.TextColor(macTextTertiary),
						s.NoShrink(true),
					)
				}
				if box.ExerciseCount > 0 {
					ui.Text(i18n.Tf("习题 %d", box.ExerciseCount)).Style(
						s.FontSize(12),
						s.TextColor(macTextTertiary),
						s.NoShrink(true),
					)
				}
			})
		})
	})
}

func treeCardBackground(kind model.NodeKind) s.Color {
	switch kind {
	case model.NodeKindRoot:
		return treeCardBgRoot
	case model.NodeKindChapter:
		return treeCardBgChapter
	case model.NodeKindFork:
		return treeCardBgFork
	default:
		return treeCardBgSection
	}
}

func treeCardMetaLabel(box tree.NodeBox) string {
	switch box.Node.Kind {
	case model.NodeKindRoot:
		return i18n.T("课程总纲")
	case model.NodeKindChapter:
		// Original教材 titles often already start with "第N章"; avoid a conflicting ordinal.
		if titleHasChapterNumber(box.Node.Title) {
			return i18n.T("章")
		}
		return i18n.Tf("第 %d 章", box.ChapterOrdinal)
	case model.NodeKindFork:
		return i18n.T("⎇ 追问分支")
	default:
		return i18n.T("小节精讲")
	}
}

// titleHasChapterNumber reports whether title starts with a "第…章" prefix.
func titleHasChapterNumber(title string) bool {
	t := strings.TrimSpace(strings.ReplaceAll(title, "[待整理]", ""))
	if !strings.HasPrefix(t, "第") {
		return false
	}
	rs := []rune(t)
	if len(rs) > 8 {
		rs = rs[:8]
	}
	for i := 1; i < len(rs); i++ {
		if rs[i] == '章' {
			return true
		}
	}
	return false
}

func treeCardBadgeLine(box tree.NodeBox) string {
	parts := []string{learnStatusLabel(box.Node.LearnStatus)}
	if gl := nodeGenStatusLabel(box.Node); gl != "" && box.Node.Kind != model.NodeKindFork {
		parts = append(parts, gl)
	}
	if box.ForkCount > 0 {
		parts = append(parts, fmt.Sprintf("⎇%d", box.ForkCount))
	}
	if box.ExerciseCount > 0 {
		parts = append(parts, fmt.Sprintf("✎%d", box.ExerciseCount))
	}
	return strings.Join(parts, " · ")
}

func clampFontSize(v, minV, maxV float32) float32 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func nodeIndent(kind model.NodeKind) float32 {
	switch kind {
	case model.NodeKindChapter:
		return 16
	case model.NodeKindSection:
		return 32
	case model.NodeKindFork:
		return 48
	default:
		return 0
	}
}
