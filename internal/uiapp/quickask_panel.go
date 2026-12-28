package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	RightTabQuickAsk = 0
	RightTabForks    = 1
	RightTabQuiz     = 2
)

var (
	quickAskCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macWindowBg),
	)
	quickAskQuotePillStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(8),
		s.PaddingY(4),
		s.Radius(8),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 0, 0, 2),
		s.BorderColor(macSeparator),
	)
	quickAskComposerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingTop(16),
		s.Gap(8),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(macSeparator),
	)
)

// ApplySelection stores the active text selection anchor in main-thread signals
// and anchors the floating selection bubble at the pointer release point (with a
// reader-center fallback for programmatic selections).
func (a *App) ApplySelection(targetType, targetID string, anchor QuoteAnchor) {
	x, y := a.consumePointerOrFallback()
	a.applySelectionAt(targetType, targetID, anchor, x, y)
}

func (a *App) applySelectionAt(targetType, targetID string, anchor QuoteAnchor, x, y float32) {
	q := strings.TrimSpace(anchor.QuoteText)
	if q == "" {
		return
	}
	if targetType != "lesson" && targetType != "message" {
		targetType = "lesson"
	}
	occ := anchor.Occurrence
	if occ <= 0 {
		occ = 1
	}
	if a.SelectionBubbleStreaming.Peek() {
		a.CancelQuickAskStream()
	}
	a.SelectedTargetType.Set(targetType)
	a.SelectedTargetID.Set(targetID)
	a.SelectedQuote.Set(q)
	a.SelectedPrefix.Set(anchor.PrefixText)
	a.SelectedSuffix.Set(anchor.SuffixText)
	a.SelectedOccurrence.Set(occ)
	a.SelectionAnchorX.Set(x)
	a.SelectionAnchorY.Set(y)
	if a.SelectionBubbleAsk.Peek() {
		a.SelectionBubbleAsk.Set(false)
	}
	if a.SelectionBubbleDraft.Peek() != "" {
		a.SelectionBubbleDraft.Set("")
	}
}

// ClearSelection clears the current text selection state and hides the floating bubble.
func (a *App) ClearSelection() {
	if a.SelectedQuote.Peek() != "" {
		a.SelectedQuote.Set("")
	}
	if a.SelectedPrefix.Peek() != "" {
		a.SelectedPrefix.Set("")
	}
	if a.SelectedSuffix.Peek() != "" {
		a.SelectedSuffix.Set("")
	}
	if a.SelectedOccurrence.Peek() != 1 {
		a.SelectedOccurrence.Set(1)
	}
	if a.SelectionBubbleAsk.Peek() {
		a.SelectionBubbleAsk.Set(false)
	}
	if a.SelectionBubbleDraft.Peek() != "" {
		a.SelectionBubbleDraft.Set("")
	}
}

// StartQuickAskFromSelection opens the right-hand QuickAsk panel with the selected quote attached.
func (a *App) StartQuickAskFromSelection() {
	a.RightPanelTab.Set(RightTabQuickAsk)
	a.RightPanelOpen.Set(true)
	a.StatusMessage.Set(i18n.T("已选中引用片段，可在右侧输入问题并点击「快速提问」"))
}

// StartForkFromSelection opens the Fork creation modal prefilled with the selected quote.
func (a *App) StartForkFromSelection() {
	quote := strings.TrimSpace(a.SelectedQuote.Peek())
	targetType := a.SelectedTargetType.Peek()
	originType := "lesson_quote"
	if targetType == "message" {
		originType = "message_quote"
	}
	refID := strings.TrimSpace(a.SelectedTargetID.Peek())
	if refID == "" {
		refID = a.ActiveNodeID.Peek()
	}
	a.OpenNewForkModal(a.ActiveNodeID.Peek(), originType, refID, quote)
}

// CancelQuickAskStream cancels any in-flight QuickAsk streaming request and resets transient preview signals.
func (a *App) CancelQuickAskStream() {
	wasBubbleStream := a.SelectionBubbleStreaming.Peek()
	bubbleQuestion := a.QuickAskStreamQuestion.Peek()
	a.quickAskStreamSeq.Add(1)
	a.quickAskStreamCancelMu.Lock()
	cancel := a.quickAskStreamCancel
	a.quickAskStreamCancel = nil
	a.quickAskStreamCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if a.QuickAskStreaming.Peek() {
		a.QuickAskStreaming.Set(false)
	}
	if !a.QuickAskStreamDone.Peek() {
		a.QuickAskStreamDone.Set(true)
	}
	if a.QuickAskStreamPreview.Peek() != "" {
		a.QuickAskStreamPreview.Set("")
	}
	if a.QuickAskStreamQuestion.Peek() != "" {
		a.QuickAskStreamQuestion.Set("")
	}
	if a.QuickAskStreamQuote.Peek() != "" {
		a.QuickAskStreamQuote.Set("")
	}
	if a.QuickAskStreamEngine.Peek() != "" {
		a.QuickAskStreamEngine.Set("")
	}
	if wasBubbleStream {
		if a.SelectionBubbleStreaming.Peek() {
			a.SelectionBubbleStreaming.Set(false)
		}
		if bubbleQuestion != "" && a.SelectionBubbleDraft.Peek() == "" {
			a.SelectionBubbleDraft.Set(bubbleQuestion)
		}
	}
}

func (a *App) loadQuickAsksAsync(nodeID string) {
	st := a.Store()
	if st == nil || strings.TrimSpace(nodeID) == "" {
		return
	}
	go func() {
		items, err := st.ListQuickAsks(context.Background(), nodeID)
		a.Post(func() {
			if a.ActiveNodeID.Peek() != nodeID {
				return
			}
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("加载 QuickAsk 批注失败：%s", err.Error()))
				return
			}
			a.QuickAsks.Set(items)
		})
	}()
}

// SubmitQuickAsk submits the question currently typed in QuickAskDraft for the active node.
func (a *App) SubmitQuickAsk() {
	question := strings.TrimSpace(a.QuickAskDraft.Peek())
	if question == "" {
		return
	}
	nodeID := a.ActiveNodeID.Peek()
	if nodeID == "" {
		a.ErrorMessage.Set(i18n.T("请先选择一个学习节点"))
		return
	}
	anchor := QuoteAnchor{
		QuoteText:  strings.TrimSpace(a.SelectedQuote.Peek()),
		PrefixText: a.SelectedPrefix.Peek(),
		SuffixText: a.SelectedSuffix.Peek(),
		Occurrence: a.SelectedOccurrence.Peek(),
	}
	targetType := a.SelectedTargetType.Peek()
	if targetType != "message" {
		targetType = "lesson"
	}
	targetID := strings.TrimSpace(a.SelectedTargetID.Peek())
	if targetID == "" {
		targetID = nodeID
	}

	a.QuickAskDraft.Set("")
	a.ClearSelection()
	a.SubmitQuickAskForNode(nodeID, question, anchor, targetType, targetID)
}

// SubmitRightPanelFork creates a new Fork node from the persistent right-side Ask & Fork composer
// (carrying any selected quote and anchor metadata) and streams the initial tutor answer.
func (a *App) SubmitRightPanelFork() {
	question := strings.TrimSpace(a.QuickAskDraft.Peek())
	if question == "" {
		a.OpenNewForkModal(a.ActiveNodeID.Peek(), "lesson_quote", a.ActiveNodeID.Peek(), a.SelectedQuote.Peek())
		return
	}
	parentID := a.ActiveNodeID.Peek()
	if parentID == "" {
		a.ErrorMessage.Set(i18n.T("请先选择一个学习节点"))
		return
	}
	quote := strings.TrimSpace(a.SelectedQuote.Peek())
	originType := "node"
	if quote != "" {
		if a.SelectedTargetType.Peek() == "message" {
			originType = "message_quote"
		} else {
			originType = "lesson_quote"
		}
	}
	refID := strings.TrimSpace(a.SelectedTargetID.Peek())
	if refID == "" {
		refID = parentID
	}
	title := truncateRunes(question, 22)

	a.QuickAskDraft.Set("")
	a.ClearSelection()
	a.CreateForkAsync(parentID, title, quote, originType, refID, question)
}

// SubmitQuickAskForNode streams a lightweight QuickAsk answer via the active AI engine (with offline fallback)
// and persists the completed annotation to SQLite quick_asks.
func (a *App) SubmitQuickAskForNode(nodeID, question string, anchor QuoteAnchor, targetType, targetID string) {
	a.submitQuickAskForNode(nodeID, question, anchor, targetType, targetID, true, false)
}

func (a *App) submitQuickAskForNode(nodeID, question string, anchor QuoteAnchor, targetType, targetID string, openRightPanel, fromBubble bool) {
	nodeID = strings.TrimSpace(nodeID)
	question = strings.TrimSpace(question)
	if nodeID == "" || question == "" {
		return
	}
	st := a.Store()
	if st == nil {
		return
	}

	a.CancelQuickAskStream()
	seq := a.quickAskStreamSeq.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	a.quickAskStreamCancelMu.Lock()
	a.quickAskStreamCancel = cancel
	a.quickAskStreamCancelMu.Unlock()

	courseID := a.ActiveCourseID.Peek()
	activeNode := a.findNodeByIDPeek(nodeID)
	if activeNode != nil && activeNode.CourseID != "" {
		courseID = activeNode.CourseID
	}
	if anchor.Occurrence <= 0 {
		anchor.Occurrence = 1
	}
	if targetType != "message" {
		targetType = "lesson"
	}
	if targetID == "" {
		targetID = nodeID
	}

	if openRightPanel {
		a.RightPanelTab.Set(RightTabQuickAsk)
		a.RightPanelOpen.Set(true)
	}
	a.QuickAskStreaming.Set(true)
	a.QuickAskStreamDone.Set(false)
	a.QuickAskStreamPreview.Set("")
	a.QuickAskStreamQuestion.Set(question)
	a.QuickAskStreamQuote.Set(anchor.QuoteText)
	a.QuickAskStreamEngine.Set("")
	a.ErrorMessage.Set("")
	if fromBubble {
		a.SelectionBubbleAsk.Set(true)
		a.SelectionBubbleStreaming.Set(true)
	}
	bubbleAnchorX := a.SelectionAnchorX.Peek()
	bubbleAnchorY := a.SelectionAnchorY.Peek()

	go func() {
		defer func() {
			a.quickAskStreamCancelMu.Lock()
			if a.quickAskStreamSeq.Load() == seq {
				a.quickAskStreamCancel = nil
			}
			a.quickAskStreamCancelMu.Unlock()
			cancel()
		}()

		var eng ai.Engine
		if a.forkChatEngine != nil {
			eng = a.forkChatEngine()
		} else if a.aiMgr != nil {
			eng, _ = a.aiMgr.ActiveEngine()
		}

		systemPrompt := buildQuickAskSystemPrompt(activeNode, anchor)
		req := ai.ChatRequest{
			CourseID:     courseID,
			NodeID:       nodeID,
			SystemPrompt: systemPrompt,
			Prompt:       question,
			Messages:     []ai.ChatMessage{{Role: "user", Content: question}},
		}
		if course, err := st.GetCourse(ctx, courseID); err == nil && course != nil {
			req.MaterialsDir = st.CourseMaterialsDir(course.DirName)
		}

		var buf strings.Builder
		engineUsed := ""
		var streamErr error

		onChunk := func(ch ai.Chunk) {
			if ctx.Err() != nil || a.quickAskStreamSeq.Load() != seq {
				return
			}
			if ch.Reset {
				buf.Reset()
			}
			if ch.Delta != "" {
				buf.WriteString(ch.Delta)
			}
			if ch.EngineUsed != "" {
				engineUsed = ch.EngineUsed
			}
			preview := buf.String()
			engLabel := engineUsed
			a.Post(func() {
				if a.quickAskStreamSeq.Load() != seq || a.ActiveNodeID.Peek() != nodeID {
					return
				}
				a.QuickAskStreamPreview.Set(preview)
				if engLabel != "" {
					a.QuickAskStreamEngine.Set(engLabel)
				}
			})
		}

		if eng != nil {
			engineUsed = eng.ID()
			streamErr = eng.StreamChat(ctx, req, onChunk)
		} else {
			streamErr = errors.New("no active AI engine")
		}

		if ctx.Err() != nil || a.quickAskStreamSeq.Load() != seq {
			return
		}

		// Offline fallback if active engine failed or unavailable.
		if streamErr != nil && !errors.Is(streamErr, context.Canceled) {
			offline := ai.NewOfflineEngine(st)
			buf.Reset()
			onChunk(ai.Chunk{Reset: true})
			engineUsed = offline.ID()
			_ = offline.StreamChat(ctx, req, onChunk)
		}

		if ctx.Err() != nil || a.quickAskStreamSeq.Load() != seq {
			return
		}

		finalAnswer := strings.TrimSpace(buf.String())
		if finalAnswer == "" {
			finalAnswer = i18n.T("（未获取到回答内容）")
		}

		saved, saveErr := st.CreateQuickAsk(ctx, model.QuickAsk{
			CourseID:   courseID,
			NodeID:     nodeID,
			TargetType: targetType,
			TargetID:   targetID,
			QuoteText:  anchor.QuoteText,
			PrefixText: anchor.PrefixText,
			SuffixText: anchor.SuffixText,
			Occurrence: anchor.Occurrence,
			Question:   question,
			AnswerMD:   finalAnswer,
			EngineUsed: engineUsed,
			CreatedAt:  time.Now().UnixMilli(),
		})
		items, listErr := st.ListQuickAsks(ctx, nodeID)

		a.Post(func() {
			if a.quickAskStreamSeq.Load() != seq {
				return
			}
			a.QuickAskStreamDone.Set(true)
			a.QuickAskStreaming.Set(false)
			a.QuickAskStreamPreview.Set("")
			a.QuickAskStreamQuestion.Set("")
			a.QuickAskStreamQuote.Set("")
			if fromBubble {
				if a.SelectionBubbleStreaming.Peek() {
					a.SelectionBubbleStreaming.Set(false)
				}
			}
			if saveErr != nil {
				a.ErrorMessage.Set(i18n.Tf("保存提问批注失败：%s", saveErr.Error()))
				if fromBubble {
					if a.SelectionBubbleAsk.Peek() {
						a.SelectionBubbleAsk.Set(false)
					}
					if a.SelectionBubbleDraft.Peek() == "" {
						a.SelectionBubbleDraft.Set(question)
					}
				}
				return
			}
			if a.ActiveNodeID.Peek() == nodeID && listErr == nil {
				a.QuickAsks.Set(items)
			}
			_ = saved
			if fromBubble {
				if a.SelectionBubbleAsk.Peek() {
					a.SelectionBubbleAsk.Set(false)
				}
				if a.SelectionBubbleDraft.Peek() != "" {
					a.SelectionBubbleDraft.Set("")
				}
				a.ClearSelection()
				if saved.ID != "" {
					a.openAnswerBubbleAt(saved.ID, bubbleAnchorX, bubbleAnchorY)
				}
			}
			a.StatusMessage.Set(i18n.T("已保存提问批注"))
		})
	}()
}

// DeleteQuickAskAsync deletes a saved QuickAsk annotation by ID and refreshes the node's list.
func (a *App) DeleteQuickAskAsync(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	nodeID := a.ActiveNodeID.Peek()
	st := a.Store()
	if st == nil {
		return
	}
	go func() {
		ctx := context.Background()
		if err := st.DeleteQuickAsk(ctx, id); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("删除批注失败：%s", err.Error()))
			})
			return
		}
		items, listErr := st.ListQuickAsks(ctx, nodeID)
		a.Post(func() {
			if a.HighlightedAnchor.Peek().ID == id {
				a.HighlightedAnchor.Set(model.QuickAsk{})
			}
			if a.AnswerBubbleOpen.Peek() && a.AnswerBubbleQAID.Peek() == id {
				remaining := ""
				if _, group, ok := answerBubbleQAs(a.QuickAsks.Peek(), id); ok {
					for _, g := range group {
						if g.ID != id {
							remaining = g.ID
							break
						}
					}
				}
				if remaining != "" {
					a.AnswerBubbleQAID.Set(remaining)
				} else {
					a.CloseAnswerBubble()
				}
			}
			if a.ActiveNodeID.Peek() == nodeID && listErr == nil {
				a.QuickAsks.Set(items)
			}
			a.StatusMessage.Set(i18n.T("已删除提问批注"))
		})
	}()
}

// LocateQuickAskInReader locates qa in the active node's rendered plain text using dual matching
// (occurrence + prefix/suffix context) and highlights the matched excerpt in the reader banner.
func (a *App) LocateQuickAskInReader(qa model.QuickAsk) {
	if strings.TrimSpace(qa.QuoteText) == "" {
		return
	}
	n := a.ActiveNode.Peek()
	plain := MarkdownToPlainText(n.ContentMD)
	anchor := QuoteAnchor{
		QuoteText:  qa.QuoteText,
		PrefixText: qa.PrefixText,
		SuffixText: qa.SuffixText,
		Occurrence: qa.Occurrence,
	}
	startRune, endRune, found := LocateQuoteAnchor(plain, anchor)
	if !found {
		a.HighlightedAnchor.Set(qa)
		a.StatusMessage.Set(i18n.T("原文已变动，已展示保存的摘录上下文"))
		return
	}

	plainRunes := []rune(plain)
	pStart := startRune - AnchorContextRunes
	if pStart < 0 {
		pStart = 0
	}
	sEnd := endRune + AnchorContextRunes
	if sEnd > len(plainRunes) {
		sEnd = len(plainRunes)
	}
	located := qa
	located.PrefixText = string(plainRunes[pStart:startRune])
	located.QuoteText = string(plainRunes[startRune:endRune])
	located.SuffixText = string(plainRunes[endRune:sEnd])
	a.HighlightedAnchor.Set(located)
	a.StatusMessage.Set(i18n.Tf("已定位到原文第 %d 处匹配片段", located.Occurrence))
}

func buildQuickAskSystemPrompt(node *model.Node, anchor QuoteAnchor) string {
	var b strings.Builder
	b.WriteString(i18n.T("你是 ForkLearn 学习树中的轻量答疑助手（QuickAsk）。请围绕用户当前阅读的讲义与划选摘录，给出精准、清晰、结构紧凑的中文解答，必要时使用规范的 LaTeX 数学公式（行内 `$...$`，块级 `$$...$$`）。\n"))
	if node != nil {
		b.WriteString(i18n.T("\n当前节点标题："))
		b.WriteString(node.Title)
		if node.Summary != "" {
			b.WriteString(i18n.T("\n节点摘要："))
			b.WriteString(node.Summary)
		}
		if node.ContentMD != "" {
			b.WriteString(i18n.T("\n节点讲义片段：\n"))
			b.WriteString(truncateRunes(node.ContentMD, 2400))
		}
	}
	if anchor.QuoteText != "" {
		b.WriteString(i18n.T("\n\n用户划选的原文片段："))
		b.WriteString(anchor.QuoteText)
		if anchor.PrefixText != "" || anchor.SuffixText != "" {
			b.WriteString(i18n.T("\n上下文："))
			b.WriteString(anchor.PrefixText)
			b.WriteString("【")
			b.WriteString(anchor.QuoteText)
			b.WriteString("】")
			b.WriteString(anchor.SuffixText)
		}
	}
	return b.String()
}

func encodeAnchorJSON(anchor QuoteAnchor) string {
	raw, err := json.Marshal(anchor)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// renderRightStudyPanel renders the collapsible persistent right-hand panel in Study Split view,
// featuring QuickAsk annotations, live streaming answers, Fork branch list, and the permanent Ask & Fork composer.
func (a *App) renderRightStudyPanel() {
	ui.Column().Style(forkDrawerStyle).Children(func() {
		// Tab header: QuickAsk & Ask vs Fork Branch List + Collapse.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Button(func() string {
				cnt := len(a.QuickAsks.Get())
				if cnt > 0 {
					return i18n.Tf("提问批注 (%d)", cnt)
				}
				return i18n.T("提问批注")
			}).Style(
				statusPillBtnStyle,
				s.When(func() bool { return a.RightPanelTab.Get() == RightTabQuickAsk },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.RightPanelTab.Set(RightTabQuickAsk)
			})

			ui.Button(func() string {
				n := a.ActiveNode.Get()
				forks := directForksForNode(a.Nodes.Get(), n.ID)
				if len(forks) > 0 {
					return i18n.Tf("分支 (%d)", len(forks))
				}
				return i18n.T("分支")
			}).Style(
				statusPillBtnStyle,
				s.When(func() bool { return a.RightPanelTab.Get() == RightTabForks },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.RightPanelTab.Set(RightTabForks)
			})

			ui.Button(func() string {
				cnt := len(a.Exercises.Get())
				if cnt > 0 {
					return i18n.Tf("随堂习题 (%d)", cnt)
				}
				return i18n.T("随堂习题")
			}).Style(
				statusPillBtnStyle,
				s.When(func() bool { return a.RightPanelTab.Get() == RightTabQuiz },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.RightPanelTab.Set(RightTabQuiz)
				a.loadExercisesAsync()
			})

			ui.Box().Style(s.Grow(1))
			ui.Button(i18n.T("收起")).Style(btnTextStyle).OnClick(func() {
				a.RightPanelOpen.Set(false)
			})
		})

		ui.DynamicOn(a.RightPanelTab.Get, func(tab int) {
			switch tab {
			case RightTabForks:
				a.renderRightForksTab()
			case RightTabQuiz:
				a.renderRightQuizTab()
			default:
				a.renderRightQuickAskTab()
			}
		})
	})
}

func (a *App) renderRightQuickAskTab() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingBottom(10)).Children(func() {
				// Live streaming QuickAsk answer card.
				ui.Show(func() bool { return a.QuickAskStreaming.Get() }, func() {
					ui.Column().Style(quickAskCardStyle, s.BorderColor(macAccent)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text(func() string {
								if eng := a.QuickAskStreamEngine.Get(); eng != "" {
									return i18n.Tf("快速提问 · %s", eng)
								}
								return i18n.T("快速提问 · 正在回答…")
							}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary), s.Grow(1))
							ui.Button(i18n.T("停止")).Style(dangerCompactBtnStyle).OnClick(func() {
								a.CancelQuickAskStream()
							})
						})

						ui.Show(func() bool {
							return strings.TrimSpace(a.QuickAskStreamQuote.Get()) != ""
						}, func() {
							ui.Column().Style(quickAskQuotePillStyle).Children(func() {
								ui.Text(func() string {
									return "「" + truncateRunes(a.QuickAskStreamQuote.Get(), 80) + "」"
								}).Style(s.FontSize(11), s.TextColor(macTextSecondary))
							})
						})

						ui.Text(func() string {
							return i18n.Tf("问：%s", a.QuickAskStreamQuestion.Get())
						}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))

						streamText := func() string {
							if txt := a.QuickAskStreamPreview.Get(); txt != "" {
								return txt
							}
							return i18n.T("_正在生成解答…_")
						}
						markdown.Stream(streamText, a.QuickAskStreamDone.Get, &a.mdOpts)
					})
				})

				// Empty state when no saved QuickAsks and not streaming.
				ui.Show(func() bool {
					return len(a.QuickAsks.Get()) == 0 && !a.QuickAskStreaming.Get()
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.PaddingY(20), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(i18n.T("暂无提问批注")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
						ui.Text(i18n.T("划选左侧讲义或直接在下方输入框提问。")).Style(s.FontSize(11), s.TextColor(macTextSecondary))
					})
				})

				// Saved QuickAsks list for active node.
				ui.For(a.QuickAsks, func(qa model.QuickAsk) string { return qa.ID }, func(qa model.QuickAsk) {
					item := qa
					ui.Column().Style(quickAskCardStyle).Children(func() {
						if strings.TrimSpace(item.QuoteText) != "" {
							ui.Column().Style(quickAskQuotePillStyle).Children(func() {
								occTag := ""
								if item.Occurrence > 1 {
									occTag = fmt.Sprintf("  #%d", item.Occurrence)
								}
								ui.Text("「"+truncateRunes(item.QuoteText, 72)+"」"+occTag).Style(
									s.FontSize(11),
									s.TextColor(macTextSecondary),
									s.LineHeight(1.4),
								)
							})
						}

						ui.Text(i18n.Tf("问：%s", item.Question)).Style(
							s.FontSize(12),
							s.FontWeight(s.Semibold),
							s.TextColor(macTextPrimary),
							s.LineHeight(1.4),
						)

						ansMD := item.AnswerMD
						markdown.Stream(func() string { return ansMD }, func() bool { return true }, &a.mdOpts)

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
							if strings.TrimSpace(item.QuoteText) != "" {
								ui.Button(i18n.T("定位原文")).Style(btnTextStyle).OnClick(func() {
									a.LocateQuickAskInReader(item)
								})
							}
							ui.Button(i18n.T("转为分支")).Style(btnTextStyle).OnClick(func() {
								a.CreateForkAsync(a.ActiveNodeID.Peek(), truncateRunes(item.Question, 22), item.QuoteText, "lesson_quote", a.ActiveNodeID.Peek(), item.Question)
							})
							ui.Box().Style(s.Grow(1))
							ui.Button(i18n.T("删除")).Style(dangerCompactBtnStyle).OnClick(func() {
								a.DeleteQuickAskAsync(item.ID)
							})
						})
					})
				})
			})
		})

		// Permanent Ask & Fork composer at the bottom of the right panel.
		ui.Column().Style(quickAskComposerStyle).Children(func() {
			ui.Show(func() bool {
				return strings.TrimSpace(a.SelectedQuote.Get()) != ""
			}, func() {
				ui.Row().Style(quickAskQuotePillStyle, s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(func() string {
						return i18n.Tf("引用：「%s」", truncateRunes(a.SelectedQuote.Get(), 30))
					}).Style(s.FontSize(11), s.TextColor(macAccent), s.SingleLine(true), s.Grow(1))
					ui.Button("×").Style(compactBtnStyle).OnClick(func() {
						a.ClearSelection()
					})
				})
			})

			ui.DynamicOn(func() string {
				if a.LayoutNarrow.Get() {
					return "narrow"
				}
				return "wide"
			}, func(layout string) {
				placeholder := i18n.T("输入问题，Enter 快速提问；或点「转为分支」深入追问…")
				if layout == "narrow" {
					placeholder = i18n.T("输入问题，Enter 快速提问…")
				}
				ui.TextInput(a.QuickAskDraft).
					Placeholder(placeholder).
					OnSubmit(func() {
						if !a.QuickAskStreaming.Peek() {
							a.SubmitQuickAsk()
						}
					}).
					Style(s.Width(s.Fill))
			})

			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				primaryButton(i18n.T("快速提问")).
					Style(s.Grow(1)).
					Disabled(func() bool {
						return a.QuickAskStreaming.Get() || strings.TrimSpace(a.QuickAskDraft.Get()) == ""
					}).
					OnClick(func() {
						a.SubmitQuickAsk()
					})

				ui.Button(i18n.T("转为分支")).
					Label(i18n.T("转为分支深入追问")).
					Style(treeActionBtnStyle).
					Disabled(func() bool {
						return strings.TrimSpace(a.QuickAskDraft.Get()) == ""
					}).
					OnClick(func() {
						a.SubmitRightPanelFork()
					})
			})
		})
	})
}

func (a *App) renderRightForksTab() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(i18n.T("当前节点关联分支")).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.Grow(1))
			ui.Button(i18n.T("新建分支")).Style(treeActionBtnStyle).OnClick(func() {
				a.OpenNewForkModal(a.ActiveNodeID.Peek(), "node", a.ActiveNodeID.Peek(), a.SelectedQuote.Peek())
			})
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(func() string {
				n := a.ActiveNode.Get()
				forks := directForksForNode(a.Nodes.Get(), n.ID)
				var b strings.Builder
				b.WriteString(n.ID)
				for _, f := range forks {
					b.WriteByte('|')
					b.WriteString(f.ID)
					b.WriteByte(':')
					b.WriteString(string(f.LearnStatus))
				}
				return b.String()
			}, func(_ string) {
				n := a.ActiveNode.Peek()
				forks := directForksForNode(a.Nodes.Peek(), n.ID)
				if len(forks) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.PaddingY(20), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(i18n.T("暂无关联分支")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
						ui.Text(i18n.T("点击右上角「新建分支」即可追问；也可在「提问批注」标签输入问题后点击「转为分支」。")).Style(s.FontSize(11), s.TextColor(macTextSecondary))
					})
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, f := range forks {
						forkNode := f
						ui.Column().Style(forkDrawerItemStyle).OnClick(func() {
							a.SelectNode(forkNode.ID)
						}).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Box().Style(statusDotBaseStyle, s.Background(learnStatusDotColor(forkNode.LearnStatus)))
								ui.Text("⎇ "+cleanDisplayTitle(forkNode.Title)).Style(
									s.FontSize(12),
									s.FontWeight(s.Medium),
									s.TextColor(macTextPrimary),
									s.SingleLine(true),
									s.Grow(1),
								)
							})
							if forkNode.QuoteText != "" {
								ui.Text(truncateRunes(forkNode.QuoteText, 48)).Style(
									s.FontSize(11),
									s.TextColor(macTextSecondary),
									s.SingleLine(true),
								)
							}
						})
					}
				})
			})
		})
	})
}
