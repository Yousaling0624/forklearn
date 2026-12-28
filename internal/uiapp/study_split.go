package uiapp

import (
	"fmt"
	"strings"

	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/tree"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	outlinePaneStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.PaddingX(8),
		s.PaddingY(16),
		s.Gap(8),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(macSeparator),
	)
	outlineHeaderStyle = s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(8),
		s.PaddingX(8),
		s.PaddingBottom(4),
	)
	outlineItemStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(8),
		s.PaddingY(8),
		s.Gap(8),
		s.Align(s.Center),
		s.Radius(8),
		s.Hover(s.Background(macHoverBg)),
	)
	outlineChevronStyle = s.Of(
		s.Width(18),
		s.Height(22),
		s.Padding(0),
		s.Radius(4),
		s.Background(s.Transparent),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.TextColor(macTextTertiary),
		s.NoShrink(true),
		s.Hover(s.Background(macHoverBg), s.TextColor(macTextPrimary)),
	)
	outlineToggleAllStyle = s.Of(
		s.Height(24),
		s.PaddingX(7),
		s.PaddingY(0),
		s.Radius(6),
		s.Background(s.Transparent),
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.TextColor(macTextSecondary),
		s.NoShrink(true),
		s.Hover(s.Background(macHoverBg), s.TextColor(macTextPrimary)),
	)
	outlineChildPillStyle = s.Of(
		s.PaddingX(5),
		s.PaddingY(1),
		s.Radius(4),
		s.Background(macControlBg),
		s.FontSize(10),
		s.FontWeight(s.Medium),
		s.TextColor(macTextSecondary),
		s.NoShrink(true),
	)
	readerPaneStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.PaddingX(32),
		s.Align(s.Center),
		s.Background(macWindowBg),
	)
	readerColumnStyle = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(720),
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(12),
	)
	// readerScrollColumnStyle is the scrolling body of the reader: the header
	// scrolls with the lecture so the full pane height is available for reading.
	readerScrollColumnStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingTop(24),
		s.PaddingBottom(32),
		s.Gap(20),
	)
	readerHeaderStyle = s.Of(
		s.Width(s.Fill),
		s.Gap(10),
		s.PaddingBottom(16),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
)

// renderStudySplit renders the Immersive Split Study view:
// macOS Source List sidebar + dynamic Fork workspace or streaming Markdown lecture reader (+ optional Fork drawer).
func (a *App) renderStudySplit() {
	ui.DynamicOn(a.LayoutNarrow.Get, func(narrow bool) {
		limits := ui.SplitLimits{FirstMin: 200, FirstMax: 400, SecondMin: 380}
		if narrow {
			// Keep the reader column readable on narrow windows by capping the sidebar
			// and the (already compacted) right panel.
			limits = ui.SplitLimits{FirstMin: 180, FirstMax: 280, SecondMin: 520}
		}
		ui.Split(a.SidebarWidth, a.renderOutlinePane, a.renderStudyMainPane).
			Limits(limits).
			Reset(260).
			Style(s.Width(s.Fill), s.Height(s.Fill))
	})
}

func (a *App) renderOutlinePane() {
	ui.Column().Style(outlinePaneStyle).Children(func() {
		ui.Row().Style(outlineHeaderStyle).Children(func() {
			ui.Text(i18n.T("课程目录")).Style(
				s.FontSize(12),
				s.FontWeight(s.Semibold),
				s.TextColor(macTextSecondary),
				s.Grow(1),
			)
			ui.Button(func() string {
				if tree.HasCollapsedCollapsibleNodes(a.Nodes.Get(), a.OutlineCollapsed.Get()) {
					return i18n.T("一键展开")
				}
				return i18n.T("收起小节")
			}).Style(outlineToggleAllStyle).OnClick(func() {
				nodes := a.Nodes.Peek()
				if tree.HasCollapsedCollapsibleNodes(nodes, a.OutlineCollapsed.Peek()) {
					a.OutlineCollapsed.Set(map[string]bool{})
				} else {
					a.OutlineCollapsed.Set(tree.DefaultCollapsedChapters(nodes))
				}
			})
			ui.Text(func() string {
				return fmt.Sprintf("%d", countOutlineNodes(a.Nodes.Get()))
			}).Style(s.FontSize(12), s.TextColor(macTextTertiary))
		})

		ui.Row().Style(s.Width(s.Fill), s.PaddingX(8), s.Gap(8)).Children(func() {
			primaryButton(i18n.T("生成精讲")).
				Style(s.Grow(1)).
				Disabled(func() bool { return a.ActiveCourseID.Get() == "" }).
				OnClick(func() {
					a.GenerateAllLectures()
				})
		})

		ui.Show(func() bool {
			return countFailedCourseNodes(a.Nodes.Get()) > 0
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.PaddingX(8)).Children(func() {
				warningActionButton(func() string {
					return i18n.Tf("重解析失败文件 (%d)", countFailedCourseNodes(a.Nodes.Get()))
				}, func() {
					a.RescanActiveCourseRawFiles(true)
				}).Style(s.Grow(1), s.Justify(s.Center)).
					Disabled(func() bool { return a.ImportBusy.Get() })
			})
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(func() string {
				nodes := a.Nodes.Get()
				collapsed := a.OutlineCollapsed.Get()
				var b strings.Builder
				for _, n := range nodes {
					b.WriteString(n.ID)
					b.WriteByte(':')
					b.WriteString(n.Title)
					b.WriteByte(':')
					b.WriteString(string(n.LearnStatus))
					b.WriteByte(':')
					b.WriteString(string(n.GenStatus))
					if collapsed[n.ID] {
						b.WriteString(":c")
					}
					b.WriteByte('|')
				}
				return b.String()
			}, func(_ string) {
				entries := tree.BuildVisibleOutlineOrder(a.Nodes.Peek(), a.OutlineCollapsed.Peek())
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, entry := range entries {
						node := entry.Node
						depth := entry.Depth
						if depth > 6 {
							depth = 6
						}
						padLeft := float32(6) + float32(depth)*14
						isSelected := func() bool { return a.ActiveNodeID.Get() == node.ID }
						displayTitle := cleanDisplayTitle(node.Title)
						if node.Kind == model.NodeKindFork {
							displayTitle = "⎇ " + displayTitle
						}
						isPendingOrganize := node.IsFallbackNode || node.GenStatus == model.GenStatusFailed
						dotColor := learnStatusDotColor(node.LearnStatus)
						if isPendingOrganize {
							dotColor = macFallbackDot
						}
						ui.Row().Style(
							outlineItemStyle,
							s.PaddingLeft(padLeft),
							s.When(isSelected, s.Background(macSelectionBg)),
						).OnClick(func() {
							a.SelectNode(node.ID)
						}).Children(func() {
							if entry.HasChildren {
								glyph := "▾"
								if entry.Collapsed {
									glyph = "▸"
								}
								ui.Button(glyph).Style(outlineChevronStyle).OnClick(func() {
									a.ToggleOutlineNodeCollapse(node.ID)
								})
							} else {
								ui.Box().Style(s.Width(18), s.NoShrink(true))
							}
							ui.Box().Style(statusDotBaseStyle, s.Background(dotColor))
							ui.Text(displayTitle).Style(
								s.FontSize(13),
								s.FontWeight(s.Weight(400)),
								s.MaxLines(2),
								s.TextColor(macTextPrimary),
								s.When(isSelected, s.FontWeight(s.Medium), s.TextColor(macAccent)),
								s.Grow(1),
								s.MinWidth(0),
							).Tooltip(displayTitle)
							if entry.HasChildren && entry.Collapsed {
								ui.Text(fmt.Sprintf("%d", entry.DirectChildren)).Style(outlineChildPillStyle)
							}
							if isPendingOrganize {
								// Single faint gray dot on the left only; no orange and no text badge.
							} else if gl := genStatusLabel(node.GenStatus); gl != "" && node.Kind != model.NodeKindFork {
								ui.Text(gl).Style(
									s.FontSize(11),
									s.TextColor(macTextTertiary),
									s.NoShrink(true),
								)
							} else {
								ui.Text(nodeKindLabel(node.Kind)).Style(
									s.FontSize(11),
									s.TextColor(macTextTertiary),
									s.NoShrink(true),
								)
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) renderStudyMainPane() {
	ui.DynamicOn(func() string {
		n := a.ActiveNode.Get()
		if n.ID == "" {
			return "empty"
		}
		if n.Kind == model.NodeKindFork {
			return "fork"
		}
		if a.RightPanelOpen.Get() || a.ForkDrawerOpen.Get() {
			if a.LayoutNarrow.Get() {
				return "trunk_panel_narrow"
			}
			return "trunk_panel"
		}
		return "trunk"
	}, func(mode string) {
		switch mode {
		case "fork":
			a.renderForkWorkspace()
		case "trunk_panel", "trunk_panel_narrow":
			panelW := float32(384)
			if mode == "trunk_panel_narrow" {
				panelW = 300
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					a.renderTrunkReaderPane()
				})
				ui.Box().Style(s.Width(panelW), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
					a.renderRightStudyPanel()
				})
			})
		default:
			a.renderTrunkReaderPane()
		}
	})
}

func (a *App) renderTrunkReaderPane() {
	padX := float32(32)
	if a.LayoutNarrow.Peek() {
		padX = 20
	}
	pane := ui.Column().Style(readerPaneStyle, s.PaddingX(padX))
	a.readerElement = pane
	pane.Children(func() {
		ui.Show(func() bool {
			return a.ActiveNode.Get().ID != ""
		}, func() {
			ui.Column().Style(readerColumnStyle).Children(func() {
				a.renderLocatedAnchorBanner()

				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Column().Style(readerScrollColumnStyle).Children(func() {
						ui.Column().Style(readerHeaderStyle).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.Row().Style(subtleMetaPillStyle, s.Gap(8), s.Align(s.Center)).Children(func() {
									ui.Show(func() bool {
										n := a.ActiveNode.Get()
										return n.IsFallbackNode || n.GenStatus == model.GenStatusFailed
									}, func() {
										ui.Box().Style(fallbackDotStyle)
									})
									ui.Text(func() string {
										n := a.ActiveNode.Get()
										base := fmt.Sprintf("%s · %s", nodeKindLabel(n.Kind), learnStatusLabel(n.LearnStatus))
										if gl := genStatusLabel(n.GenStatus); gl != "" && !n.IsFallbackNode {
											return base + " · " + gl
										}
										return base
									}).Style(s.FontSize(12), s.FontWeight(s.Weight(400)), s.TextColor(macTextSecondary))
								})

								ui.Box().Style(s.Grow(1))

								a.renderLearnStatusSelector(
									func() string { return a.ActiveNodeID.Peek() },
									func() model.LearnStatus { return a.ActiveNode.Get().LearnStatus },
								)
							})

							ui.Text(func() string {
								return cleanDisplayTitle(a.ActiveNode.Get().Title)
							}).Style(s.FontSize(26), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.LineHeight(1.3))

							ui.Show(func() bool {
								n := a.ActiveNode.Get()
								// Fallback nodes explain the failure inside their body copy; avoid repeating it here.
								if n.IsFallbackNode {
									return false
								}
								return strings.TrimSpace(effectiveNodeSummary(a.Nodes.Get(), n)) != ""
							}, func() {
								ui.Text(func() string {
									return effectiveNodeSummary(a.Nodes.Get(), a.ActiveNode.Get())
								}).Style(s.FontSize(15), s.FontWeight(s.Weight(400)), s.TextColor(macTextSecondary), s.LineHeight(1.8), s.Wrap(true), s.Width(s.Fill))
							})

							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								primaryButton(i18n.T("新建分支")).OnClick(func() {
									a.OpenNewForkModal(a.ActiveNodeID.Peek(), "lesson_quote", a.ActiveNodeID.Peek(), a.SelectedQuote.Peek())
								})

								ui.Show(func() bool {
									n := a.ActiveNode.Get()
									return n.ID != "" && n.Kind != model.NodeKindRoot && n.Kind != model.NodeKindFork
								}, func() {
									ui.Button(i18n.T("重新解析")).
										Style(btnSecondaryStyle).
										Disabled(func() bool { return a.ImportBusy.Get() }).
										OnClick(func() {
											a.RescanNodeRawFile(a.ActiveNode.Peek().ID)
										})
								})

								// Fallback nodes caused by a stopped local MinerU service offer a one-click start
								// right next to the reader, matching the hint in the node body.
								ui.Show(func() bool {
									n := a.ActiveNode.Get()
									if !n.IsFallbackNode {
										return false
									}
									rawErr := n.GenError
									if rawErr == "" {
										rawErr = n.Summary
									}
									return a.MinerUServerBusy.Get() || importer.IsMinerUServiceNotRunning(rawErr)
								}, func() {
									ui.Button(func() string {
										if a.MinerUServerBusy.Get() {
											return i18n.T("正在启动 MinerU 服务…")
										}
										return i18n.T("启动 MinerU 服务")
									}).Style(btnSecondaryStyle).
										Disabled(func() bool { return a.MinerUServerBusy.Get() }).
										OnClick(func() {
											a.StartMinerUServerAsync()
										})
								})

								ui.Button(i18n.T("更多")).Label(i18n.T("更多")).Style(btnSecondaryStyle).PopoverMenuButton(func(m *ui.Menu) {
									panelLabel := i18n.T("显示右侧面板")
									if a.RightPanelOpen.Peek() {
										panelLabel = i18n.T("隐藏右侧面板")
									}
									m.Item(panelLabel).OnClick(func() {
										next := !a.RightPanelOpen.Peek()
										a.RightPanelOpen.Set(next)
										a.ForkDrawerOpen.Set(false)
										if next {
											a.RightPanelTab.Set(RightTabQuickAsk)
										}
									})

									branchLabel := i18n.T("分支列表")
									n := a.ActiveNode.Peek()
									if forks := directForksForNode(a.Nodes.Peek(), n.ID); len(forks) > 0 {
										branchLabel = i18n.Tf("分支 (%d)", len(forks))
									}
									m.Item(branchLabel).OnClick(func() {
										a.RightPanelTab.Set(RightTabForks)
										a.RightPanelOpen.Set(true)
									})

									quizLabel := i18n.T("随堂习题")
									if cnt := a.ExerciseCounts.Peek()[n.ID]; cnt > 0 {
										quizLabel = i18n.Tf("随堂习题 (%d)", cnt)
									}
									m.Item(quizLabel).OnClick(func() {
										a.OpenQuizPanel()
									})

									showRescan := n.ID != "" && n.Kind != model.NodeKindRoot && n.Kind != model.NodeKindFork
									showRegen := n.ID != "" && curriculum.IsLectureTarget(a.Nodes.Peek(), n.ID)
									if showRescan || showRegen {
										m.Separator()
									}
									if showRescan {
										m.Item(i18n.T("重新解析")).
											Disabled(a.ImportBusy.Peek()).
											OnClick(func() {
												a.RescanNodeRawFile(a.ActiveNode.Peek().ID)
											})
									}
									if showRegen {
										m.Item(i18n.T("重新生成")).OnClick(func() {
											a.RegenerateActiveNode()
										})
									}
								})

								ui.Box().Style(s.Grow(1))
							})

							ui.Show(func() bool {
								n := a.ActiveNode.Get()
								return !n.IsFallbackNode && n.GenStatus == model.GenStatusFailed && n.GenError != ""
							}, func() {
								ui.Text(func() string {
									return i18n.Tf("精编失败：%s", humanizeImportError(a.ActiveNode.Get().GenError))
								}).Style(s.FontSize(12), s.TextColor(macDanger))
							})
						})

						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							readerContent := func() string {
								n := a.ActiveNode.Get()
								if n.ID == "" {
									return ""
								}
								if a.StreamingNodeID.Get() == n.ID {
									if preview := a.StreamingPreview.Get(); preview != "" {
										return preview
									}
									if n.ContentMD != "" {
										return n.ContentMD
									}
									return i18n.T("_正在调用 AI 精编本节讲义…_")
								}
								if n.ContentMD == "" {
									if n.GenStatus == model.GenStatusQueued {
										return i18n.T("_本节已加入精讲队列，正在等待生成…_")
									}
									return i18n.T("该节点暂无讲义正文。")
								}
								return n.ContentMD
							}
							readerDone := func() bool {
								n := a.ActiveNode.Get()
								if n.ID != "" && a.StreamingNodeID.Get() == n.ID {
									return a.StreamingDone.Get()
								}
								return true
							}
							a.renderSelectableMarkdown("lesson", func() string { return a.ActiveNodeID.Peek() }, func() string {
								n := a.ActiveNode.Get()
								content := readerContent()
								if n.IsFallbackNode && a.StreamingNodeID.Get() != n.ID {
									rawErr := n.GenError
									if rawErr == "" {
										rawErr = strings.TrimPrefix(strings.TrimSpace(n.Summary), "解析失败待整理兜底节点：")
									}
									content = importer.NormalizeFallbackContent(n.SourceFile, rawErr, content)
								}
								return stripReaderDuplicateHeader(n, content)
							}, readerDone)
						})
					})
				})
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("请选择一个学习节点")).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))
				ui.Text(i18n.T("在左侧目录选择章节，或按 Ctrl/Cmd+K 快速检索节点。")).Style(s.FontSize(13), s.TextColor(macTextSecondary))
			})
		})
	})
}

// stripReaderDuplicateHeader removes a leading Markdown heading that repeats
// the node title and a leading paragraph/blockquote that repeats the node summary.
// The reader header already shows both, so rendering them again in the body would
// duplicate the same information. The stored content is never modified.
func stripReaderDuplicateHeader(n model.Node, content string) string {
	if strings.TrimSpace(content) == "" {
		return content
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	rest := strings.TrimLeft(normalized, "\n")
	changed := false

	title := strings.TrimSpace(n.Title)
	cleanTitle := cleanDisplayTitle(title)
	firstLine, afterFirst, hasNewline := strings.Cut(rest, "\n")
	if hasNewline {
		trimmed := strings.TrimSpace(firstLine)
		if level, heading, ok := parseATXHeading(trimmed); ok && level > 0 && level <= 2 {
			if readerTextsMatch(heading, title) || readerTextsMatch(heading, cleanTitle) {
				rest = strings.TrimLeft(afterFirst, "\n")
				changed = true
			}
		}
	}

	summary := strings.TrimSpace(n.Summary)
	if summary != "" {
		lines := strings.Split(rest, "\n")
		end := 0
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
			end++
		}
		if end > 0 {
			paragraph := strings.Join(lines[:end], "\n")
			cleanedPara := stripLeadingSummaryDecor(paragraph)
			if readerTextsMatch(cleanedPara, summary) {
				rest = strings.TrimLeft(strings.Join(lines[end:], "\n"), "\n")
				changed = true
			}
		}
	}

	if !changed {
		return content
	}
	return rest
}

func stripLeadingSummaryDecor(para string) string {
	lines := strings.Split(para, "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		t = strings.TrimPrefix(t, ">")
		lines[i] = strings.TrimSpace(t)
	}
	joined := strings.TrimSpace(strings.Join(lines, " "))
	for _, prefix := range []string{"摘要：", "摘要:", "本节摘要：", "本节摘要:", "导读：", "导读:", "概要：", "概要:", "Summary:", "summary:"} {
		joined = strings.TrimSpace(strings.TrimPrefix(joined, prefix))
	}
	return joined
}

func readerTextsMatch(a, b string) bool {
	na := comparableReaderText(a)
	nb := comparableReaderText(b)
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	ra := []rune(na)
	rb := []rune(nb)
	minLen := len(ra)
	if len(rb) < minLen {
		minLen = len(rb)
	}
	// Match when one is a substantial prefix/substring of the other
	// (e.g., "# Transformer 与注意力机制精读" vs "Transformer 与注意力机制精读 · 课程总纲").
	if minLen >= 4 && (strings.Contains(na, nb) || strings.Contains(nb, na)) {
		return true
	}
	return false
}

func parseATXHeading(line string) (int, string, bool) {
	if !strings.HasPrefix(line, "#") {
		return 0, "", false
	}
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, "", false
	}
	if level < len(line) && line[level] != ' ' && line[level] != '\t' {
		return 0, "", false
	}
	text := strings.TrimSpace(line[level:])
	text = strings.TrimSpace(strings.TrimRight(text, "#"))
	return level, text, true
}

// comparableReaderText reduces Markdown/LaTeX decoration and whitespace so
// that a heading such as "## 1.1 从 RNN 瓶颈到 $O(1)$ 全局注意力" matches the
// plain node title "1.1 从 RNN 瓶颈到 O(1) 全局注意力".
func comparableReaderText(v string) string {
	v = strings.TrimSpace(v)
	v = cleanDisplayTitle(v)
	var b strings.Builder
	for _, r := range v {
		switch r {
		case '$', '*', '_', '`', '~', '\\', '\u00a0':
			continue
		}
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.ToLower(strings.TrimSpace(b.String()))
}

// countOutlineNodes counts chapters/sections/forks shown in the course outline
// (excluding the course root node).
func countOutlineNodes(nodes []model.Node) int {
	n := 0
	for _, node := range nodes {
		if node.Kind == model.NodeKindRoot {
			continue
		}
		n++
	}
	return n
}

// directForksForNode returns only the branches attached directly to nodeID.
func directForksForNode(nodes []model.Node, nodeID string) []model.Node {
	var out []model.Node
	for _, n := range nodes {
		if n.Kind == model.NodeKindFork && n.ParentID == nodeID {
			out = append(out, n)
		}
	}
	return out
}
