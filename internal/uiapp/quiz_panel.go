package uiapp

import (
	"context"
	"fmt"
	"strings"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/quiz"
	"forklearn/internal/tree"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

var (
	quizCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macWindowBg),
	)
	quizBadgeStyle = s.Of(
		s.PaddingX(8),
		s.PaddingY(4),
		s.Radius(8),
		s.FontSize(11),
		s.FontWeight(s.Weight(400)),
		s.TextColor(macTextSecondary),
		s.Background(macSidebarBg),
		s.NoShrink(true),
	)
	quizOptionBtnStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(8),
		s.PaddingY(8),
		s.Radius(8),
		s.FontSize(13),
		s.TextColor(macTextPrimary),
		s.Background(macSidebarBg),
		s.BorderWidth(0),
		s.Hover(s.Background(macControlHover)),
	)
	quizFeedbackBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(8),
		s.Gap(4),
		s.Radius(8),
		s.Background(macSidebarBg),
	)
)

func (a *App) resolveQuizEngine() ai.Engine {
	if a.quizEngine != nil {
		return a.quizEngine()
	}
	if mgr := a.AIManager(); mgr != nil {
		eng, _ := mgr.ActiveEngine()
		return eng
	}
	return nil
}

// OpenQuizPanel opens the right-hand Study panel directly to the Exercises tab.
func (a *App) OpenQuizPanel() {
	a.RightPanelTab.Set(RightTabQuiz)
	a.RightPanelOpen.Set(true)
	a.loadExercisesAsync()
}

// SetQuizIncludeSubtree switches between current-node and subtree exercise aggregation and reloads.
func (a *App) SetQuizIncludeSubtree(include bool) {
	if a.QuizIncludeSubtree.Peek() != include {
		a.QuizIncludeSubtree.Set(include)
	}
	a.loadExercisesAsync()
}

func (a *App) loadExercisesAsync() {
	st := a.Store()
	courseID := a.ActiveCourseID.Peek()
	nodeID := a.ActiveNodeID.Peek()
	includeSubtree := a.QuizIncludeSubtree.Peek()
	nodes := a.Nodes.Peek()
	if st == nil || courseID == "" || nodeID == "" {
		a.Exercises.Set(nil)
		return
	}

	targetIDs := []string{nodeID}
	if includeSubtree {
		targetIDs = tree.CollectSubtreeIDs(nodes, nodeID)
	}

	seq := a.quizLoadSeq.Add(1)
	go func() {
		ctx := context.Background()
		items, err := st.ListExercisesByNodeIDs(ctx, courseID, targetIDs)
		counts, _ := st.CountExercisesByNode(ctx, courseID)
		if counts == nil {
			counts = map[string]int{}
		}
		a.Post(func() {
			if a.quizLoadSeq.Load() != seq || a.ActiveCourseID.Peek() != courseID || a.ActiveNodeID.Peek() != nodeID {
				return
			}
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("加载习题列表失败：%s", err.Error()))
				return
			}
			a.Exercises.Set(items)
			a.ExerciseCounts.Set(counts)
		})
	}()
}

// ExtractExercisesAsync runs the dual-engine (AI + offline regex fallback) textbook example/exercise extractor.
func (a *App) ExtractExercisesAsync() {
	if a.QuizBusy.Peek() {
		return
	}
	st := a.Store()
	courseID := a.ActiveCourseID.Peek()
	nodeID := a.ActiveNodeID.Peek()
	includeSubtree := a.QuizIncludeSubtree.Peek()
	if st == nil || courseID == "" || nodeID == "" {
		a.ErrorMessage.Set(i18n.T("请先选择一个学习节点"))
		return
	}

	eng := a.resolveQuizEngine()
	a.QuizBusy.Set(true)
	if eng != nil {
		a.QuizBusyText.Set(i18n.T("正在使用 AI 摘取课本例题与习题…"))
	} else {
		a.QuizBusyText.Set(i18n.T("正在使用本地规则引擎摘取课本例题与习题…"))
	}
	a.ErrorMessage.Set("")

	go func() {
		ctx := context.Background()
		res, err := quiz.ExtractFromNode(ctx, st, eng, courseID, nodeID, includeSubtree)
		a.Post(func() {
			a.QuizBusy.Set(false)
			a.QuizBusyText.Set("")
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("摘取课本例题/习题失败：%s", err.Error()))
				return
			}
			a.loadExercisesAsync()
			modeLabel := i18n.T("本地正则")
			if res.UsedAI {
				modeLabel = i18n.T("AI 精修")
			}
			if len(res.Created) == 0 && res.Skipped == 0 {
				a.StatusMessage.Set(i18n.T("未在当前教材片段中检测到可摘取的例题或习题"))
				return
			}
			a.StatusMessage.Set(i18n.Tf("%s摘取完成：新增 %d 题，去重跳过 %d 题", modeLabel, len(res.Created), res.Skipped))
		})
	}()
}

// OpenQuizBatchModal resets defaults and opens the AI batch exercise generation dialog.
func (a *App) OpenQuizBatchModal() {
	a.QuizBatchCount.Set(3)
	a.QuizBatchSubtree.Set(a.QuizIncludeSubtree.Peek())
	a.QuizBatchType.Set("mixed")
	a.QuizBatchDifficulty.Set("medium")
	a.QuizBatchFocus.Set("")
	a.QuizBatchError.Set("")
	a.QuizBatchOpen.Set(true)
}

// SubmitQuizBatchModal triggers AI batch exercise generation for the active node or subtree.
func (a *App) SubmitQuizBatchModal() {
	if a.QuizBusy.Peek() {
		return
	}
	st := a.Store()
	courseID := a.ActiveCourseID.Peek()
	nodeID := a.ActiveNodeID.Peek()
	if st == nil || courseID == "" || nodeID == "" {
		a.QuizBatchError.Set(i18n.T("请先选择一个学习节点"))
		return
	}
	eng := a.resolveQuizEngine()
	if eng == nil {
		a.QuizBatchError.Set(i18n.T("当前为离线模式，AI 出题需要配置至少一个本地 CLI 或自定义模型源"))
		return
	}

	req := quiz.BatchGenerateRequest{
		CourseID:       courseID,
		NodeID:         nodeID,
		IncludeSubtree: a.QuizBatchSubtree.Peek(),
		Count:          a.QuizBatchCount.Peek(),
		QTypePref:      a.QuizBatchType.Peek(),
		Difficulty:     a.QuizBatchDifficulty.Peek(),
		FocusPrompt:    strings.TrimSpace(a.QuizBatchFocus.Peek()),
	}

	a.QuizBatchError.Set("")
	a.QuizBatchOpen.Set(false)
	a.QuizBusy.Set(true)
	a.QuizBusyText.Set(i18n.Tf("正在使用 AI 批量生成 %d 道新题…", req.Count))
	a.ErrorMessage.Set("")

	go func() {
		ctx := context.Background()
		res, err := quiz.GenerateBatch(ctx, st, eng, req)
		a.Post(func() {
			a.QuizBusy.Set(false)
			a.QuizBusyText.Set("")
			if err != nil {
				a.ErrorMessage.Set(err.Error())
				return
			}
			a.loadExercisesAsync()
			a.StatusMessage.Set(i18n.Tf("AI 批量出题完成：新增 %d 题（去重跳过 %d 题）", len(res.Created), res.Skipped))
		})
	}()
}

// GenerateVariantAsync creates a single AI variant exercise derived from parentExerciseID.
func (a *App) GenerateVariantAsync(parentExerciseID string) {
	if a.QuizBusy.Peek() || strings.TrimSpace(parentExerciseID) == "" {
		return
	}
	st := a.Store()
	if st == nil {
		return
	}
	eng := a.resolveQuizEngine()
	if eng == nil {
		a.ErrorMessage.Set(i18n.T("当前为离线模式，AI 变式出题需要配置至少一个本地 CLI 或自定义模型源"))
		return
	}

	a.QuizBusy.Set(true)
	a.QuizBusyText.Set(i18n.T("正在基于母题生成相似变式新题…"))
	a.ErrorMessage.Set("")

	go func() {
		ctx := context.Background()
		variant, err := quiz.GenerateVariant(ctx, st, eng, parentExerciseID, "")
		a.Post(func() {
			a.QuizBusy.Set(false)
			a.QuizBusyText.Set("")
			if err != nil {
				a.ErrorMessage.Set(err.Error())
				return
			}
			a.loadExercisesAsync()
			a.StatusMessage.Set(i18n.Tf("已生成母题变式新题：%s", truncateRunes(variant.StemMD, 24)))
		})
	}()
}

// OpenQuizManualModal opens the manual exercise entry modal.
func (a *App) OpenQuizManualModal() {
	a.QuizManualOrigin.Set("manual")
	a.QuizManualType.Set("single_choice")
	a.QuizManualDifficulty.Set("medium")
	a.QuizManualStem.Set("")
	a.QuizManualOptions.Set("")
	a.QuizManualAnswer.Set("")
	a.QuizManualAnalysis.Set("")
	a.QuizManualError.Set("")
	a.QuizManualOpen.Set(true)
}

// SubmitQuizManualModal validates and saves a manually entered exercise.
func (a *App) SubmitQuizManualModal() {
	st := a.Store()
	courseID := a.ActiveCourseID.Peek()
	nodeID := a.ActiveNodeID.Peek()
	if st == nil || courseID == "" || nodeID == "" {
		a.QuizManualError.Set(i18n.T("请先选择一个学习节点"))
		return
	}
	stem := strings.TrimSpace(a.QuizManualStem.Peek())
	if stem == "" {
		a.QuizManualError.Set(i18n.T("请输入题干内容"))
		return
	}
	qType := a.QuizManualType.Peek()
	var opts []string
	if qType == "single_choice" {
		for _, line := range strings.Split(strings.ReplaceAll(a.QuizManualOptions.Peek(), "\r\n", "\n"), "\n") {
			if t := strings.TrimSpace(line); t != "" {
				opts = append(opts, t)
			}
		}
		if len(opts) < 2 {
			a.QuizManualError.Set(i18n.T("单选题请至少输入 2 行选项（例如 A. ...）"))
			return
		}
	}

	ex := model.Exercise{
		CourseID:    courseID,
		NodeID:      nodeID,
		Origin:      a.QuizManualOrigin.Peek(),
		QType:       qType,
		Difficulty:  a.QuizManualDifficulty.Peek(),
		StemMD:      stem,
		OptionsJSON: quiz.EncodeOptions(opts),
		AnswerMD:    strings.TrimSpace(a.QuizManualAnswer.Peek()),
		AnalysisMD:  strings.TrimSpace(a.QuizManualAnalysis.Peek()),
		Status:      "unanswered",
	}
	quiz.NormalizeExercise(&ex)

	a.QuizManualError.Set("")
	a.QuizManualOpen.Set(false)

	go func() {
		ctx := context.Background()
		_, err := st.CreateExercise(ctx, ex)
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("保存手动题目失败：%s", err.Error()))
				return
			}
			a.loadExercisesAsync()
			a.StatusMessage.Set(i18n.T("已保存手动录入习题"))
		})
	}()
}

// SubmitExerciseAnswerAsync grades userAnswer for exerciseID (instant for single_choice,
// AI diagnostic grading with offline self-evaluation fallback for fill_blank/derivation).
func (a *App) SubmitExerciseAnswerAsync(exerciseID, userAnswer string) {
	st := a.Store()
	if st == nil || strings.TrimSpace(exerciseID) == "" {
		return
	}
	ans := strings.TrimSpace(userAnswer)
	if ans == "" {
		a.ErrorMessage.Set(i18n.T("请先输入或选择你的作答内容"))
		return
	}
	eng := a.resolveQuizEngine()
	a.QuizBusy.Set(true)
	a.QuizBusyText.Set(i18n.T("正在批改作答…"))
	a.ErrorMessage.Set("")

	go func() {
		ctx := context.Background()
		updated, res, err := quiz.GradeExercise(ctx, st, eng, exerciseID, ans)
		a.Post(func() {
			a.QuizBusy.Set(false)
			a.QuizBusyText.Set("")
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("批改失败：%s", err.Error()))
				return
			}
			// Auto-expand reference analysis after submission.
			shown := cloneBoolMap(a.QuizShowAnalysis.Peek())
			shown[exerciseID] = true
			a.QuizShowAnalysis.Set(shown)
			a.loadExercisesAsync()
			if res.Correct {
				a.StatusMessage.Set(i18n.Tf("回答正确！%s", exerciseStatusLabel(updated.Status)))
			} else if res.UsedAI {
				a.StatusMessage.Set(i18n.T("AI 诊断批改完成，建议查看评语并巩固"))
			} else {
				a.StatusMessage.Set(i18n.T("已保存作答，请对照解析自评或发起分支精讲"))
			}
		})
	}()
}

// SetExerciseStatusAsync updates an exercise's mastery status (unanswered/correct/review/mastered).
func (a *App) SetExerciseStatusAsync(exerciseID, status string) {
	st := a.Store()
	if st == nil || strings.TrimSpace(exerciseID) == "" {
		return
	}
	go func() {
		err := st.UpdateExerciseStatus(context.Background(), exerciseID, status)
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("更新习题状态失败：%s", err.Error()))
				return
			}
			a.loadExercisesAsync()
			a.StatusMessage.Set(i18n.Tf("习题状态已更新为：%s", exerciseStatusLabel(status)))
		})
	}()
}

// DeleteExerciseAsync deletes an exercise by ID and refreshes the exercise list & tree counts.
func (a *App) DeleteExerciseAsync(exerciseID string) {
	st := a.Store()
	if st == nil || strings.TrimSpace(exerciseID) == "" {
		return
	}
	go func() {
		err := st.DeleteExercise(context.Background(), exerciseID)
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("删除习题失败：%s", err.Error()))
				return
			}
			a.loadExercisesAsync()
			a.StatusMessage.Set(i18n.T("已删除该道习题"))
		})
	}()
}

// StartForkFromExercise creates a dedicated Fork Q&A node anchored to ex.NodeID with origin_type="exercise"
// and automatically sends an initial heuristic tutoring prompt carrying the stem, analysis, and user attempt.
func (a *App) StartForkFromExercise(ex model.Exercise) {
	spec := quiz.BuildExerciseForkSpec(ex)
	parentID := spec.ParentNodeID
	if parentID == "" {
		parentID = a.ActiveNodeID.Peek()
	}
	a.CreateForkAsync(parentID, spec.Title, spec.QuoteText, spec.OriginType, spec.OriginRefID, spec.InitialQuestion)
}

func (a *App) setQuizDraftAnswer(exerciseID, val string) {
	cur := cloneStringMap(a.QuizDraftAnswers.Peek())
	cur[exerciseID] = val
	a.QuizDraftAnswers.Set(cur)
}

func (a *App) toggleQuizAnalysis(exerciseID string) {
	cur := cloneBoolMap(a.QuizShowAnalysis.Peek())
	if cur[exerciseID] {
		delete(cur, exerciseID)
	} else {
		cur[exerciseID] = true
	}
	a.QuizShowAnalysis.Set(cur)
}

func (a *App) filteredExercises(items []model.Exercise) []model.Exercise {
	originF := a.QuizFilterOrigin.Get()
	typeF := a.QuizFilterType.Get()
	statusF := a.QuizFilterStatus.Get()
	out := make([]model.Exercise, 0, len(items))
	for _, ex := range items {
		if originF != "" && ex.Origin != originF {
			continue
		}
		if typeF != "" && ex.QType != typeF {
			continue
		}
		if statusF != "" && ex.Status != statusF {
			continue
		}
		out = append(out, ex)
	}
	return out
}

func (a *App) renderRightQuizTab() {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8)).Children(func() {
		// Scope toggle: Current Node vs Subtree.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Button(i18n.T("仅当前节点")).Style(
				statusPillBtnStyle,
				s.When(func() bool { return !a.QuizIncludeSubtree.Get() },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.SetQuizIncludeSubtree(false)
			})
			ui.Button(i18n.T("含下级小节")).Style(
				statusPillBtnStyle,
				s.When(func() bool { return a.QuizIncludeSubtree.Get() },
					s.Background(macSelectionBg),
					s.TextColor(macAccent),
				),
			).OnClick(func() {
				a.SetQuizIncludeSubtree(true)
			})
			ui.Box().Style(s.Grow(1))
			ui.Text(func() string {
				return i18n.Tf("共 %d 题", len(a.filteredExercises(a.Exercises.Get())))
			}).Style(s.FontSize(11), s.TextColor(macTextTertiary), s.NoShrink(true))
		})

		// Primary Quiz actions: Extract textbook, AI Batch Generate, Manual Entry.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Button(i18n.T("摘取教材题")).
				Style(compactBtnStyle).
				Disabled(func() bool { return a.QuizBusy.Get() }).
				OnClick(func() {
					a.ExtractExercisesAsync()
				})
			ui.Button(i18n.T("AI 批量出题")).
				Style(compactBtnStyle).
				Disabled(func() bool { return a.QuizBusy.Get() }).
				OnClick(func() {
					a.OpenQuizBatchModal()
				})
			ui.Button(i18n.T("手动录题")).
				Style(compactBtnStyle).
				OnClick(func() {
					a.OpenQuizManualModal()
				})
		})

		// Filter bar: Origin / Type / Status popover menus (hidden when there are no exercises yet).
		ui.Show(func() bool { return len(a.Exercises.Get()) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Button(func() string {
					if v := a.QuizFilterOrigin.Get(); v != "" {
						return exerciseOriginLabel(v) + " ▾"
					}
					return i18n.T("全部来源 ▾")
				}).Style(statusPillBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
					cur := a.QuizFilterOrigin.Get()
					for _, opt := range [][2]string{
						{"", i18n.T("全部来源")},
						{"textbook_example", i18n.T("课本例题")},
						{"textbook_exercise", i18n.T("课本习题")},
						{"ai_generated", i18n.T("AI 变式/新题")},
						{"manual", i18n.T("手动录入")},
					} {
						val, lbl := opt[0], opt[1]
						m.Item(lbl).Checked(cur == val).OnClick(func() { a.QuizFilterOrigin.Set(val) })
					}
				})

				ui.Button(func() string {
					if v := a.QuizFilterType.Get(); v != "" {
						return exerciseTypeLabel(v) + " ▾"
					}
					return i18n.T("全部题型 ▾")
				}).Style(statusPillBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
					cur := a.QuizFilterType.Get()
					for _, opt := range [][2]string{
						{"", i18n.T("全部题型")},
						{"single_choice", i18n.T("单选题")},
						{"fill_blank", i18n.T("填空题")},
						{"derivation", i18n.T("推导简答题")},
					} {
						val, lbl := opt[0], opt[1]
						m.Item(lbl).Checked(cur == val).OnClick(func() { a.QuizFilterType.Set(val) })
					}
				})

				ui.Button(func() string {
					if v := a.QuizFilterStatus.Get(); v != "" {
						return exerciseStatusLabel(v) + " ▾"
					}
					return i18n.T("全部状态 ▾")
				}).Style(statusPillBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
					cur := a.QuizFilterStatus.Get()
					for _, opt := range [][2]string{
						{"", i18n.T("全部状态")},
						{"unanswered", i18n.T("未作答")},
						{"correct", i18n.T("已答对")},
						{"review", i18n.T("需巩固")},
						{"mastered", i18n.T("已掌握")},
					} {
						val, lbl := opt[0], opt[1]
						m.Item(lbl).Checked(cur == val).OnClick(func() { a.QuizFilterStatus.Set(val) })
					}
				})
			})

		})

		// Busy progress indicator.
		ui.Show(func() bool { return a.QuizBusy.Get() }, func() {
			ui.Row().Style(s.Width(s.Fill), s.PaddingX(8), s.PaddingY(6), s.Radius(6), s.Background(macSelectionBg)).Children(func() {
				ui.Text(func() string {
					if t := a.QuizBusyText.Get(); t != "" {
						return t
					}
					return i18n.T("正在处理习题任务…")
				}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(macAccent))
			})
		})

		// Scrollable list of exercise cards.
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(func() string {
				items := a.filteredExercises(a.Exercises.Get())
				var b strings.Builder
				for _, ex := range items {
					b.WriteString(ex.ID)
					b.WriteByte(':')
					b.WriteString(ex.Status)
					b.WriteByte(':')
					b.WriteString(ex.UserAnswer)
					b.WriteByte(':')
					b.WriteString(fmt.Sprintf("%d", ex.UpdatedAt))
					b.WriteByte('|')
				}
				return b.String()
			}, func(_ string) {
				items := a.filteredExercises(a.Exercises.Peek())
				if len(items) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.PaddingY(24), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(i18n.T("当前范围暂无习题")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
						ui.Text(i18n.T("点击上方「摘取教材题」、「AI 批量出题」或「手动录题」开始精练。")).
							Style(s.FontSize(11), s.TextColor(macTextSecondary))
					})
					return
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(16)).Children(func() {
					for idx, item := range items {
						a.renderExerciseCard(idx+1, item)
					}
				})
			})
		})
	})
}

func (a *App) renderExerciseCard(num int, item model.Exercise) {
	ex := item
	opts := quiz.ParseOptions(ex.OptionsJSON)

	// Per-card local draft signal seeded from stored draft or saved user_answer.
	initialDraft := ex.UserAnswer
	if saved, ok := a.QuizDraftAnswers.Peek()[ex.ID]; ok {
		initialDraft = saved
	}
	draftSig := ui.NewSignal(initialDraft)

	ui.Column().Style(quizCardStyle).Children(func() {
		// Header badges.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(fmt.Sprintf("#%d", num)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary), s.NoShrink(true))
			ui.Text(exerciseOriginLabel(ex.Origin)).Style(quizBadgeStyle)
			ui.Text(exerciseTypeLabel(ex.QType)).Style(quizBadgeStyle)
			ui.Text(exerciseDifficultyLabel(ex.Difficulty)).Style(quizBadgeStyle)
			if ex.ParentExerciseID != "" {
				ui.Text(i18n.T("变式")).Style(quizBadgeStyle, s.TextColor(macAccent), s.Background(macSelectionBg))
			}
			ui.Box().Style(s.Grow(1))
			ui.Text(exerciseStatusLabel(ex.Status)).Style(
				quizBadgeStyle,
				s.TextColor(exerciseStatusColor(ex.Status)),
			)
		})

		// Stem rendered with full Markdown + pure-Go LaTeX math.
		markdown.View(ex.StemMD, &a.mdOpts)

		// Interactive answering area.
		if ex.QType == "single_choice" && len(opts) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for i, optText := range opts {
					opt := optText
					letter := string(rune('A' + i))
					if len(opt) > 0 && opt[0] >= 'A' && opt[0] <= 'F' {
						letter = opt[:1]
					}
					chosenLetter := letter
					isPicked := func() bool {
						return strings.EqualFold(strings.TrimSpace(draftSig.Get()), chosenLetter)
					}
					ui.Button(opt).Style(
						quizOptionBtnStyle,
						s.When(isPicked, s.Background(macSelectionBg), s.BorderColor(macAccent), s.TextColor(macAccent)),
					).OnClick(func() {
						draftSig.Set(chosenLetter)
						a.setQuizDraftAnswer(ex.ID, chosenLetter)
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				primaryButton(i18n.T("提交判分")).
					Disabled(func() bool { return strings.TrimSpace(draftSig.Get()) == "" || a.QuizBusy.Get() }).
					OnClick(func() {
						a.SubmitExerciseAnswerAsync(ex.ID, draftSig.Peek())
					})
				ui.Button(func() string {
					if a.QuizShowAnalysis.Get()[ex.ID] {
						return i18n.T("收起解析")
					}
					return i18n.T("查看解析")
				}).Style(compactBtnStyle).OnClick(func() {
					a.toggleQuizAnalysis(ex.ID)
				})
			})
		} else {
			ui.TextInput(draftSig).
				Placeholder(i18n.T("输入你的作答或推导要点…")).
				OnSubmit(func() {
					a.setQuizDraftAnswer(ex.ID, draftSig.Peek())
					a.SubmitExerciseAnswerAsync(ex.ID, draftSig.Peek())
				}).
				Style(s.Width(s.Fill))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				primaryButton(i18n.T("提交批改")).
					Disabled(func() bool { return strings.TrimSpace(draftSig.Get()) == "" || a.QuizBusy.Get() }).
					OnClick(func() {
						a.setQuizDraftAnswer(ex.ID, draftSig.Peek())
						a.SubmitExerciseAnswerAsync(ex.ID, draftSig.Peek())
					})
				ui.Button(func() string {
					if a.QuizShowAnalysis.Get()[ex.ID] {
						return i18n.T("收起解析")
					}
					return i18n.T("查看解析")
				}).Style(compactBtnStyle).OnClick(func() {
					a.toggleQuizAnalysis(ex.ID)
				})
			})
		}

		// Grading / diagnostic feedback box.
		if strings.TrimSpace(ex.AIFeedbackMD) != "" {
			ui.Column().Style(quizFeedbackBoxStyle).Children(func() {
				ui.Text(i18n.T("批改反馈")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))
				markdown.View(ex.AIFeedbackMD, &a.mdOpts)
			})
		}

		// Toggleable reference answer & analysis.
		ui.Show(func() bool { return a.QuizShowAnalysis.Get()[ex.ID] }, func() {
			ui.Column().Style(quizFeedbackBoxStyle, s.BorderColor(macSeparator)).Children(func() {
				if strings.TrimSpace(ex.AnswerMD) != "" {
					ui.Text(i18n.T("标准答案")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary))
					markdown.View(ex.AnswerMD, &a.mdOpts)
				}
				if strings.TrimSpace(ex.AnalysisMD) != "" {
					ui.Text(i18n.T("参考解析")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(macTextSecondary))
					markdown.View(ex.AnalysisMD, &a.mdOpts)
				}
				if strings.TrimSpace(ex.AnswerMD) == "" && strings.TrimSpace(ex.AnalysisMD) == "" {
					ui.Text(i18n.T("该题暂无参考答案或解析，可点击下方「分支精讲」让 AI 导师推导。")).
						Style(s.FontSize(11), s.TextColor(macTextTertiary))
				}
			})
		})

		// Footer actions: Status switcher, Variant Generate, 分支精讲, Delete.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Button(i18n.T("标记状态 ▾")).Style(statusPillBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
				for _, stVal := range []string{"unanswered", "correct", "review", "mastered"} {
					target := stVal
					m.Item(exerciseStatusLabel(target)).
						Checked(ex.Status == target).
						OnClick(func() {
							a.SetExerciseStatusAsync(ex.ID, target)
						})
				}
			})
			ui.Button(i18n.T("变式出题")).
				Style(statusPillBtnStyle).
				Disabled(func() bool { return a.QuizBusy.Get() }).
				OnClick(func() {
					a.GenerateVariantAsync(ex.ID)
				})
			ui.Button(i18n.T("分支精讲")).
				Style(statusPillBtnStyle, s.TextColor(macAccent)).
				OnClick(func() {
					a.StartForkFromExercise(ex)
				})
			ui.Box().Style(s.Grow(1))
			ui.Button(i18n.T("删除")).Style(dangerCompactBtnStyle).OnClick(func() {
				a.DeleteExerciseAsync(ex.ID)
			})
		})
	})
}

func (a *App) renderQuizBatchModal() {
	ui.Dialog(a.QuizBatchOpen, func(panel ui.Element) {
		panel.Style(modalPanelStyle, s.Width(480))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("AI 批量出题")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.QuizBatchOpen.Set(false)
			})
		})

		// Count selector (1-6).
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("出题数量（1–6 题）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.Row().Style(s.Gap(6)).Children(func() {
				for n := 1; n <= 6; n++ {
					countVal := n
					ui.Button(i18n.Tf("%d 题", countVal)).Style(
						statusPillBtnStyle,
						s.When(func() bool { return a.QuizBatchCount.Get() == countVal },
							s.Background(macSelectionBg),
							s.TextColor(macAccent),
						),
					).OnClick(func() {
						a.QuizBatchCount.Set(countVal)
					})
				}
			})
		})

		ui.Checkbox(a.QuizBatchSubtree, i18n.T("包含全部下级小节讲义与母题"))

		// Question type preference.
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("题型偏好")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.Row().Style(s.Gap(6)).Children(func() {
				for _, opt := range [][2]string{
					{"mixed", i18n.T("混合")},
					{"single_choice", i18n.T("单选题")},
					{"fill_blank", i18n.T("填空题")},
					{"derivation", i18n.T("推导简答题")},
				} {
					val, lbl := opt[0], opt[1]
					ui.Button(lbl).Style(
						statusPillBtnStyle,
						s.When(func() bool { return a.QuizBatchType.Get() == val },
							s.Background(macSelectionBg),
							s.TextColor(macAccent),
						),
					).OnClick(func() {
						a.QuizBatchType.Set(val)
					})
				}
			})
		})

		// Difficulty selector.
		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("难度梯度")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.Row().Style(s.Gap(6)).Children(func() {
				for _, opt := range [][2]string{
					{"basic", i18n.T("基础")},
					{"medium", i18n.T("中等")},
					{"advanced", i18n.T("进阶")},
				} {
					val, lbl := opt[0], opt[1]
					ui.Button(lbl).Style(
						statusPillBtnStyle,
						s.When(func() bool { return a.QuizBatchDifficulty.Get() == val },
							s.Background(macSelectionBg),
							s.TextColor(macAccent),
						),
					).OnClick(func() {
						a.QuizBatchDifficulty.Set(val)
					})
				}
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("补充出题重点（可选）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextInput(a.QuizBatchFocus).
				Placeholder(i18n.T("例如：侧重矩阵维度推导与边界条件分析")).
				Style(s.Width(s.Fill))
		})

		ui.Show(func() bool { return a.QuizBatchError.Get() != "" }, func() {
			ui.Text(a.QuizBatchError).Style(s.FontSize(12), s.TextColor(macDanger))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() { a.QuizBatchOpen.Set(false) })
			primaryButton(i18n.T("开始生成")).OnClick(func() { a.SubmitQuizBatchModal() })
		})
	})
}

func (a *App) renderQuizManualModal() {
	ui.Dialog(a.QuizManualOpen, func(panel ui.Element) {
		panel.Style(modalPanelStyle, s.Width(520))

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("手动录入习题")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.QuizManualOpen.Set(false)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for _, opt := range [][2]string{
				{"single_choice", i18n.T("单选题")},
				{"fill_blank", i18n.T("填空题")},
				{"derivation", i18n.T("推导简答题")},
			} {
				val, lbl := opt[0], opt[1]
				ui.Button(lbl).Style(
					statusPillBtnStyle,
					s.When(func() bool { return a.QuizManualType.Get() == val },
						s.Background(macSelectionBg),
						s.TextColor(macAccent),
					),
				).OnClick(func() { a.QuizManualType.Set(val) })
			}
			ui.Box().Style(s.Grow(1))
			for _, opt := range [][2]string{
				{"basic", i18n.T("基础")},
				{"medium", i18n.T("中等")},
				{"advanced", i18n.T("进阶")},
			} {
				val, lbl := opt[0], opt[1]
				ui.Button(lbl).Style(
					statusPillBtnStyle,
					s.When(func() bool { return a.QuizManualDifficulty.Get() == val },
						s.Background(macSelectionBg),
						s.TextColor(macAccent),
					),
				).OnClick(func() { a.QuizManualDifficulty.Set(val) })
			}
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("题干（支持 Markdown 与 LaTeX）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextInput(a.QuizManualStem).Placeholder(i18n.T("输入完整题干…")).Style(s.Width(s.Fill))
		})

		ui.Show(func() bool { return a.QuizManualType.Get() == "single_choice" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(i18n.T("选项（每行一个，如 A. 选项1）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
				ui.TextArea(a.QuizManualOptions).Placeholder("A. ...\nB. ...\nC. ...\nD. ...").Style(s.Width(s.Fill), s.Height(84))
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("标准答案")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextInput(a.QuizManualAnswer).Placeholder(i18n.T("单选填选项字母（如 C），填空/推导填标准答案")).Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("参考解析（可选）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextArea(a.QuizManualAnalysis).Placeholder(i18n.T("输入分步参考解析…")).Style(s.Width(s.Fill), s.Height(72))
		})

		ui.Show(func() bool { return a.QuizManualError.Get() != "" }, func() {
			ui.Text(a.QuizManualError).Style(s.FontSize(12), s.TextColor(macDanger))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() { a.QuizManualOpen.Set(false) })
			primaryButton(i18n.T("保存习题")).OnClick(func() { a.SubmitQuizManualModal() })
		})
	})
}

func exerciseOriginLabel(origin string) string {
	switch origin {
	case "textbook_example":
		return i18n.T("课本例题")
	case "textbook_exercise":
		return i18n.T("课本习题")
	case "ai_generated":
		return i18n.T("AI 出题")
	case "manual":
		return i18n.T("手动录入")
	default:
		return i18n.T("习题")
	}
}

func exerciseTypeLabel(qType string) string {
	switch qType {
	case "single_choice":
		return i18n.T("单选")
	case "fill_blank":
		return i18n.T("填空")
	case "derivation":
		return i18n.T("推导")
	default:
		return i18n.T("习题")
	}
}

func exerciseDifficultyLabel(diff string) string {
	switch diff {
	case "basic":
		return i18n.T("基础")
	case "advanced":
		return i18n.T("进阶")
	default:
		return i18n.T("中等")
	}
}

func exerciseStatusLabel(status string) string {
	switch status {
	case "correct":
		return i18n.T("已答对")
	case "review":
		return i18n.T("需巩固")
	case "mastered":
		return i18n.T("已掌握")
	default:
		return i18n.T("未作答")
	}
}

func exerciseStatusColor(status string) s.Color {
	switch status {
	case "correct", "mastered":
		return macStatusMastered
	case "review":
		return macDanger
	default:
		return macTextTertiary
	}
}

func exercisesEqual(a, b []model.Exercise) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringMapEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func cloneStringMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
