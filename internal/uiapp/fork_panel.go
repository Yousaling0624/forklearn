package uiapp

import (
	"context"
	"errors"
	"strings"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/store"
	"forklearn/internal/tree"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var (
	forkOriginCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macSidebarBg),
		s.Hover(s.Background(macControlBg)),
	)
	forkQuoteBoxStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingLeft(8),
		s.PaddingY(4),
		s.BorderWidth(0, 0, 0, 2),
		s.BorderColor(macSeparator),
	)
	forkMsgUserStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(4),
		s.Radius(8),
		s.Background(macControlBg),
	)
	forkMsgAssistantStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macSidebarBg),
	)
	forkComposerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingTop(16),
		s.Gap(8),
		s.Align(s.Center),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(macSeparator),
	)
	forkDrawerStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(16),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(macSeparator),
	)
	forkDrawerItemStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(4),
		s.Radius(8),
		s.Background(macWindowBg),
		s.Hover(s.Background(macHoverBg)),
	)
	statusPillBtnStyle = s.Of(
		btnTextStyle,
		s.FontSize(12),
	)
)

// OpenNewForkModal opens the Fork creation sheet anchored to parentID (defaulting to the active node).
func (a *App) OpenNewForkModal(parentID, originType, originRefID, quote string) {
	if strings.TrimSpace(parentID) == "" {
		parentID = a.ActiveNodeID.Peek()
	}
	if strings.TrimSpace(parentID) == "" {
		a.ErrorMessage.Set(i18n.T("请先选择一个学习节点再新建分支"))
		return
	}
	if strings.TrimSpace(originRefID) == "" {
		originRefID = parentID
	}
	if strings.TrimSpace(originType) == "" {
		if strings.TrimSpace(quote) != "" {
			if p := a.findNodeByIDPeek(parentID); p != nil && p.Kind == model.NodeKindFork {
				originType = "message_quote"
			} else {
				originType = "lesson_quote"
			}
		} else {
			originType = "node"
		}
	}
	a.ForkModalParentID.Set(parentID)
	a.ForkModalOriginType.Set(originType)
	a.ForkModalOriginRefID.Set(originRefID)
	a.ForkModalTitle.Set("")
	a.ForkModalQuote.Set(strings.TrimSpace(quote))
	a.ForkModalQuestion.Set("")
	a.ForkModalError.Set("")
	a.ForkModalOpen.Set(true)
}

// SubmitNewForkModal validates the Fork modal and creates the new Fork node.
func (a *App) SubmitNewForkModal() {
	parentID := strings.TrimSpace(a.ForkModalParentID.Peek())
	if parentID == "" {
		a.ForkModalError.Set(i18n.T("缺少来源父节点"))
		return
	}
	title := strings.TrimSpace(a.ForkModalTitle.Peek())
	quote := strings.TrimSpace(a.ForkModalQuote.Peek())
	question := strings.TrimSpace(a.ForkModalQuestion.Peek())
	originType := strings.TrimSpace(a.ForkModalOriginType.Peek())
	originRefID := strings.TrimSpace(a.ForkModalOriginRefID.Peek())

	if title == "" && question == "" {
		a.ForkModalError.Set(i18n.T("请填写分支标题或首轮追问"))
		return
	}
	if title == "" {
		if question != "" {
			title = truncateRunes(question, 22)
		} else if p := a.findNodeByIDPeek(parentID); p != nil {
			title = i18n.Tf("追问：%s", truncateRunes(cleanDisplayTitle(p.Title), 18))
		} else {
			title = i18n.T("新分支")
		}
	}

	a.ForkModalError.Set("")
	a.ForkModalOpen.Set(false)
	a.CreateForkAsync(parentID, title, quote, originType, originRefID, question)
}

// CreateForkAsync creates a persistent Fork node in SQLite under parentID, updates the tree,
// switches into Study view for the new Fork, and optionally dispatches an initial question.
func (a *App) CreateForkAsync(parentID, title, quote, originType, originRefID, initialQuestion string) {
	courseID := a.ActiveCourseID.Peek()
	st := a.Store()
	if st == nil || strings.TrimSpace(parentID) == "" {
		return
	}
	a.ErrorMessage.Set("")
	a.StatusMessage.Set(i18n.T("正在创建追问分支…"))

	go func() {
		ctx := context.Background()
		created, err := st.CreateForkNode(ctx, store.CreateForkParams{
			CourseID:    courseID,
			ParentID:    parentID,
			Title:       title,
			OriginType:  originType,
			OriginRefID: originRefID,
			QuoteText:   quote,
		})
		if err == nil {
			// Starting a branch means the user is now actively learning the parent node.
			if parent := a.findNodeByIDPeek(parentID); parent != nil && parent.LearnStatus == model.LearnStatusTodo {
				_ = st.UpdateNodeLearnStatus(ctx, parentID, model.LearnStatusLearning)
			}
		}
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("创建分支失败：%s", err.Error()))
			})
			return
		}
		nodes, listErr := st.ListNodes(ctx, created.CourseID)
		a.Post(func() {
			if a.ActiveCourseID.Peek() != created.CourseID {
				return
			}
			if listErr == nil {
				a.Nodes.Set(nodes)
			}
			// Ensure parent node is expanded on the tree canvas so the new fork is immediately visible.
			curCollapsed := cloneBoolMap(a.TreeCollapsed.Peek())
			if curCollapsed[parentID] {
				delete(curCollapsed, parentID)
				a.TreeCollapsed.Set(curCollapsed)
			}
			// Let the topology auto-fit the enlarged tree next time it is shown.
			a.canvasSizeMu.Lock()
			a.treeAutoFitCourse = ""
			a.canvasSizeMu.Unlock()
			a.ViewMode.Set(ViewModeStudy)
			a.SelectNode(created.ID)
			a.StatusMessage.Set(i18n.Tf("已创建分支：%s", cleanDisplayTitle(created.Title)))
			if q := strings.TrimSpace(initialQuestion); q != "" {
				a.SendForkMessageForNode(created.ID, q)
			}
		})
	}()
}

// CancelForkStream cancels any in-flight Fork AI streaming response cleanly.
func (a *App) CancelForkStream() {
	a.forkStreamSeq.Add(1)
	a.forkStreamCancelMu.Lock()
	cancel := a.forkStreamCancel
	a.forkStreamCancel = nil
	a.forkStreamCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if a.ForkStreaming.Peek() {
		a.ForkStreaming.Set(false)
	}
	if !a.ForkStreamDone.Peek() {
		a.ForkStreamDone.Set(true)
	}
	if a.ForkStreamPreview.Peek() != "" {
		a.ForkStreamPreview.Set("")
	}
}

func (a *App) loadForkMessagesAsync(nodeID string) {
	st := a.Store()
	if st == nil || strings.TrimSpace(nodeID) == "" {
		return
	}
	go func() {
		msgs, err := st.ListMessages(context.Background(), nodeID)
		a.Post(func() {
			if a.ActiveNodeID.Peek() != nodeID {
				return
			}
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("加载分支对话失败：%s", err.Error()))
				return
			}
			a.ForkMessages.Set(msgs)
		})
	}()
}

// SendForkMessage dispatches the current ForkDraft to the active Fork node.
func (a *App) SendForkMessage() {
	nodeID := a.ActiveNodeID.Peek()
	text := strings.TrimSpace(a.ForkDraft.Peek())
	if nodeID == "" || text == "" {
		return
	}
	a.ForkDraft.Set("")
	a.SendForkMessageForNode(nodeID, text)
}

// SendForkMessageForNode appends a user message to SQLite and streams an AI tutor reply for nodeID.
func (a *App) SendForkMessageForNode(nodeID, text string) {
	nodeID = strings.TrimSpace(nodeID)
	text = strings.TrimSpace(text)
	if nodeID == "" || text == "" {
		return
	}
	node := a.findNodeByIDPeek(nodeID)
	if node == nil || node.Kind != model.NodeKindFork {
		a.ErrorMessage.Set(i18n.T("仅支持在分支节点中发送追问"))
		return
	}
	st := a.Store()
	if st == nil {
		return
	}

	// Cancel any prior stream before starting a new turn.
	a.CancelForkStream()
	seq := a.forkStreamSeq.Add(1)
	ctx, cancel := context.WithCancel(context.Background())
	a.forkStreamCancelMu.Lock()
	a.forkStreamCancel = cancel
	a.forkStreamCancelMu.Unlock()

	a.ErrorMessage.Set("")
	a.ForkStreaming.Set(true)
	a.ForkStreamPreview.Set("")
	a.ForkStreamDone.Set(false)
	a.ForkStreamEngine.Set("")
	a.StatusMessage.Set(i18n.T("导师正在思考…"))

	go func() {
		defer func() {
			a.forkStreamCancelMu.Lock()
			if a.forkStreamSeq.Load() == seq {
				a.forkStreamCancel = nil
			}
			a.forkStreamCancelMu.Unlock()
			cancel()
		}()

		now := time.Now().Unix()
		userMsg := model.Message{
			ID:        "msg_" + randomHex(6),
			NodeID:    nodeID,
			Role:      "user",
			ContentMD: text,
			CreatedAt: now,
		}
		if err := st.CreateMessage(ctx, userMsg); err != nil {
			a.Post(func() {
				if a.forkStreamSeq.Load() != seq {
					return
				}
				a.ForkStreaming.Set(false)
				a.ForkStreamDone.Set(true)
				a.ErrorMessage.Set(i18n.Tf("保存追问消息失败：%s", err.Error()))
			})
			return
		}
		if msgs, err := st.ListMessages(ctx, nodeID); err == nil {
			a.Post(func() {
				if a.ActiveNodeID.Peek() == nodeID {
					a.ForkMessages.Set(msgs)
				}
			})
		}

		var (
			acc               strings.Builder
			usedLabel         string
			isOfflineFallback bool
			piEntryID         string
		)
		onChunk := func(ch ai.Chunk) {
			if ch.Reset {
				acc.Reset()
			}
			if ch.Delta != "" {
				acc.WriteString(ch.Delta)
			}
			if ch.EngineUsed != "" {
				usedLabel = ch.EngineUsed
			}
			if ch.IsOfflineFallback {
				isOfflineFallback = true
			}
			if ch.PiEntryID != "" {
				piEntryID = ch.PiEntryID
			}
			snapshot := acc.String()
			done := ch.Done
			a.Post(func() {
				if a.forkStreamSeq.Load() != seq || a.ActiveNodeID.Peek() != nodeID {
					return
				}
				a.ForkStreamPreview.Set(snapshot)
				if done {
					a.ForkStreamDone.Set(true)
				}
			})
		}

		systemPrompt := i18n.T("你是 ForkLearn 专属课程导师。请结合祖先课程上下文、引用片段与当前分支对话历史，用清晰、准确、结构化的中文回答学生追问，必要时给出公式、代码或类比。")
		var streamErr error

		if a.forkChatEngine != nil {
			eng := a.forkChatEngine()
			if eng == nil {
				eng = ai.NewOfflineEngine(st)
			}
			usedLabel = eng.ID()
			convCtx, _ := ai.BuildConversationContext(ctx, st, nodeID, "")
			req := ai.ChatRequest{
				CourseID:       node.CourseID,
				NodeID:         nodeID,
				SystemPrompt:   systemPrompt,
				ContextSummary: convCtx.ContextSummary,
				Messages:       convCtx.Messages,
			}
			streamErr = eng.StreamChat(ctx, req, onChunk)
		} else {
			mgr := a.AIManager()
			if mgr == nil {
				streamErr = errors.New(i18n.T("AI 管理器未初始化"))
			} else {
				req := ai.ChatRequest{
					CourseID:     node.CourseID,
					NodeID:       nodeID,
					SystemPrompt: systemPrompt,
				}
				streamErr = mgr.StreamChat(ctx, req, onChunk)
			}
		}

		if ctx.Err() != nil {
			a.Post(func() {
				if a.forkStreamSeq.Load() != seq {
					return
				}
				a.ForkStreaming.Set(false)
				a.ForkStreamDone.Set(true)
				a.ForkStreamPreview.Set("")
				a.StatusMessage.Set(i18n.T("已停止本次分支生成"))
			})
			return
		}

		reply := strings.TrimSpace(acc.String())
		if streamErr != nil && reply == "" {
			a.Post(func() {
				if a.forkStreamSeq.Load() != seq {
					return
				}
				a.ForkStreaming.Set(false)
				a.ForkStreamDone.Set(true)
				a.ForkStreamPreview.Set("")
				a.ErrorMessage.Set(i18n.Tf("分支对话生成失败：%s", streamErr.Error()))
			})
			return
		}

		if reply != "" {
			assistantMsg := model.Message{
				ID:                "msg_" + randomHex(6),
				NodeID:            nodeID,
				Role:              "assistant",
				ContentMD:         reply,
				EngineUsed:        usedLabel,
				PiEntryID:         piEntryID,
				IsOfflineFallback: isOfflineFallback,
				CreatedAt:         time.Now().Unix(),
			}
			if err := st.CreateMessage(context.Background(), assistantMsg); err != nil {
				a.Post(func() {
					if a.forkStreamSeq.Load() != seq {
						return
					}
					a.ForkStreaming.Set(false)
					a.ForkStreamDone.Set(true)
					a.ErrorMessage.Set(i18n.Tf("保存导师回复失败：%s", err.Error()))
				})
				return
			}
		}

		finalMsgs, _ := st.ListMessages(context.Background(), nodeID)
		a.Post(func() {
			if a.forkStreamSeq.Load() != seq {
				return
			}
			if a.ActiveNodeID.Peek() == nodeID && finalMsgs != nil {
				a.ForkMessages.Set(finalMsgs)
			}
			a.ForkStreaming.Set(false)
			a.ForkStreamDone.Set(true)
			a.ForkStreamPreview.Set("")
			a.ForkStreamEngine.Set(usedLabel)
			if usedLabel != "" {
				a.StatusMessage.Set(i18n.Tf("分支回复已完成（%s）", usedLabel))
			} else {
				a.StatusMessage.Set(i18n.T("分支回复已完成"))
			}
		})
	}()
}

// JumpToTrunkAncestor jumps O(1) from any Fork node (even deeply nested) back to its trunk_ancestor_id.
func (a *App) JumpToTrunkAncestor(nodeID string) {
	if strings.TrimSpace(nodeID) == "" {
		nodeID = a.ActiveNodeID.Peek()
	}
	nodes := a.Nodes.Peek()
	trunkID := tree.ResolveTrunkAncestorID(nodes, nodeID)
	if trunkID == "" {
		a.ErrorMessage.Set(i18n.T("未找到对应的主干祖先节点"))
		return
	}
	a.SelectNode(trunkID)
	if target := a.findNodeByIDPeek(trunkID); target != nil {
		a.StatusMessage.Set(i18n.Tf("已回溯主干：%s", cleanDisplayTitle(target.Title)))
	}
}

// JumpToForkOrigin jumps from a Fork node to its immediate origin node (OriginRefID or ParentID).
// For exercise-originated forks, it also opens the right-hand Exercises tab.
func (a *App) JumpToForkOrigin(nodeID string) {
	if strings.TrimSpace(nodeID) == "" {
		nodeID = a.ActiveNodeID.Peek()
	}
	n := a.findNodeByIDPeek(nodeID)
	if n == nil {
		return
	}
	targetID := strings.TrimSpace(n.ParentID)
	if n.OriginType != "exercise" {
		if ref := strings.TrimSpace(n.OriginRefID); ref != "" && a.findNodeByIDPeek(ref) != nil {
			targetID = ref
		}
	}
	if targetID == "" {
		return
	}
	a.SelectNode(targetID)
	if n.OriginType == "exercise" {
		a.OpenQuizPanel()
	}
	if target := a.findNodeByIDPeek(targetID); target != nil {
		a.StatusMessage.Set(i18n.Tf("已跳转到来源：%s", cleanDisplayTitle(target.Title)))
	}
}

// DeleteActiveForkSubtree cascade-deletes the currently active Fork node and all its nested sub-forks.
func (a *App) DeleteActiveForkSubtree() {
	nodeID := strings.TrimSpace(a.ActiveNodeID.Peek())
	n := a.findNodeByIDPeek(nodeID)
	if n == nil || n.Kind != model.NodeKindFork {
		a.DeleteForkSubtreeAsync(nodeID)
		return
	}
	subCount := 0
	for _, id := range tree.CollectSubtreeIDs(a.Nodes.Peek(), nodeID) {
		if id != nodeID {
			subCount++
		}
	}
	body := i18n.Tf("确定删除分支「%s」吗？", cleanDisplayTitle(n.Title))
	if subCount > 0 {
		body += i18n.Tf("它下面还有 %d 个子分支，会一并删除。", subCount)
	}
	body += i18n.T("此操作不可撤销。")
	a.ShowConfirm(i18n.T("删除分支"), body, i18n.T("确认删除"), true, func() {
		a.DeleteForkSubtreeAsync(nodeID)
	})
}

// DeleteForkSubtreeAsync cascade-deletes a Fork subtree without harming its parent or trunk nodes.
func (a *App) DeleteForkSubtreeAsync(nodeID string) {
	nodeID = strings.TrimSpace(nodeID)
	n := a.findNodeByIDPeek(nodeID)
	if n == nil {
		return
	}
	if n.Kind != model.NodeKindFork {
		a.ErrorMessage.Set(i18n.T("仅支持删除追问分支节点，主干课程节点不可删除"))
		return
	}

	courseID := n.CourseID
	fallbackID := n.ParentID
	if fallbackID == "" {
		fallbackID = n.TrunkAncestorID
	}
	a.CancelForkStream()
	st := a.Store()
	if st == nil {
		return
	}

	go func() {
		ctx := context.Background()
		deletedCount, err := st.DeleteForkSubtree(ctx, nodeID)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("删除分支失败：%s", err.Error()))
			})
			return
		}
		nodes, listErr := st.ListNodes(ctx, courseID)
		exCounts, _ := st.CountExercisesByNode(ctx, courseID)
		if exCounts == nil {
			exCounts = map[string]int{}
		}
		a.Post(func() {
			if a.ActiveCourseID.Peek() != courseID {
				return
			}
			if listErr == nil {
				a.Nodes.Set(nodes)
			}
			a.ExerciseCounts.Set(exCounts)
			if a.ActiveNodeID.Peek() == nodeID || !hasNodeID(nodes, a.ActiveNodeID.Peek()) {
				nextID := fallbackID
				if !hasNodeID(nodes, nextID) {
					nextID = pickDefaultNodeID(nodes)
				}
				a.SelectNode(nextID)
			}
			a.StatusMessage.Set(i18n.Tf("已删除分支（共 %d 个节点）", deletedCount))
		})
	}()
}

// SetNodeLearnStatus updates a node's learning status (todo/learning/mastered) in SQLite and refreshes UI.
func (a *App) SetNodeLearnStatus(nodeID string, status model.LearnStatus) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return
	}
	courseID := a.ActiveCourseID.Peek()
	st := a.Store()
	if st == nil {
		return
	}

	go func() {
		ctx := context.Background()
		if err := st.UpdateNodeLearnStatus(ctx, nodeID, status); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("更新学习状态失败：%s", err.Error()))
			})
			return
		}
		nodes, listErr := st.ListNodes(ctx, courseID)
		a.Post(func() {
			if a.ActiveCourseID.Peek() != courseID {
				return
			}
			if listErr == nil {
				a.Nodes.Set(nodes)
			}
			a.StatusMessage.Set(i18n.Tf("学习状态已更新为：%s", learnStatusLabel(status)))
		})
	}()
}

func (a *App) findNodeByIDPeek(id string) *model.Node {
	if id == "" {
		return nil
	}
	nodes := a.Nodes.Peek()
	for i := range nodes {
		if nodes[i].ID == id {
			n := nodes[i]
			return &n
		}
	}
	return nil
}

func (a *App) descendantForksForNode(nodes []model.Node, nodeID string) []model.Node {
	if nodeID == "" {
		return nil
	}
	subList := tree.CollectSubtreeIDs(nodes, nodeID)
	sub := make(map[string]bool, len(subList))
	for _, id := range subList {
		sub[id] = true
	}
	ordered := tree.BuildOutlineOrder(nodes)
	out := make([]model.Node, 0)
	for _, entry := range ordered {
		if entry.Node.ID == nodeID {
			continue
		}
		if sub[entry.Node.ID] && entry.Node.Kind == model.NodeKindFork {
			out = append(out, entry.Node)
		}
	}
	return out
}

func (a *App) renderLearnStatusSelector(nodeIDFn func() string, statusFn func() model.LearnStatus) {
	statuses := []model.LearnStatus{
		model.LearnStatusTodo,
		model.LearnStatusLearning,
		model.LearnStatusMastered,
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		for _, stVal := range statuses {
			targetStatus := stVal
			ui.Button(learnStatusLabel(targetStatus)).Style(
				statusPillBtnStyle,
				s.When(func() bool { return statusFn() == targetStatus },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.SetNodeLearnStatus(nodeIDFn(), targetStatus)
			})
		}
	})
}

// renderForkWorkspace renders the dedicated Fork Q&A branching workspace inside the Study split view.
func (a *App) renderForkWorkspace() {
	padX := float32(32)
	if a.LayoutNarrow.Peek() {
		padX = 20
	}
	pane := ui.Column().Style(readerPaneStyle, s.PaddingX(padX))
	a.readerElement = pane
	pane.Children(func() {
		ui.Column().Style(readerColumnStyle).Children(func() {
			// Scrollable header + conversation list + live streaming assistant bubble.
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(readerScrollColumnStyle).Children(func() {
					// Header: Kind + Origin Jump + Trunk Ancestor Jump + Nested Fork + Delete.
					ui.Column().Style(readerHeaderStyle).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(func() string {
								n := a.ActiveNode.Get()
								return i18n.Tf("追问分支 · %s", learnStatusLabel(n.LearnStatus))
							}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary), s.Grow(1))

							a.renderLearnStatusSelector(
								func() string { return a.ActiveNodeID.Peek() },
								func() model.LearnStatus { return a.ActiveNode.Get().LearnStatus },
							)
						})

						ui.Text(func() string {
							return cleanDisplayTitle(a.ActiveNode.Get().Title)
						}).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))

						// Action bar: Nested Fork, O(1) Back to Trunk, Delete Fork Subtree.
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							primaryButton(i18n.T("新建子分支")).OnClick(func() {
								a.OpenNewForkModal(a.ActiveNodeID.Peek(), "node", a.ActiveNodeID.Peek(), "")
							})
							ui.Button(i18n.T("回溯主干")).Style(btnSecondaryStyle).OnClick(func() {
								a.JumpToTrunkAncestor(a.ActiveNodeID.Peek())
							})
							ui.Box().Style(s.Grow(1))
							ui.Button(i18n.T("删除分支")).Style(dangerCompactBtnStyle).OnClick(func() {
								a.DeleteActiveForkSubtree()
							})
						})

						// Clickable Origin Context Card (jumps back to parent/source node).
						ui.Column().Style(forkOriginCardStyle).OnClick(func() {
							a.JumpToForkOrigin(a.ActiveNodeID.Peek())
						}).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(func() string {
									n := a.ActiveNode.Get()
									nodes := a.Nodes.Get()
									parentTitle := i18n.T("未知来源")
									for _, cand := range nodes {
										if cand.ID == n.ParentID {
											parentTitle = cand.Title
											break
										}
									}
									return i18n.Tf("来源节点：%s（点击跳转）", cleanDisplayTitle(parentTitle))
								}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary), s.Grow(1))

								ui.Text(func() string {
									n := a.ActiveNode.Get()
									return originTypeLabel(n.OriginType)
								}).Style(s.FontSize(10), s.TextColor(macTextTertiary), s.NoShrink(true))
							})

							ui.Show(func() bool {
								return strings.TrimSpace(a.ActiveNode.Get().QuoteText) != ""
							}, func() {
								ui.Column().Style(forkQuoteBoxStyle).Children(func() {
									ui.Text(func() string {
										return a.ActiveNode.Get().QuoteText
									}).Style(s.FontSize(12), s.TextColor(macTextSecondary), s.LineHeight(1.45))
								})
							})
						})

						// Multi-turn conversation list + live streaming assistant bubble.
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
							ui.Show(func() bool {
								return len(a.ForkMessages.Get()) == 0 && !a.ForkStreaming.Get()
							}, func() {
								ui.Column().Style(s.Width(s.Fill), s.PaddingY(24), s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text(i18n.T("尚无分支对话")).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
									ui.Text(i18n.T("在下方输入你的追问，导师会自动携带主干祖先与引用上下文作答。")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
								})
							})

							ui.For(a.ForkMessages, func(m model.Message) string { return m.ID }, func(m model.Message) {
								msg := m
								if msg.Role == "user" {
									ui.Column().Style(forkMsgUserStyle).Children(func() {
										ui.Text(i18n.T("你")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary))
										ui.Text(msg.ContentMD).Style(s.FontSize(15), s.TextColor(macTextPrimary), s.LineHeight(1.8))
									})
								} else {
									ui.Column().Style(forkMsgAssistantStyle).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
											label := i18n.T("AI 导师")
											if msg.EngineUsed != "" {
												label = i18n.Tf("AI 导师 · %s", msg.EngineUsed)
											}
											ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary), s.Grow(1))
											ui.Button(i18n.T("从此追问")).Style(btnTextStyle).OnClick(func() {
												a.OpenNewForkModal(a.ActiveNodeID.Peek(), "message_quote", msg.ID, truncateRunes(msg.ContentMD, 120))
											})
										})
										msgText := msg.ContentMD
										msgID := msg.ID
										a.renderSelectableMarkdown("message", func() string { return msgID }, func() string { return msgText }, func() bool { return true })
									})
								}
							})

							ui.Show(func() bool { return a.ForkStreaming.Get() }, func() {
								ui.Column().Style(forkMsgAssistantStyle).Children(func() {
									ui.Text(i18n.T("AI 导师 · 正在回答…")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary))
									streamContent := func() string {
										if txt := a.ForkStreamPreview.Get(); txt != "" {
											return txt
										}
										return i18n.T("_正在连接 AI 导师…_")
									}
									markdown.Stream(streamContent, a.ForkStreamDone.Get, &a.mdOpts)
								})
							})
						})
					})
				})
			})

			// Bottom composer bar.
			ui.Row().Style(forkComposerStyle).Children(func() {
				ui.TextInput(a.ForkDraft).
					Placeholder(i18n.T("继续追问当前分支，Enter 发送…")).
					OnSubmit(func() {
						if !a.ForkStreaming.Peek() {
							a.SendForkMessage()
						}
					}).
					Style(s.Grow(1))

				ui.Show(func() bool { return a.ForkStreaming.Get() }, func() {
					ui.Button(i18n.T("停止")).Style(dangerCompactBtnStyle).OnClick(func() {
						a.CancelForkStream()
					})
				}, func() {
					primaryButton(i18n.T("发送")).
						Disabled(func() bool { return strings.TrimSpace(a.ForkDraft.Get()) == "" }).
						OnClick(func() {
							a.SendForkMessage()
						})
				})
			})
		})
	})
}

// renderForkDrawer renders the collapsible right-hand Fork branch list for trunk nodes in Study view.
func (a *App) renderForkDrawer() {
	ui.Column().Style(forkDrawerStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(i18n.T("关联分支")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
			ui.Button(i18n.T("新建分支")).Style(treeActionBtnStyle).OnClick(func() {
				a.OpenNewForkModal(a.ActiveNodeID.Peek(), "node", a.ActiveNodeID.Peek(), "")
			})
			ui.Button(i18n.T("收起")).Style(compactBtnStyle).OnClick(func() {
				a.ForkDrawerOpen.Set(false)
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
				activeID := a.ActiveNodeID.Peek()
				forks := directForksForNode(a.Nodes.Peek(), activeID)
				if len(forks) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.PaddingY(20), s.Gap(6)).Children(func() {
						ui.Text(i18n.T("本节暂无追问分支")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
						ui.Text(i18n.T("点击上方「新建分支」可围绕本节难点发起独立对话。")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
					})
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for _, f := range forks {
						fk := f
						ui.Column().Style(forkDrawerItemStyle).OnClick(func() {
							a.SelectNode(fk.ID)
						}).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Box().Style(statusDotBaseStyle, s.Background(learnStatusDotColor(fk.LearnStatus)))
								ui.Text(cleanDisplayTitle(fk.Title)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(macTextPrimary), s.SingleLine(true), s.Grow(1))
							})
							if fk.QuoteText != "" {
								ui.Text("「"+truncateRunes(fk.QuoteText, 48)+"」").Style(s.FontSize(11), s.TextColor(macTextSecondary), s.MaxLines(2))
							}
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text(learnStatusLabel(fk.LearnStatus)).Style(s.FontSize(10), s.TextColor(macTextTertiary), s.Grow(1))
								ui.Button(i18n.T("删除")).Style(dangerCompactBtnStyle).OnClick(func() {
									a.SelectNode(fk.ID)
									a.DeleteActiveForkSubtree()
								})
							})
						})
					}
				})
			})
		})
	})
}

func (a *App) renderNewForkModal() {
	ui.Dialog(a.ForkModalOpen, func(panel ui.Element) {
		panel.Style(modalPanelStyle)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text(i18n.T("新建追问分支")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.ForkModalOpen.Set(false)
			})
		})

		ui.Text(func() string {
			pid := a.ForkModalParentID.Get()
			for _, n := range a.Nodes.Get() {
				if n.ID == pid {
					return i18n.Tf("关联节点：%s", cleanDisplayTitle(n.Title))
				}
			}
			return i18n.T("关联当前节点")
		}).Style(s.FontSize(12), s.TextColor(macTextSecondary))

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("分支标题（可选，留空将按问题自动命名）")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextInput(a.ForkModalTitle).
				Placeholder(i18n.T("例如：为什么这里要做近似？")).
				AutoFocus().
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("引用原文片段（可选）")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextInput(a.ForkModalQuote).
				Placeholder(i18n.T("粘贴讲义或对话中令你困惑的句子")).
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("首轮追问（可选，创建后立即发送）")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextInput(a.ForkModalQuestion).
				Placeholder(i18n.T("输入你想让导师深入讲解的问题")).
				OnSubmit(func() {
					a.SubmitNewForkModal()
				}).
				Style(s.Width(s.Fill))
		})

		ui.Show(func() bool { return a.ForkModalError.Get() != "" }, func() {
			ui.Text(a.ForkModalError).Style(s.FontSize(12), s.TextColor(macDanger))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() {
				a.ForkModalOpen.Set(false)
			})
			primaryButton(i18n.T("新建分支")).OnClick(func() {
				a.SubmitNewForkModal()
			})
		})
	})
}

func originTypeLabel(t string) string {
	switch t {
	case "lesson_quote":
		return i18n.T("讲义划词引用")
	case "message_quote":
		return i18n.T("对话追问引用")
	case "exercise":
		return i18n.T("习题精讲")
	default:
		return i18n.T("节点分支")
	}
}

func truncateRunes(s string, maxRunes int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxRunes {
		return string(rs)
	}
	if maxRunes <= 1 {
		return string(rs[:1])
	}
	return string(rs[:maxRunes-1]) + "…"
}

func cloneBoolMap(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		if v {
			out[k] = true
		}
	}
	return out
}
