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
	treeRootBg         = s.LightDark(s.Hex("#111111"), s.Hex("#1F1F27"))
	treeRootBorder     = s.LightDark(s.Hex("#27272A"), s.Hex("#3B82F660"))
	treeRootText       = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#F3F3F5"))
	treeRootMeta       = s.LightDark(s.Hex("#A1A1AA"), s.Hex("#9B9BA3"))
	treeRootShadow     = s.LightDark(s.Hex("#00000024"), s.Hex("#00000070"))
	treeCardBgRoot     = treeRootBg
	treeCardBgChapter  = macCardBg
	treeCardBgSection  = macCardBg
	treeCardBgFork     = s.LightDark(s.Hex("#F5F7FF"), s.Hex("#1A1F33"))
	treeForkBorder     = s.LightDark(s.Hex("#C7D2FE"), s.Hex("#3730A380"))
	treeForkMeta       = s.LightDark(s.Hex("#4F46E5"), s.Hex("#A5B4FC"))
	treeCardBorder     = s.LightDark(s.Hex("#E4E4E7"), s.Hex("#2C2C33"))
	treeHoverBorder    = s.LightDark(s.Hex("#C4C4CC"), s.Hex("#4A4A55"))
	treeHoverShadow    = s.LightDark(s.Hex("#00000018"), s.Hex("#00000070"))
	treeAccentDone     = s.LightDark(s.Hex("#10B981"), s.Hex("#34D399"))
	treeAccentTodo     = s.LightDark(s.Hex("#D4D4D8"), s.Hex("#3E3E44"))
	treeToggleOpenBg   = macControlBg
	treeToggleHoverBg  = treeHoverBorder
	treeToggleClosedBg = s.LightDark(s.Hex("#2563EB14"), s.Hex("#3B82F626"))
	treeEdgeColor      = s.LightDark(s.Hex("#D4D4D8"), s.Hex("#36363E"))
	treeForkEdgeColor  = s.LightDark(s.Hex("#C7D2FE"), s.Hex("#3B3563"))
)

type treeWatchKey struct {
	nodeCount      int
	activeID       string
	orientation    tree.TreeOrientation
	hoverID        string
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
	if layout.Orientation == tree.OrientationHorizontal {
		// Horizontal trees are designed to use wide desktop viewports: fit the full
		// left-to-right span across the canvas while keeping a readable scale.
		if zoom < treeMinZoom {
			zoom = treeMinZoom
		}
	} else {
		// Prefer a comfortable readable zoom (~0.85-1.0) for tall vertical trees instead
		// of shrinking cards to microscopic size; anchor the tree near the top-center.
		const minReadableZoom float32 = 0.85
		if zoom < minReadableZoom {
			if zy < minReadableZoom && zx >= minReadableZoom {
				zoom = minReadableZoom
			} else {
				zoom = clampZoom(zoom)
			}
		}
	}

	midX := (layout.Bounds.MinX + layout.Bounds.MaxX) / 2
	panX = -midX * zoom
	contentH := bh * zoom
	top := padTop + (availH-contentH)/2
	if top < padTop {
		top = padTop
	}
	panY = top - h/2 - layout.Bounds.MinY*zoom
	return panX, panY, zoom
}

// FitTreeToView scales and centers the entire visible tree inside the canvas viewport.
func (a *App) FitTreeToView() {
	a.fitTreeCamera()
	a.StatusMessage.Set(i18n.T("已自适应视图"))
}

// fitTreeCamera updates pan/zoom signals to fit the current visible tree without touching status copy.
func (a *App) fitTreeCamera() {
	if a.Tree3DMode.Peek() {
		a.fitTree3DCamera()
		return
	}
	layout := a.ComputeTreeLayout()
	w, h := a.canvasSize()
	panX, panY, zoom := computeFitTransform(layout, w, h)
	a.TreeZoom.Set(zoom)
	a.TreePanX.Set(panX)
	a.TreePanY.Set(panY)
	a.recordTreeFit(w, h, panX, panY, zoom)
}

// ComputeTreeLayout computes the current tree layout from Peeked signals (safe for Draw & event handlers).
func (a *App) ComputeTreeLayout() tree.Layout {
	return tree.ComputeLayout(a.Nodes.Peek(), tree.LayoutOptions{
		ActiveNodeID:   a.ActiveNodeID.Peek(),
		Collapsed:      a.TreeCollapsed.Peek(),
		ExerciseCounts: a.ExerciseCounts.Peek(),
		Orientation:    a.TreeOrientation.Peek(),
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

// ToggleTreeOrientation switches the learning tree between horizontal and vertical
// layouts and re-fits the camera so the new orientation is immediately readable.
func (a *App) ToggleTreeOrientation() {
	next := tree.OrientationVertical
	if a.TreeOrientation.Peek() == tree.OrientationVertical {
		next = tree.OrientationHorizontal
	}
	a.TreeOrientation.Set(next)
	a.fitTreeCamera()
	if next == tree.OrientationVertical {
		a.StatusMessage.Set(i18n.T("已切换为竖向布局"))
	} else {
		a.StatusMessage.Set(i18n.T("已切换为横向布局"))
	}
}

// ExpandAllTreeNodes expands every chapter, section, and fork branch on the canvas.
func (a *App) ExpandAllTreeNodes() {
	a.TreeCollapsed.Set(map[string]bool{})
	a.fitTreeCamera()
	a.StatusMessage.Set(i18n.T("已展开全部学习树节点"))
}

// CollapseAllChapters collapses every chapter node so only the root and chapter row remain visible.
func (a *App) CollapseAllChapters() {
	nodes := a.Nodes.Peek()
	next := tree.DefaultCollapsedChapters(nodes)
	if len(next) == 0 {
		a.StatusMessage.Set(i18n.T("当前章节没有下级小节，无需收起"))
		return
	}
	a.TreeCollapsed.Set(next)
	a.fitTreeCamera()
	a.StatusMessage.Set(i18n.Tf("已收起 %d 个章节（点击节点上的 + 可展开）", len(next)))
}

// CenterActiveNode pans the canvas so the currently active node sits at the viewport center.
func (a *App) CenterActiveNode() {
	if a.Tree3DMode.Peek() {
		a.centerActiveNode3D()
		return
	}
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
	if a.Tree3DMode.Peek() {
		a.zoomTree3DBy(factor)
		return
	}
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
			// Full-bleed GPU ui.Painter Interactive Tree Canvas (2D or 3D exploration).
			ui.DynamicOn(a.Tree3DMode.Get, func(explore bool) {
				if explore {
					a.mountTree3DCanvas()
					return
				}
				a.mountPainterCanvas()
			})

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
		ui.Show(func() bool { return !a.Tree3DMode.Get() }, func() {
			ui.Button(func() string {
				if a.TreeOrientation.Get() == tree.OrientationVertical {
					return i18n.T("切换横向")
				}
				return i18n.T("切换竖向")
			}).Style(btnTextStyle).OnClick(func() {
				a.ToggleTreeOrientation()
			})
		})
		ui.Button(i18n.T("一键展开")).Style(btnTextStyle).OnClick(func() {
			a.ExpandAllTreeNodes()
		})
		ui.Button(i18n.T("收起小节")).Style(btnTextStyle).OnClick(func() {
			a.CollapseAllChapters()
		})
		ui.Button(i18n.T("居中当前")).Style(btnTextStyle).OnClick(func() {
			a.CenterActiveNode()
		})
		ui.Show(func() bool { return !a.Tree3DMode.Get() }, func() {
			ui.Button(i18n.T("适应视图")).Style(btnTextStyle).OnClick(func() {
				a.FitTreeToView()
			})
		})
		ui.Show(func() bool { return a.Tree3DMode.Get() }, func() {
			a.renderTree3DToolbarControls()
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.Background(macSeparator), s.NoShrink(true))

		// 2D / 3D exploration mode toggle.
		ui.Button(i18n.T("2D")).Style(btnTextStyle, s.When(func() bool { return !a.Tree3DMode.Get() },
			s.Background(macControlBg), s.TextColor(macTextPrimary))).OnClick(func() {
			a.SetTree3DMode(false)
		})
		ui.Button(i18n.T("3D 探索")).Style(btnTextStyle, s.When(func() bool { return a.Tree3DMode.Get() },
			s.Background(macSelectionBg), s.TextColor(macAccent))).OnClick(func() {
			a.SetTree3DMode(true)
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.Background(macSeparator), s.NoShrink(true))

		// Zoom controls.
		ui.Button("−").Style(btnTextStyle).OnClick(func() {
			a.ZoomTreeBy(1.0 / 1.15)
		})
		ui.Text(func() string {
			if a.Tree3DMode.Get() {
				return fmt.Sprintf("%d%%", a.tree3DZoomPercentFor(a.Tree3DDist.Get()))
			}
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

			// Draw the continuous vertical central trunk spine (with accent highlight
			// down to the active chapter's branch point) before the branch edges.
			strokeTreeTrunk(p, layout.Trunk, toScreenX, toScreenY, zoom)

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

			// Draw refined, hierarchical node cards: distinct root anchor, chapter accent
			// stripe + progress, tinted fork branches, and pill expand/collapse chips.
			hoverID := a.TreeHoverNodeID.Peek()
			for _, box := range layout.Nodes {
				sx := toScreenX(box.X)
				sy := toScreenY(box.Y)
				sw := box.W * zoom
				sh := box.H * zoom

				if sx+sw < r.X-30 || sx > r.X+r.W+30 || sy+sh < r.Y-30 || sy > r.Y+r.H+30 {
					continue
				}
				drawTreeNodeCard(p, box, sx, sy, sw, sh, zoom, box.Node.ID == hoverID)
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
			hoverID:        a.TreeHoverNodeID.Get(),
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

// strokeTreeTrunk draws the crisp central spine (vertical top-to-bottom or horizontal
// left-to-right) running outward from the root, an accent highlight segment to the
// active chapter's branch point, and a clean rounded end cap.
func strokeTreeTrunk(p *ui.Painter, t tree.Trunk, toScreenX, toScreenY func(float32) float32, zoom float32) {
	x1 := toScreenX(t.StartX)
	y1 := toScreenY(t.StartY)
	x2 := toScreenX(t.EndX)
	y2 := toScreenY(t.EndY)
	if x1 == x2 && y1 == y2 {
		return
	}
	var base ui.Path
	base.MoveTo(x1, y1)
	base.LineTo(x2, y2)
	base.Cap(ui.RoundCap)
	p.StrokePath(&base, 2.0, treeEdgeColor)

	ax := toScreenX(t.ActiveEndX)
	ay := toScreenY(t.ActiveEndY)
	if ax != x1 || ay != y1 {
		var hi ui.Path
		hi.MoveTo(x1, y1)
		hi.LineTo(ax, ay)
		hi.Cap(ui.RoundCap)
		p.StrokePath(&hi, 2.4, macAccent)
	}

	// Subtle clean end cap at the far end of the spine.
	capD := clampFontSize(5*zoom, 3.6, 6.4)
	p.Fill(ui.Rect{X: x2 - capD/2, Y: y2 - capD/2, W: capD, H: capD}, treeEdgeColor, capD/2)
}

// strokeTreeBranchEdge draws a smooth, organic cubic Bezier branch with round caps
// and subtle connection anchor dots where the curve meets each card.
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
	c1x := toScreenX(e.Ctrl1X)
	c1y := toScreenY(e.Ctrl1Y)
	c2x := toScreenX(e.Ctrl2X)
	c2y := toScreenY(e.Ctrl2Y)

	var path ui.Path
	path.MoveTo(fx, fy)
	path.CubeTo(c1x, c1y, c2x, c2y, tx, ty)
	path.Cap(ui.RoundCap).Join(ui.RoundJoin)

	col := treeEdgeColor
	strokeW := float32(1.5)
	if e.IsFork {
		col = treeForkEdgeColor
		dash := 5 * zoom
		if dash < 3 {
			dash = 3
		}
		gap := 4 * zoom
		if gap < 2.5 {
			gap = 2.5
		}
		path.Dash(0, dash, gap)
	}
	if e.OnActivePath {
		col = macAccent
		strokeW = 2.2
	}
	p.StrokePath(&path, strokeW, col)

	// Subtle anchor dots at edge endpoints so Bezier curves attach cleanly to cards.
	dotD := clampFontSize(6*zoom, 3.5, 7)
	p.Fill(ui.Rect{X: fx - dotD/2, Y: fy - dotD/2, W: dotD, H: dotD}, col, dotD/2)
	p.Fill(ui.Rect{X: tx - dotD/2, Y: ty - dotD/2, W: dotD, H: dotD}, col, dotD/2)
}

func drawTreeNodeCard(p *ui.Painter, box tree.NodeBox, sx, sy, sw, sh, zoom float32, hovered bool) {
	kind := box.Node.Kind
	isPending := box.Node.IsFallbackNode || box.Node.GenStatus == model.GenStatusFailed
	cardRect := ui.Rect{X: sx, Y: sy, W: sw, H: sh}
	radius := float32(10) * zoom
	if kind == model.NodeKindRoot {
		radius = 12 * zoom
	}
	if radius < 4 {
		radius = 4
	}

	// Elevation: active/hover/root cards float above the dot grid.
	switch {
	case box.IsActive:
		p.Shadow(cardRect, radius, 0, 2*zoom, 12*zoom, 0, canvasActiveGlow)
	case hovered:
		p.Shadow(cardRect, radius, 0, 3*zoom, 12*zoom, 0, treeHoverShadow)
	case kind == model.NodeKindRoot:
		p.Shadow(cardRect, radius, 0, 3*zoom, 12*zoom, 0, treeRootShadow)
	default:
		p.Shadow(cardRect, radius, 0, 1.5*zoom, 6*zoom, 0, canvasCardShadow)
	}

	fill := treeCardBgSection
	switch kind {
	case model.NodeKindRoot:
		fill = treeCardBgRoot
	case model.NodeKindFork:
		fill = treeCardBgFork
	case model.NodeKindChapter, model.NodeKindSection:
		fill = macCardBg
	}
	p.Fill(cardRect, fill, radius)

	borderColor := treeCardBorder
	borderW := float32(1)
	switch kind {
	case model.NodeKindRoot:
		borderColor = treeRootBorder
	case model.NodeKindFork:
		borderColor = treeForkBorder
	}
	if box.OnActivePath {
		borderColor = macAccentBorder
		borderW = 1.4
	}
	if hovered && !box.IsActive {
		borderColor = treeHoverBorder
		borderW = 1.2
	}
	if box.IsActive {
		borderColor = macAccent
		borderW = 1.8
	}
	p.Border(cardRect, borderColor, borderW, radius)

	if zoom < 0.3 {
		return
	}

	padL := 16 * zoom
	padR := 14 * zoom
	if box.HasChildren {
		padR = (tree.ToggleSize + 14) * zoom
	}
	contentW := sw - padL - padR
	if contentW < 12*zoom {
		drawTreeToggle(p, box, sx, sy, zoom)
		return
	}
	dotD := clampFontSize(6*zoom, 3, 6.5)
	dotColor := learnStatusDotColor(box.Node.LearnStatus)
	if isPending {
		dotColor = macFallbackDot
	}
	metaAttr := s.Of(
		s.Font(uiFontFamily),
		s.FontSize(clampFontSize(10*zoom, 7, 11.5)),
		s.FontWeight(s.Medium),
		s.SingleLine(true),
	)
	titleText := cleanDisplayTitle(box.Node.Title)

	switch kind {
	case model.NodeKindRoot:
		metaText := i18n.T("课程总纲")
		statsText := ""
		if box.ChapterCount > 0 || box.TotalLeafCount > 0 {
			statsText = i18n.Tf("%d 章 · %d/%d 已掌握", box.ChapterCount, box.MasteredCount, box.TotalLeafCount)
		}
		var statsL *ui.TextLayout
		metaWidth := contentW
		if statsText != "" && contentW > 118*zoom {
			statsL = p.ShapeText(statsText, metaAttr, contentW*0.64)
			metaWidth = contentW - statsL.Width - 8*zoom
			if metaWidth < 28*zoom {
				statsL = nil
				metaWidth = contentW
			}
		}
		metaL := p.ShapeText(metaText, metaAttr, metaWidth)
		titleAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(15*zoom, 8.5, 18)),
			s.FontWeight(s.Semibold),
			s.SingleLine(true),
		)
		titleL := p.ShapeText(titleText, titleAttr, contentW)
		gap := 6 * zoom
		totalH := metaL.Height + gap + titleL.Height
		top := sy + (sh-totalH)/2
		p.Text(metaL, sx+padL, top, treeRootMeta)
		if statsL != nil {
			p.Text(statsL, sx+sw-padR-statsL.Width, top+(metaL.Height-statsL.Height)/2, treeRootMeta)
		}
		p.Text(titleL, sx+padL, top+metaL.Height+gap, treeRootText)

	case model.NodeKindChapter:
		// 3px left accent stripe reflecting chapter progress status.
		accCol := chapterAccentColor(box, isPending)
		barW := 3 * zoom
		if barW < 1.6 {
			barW = 1.6
		}
		p.Fill(
			ui.Rect{X: sx + 0.8*zoom, Y: sy + 10*zoom, W: barW, H: sh - 20*zoom},
			accCol,
			barW/2,
		)

		overline := treeCardMetaLabel(box)
		pillText := ""
		if box.DirectChildren > 0 {
			pillText = i18n.Tf("%d 节", box.DirectChildren)
		}
		var pillL *ui.TextLayout
		pillW := float32(0)
		pillAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(9.5*zoom, 6.5, 11)),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		if pillText != "" {
			pillL = p.ShapeText(pillText, pillAttr, 64*zoom)
			pillW = pillL.Width + 12*zoom
		}
		hasProgress := box.DirectChildren > 0 && box.TotalLeafCount > 0
		topPad := 12 * zoom
		bottomReserve := 12 * zoom
		if hasProgress {
			bottomReserve = 19 * zoom
		}
		availH := sh - topPad - bottomReserve
		titleAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(13.5*zoom, 8, 16)),
			s.FontWeight(s.Semibold),
			s.SingleLine(true),
		)
		titleL := p.ShapeText(titleText, titleAttr, contentW)
		metaMaxW := contentW - dotD - 6*zoom
		if pillL != nil {
			metaMaxW -= pillW + 6*zoom
		}
		if metaMaxW < 16*zoom {
			metaMaxW = 16 * zoom
		}
		metaL := p.ShapeText(overline, metaAttr, metaMaxW)
		gap := 5 * zoom
		blockH := metaL.Height + gap + titleL.Height
		top := sy + topPad + (availH-blockH)/2
		if top < sy+6*zoom {
			top = sy + 6*zoom
		}
		p.Fill(
			ui.Rect{X: sx + padL, Y: top + metaL.Height/2 - dotD/2, W: dotD, H: dotD},
			dotColor,
			dotD/2,
		)
		p.Text(metaL, sx+padL+dotD+5*zoom, top, macTextSecondary)
		if pillL != nil {
			pillH := 16 * zoom
			pillRect := ui.Rect{
				X: sx + sw - padR - pillW,
				Y: top + (metaL.Height-pillH)/2,
				W: pillW,
				H: pillH,
			}
			p.Fill(pillRect, macControlBg, 5*zoom)
			p.Text(pillL, pillRect.X+6*zoom, pillRect.Y+(pillH-pillL.Height)/2, macTextSecondary)
		}
		titleColor := macTextPrimary
		if box.IsActive {
			titleColor = macAccent
		}
		p.Text(titleL, sx+padL, top+metaL.Height+gap, titleColor)
		if hasProgress {
			ratio := float32(box.MasteredCount) / float32(box.TotalLeafCount)
			if ratio < 0 {
				ratio = 0
			}
			if ratio > 1 {
				ratio = 1
			}
			trackW := contentW
			trackH := 2.5 * zoom
			if trackH < 1.5 {
				trackH = 1.5
			}
			trackY := sy + sh - 11*zoom
			p.Fill(ui.Rect{X: sx + padL, Y: trackY, W: trackW, H: trackH}, macControlBg, trackH/2)
			if ratio > 0 {
				p.Fill(ui.Rect{X: sx + padL, Y: trackY, W: trackW * ratio, H: trackH}, accCol, trackH/2)
			}
		}

	case model.NodeKindSection:
		parts := []string{i18n.T("小节")}
		if !isPending && box.Node.GenStatus == model.GenStatusDone {
			parts = append(parts, i18n.T("已精编"))
		}
		if box.ForkCount > 0 {
			parts = append(parts, fmt.Sprintf("⎇%d", box.ForkCount))
		}
		if box.ExerciseCount > 0 {
			parts = append(parts, fmt.Sprintf("✎%d", box.ExerciseCount))
		}
		metaL := p.ShapeText(strings.Join(parts, " · "), metaAttr, contentW-dotD-6*zoom)
		titleAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(13*zoom, 8, 15.5)),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		titleL := p.ShapeText(titleText, titleAttr, contentW)
		gap := 5 * zoom
		blockH := metaL.Height + gap + titleL.Height
		top := sy + (sh-blockH)/2
		p.Fill(
			ui.Rect{X: sx + padL, Y: top + metaL.Height/2 - dotD/2, W: dotD, H: dotD},
			dotColor,
			dotD/2,
		)
		p.Text(metaL, sx+padL+dotD+5*zoom, top, macTextTertiary)
		titleColor := macTextPrimary
		if box.IsActive {
			titleColor = macAccent
		}
		p.Text(titleL, sx+padL, top+metaL.Height+gap, titleColor)

	default: // Fork branch
		metaL := p.ShapeText(i18n.T("⎇ 追问分支"), metaAttr, contentW-dotD-6*zoom)
		titleAttr := s.Of(
			s.Font(uiFontFamily),
			s.FontSize(clampFontSize(12.5*zoom, 8, 15)),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
		)
		titleL := p.ShapeText(titleText, titleAttr, contentW)
		gap := 4 * zoom
		blockH := metaL.Height + gap + titleL.Height
		top := sy + (sh-blockH)/2
		p.Fill(
			ui.Rect{X: sx + padL, Y: top + metaL.Height/2 - dotD/2, W: dotD, H: dotD},
			dotColor,
			dotD/2,
		)
		p.Text(metaL, sx+padL+dotD+5*zoom, top, treeForkMeta)
		titleColor := macTextPrimary
		if box.IsActive {
			titleColor = macAccent
		}
		p.Text(titleL, sx+padL, top+metaL.Height+gap, titleColor)
	}

	drawTreeToggle(p, box, sx, sy, zoom)
}

func chapterAccentColor(box tree.NodeBox, isPending bool) s.Color {
	if isPending {
		return macFallbackDot
	}
	if box.IsActive {
		return macAccent
	}
	switch box.Node.LearnStatus {
	case model.LearnStatusMastered:
		return treeAccentDone
	case model.LearnStatusLearning:
		return macAccent
	default:
		return treeAccentTodo
	}
}

func drawTreeToggle(p *ui.Painter, box tree.NodeBox, sx, sy, zoom float32) {
	if !box.HasChildren {
		return
	}
	tr := box.ToggleRect()
	tRect := ui.Rect{
		X: sx + (tr.X-box.X)*zoom,
		Y: sy + (tr.Y-box.Y)*zoom,
		W: tr.W * zoom,
		H: tr.H * zoom,
	}
	rad := 6 * zoom
	if rad < 3 {
		rad = 3
	}
	bg := treeToggleOpenBg
	fg := macTextSecondary
	border := treeCardBorder
	glyph := "−"
	fontSize := 11.5 * zoom
	if box.Collapsed {
		bg = treeToggleClosedBg
		fg = macAccent
		border = macAccentBorder
		glyph = fmt.Sprintf("+%d", box.DirectChildren)
		if box.DirectChildren > 99 {
			glyph = "+99"
		}
		fontSize = 9.5 * zoom
	}
	p.Fill(tRect, bg, rad)
	p.Border(tRect, border, 1, rad)
	attr := s.Of(
		s.Font(uiFontFamily),
		s.FontSize(clampFontSize(fontSize, 6.5, 12.5)),
		s.FontWeight(s.Medium),
		s.SingleLine(true),
	)
	gl := p.ShapeText(glyph, attr, tRect.W)
	p.Text(gl, tRect.X+(tRect.W-gl.Width)/2, tRect.Y+(tRect.H-gl.Height)/2, fg)
}

func (a *App) renderTreeHoverCard() {
	ui.DynamicOn(a.Tree3DMode.Get, func(explore bool) {
		if explore {
			a.renderTree3DCard()
			return
		}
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
		return i18n.T("小节")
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
