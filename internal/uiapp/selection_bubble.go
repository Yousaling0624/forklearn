package uiapp

import (
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	bubbleMargin        float32 = 16
	bubbleAnchorOffset  float32 = 10
	selectionPillWidth  float32 = 300
	selectionPillHeight float32 = 44
	selectionAskWidth   float32 = 392
	selectionAskHeight  float32 = 168
	selectionStreamH    float32 = 260
	answerBubbleWidth   float32 = 404
	answerBubbleHeight  float32 = 440
)

var (
	selectionPillStyle = s.Of(
		s.PaddingX(8),
		s.PaddingY(6),
		s.Gap(6),
		s.Align(s.Center),
		s.Radius(10),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(hoverCardShadow),
	)
	selectionAskCardStyle = s.Of(
		s.Padding(12),
		s.Gap(8),
		s.Radius(12),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(hoverCardShadow),
	)
	answerBubbleCardStyle = s.Of(
		s.Padding(14),
		s.Gap(10),
		s.Radius(12),
		s.Background(macElevatedBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(hoverCardShadow),
	)
	bubblePrimaryBtnStyle = s.Of(
		btnPrimaryStyle,
		s.Height(28),
		s.PaddingX(12),
		s.FontSize(12),
	)
	bubbleSmallBtnStyle = s.Of(
		btnSecondaryStyle,
		s.Height(28),
		s.PaddingX(10),
		s.FontSize(12),
	)
	bubbleIconBtnStyle = s.Of(
		btnTextStyle,
		s.Height(24),
		s.Width(24),
		s.PaddingX(0),
		s.PaddingY(0),
		s.Justify(s.Center),
		s.FontSize(14),
	)
	bubbleDividerStyle = s.Of(
		s.Width(s.Fill),
		s.Height(1),
		s.Background(macSeparator),
	)
)

func (a *App) recordPointer(x, y float32) {
	a.lastPointerX = x
	a.lastPointerY = y
	a.lastPointerValid = true
}

// consumePointerOrFallback returns the most recent pointer position for a
// bubble anchor, consuming it, or a sensible reader/window fallback when no
// pointer event has happened (e.g. programmatic selection in headless tests).
func (a *App) consumePointerOrFallback() (float32, float32) {
	if a.lastPointerValid {
		x, y := a.lastPointerX, a.lastPointerY
		a.lastPointerValid = false
		return x, y
	}
	return a.fallbackBubblePoint()
}

func (a *App) fallbackBubblePoint() (float32, float32) {
	if a.readerElement.Valid() {
		if b := a.readerElement.Bounds(); b.W > 0 && b.H > 0 {
			return b.X + b.W*0.5, b.Y + b.H*0.35
		}
	}
	w, h := a.windowDimsPeek()
	return w * 0.5, h * 0.35
}

func (a *App) windowDims() (float32, float32) {
	if a.windowSize != nil {
		if sz := a.windowSize.Get(); sz.Width > 0 && sz.Height > 0 {
			return sz.Width, sz.Height
		}
	}
	return 1360, 860
}

func (a *App) windowDimsPeek() (float32, float32) {
	if a.windowSize != nil {
		if sz := a.windowSize.Peek(); sz.Width > 0 && sz.Height > 0 {
			return sz.Width, sz.Height
		}
	}
	return 1360, 860
}

// placeBubble positions a bubble of bubbleW x bubbleH above the anchor point
// (offset by bubbleAnchorOffset), flipping below near the top edge and
// clamping inside the window with bubbleMargin safe margins.
func placeBubble(anchorX, anchorY, winW, winH, bubbleW, bubbleH float32) (float32, float32) {
	if winW <= 0 {
		winW = 1360
	}
	if winH <= 0 {
		winH = 860
	}
	x := anchorX - bubbleW*0.5
	maxX := winW - bubbleMargin - bubbleW
	if maxX < bubbleMargin {
		maxX = bubbleMargin
	}
	if x > maxX {
		x = maxX
	}
	if x < bubbleMargin {
		x = bubbleMargin
	}

	y := anchorY - bubbleAnchorOffset - bubbleH
	if y < bubbleMargin {
		y = anchorY + bubbleAnchorOffset
	}
	maxY := winH - bubbleMargin - bubbleH
	if maxY < bubbleMargin {
		maxY = bubbleMargin
	}
	if y > maxY {
		y = maxY
	}
	if y < bubbleMargin {
		y = bubbleMargin
	}
	return x, y
}

func (a *App) bubblePositionStyle(anchorX, anchorY func() float32, bubbleW, bubbleH float32) s.Attr {
	return s.Dynamic(func() s.Attr {
		winW, winH := a.windowDims()
		x, y := placeBubble(anchorX(), anchorY(), winW, winH, bubbleW, bubbleH)
		return s.Of(s.Position(s.Absolute), s.Left(x), s.Top(y))
	})
}

// OpenSelectionBubbleAsk expands the selection bubble into its inline ask
// composer without opening the right-hand panel.
func (a *App) OpenSelectionBubbleAsk() {
	if strings.TrimSpace(a.SelectedQuote.Peek()) == "" {
		return
	}
	if a.SelectionBubbleStreaming.Peek() {
		a.CancelQuickAskStream()
	}
	if a.SelectionBubbleDraft.Peek() != "" {
		a.SelectionBubbleDraft.Set("")
	}
	a.SelectionBubbleAsk.Set(true)
	a.StatusMessage.Set(i18n.T("输入问题，Enter 发送"))
}

// CloseSelectionBubble cancels any inline stream and clears the selection.
func (a *App) CloseSelectionBubble() {
	if a.SelectionBubbleStreaming.Peek() {
		a.CancelQuickAskStream()
	}
	a.ClearSelection()
}

// SubmitBubbleQuickAsk submits the question typed in the inline selection
// bubble and streams the answer live inside that bubble.
func (a *App) SubmitBubbleQuickAsk() {
	question := strings.TrimSpace(a.SelectionBubbleDraft.Peek())
	if question == "" {
		return
	}
	nodeID := strings.TrimSpace(a.ActiveNodeID.Peek())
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
	if anchor.QuoteText == "" {
		return
	}
	targetType := a.SelectedTargetType.Peek()
	if targetType != "message" {
		targetType = "lesson"
	}
	targetID := strings.TrimSpace(a.SelectedTargetID.Peek())
	if targetID == "" {
		targetID = nodeID
	}
	a.SelectionBubbleDraft.Set("")
	a.submitQuickAskForNode(nodeID, question, anchor, targetType, targetID, false, true)
}

// OpenAnswerBubble opens the answer bubble for the QuickAsk with id near the
// last pointer position (or a reader fallback when called programmatically).
func (a *App) OpenAnswerBubble(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if _, _, ok := answerBubbleQAs(a.QuickAsks.Peek(), id); !ok {
		return
	}
	x, y := a.consumePointerOrFallback()
	a.openAnswerBubbleAt(id, x, y)
}

// OpenAnswerBubbleAt opens the answer bubble at an explicit anchor point.
func (a *App) OpenAnswerBubbleAt(id string, x, y float32) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	if _, _, ok := answerBubbleQAs(a.QuickAsks.Peek(), id); !ok {
		return
	}
	a.openAnswerBubbleAt(id, x, y)
}

func (a *App) openAnswerBubbleAt(id string, x, y float32) {
	a.AnswerAnchorX.Set(x)
	a.AnswerAnchorY.Set(y)
	a.AnswerBubbleQAID.Set(id)
	a.AnswerBubbleOpen.Set(true)
}

// CloseAnswerBubble dismisses the answer bubble.
func (a *App) CloseAnswerBubble() {
	if a.AnswerBubbleOpen.Peek() {
		a.AnswerBubbleOpen.Set(false)
	}
	if a.AnswerBubbleQAID.Peek() != "" {
		a.AnswerBubbleQAID.Set("")
	}
}

// ContinueAskFromAnswerBubble switches the answer bubble into the inline ask
// composer pre-attached to the same quote/anchor.
func (a *App) ContinueAskFromAnswerBubble() {
	id := strings.TrimSpace(a.AnswerBubbleQAID.Peek())
	primary, _, ok := answerBubbleQAs(a.QuickAsks.Peek(), id)
	if !ok {
		return
	}
	nodeID := a.ActiveNodeID.Peek()
	targetType := primary.TargetType
	if targetType != "message" {
		targetType = "lesson"
	}
	targetID := strings.TrimSpace(primary.TargetID)
	if targetID == "" {
		targetID = nodeID
	}
	anchor := QuoteAnchor{
		QuoteText:  primary.QuoteText,
		PrefixText: primary.PrefixText,
		SuffixText: primary.SuffixText,
		Occurrence: primary.Occurrence,
	}
	x := a.AnswerAnchorX.Peek()
	y := a.AnswerAnchorY.Peek()
	a.CloseAnswerBubble()
	a.applySelectionAt(targetType, targetID, anchor, x, y)
	a.SelectionBubbleStreaming.Set(false)
	a.SelectionBubbleDraft.Set("")
	a.SelectionBubbleAsk.Set(true)
	a.StatusMessage.Set(i18n.T("输入问题，Enter 发送"))
}

func quickAskOccurrence(qa model.QuickAsk) int {
	if qa.Occurrence <= 0 {
		return 1
	}
	return qa.Occurrence
}

func normalizedQuickAskTargetType(t string) string {
	if t == "message" {
		return "message"
	}
	return "lesson"
}

func sameQuickAskQuote(a, b model.QuickAsk) bool {
	return normalizedQuickAskTargetType(a.TargetType) == normalizedQuickAskTargetType(b.TargetType) &&
		a.TargetID == b.TargetID &&
		strings.TrimSpace(a.QuoteText) == strings.TrimSpace(b.QuoteText) &&
		quickAskOccurrence(a) == quickAskOccurrence(b)
}

// answerBubbleQAs returns the clicked QuickAsk as primary and every saved
// QuickAsk attached to the same excerpt (primary first).
func answerBubbleQAs(qas []model.QuickAsk, qaID string) (model.QuickAsk, []model.QuickAsk, bool) {
	idx := -1
	for i := range qas {
		if qas[i].ID == qaID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return model.QuickAsk{}, nil, false
	}
	primary := qas[idx]
	group := []model.QuickAsk{primary}
	for i := range qas {
		if i == idx {
			continue
		}
		if sameQuickAskQuote(qas[i], primary) {
			group = append(group, qas[i])
		}
	}
	return primary, group, true
}

// renderSelectionOverlay mounts the floating selection bubble and the
// clickable QuickAsk answer bubble as window overlays.
func (a *App) renderSelectionOverlay() {
	ui.Show(func() bool {
		return a.ViewMode.Get() == ViewModeStudy && strings.TrimSpace(a.SelectedQuote.Get()) != ""
	}, func() {
		ui.Overlay(func() {
			a.renderSelectionBubble()
		})
	})
	ui.Show(func() bool {
		return a.ViewMode.Get() == ViewModeStudy && a.AnswerBubbleOpen.Get() && strings.TrimSpace(a.AnswerBubbleQAID.Get()) != ""
	}, func() {
		ui.Overlay(func() {
			a.renderAnswerBubble()
		})
	})
}

func (a *App) renderSelectionBubble() {
	ui.DynamicOn(func() string {
		if !a.SelectionBubbleAsk.Get() {
			return "pill"
		}
		if a.SelectionBubbleStreaming.Get() {
			return "stream"
		}
		return "ask"
	}, func(mode string) {
		switch mode {
		case "pill":
			a.renderSelectionPill()
		case "stream":
			a.renderSelectionStreamCard()
		default:
			a.renderSelectionAskCard()
		}
	})
}

func (a *App) renderSelectionPill() {
	ui.Row().Style(
		selectionPillStyle,
		a.bubblePositionStyle(
			func() float32 { return a.SelectionAnchorX.Get() },
			func() float32 { return a.SelectionAnchorY.Get() },
			selectionPillWidth, selectionPillHeight,
		),
	).
		OnPressOutside(func() { a.ClearSelection() }).
		OverlayShortcut(0, ui.KeyEscape, func() { a.ClearSelection() }).
		Children(func() {
			ui.Button(i18n.T("快速提问")).Style(bubblePrimaryBtnStyle).OnClick(func() {
				a.OpenSelectionBubbleAsk()
			})
			ui.Button(i18n.T("转为分支")).Style(bubbleSmallBtnStyle).OnClick(func() {
				a.StartForkFromSelection()
			})
			ui.Button(i18n.T("复制")).Style(bubbleSmallBtnStyle).OnClick(func() {
				a.copyText(a.SelectedQuote.Peek())
				a.StatusMessage.Set(i18n.T("已复制所选片段"))
			})
			ui.Button("×").Style(bubbleIconBtnStyle).OnClick(func() {
				a.ClearSelection()
			})
		})
}

func (a *App) renderSelectionAskCard() {
	ui.Column().Style(
		selectionAskCardStyle,
		s.Width(selectionAskWidth),
		a.bubblePositionStyle(
			func() float32 { return a.SelectionAnchorX.Get() },
			func() float32 { return a.SelectionAnchorY.Get() },
			selectionAskWidth, selectionAskHeight,
		),
	).
		OnPressOutside(func() { a.CloseSelectionBubble() }).
		OverlayShortcut(0, ui.KeyEscape, func() { a.CloseSelectionBubble() }).
		Children(func() {
			a.renderSelectionQuoteHeader()
			ui.TextInput(a.SelectionBubbleDraft).
				Placeholder(i18n.T("输入你的问题，Enter 发送…")).
				OnSubmit(func() {
					if !a.SelectionBubbleStreaming.Peek() {
						a.SubmitBubbleQuickAsk()
					}
				}).
				Style(s.Width(s.Fill)).
				AutoFocus()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button(i18n.T("提问")).Style(bubblePrimaryBtnStyle).
					Disabled(func() bool {
						return strings.TrimSpace(a.SelectionBubbleDraft.Get()) == ""
					}).
					OnClick(func() {
						a.SubmitBubbleQuickAsk()
					})
				ui.Button(i18n.T("转为分支")).Style(bubbleSmallBtnStyle).OnClick(func() {
					a.StartForkFromSelection()
				})
			})
		})
}

func (a *App) renderSelectionStreamCard() {
	ui.Column().Style(
		selectionAskCardStyle,
		s.Width(selectionAskWidth),
		a.bubblePositionStyle(
			func() float32 { return a.SelectionAnchorX.Get() },
			func() float32 { return a.SelectionAnchorY.Get() },
			selectionAskWidth, selectionStreamH,
		),
	).
		OnPressOutside(func() { a.CloseSelectionBubble() }).
		OverlayShortcut(0, ui.KeyEscape, func() { a.CloseSelectionBubble() }).
		Children(func() {
			a.renderSelectionQuoteHeader()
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
}

func (a *App) renderSelectionQuoteHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(func() string {
			q := truncateRunes(a.SelectedQuote.Get(), 60)
			if occ := a.SelectedOccurrence.Get(); occ > 1 {
				return "「" + q + "」 #" + itoa(occ)
			}
			return "「" + q + "」"
		}).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.LineHeight(1.4), s.MaxLines(2), s.Grow(1))
		ui.Button("×").Style(bubbleIconBtnStyle).OnClick(func() {
			a.CloseSelectionBubble()
		})
	})
}

func (a *App) renderAnswerBubble() {
	ui.Dynamic(func() {
		qaID := strings.TrimSpace(a.AnswerBubbleQAID.Get())
		primary, group, ok := answerBubbleQAs(a.QuickAsks.Get(), qaID)
		if !ok {
			return
		}
		ui.Column().Style(
			answerBubbleCardStyle,
			s.Width(answerBubbleWidth),
			a.bubblePositionStyle(
				func() float32 { return a.AnswerAnchorX.Get() },
				func() float32 { return a.AnswerAnchorY.Get() },
				answerBubbleWidth, answerBubbleHeight,
			),
		).
			OnPressOutside(func() { a.CloseAnswerBubble() }).
			OverlayShortcut(0, ui.KeyEscape, func() { a.CloseAnswerBubble() }).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text("「"+truncateRunes(primary.QuoteText, 56)+"」").Style(
							s.FontSize(11),
							s.TextColor(macTextSecondary),
							s.LineHeight(1.4),
							s.MaxLines(2),
						)
						if len(group) > 1 {
							ui.Text(i18n.Tf("%d 条提问", len(group))).Style(
								s.FontSize(10),
								s.FontWeight(s.Medium),
								s.TextColor(macAccent),
							)
						}
					})
					ui.Button("×").Style(bubbleIconBtnStyle).OnClick(func() {
						a.CloseAnswerBubble()
					})
				})

				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						for gi, qa := range group {
							item := qa
							ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
								ui.Text(i18n.Tf("问：%s", item.Question)).Style(
									s.FontSize(12),
									s.FontWeight(s.Semibold),
									s.TextColor(macTextPrimary),
									s.LineHeight(1.45),
								)
								ansMD := item.AnswerMD
								markdown.Stream(func() string { return ansMD }, func() bool { return true }, &a.mdOpts)
								if strings.TrimSpace(item.EngineUsed) != "" {
									ui.Text(i18n.Tf("引擎：%s", item.EngineUsed)).Style(
										s.FontSize(10),
										s.TextColor(macTextTertiary),
									)
								}
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Button(i18n.T("转为分支")).Style(bubbleSmallBtnStyle).OnClick(func() {
										parentID := a.ActiveNodeID.Peek()
										originType := "lesson_quote"
										refID := parentID
										if normalizedQuickAskTargetType(item.TargetType) == "message" && strings.TrimSpace(item.TargetID) != "" {
											originType = "message_quote"
											refID = item.TargetID
										}
										a.CreateForkAsync(parentID, truncateRunes(item.Question, 22), item.QuoteText, originType, refID, item.Question)
									})
									ui.Box().Style(s.Grow(1))
									ui.Button(i18n.T("删除")).Style(dangerCompactBtnStyle).OnClick(func() {
										a.DeleteQuickAskAsync(item.ID)
									})
								})
							})
							if gi < len(group)-1 {
								ui.Box().Style(bubbleDividerStyle)
							}
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button(i18n.T("继续提问")).Style(bubblePrimaryBtnStyle).OnClick(func() {
						a.ContinueAskFromAnswerBubble()
					})
					ui.Box().Style(s.Grow(1))
					ui.Button(i18n.T("关闭")).Style(btnTextStyle).OnClick(func() {
						a.CloseAnswerBubble()
					})
				})
			})
	})
}
