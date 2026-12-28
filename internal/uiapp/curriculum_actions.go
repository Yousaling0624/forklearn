package uiapp

import (
	"context"
	"fmt"
	"strings"

	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	lectureBannerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Background(macToolbarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
	lecturePillStyle = s.Of(
		s.PaddingX(8),
		s.PaddingY(4),
		s.Radius(8),
		s.FontSize(11),
		s.FontWeight(s.Weight(400)),
		s.NoShrink(true),
	)
)

// Close stops background workers (such as the lecture generation queue, fork streams, and QuickAsk streams) cleanly.
func (a *App) Close() {
	a.CancelForkStream()
	a.CancelQuickAskStream()
	_ = a.StopWebServer()
	a.mu.RLock()
	q := a.lectureQueue
	a.mu.RUnlock()
	if q != nil {
		q.Close()
	}
}

// LectureQueue returns the underlying curriculum.Queue (for inspection or tests).
func (a *App) LectureQueue() *curriculum.Queue {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lectureQueue
}

// SelectNode activates nodeID, loads its Fork conversation history when applicable,
// and promotes it to the front of the lecture generation queue if it is an unfinished lecture target.
func (a *App) SelectNode(nodeID string) {
	if strings.TrimSpace(nodeID) == "" {
		return
	}
	prevID := a.ActiveNodeID.Peek()
	if prevID != nodeID {
		a.CancelForkStream()
		a.CancelQuickAskStream()
		a.ClearSelection()
		a.CloseAnswerBubble()
		a.HighlightedAnchor.Set(model.QuickAsk{})
		// Node-specific status hints from the previous node no longer apply.
		a.StatusMessage.Set("")
	}
	a.ActiveNodeID.Set(nodeID)
	// Direct navigation (tree, search, fork creation, selection) must never leave the
	// active node hidden under a collapsed chapter or section.
	a.expandAncestorsEverywhere(nodeID)
	a.loadQuickAsksAsync(nodeID)
	a.loadExercisesAsync()

	nodes := a.Nodes.Peek()
	var target *model.Node
	for i := range nodes {
		if nodes[i].ID == nodeID {
			target = &nodes[i]
			break
		}
	}
	if target == nil {
		a.ForkMessages.Set(nil)
		a.QuickAsks.Set(nil)
		return
	}
	if target.Kind == model.NodeKindFork {
		a.loadForkMessagesAsync(nodeID)
		return
	}
	a.ForkMessages.Set(nil)

	if target.IsFallbackNode || target.GenStatus == model.GenStatusDone {
		return
	}
	if !curriculum.IsLectureTarget(nodes, nodeID) {
		return
	}

	q := a.LectureQueue()
	if q == nil {
		return
	}
	// Only preempt when a node is already queued or the queue is actively running/paused.
	prog := a.LectureProgress.Peek()
	if target.GenStatus == model.GenStatusQueued || prog.Running || prog.Queued > 0 {
		go q.Promote(nodeID)
	}
}

// GenerateAllLectures implements the prominent 「生成精讲」 action:
// force-enqueues all eligible lecture targets (all sections + leaf chapters without child sections)
// for the active course and immediately starts/resumes the background queue.
func (a *App) GenerateAllLectures() {
	courseID := a.ActiveCourseID.Peek()
	if courseID == "" {
		a.ErrorMessage.Set(i18n.T("请先选择或创建一门课程"))
		return
	}
	q := a.LectureQueue()
	st := a.Store()
	if q == nil || st == nil {
		return
	}

	a.ErrorMessage.Set("")
	a.StatusMessage.Set(i18n.T("正在将全课章节加入精讲队列…"))

	go func() {
		ctx := context.Background()
		ids, err := q.EnqueueCourseTargets(ctx, courseID, true)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("启动精讲队列失败：%s", err.Error()))
			})
			return
		}
		nodes, listErr := st.ListNodes(ctx, courseID)
		prog := q.Progress(courseID)
		a.Post(func() {
			if a.ActiveCourseID.Peek() != courseID {
				return
			}
			if listErr == nil {
				a.Nodes.Set(nodes)
			}
			a.LectureProgress.Set(prog)
			if len(ids) == 0 {
				a.StatusMessage.Set(i18n.T("当前课程没有可精编的小节或叶章节"))
			} else {
				a.StatusMessage.Set(i18n.Tf("已将 %d 个目标节点加入精讲队列", len(ids)))
			}
		})
	}()
}

// RegenerateActiveNode queues the currently selected node at the front of the lecture queue
// while preserving its existing content_md until the new generation succeeds.
func (a *App) RegenerateActiveNode() {
	courseID := a.ActiveCourseID.Peek()
	node := a.ActiveNode.Peek()
	if courseID == "" || node.ID == "" {
		return
	}
	q := a.LectureQueue()
	st := a.Store()
	if q == nil || st == nil {
		return
	}

	a.ErrorMessage.Set("")
	go func() {
		ctx := context.Background()
		if err := q.RegenerateNode(ctx, courseID, node.ID); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("重新生成讲义失败：%s", err.Error()))
			})
			return
		}
		nodes, listErr := st.ListNodes(ctx, courseID)
		prog := q.Progress(courseID)
		a.Post(func() {
			if a.ActiveCourseID.Peek() != courseID {
				return
			}
			if listErr == nil {
				a.Nodes.Set(nodes)
			}
			a.LectureProgress.Set(prog)
			a.StatusMessage.Set(i18n.Tf("已优先插队重新精编：%s", cleanDisplayTitle(node.Title)))
		})
	}()
}

// PlanCourseOutlineAsync runs stage-1 AI outline planning for the active course from materials/source.md
// and refreshes the learning tree nodes.
func (a *App) PlanCourseOutlineAsync() {
	courseID := a.ActiveCourseID.Peek()
	if courseID == "" || a.OutlinePlanning.Peek() {
		return
	}
	a.mu.RLock()
	planner := a.planner
	q := a.lectureQueue
	a.mu.RUnlock()
	if planner == nil {
		return
	}

	a.OutlinePlanning.Set(true)
	a.ErrorMessage.Set("")
	a.StatusMessage.Set(i18n.T("正在分析教材目录骨架并规划课程大纲…"))

	go func() {
		ctx := context.Background()
		if q != nil {
			q.CancelCourse(courseID)
		}
		res, err := planner.PlanCourseOutline(ctx, courseID)
		if err != nil {
			a.Post(func() {
				a.OutlinePlanning.Set(false)
				msg := err.Error()
				switch {
				case strings.Contains(msg, "二进制或乱码"):
					a.ErrorMessage.Set(i18n.T("无法重排大纲：教材正文像是二进制或乱码数据，请先重新扫描课程资料或重新导入原始文件后再试。"))
				default:
					a.ErrorMessage.Set(i18n.Tf("规划课程大纲失败：%s", err.Error()))
				}
			})
			return
		}
		var prog curriculum.ProgressSnapshot
		if q != nil {
			prog = q.Progress(courseID)
		}
		a.Post(func() {
			a.OutlinePlanning.Set(false)
			if a.ActiveCourseID.Peek() != courseID {
				return
			}
			a.Nodes.Set(res.Nodes)
			chosenID := pickDefaultNodeID(res.Nodes)
			a.ActiveNodeID.Set(chosenID)
			a.applyDefaultCollapse(res.Nodes, chosenID)
			a.LectureProgress.Set(prog)
			mode := i18n.T("本地骨架")
			if res.UsedAI {
				mode = i18n.T("AI 智能规划")
			}
			a.StatusMessage.Set(i18n.Tf("大纲规划完成（%s）：共 %d 个节点，%d 个待精编目标", mode, len(res.Nodes), len(res.TargetNodeIDs)))
		})
	}()
}

// ToggleLecturePause pauses or resumes the background lecture generation queue.
func (a *App) ToggleLecturePause() {
	q := a.LectureQueue()
	if q == nil {
		return
	}
	courseID := a.ActiveCourseID.Peek()
	if a.LectureProgress.Peek().Paused {
		go q.Resume(courseID)
	} else {
		go q.Pause(courseID)
	}
}

// CancelCurrentLecture cancels the currently generating node and skips it without losing saved content.
func (a *App) CancelCurrentLecture() {
	q := a.LectureQueue()
	if q == nil {
		return
	}
	go q.CancelCurrent()
}

// CancelAllLectures stops the whole lecture run for the active course and clears pending nodes.
func (a *App) CancelAllLectures() {
	q := a.LectureQueue()
	if q == nil {
		return
	}
	courseID := a.ActiveCourseID.Peek()
	go q.CancelCourse(courseID)
}

// RefreshLectureProgressAsync recalculates LectureProgress for courseID off the UI thread.
func (a *App) RefreshLectureProgressAsync(courseID string) {
	q := a.LectureQueue()
	if q == nil {
		return
	}
	go func() {
		prog := q.Progress(courseID)
		a.Post(func() {
			if a.ActiveCourseID.Peek() == courseID {
				a.LectureProgress.Set(prog)
				a.LectureBannerDone.Set(false)
			}
		})
	}()
}

func (a *App) handleCurriculumEvent(ev curriculum.Event) {
	a.Post(func() {
		activeCourseID := a.ActiveCourseID.Peek()
		if ev.CourseID == "" || ev.CourseID == activeCourseID {
			a.LectureProgress.Set(ev.Progress)
			p := ev.Progress
			a.LectureBannerDone.Set(!p.Running && !p.Paused && p.Queued == 0 && p.Total > 0 && (p.Completed > 0 || p.Failed > 0))
		}

		switch ev.Kind {
		case curriculum.EventStarted:
			a.StreamingNodeID.Set(ev.NodeID)
			a.StreamingPreview.Set("")
			a.StreamingDone.Set(false)
			a.patchNodeStatusInSignal(ev.NodeID, model.GenStatusGenerating, "", false, "")
			if ev.Progress.StatusText != "" {
				a.StatusMessage.Set(ev.Progress.StatusText)
			}

		case curriculum.EventStreamReset:
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingPreview.Set("")
				a.StreamingDone.Set(false)
			}

		case curriculum.EventStreamDelta:
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingPreview.Set(a.StreamingPreview.Peek() + ev.Delta)
				a.StreamingDone.Set(false)
			}

		case curriculum.EventRetrying:
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingPreview.Set("")
				a.StreamingDone.Set(false)
			}
			a.StatusMessage.Set(i18n.Tf("「%s」触发限流，正在进行第 %d 次指数退避重试…", ev.NodeTitle, ev.Attempt))

		case curriculum.EventCompleted:
			a.patchNodeStatusInSignal(ev.NodeID, model.GenStatusDone, "", true, ev.ContentMD)
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingDone.Set(true)
				a.StreamingNodeID.Set("")
				a.StreamingPreview.Set("")
			}
			if ev.Progress.StatusText != "" {
				a.StatusMessage.Set(ev.Progress.StatusText)
			}

		case curriculum.EventFailed:
			a.patchNodeStatusInSignal(ev.NodeID, model.GenStatusFailed, ev.Error, false, "")
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingDone.Set(true)
				a.StreamingNodeID.Set("")
				a.StreamingPreview.Set("")
			}
			a.ErrorMessage.Set(i18n.Tf("「%s」精讲生成失败：%s", ev.NodeTitle, ev.Error))

		case curriculum.EventCanceled:
			a.LectureBannerDone.Set(false)
			if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingDone.Set(true)
				a.StreamingNodeID.Set("")
				a.StreamingPreview.Set("")
			}
			a.StatusMessage.Set(i18n.T("已取消当前节点精讲"))
			if ev.CourseID == activeCourseID {
				a.reloadActiveCourseNodesAsync(ev.CourseID)
			}

		case curriculum.EventStopped:
			a.LectureBannerDone.Set(false)
			if ev.NodeID == "" {
				if a.StreamingNodeID.Peek() != "" {
					a.StreamingDone.Set(true)
					a.StreamingNodeID.Set("")
					a.StreamingPreview.Set("")
				}
			} else if a.StreamingNodeID.Peek() == ev.NodeID {
				a.StreamingDone.Set(true)
				a.StreamingNodeID.Set("")
				a.StreamingPreview.Set("")
			}
			a.StatusMessage.Set(i18n.T("已取消全部精讲任务"))
			if ev.CourseID == "" || ev.CourseID == activeCourseID {
				a.reloadActiveCourseNodesAsync(activeCourseID)
			}

		case curriculum.EventPaused:
			a.StatusMessage.Set(ev.Progress.StatusText)

		case curriculum.EventResumed:
			a.StatusMessage.Set(ev.Progress.StatusText)
		}
	})
}

func (a *App) patchNodeStatusInSignal(nodeID string, status model.GenStatus, genErr string, updateContent bool, contentMD string) {
	if nodeID == "" {
		return
	}
	nodes := a.Nodes.Peek()
	idx := -1
	for i := range nodes {
		if nodes[i].ID == nodeID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	updated := make([]model.Node, len(nodes))
	copy(updated, nodes)
	updated[idx].GenStatus = status
	updated[idx].GenError = genErr
	if updateContent {
		updated[idx].ContentMD = contentMD
	}
	a.Nodes.Set(updated)
}

func (a *App) reloadActiveCourseNodesAsync(courseID string) {
	st := a.Store()
	if st == nil || courseID == "" {
		return
	}
	go func() {
		nodes, err := st.ListNodes(context.Background(), courseID)
		if err != nil {
			return
		}
		a.Post(func() {
			if a.ActiveCourseID.Peek() == courseID {
				a.Nodes.Set(nodes)
			}
		})
	}()
}

// renderLectureProgressBar renders the full-course lecture generation progress bar
// (x/y, current node, percentage bar, Pause/Resume, Cancel Current) driven by LectureProgress.
func (a *App) renderLectureProgressBar() {
	ui.Show(func() bool {
		p := a.LectureProgress.Get()
		running := p.Running || p.Paused || p.Queued > 0
		done := a.LectureBannerDone.Get() && p.Total > 0 && (p.Completed > 0 || p.Failed > 0)
		return running || done
	}, func() {
		ui.Column().Style(lectureBannerStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(func() string {
					return a.LectureProgress.Get().StatusText
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary), s.Grow(1))

				ui.Show(func() bool {
					p := a.LectureProgress.Get()
					return p.Running || p.Paused || p.Queued > 0
				}, func() {
					ui.Text(func() string {
						p := a.LectureProgress.Get()
						return fmt.Sprintf("%d%%", int(p.Percent*100+0.5))
					}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(macTextSecondary), s.NoShrink(true))

					ui.Button(func() string {
						if a.LectureProgress.Get().Paused {
							return i18n.T("继续")
						}
						return i18n.T("暂停")
					}).Style(compactBtnStyle).OnClick(func() {
						a.ToggleLecturePause()
					})

					ui.Button(i18n.T("取消当前")).Style(compactBtnStyle).
						Disabled(func() bool { return !a.LectureProgress.Get().Running }).
						OnClick(func() {
							a.CancelCurrentLecture()
						})
					ui.Button(i18n.T("取消全部")).Style(compactBtnStyle).
						OnClick(func() {
							a.CancelAllLectures()
						})
				})

				ui.Show(func() bool {
					p := a.LectureProgress.Get()
					return !p.Running && !p.Paused && p.Queued == 0
				}, func() {
					ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
						a.LectureBannerDone.Set(false)
					})
				})
			})

			ui.Show(func() bool {
				p := a.LectureProgress.Get()
				return p.Running || p.Paused || p.Queued > 0
			}, func() {
				ui.ProgressBar(func() float64 {
					return a.LectureProgress.Get().Percent
				}).Style(s.Width(s.Fill), s.Height(5))
			})
		})
	})
}

func nodeGenStatusLabel(n model.Node) string {
	if n.IsFallbackNode {
		return i18n.T("解析失败")
	}
	return genStatusLabel(n.GenStatus)
}

func genStatusLabel(st model.GenStatus) string {
	switch st {
	case model.GenStatusQueued:
		return i18n.T("排队中")
	case model.GenStatusGenerating:
		return i18n.T("精编中…")
	case model.GenStatusDone:
		return i18n.T("已精编")
	case model.GenStatusFailed:
		return i18n.T("精编失败")
	default:
		return ""
	}
}
