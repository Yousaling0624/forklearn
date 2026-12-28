package uiapp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"

	"github.com/egoist/mygo"
)

// SelectCourse switches to targetCourseID and asynchronously loads its nodes.
// If selectNodeID is non-empty, that node becomes active once loaded.
func (a *App) SelectCourse(targetCourseID string, selectNodeID string) {
	if targetCourseID == "" {
		return
	}
	a.CancelForkStream()
	a.CancelQuickAskStream()
	a.ClearSelection()
	a.CloseAnswerBubble()
	a.HighlightedAnchor.Set(model.QuickAsk{})
	a.ActiveCourseID.Set(targetCourseID)
	a.ErrorMessage.Set("")
	a.TreeCollapsed.Set(map[string]bool{})
	a.OutlineCollapsed.Set(map[string]bool{})
	a.TreePanX.Set(0)
	a.TreePanY.Set(0)
	a.TreeZoom.Set(1.0)
	a.ForkMessages.Set(nil)
	a.QuickAsks.Set(nil)

	st := a.Store()
	go func() {
		ctx := context.Background()
		nodes, err := st.ListNodes(ctx, targetCourseID)
		exCounts, _ := st.CountExercisesByNode(ctx, targetCourseID)
		if exCounts == nil {
			exCounts = map[string]int{}
		}
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("加载课程节点失败：%s", err.Error()))
				return
			}
			if a.ActiveCourseID.Peek() != targetCourseID {
				return
			}
			a.Nodes.Set(nodes)
			a.ExerciseCounts.Set(exCounts)
			chosenID := pickDefaultNodeID(nodes)
			if selectNodeID != "" && hasNodeID(nodes, selectNodeID) {
				chosenID = selectNodeID
			}
			a.applyDefaultCollapse(nodes, chosenID)
			a.SelectNode(chosenID)
			a.RefreshLectureProgressAsync(targetCourseID)
		})
	}()
}

// SubmitNewCourse validates inputs and creates a new course + root node in SQLite.
func (a *App) SubmitNewCourse() {
	title := strings.TrimSpace(a.NewCourseTitle.Peek())
	desc := strings.TrimSpace(a.NewCourseDesc.Peek())
	if title == "" {
		a.NewCourseError.Set(i18n.T("请输入课程名称"))
		return
	}
	a.NewCourseError.Set("")
	a.NewCourseOpen.Set(false)

	st := a.Store()
	go func() {
		ctx := context.Background()
		courseID := "course_" + randomHex(6)
		course := model.Course{
			ID:            courseID,
			Title:         title,
			Description:   desc,
			DirName:       courseID,
			OutlineStatus: "idle",
		}
		if err := st.CreateCourse(ctx, course); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("创建课程失败：%s", err.Error()))
			})
			return
		}

		rootID := "node_" + randomHex(6)
		rootSummary := desc
		if rootSummary == "" {
			rootSummary = i18n.T("课程总纲，等待导入教材或手动补充讲义。")
		}
		rootNode := model.Node{
			ID:              rootID,
			CourseID:        courseID,
			TrunkAncestorID: rootID,
			Kind:            model.NodeKindRoot,
			OrderIndex:      0,
			Title:           title,
			Summary:         rootSummary,
			ContentMD:       fmt.Sprintf("# %s\n\n%s\n", title, rootSummary),
			GenStatus:       model.GenStatusIdle,
			LearnStatus:     model.LearnStatusTodo,
		}
		if err := st.CreateNode(ctx, rootNode); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("创建课程根节点失败：%s", err.Error()))
			})
			return
		}

		courses, err := st.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("刷新课程列表失败：%s", err.Error()))
			})
			return
		}
		nodes, err := st.ListNodes(ctx, courseID)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("加载新课程节点失败：%s", err.Error()))
			})
			return
		}

		a.Post(func() {
			a.Courses.Set(courses)
			a.ActiveCourseID.Set(courseID)
			a.Nodes.Set(nodes)
			a.ActiveNodeID.Set(rootID)
			a.applyDefaultCollapse(nodes, rootID)
			a.StatusMessage.Set(i18n.Tf("已创建课程：%s", title))
			a.ErrorMessage.Set("")
		})
	}()
}

// ConfirmDeleteActiveCourse shows a destructive OS confirmation dialog in a goroutine and deletes the active course.
func (a *App) ConfirmDeleteActiveCourse() {
	course := a.ActiveCourse.Peek()
	if course.ID == "" {
		return
	}

	dialogs := a.dialogs
	st := a.Store()

	go func() {
		confirmed, err := dialogs.ConfirmDeleteCourse(course)
		if err != nil {
			if errors.Is(err, mygo.ErrCanceled) {
				return
			}
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("删除确认弹窗失败：%s", err.Error()))
			})
			return
		}
		if !confirmed {
			return
		}

		ctx := context.Background()
		if err := st.DeleteCourse(ctx, course.ID); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("删除课程失败：%s", err.Error()))
			})
			return
		}

		courses, err := st.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("刷新课程列表失败：%s", err.Error()))
			})
			return
		}

		var nextCourseID string
		var nextNodes []model.Node
		var nextNodeID string
		if len(courses) > 0 {
			nextCourseID = courses[0].ID
			nextNodes, _ = st.ListNodes(ctx, nextCourseID)
			nextNodeID = pickDefaultNodeID(nextNodes)
		}

		a.Post(func() {
			a.Courses.Set(courses)
			a.ActiveCourseID.Set(nextCourseID)
			a.Nodes.Set(nextNodes)
			a.ActiveNodeID.Set(nextNodeID)
			a.applyDefaultCollapse(nextNodes, nextNodeID)
			a.StatusMessage.Set(i18n.Tf("已删除课程：%s", course.Title))
			a.ErrorMessage.Set("")
		})
	}()
}

// ChooseDataDir opens a directory picker in a goroutine, migrates data, reopens SQLite, and refreshes UI state.
func (a *App) ChooseDataDir() {
	if a.cfgMgr == nil {
		a.ErrorMessage.Set(i18n.T("当前实例未配置数据目录管理器"))
		return
	}
	currentDir := a.DataDir.Peek()
	dialogs := a.dialogs

	go func() {
		selected, err := dialogs.PickDirectory(currentDir)
		if err != nil {
			if errors.Is(err, mygo.ErrCanceled) {
				return
			}
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("选择数据目录失败：%s", err.Error()))
			})
			return
		}
		selected = strings.TrimSpace(selected)
		if selected == "" || sameCleanPath(selected, currentDir) {
			return
		}

		a.mu.Lock()
		oldStore := a.store
		if oldStore != nil {
			_ = oldStore.Close()
		}

		newDir, switchErr := a.cfgMgr.SwitchDataDir(selected, true)
		if switchErr != nil {
			restoreErr := a.restoreDataDirLocked(currentDir)
			a.mu.Unlock()
			msg := i18n.Tf("切换数据目录失败：%s", switchErr.Error())
			if restoreErr != nil {
				msg += i18n.Tf("；恢复原数据目录失败：%s", restoreErr.Error())
			}
			a.Post(func() {
				a.ErrorMessage.Set(msg)
			})
			return
		}

		ctx := context.Background()
		newStore, openErr := a.openStore(ctx, newDir)
		if openErr != nil {
			restoreErr := a.restoreDataDirLocked(currentDir)
			a.mu.Unlock()
			msg := i18n.Tf("打开新数据目录数据库失败：%s", openErr.Error())
			if restoreErr != nil {
				msg += i18n.Tf("；恢复原数据目录失败：%s", restoreErr.Error())
			}
			a.Post(func() {
				a.ErrorMessage.Set(msg)
			})
			return
		}
		if _, seedErr := newStore.EnsureBuiltinSeed(ctx); seedErr != nil {
			_ = newStore.Close()
			restoreErr := a.restoreDataDirLocked(currentDir)
			a.mu.Unlock()
			msg := i18n.Tf("初始化新数据目录内置课程失败：%s", seedErr.Error())
			if restoreErr != nil {
				msg += i18n.Tf("；恢复原数据目录失败：%s", restoreErr.Error())
			}
			a.Post(func() {
				a.ErrorMessage.Set(msg)
			})
			return
		}
		a.bindStoreLocked(newStore)
		reboundAIMgr := a.aiMgr
		a.mu.Unlock()

		var (
			refreshedClis   []ai.CLIStatus
			refreshedProvs  []model.AIProvider
			refreshedSel    ai.EngineSelection
			refreshedLabel  string
			aiRefreshFailed bool
		)
		if reboundAIMgr != nil {
			clis, provs, sel, rErr := reboundAIMgr.Refresh(ctx)
			if rErr != nil {
				aiRefreshFailed = true
			} else {
				refreshedClis = clis
				refreshedProvs = provs
				refreshedSel = sel
				_, refreshedLabel = reboundAIMgr.ActiveEngine()
			}
		}

		courses, err := newStore.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("读取新目录课程失败：%s", err.Error()))
			})
			return
		}
		var nextCourseID string
		var nextNodes []model.Node
		var nextNodeID string
		if len(courses) > 0 {
			nextCourseID = courses[0].ID
			nextNodes, _ = newStore.ListNodes(ctx, nextCourseID)
			nextNodeID = pickDefaultNodeID(nextNodes)
		}

		a.Post(func() {
			a.DataDir.Set(newDir)
			a.Courses.Set(courses)
			a.ActiveCourseID.Set(nextCourseID)
			a.Nodes.Set(nextNodes)
			a.ActiveNodeID.Set(nextNodeID)
			a.applyDefaultCollapse(nextNodes, nextNodeID)
			if reboundAIMgr != nil && !aiRefreshFailed {
				a.CLIStatuses.Set(refreshedClis)
				a.AIProviders.Set(refreshedProvs)
				a.ActiveEngineSel.Set(refreshedSel)
				a.ActiveEngineLabel.Set(refreshedLabel)
			}
			a.StatusMessage.Set(i18n.Tf("数据目录已切换至：%s", newDir))
			a.ErrorMessage.Set("")
		})
	}()
}

func (a *App) openStore(ctx context.Context, dataDir string) (*store.Store, error) {
	if a.openStoreFn != nil {
		return a.openStoreFn(ctx, dataDir)
	}
	return store.Open(ctx, dataDir)
}

func (a *App) bindStoreLocked(st *store.Store) {
	a.store = st
	a.runtimeMgr = runtimeenv.NewManager(st.RuntimeDir())
	if a.aiMgr != nil {
		a.aiMgr.RebindStore(st, st.RuntimeDir())
	}
	if a.planner != nil {
		a.planner.Store = st
	}
	if a.lectureQueue != nil {
		a.lectureQueue.RebindStore(st)
	}
}

func (a *App) restoreDataDirLocked(currentDir string) error {
	var errs []error
	if _, err := a.cfgMgr.SwitchDataDir(currentDir, false); err != nil {
		errs = append(errs, errors.New(i18n.Tf("恢复原数据目录配置: %s", err.Error())))
	}
	reopened, err := a.openStore(context.Background(), currentDir)
	if err != nil {
		a.store = nil
		errs = append(errs, errors.New(i18n.Tf("重新打开原数据目录: %s", err.Error())))
	} else {
		a.bindStoreLocked(reopened)
	}
	return errors.Join(errs...)
}
