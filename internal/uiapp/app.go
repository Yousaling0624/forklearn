package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/config"
	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/mathrender"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"
	"forklearn/internal/web"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	ViewModeTree  = 0
	ViewModeStudy = 1
)

// DialogHost abstracts blocking OS dialogs so production uses mygo.Dialog
// while headless ui.NewTester tests can inject deterministic responses.
type DialogHost interface {
	ConfirmDeleteCourse(course model.Course) (bool, error)
	PickDirectory(currentDir string) (string, error)
	PickImportFiles() ([]string, error)
}

type nativeDialogHost struct{}

func (nativeDialogHost) ConfirmDeleteCourse(course model.Course) (bool, error) {
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:               mygo.MessageWarning,
		Title:              i18n.T("删除课程"),
		Message:            i18n.Tf("确定要永久删除课程“%s”吗？", course.Title),
		Detail:             i18n.T("该操作将级联删除该课程的全部学习节点、对话分支、批注、习题以及磁盘上的课程目录，且无法撤销。"),
		Buttons:            []string{i18n.T("取消"), i18n.T("永久删除")},
		DefaultButton:      0,
		CancelButton:       0,
		DestructiveButtons: []int{1},
	})
	if err != nil {
		return false, err
	}
	return res.Button == 1, nil
}

func (nativeDialogHost) PickDirectory(currentDir string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:             i18n.T("选择 ForkLearn 数据存储目录"),
		DefaultPath:       currentDir,
		ButtonLabel:       i18n.T("选择此目录"),
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func (nativeDialogHost) PickImportFiles() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       i18n.T("选择要导入的课程资料"),
		ButtonLabel: i18n.T("导入所选文件"),
		Multiple:    true,
		Filters: []mygo.FileFilter{
			{
				Name:       i18n.T("支持的文档 (PDF / PPTX / PPT / DOCX / DOC / Markdown / TXT)"),
				Extensions: []string{"pdf", "pptx", "ppt", "docx", "doc", "md", "markdown", "txt"},
			},
		},
	})
}

type parserSettings struct {
	UseChinaMirror     bool   `json:"use_china_mirror"`
	CustomParserCmd    string `json:"custom_parser_cmd"`
	PreferredEngineIdx int    `json:"preferred_engine_idx"`
}

const parserSettingsKey = "parser_settings_v1"

// App owns the root reactive state tree and coordinates background I/O with main-thread UI updates.
type App struct {
	mu              sync.RWMutex
	cfgMgr          *config.Manager
	store           *store.Store
	runtimeMgr      *runtimeenv.Manager
	aiMgr           *ai.Manager
	agentParser     *importer.AgentFileParser
	planner         *curriculum.Planner
	lectureQueue    *curriculum.Queue
	mathRenderer    *mathrender.Renderer
	mdOpts          markdown.Options
	mdSharedOpts    markdown.Options
	dialogs         DialogHost
	httpClient      *http.Client
	nodeEnvFn       func(context.Context) runtimeenv.NodeEnvStatus
	terminalLoginFn func(cliID, exePath string) error
	copyClipboardFn func(text string)
	openStoreFn     func(context.Context, string) (*store.Store, error)

	ctxMu sync.RWMutex
	uiCtx *ui.Context

	chromeMu       sync.RWMutex
	windowControls WindowControls
	windowHooksOff []func()

	webServerMu sync.Mutex
	webServer   *web.Server

	searchSeq atomic.Uint64

	installCancelMu    sync.Mutex
	installCancel      context.CancelFunc
	cliInstallCancelMu sync.Mutex
	cliInstallCancel   context.CancelFunc
	importCancelMu     sync.Mutex
	importCancel       context.CancelFunc
	installOptHook     func(runtimeenv.ToolID, runtimeenv.InstallOptions) runtimeenv.InstallOptions

	forkChatEngine         curriculum.EngineResolver
	quizEngine             curriculum.EngineResolver
	forkStreamCancelMu     sync.Mutex
	forkStreamCancel       context.CancelFunc
	forkStreamSeq          atomic.Uint64
	quickAskStreamCancelMu sync.Mutex
	quickAskStreamCancel   context.CancelFunc
	quickAskStreamSeq      atomic.Uint64
	quizLoadSeq            atomic.Uint64

	canvasSizeMu      sync.Mutex
	canvasLastW       float32
	canvasLastH       float32
	treeAutoFitCourse string
	treeHasFit        bool
	treeFitW          float32
	treeFitH          float32
	treeFitPanX       float32
	treeFitPanY       float32
	treeFitZoom       float32

	// Bubble positioning inputs (main-thread only).
	lastPointerX, lastPointerY float32
	lastPointerValid           bool
	windowSize                 ui.Reader[ui.Size]
	readerElement              ui.Element
	quickAskInputElement       ui.Element
	quickAskFocusHandled       int

	// Reactive state is grouped by domain in app_state.go. The groups are embedded so
	// existing selectors such as a.Courses and a.SearchOpen remain unchanged.
	appCoreState
	appModalState
	appImportState
	appSettingsState
	appAIState
	appCurriculumState
	appTreeForkState
	appQuickAskState
	appQuizState
}

// Options configures optional dependencies for App (mainly for testing).
type Options struct {
	Dialogs         DialogHost
	RuntimeMgr      *runtimeenv.Manager
	AIMgr           *ai.Manager
	AgentParser     *importer.AgentFileParser
	LectureEngine   curriculum.EngineResolver
	ForkChatEngine  curriculum.EngineResolver
	QuizEngine      curriculum.EngineResolver
	LectureBackoff  time.Duration
	HTTPClient      *http.Client
	NodeEnvFn       func(context.Context) runtimeenv.NodeEnvStatus
	TerminalLoginFn func(cliID, exePath string) error
	CopyClipboardFn func(text string)
	InstallOptHook  func(runtimeenv.ToolID, runtimeenv.InstallOptions) runtimeenv.InstallOptions
	OpenStoreFn     func(context.Context, string) (*store.Store, error)
	// WindowControls attaches custom title bar controls without a native
	// window; production uses AttachWindow instead.
	WindowControls WindowControls
}

// New initializes the root App state from cfgMgr and st, preloading the initial courses and nodes.
func New(cfgMgr *config.Manager, st *store.Store, opts ...Options) (*App, error) {
	if st == nil {
		return nil, errors.New("store cannot be nil")
	}

	var dialogs DialogHost = nativeDialogHost{}
	var rtMgr *runtimeenv.Manager
	var aiMgr *ai.Manager
	var agentParser *importer.AgentFileParser
	var lectureEngine curriculum.EngineResolver
	var forkChatEngine curriculum.EngineResolver
	var quizEngine curriculum.EngineResolver
	var lectureBackoff time.Duration
	var httpClient *http.Client
	var nodeEnvFn func(context.Context) runtimeenv.NodeEnvStatus
	var terminalLoginFn func(string, string) error
	var copyClipboardFn func(string)
	var installHook func(runtimeenv.ToolID, runtimeenv.InstallOptions) runtimeenv.InstallOptions
	var openStoreFn = store.Open
	var windowControls WindowControls
	for _, opt := range opts {
		if opt.Dialogs != nil {
			dialogs = opt.Dialogs
		}
		if opt.RuntimeMgr != nil {
			rtMgr = opt.RuntimeMgr
		}
		if opt.AIMgr != nil {
			aiMgr = opt.AIMgr
		}
		if opt.AgentParser != nil {
			agentParser = opt.AgentParser
		}
		if opt.LectureEngine != nil {
			lectureEngine = opt.LectureEngine
		}
		if opt.ForkChatEngine != nil {
			forkChatEngine = opt.ForkChatEngine
		}
		if opt.QuizEngine != nil {
			quizEngine = opt.QuizEngine
		}
		if opt.LectureBackoff > 0 {
			lectureBackoff = opt.LectureBackoff
		}
		if opt.HTTPClient != nil {
			httpClient = opt.HTTPClient
		}
		if opt.NodeEnvFn != nil {
			nodeEnvFn = opt.NodeEnvFn
		}
		if opt.TerminalLoginFn != nil {
			terminalLoginFn = opt.TerminalLoginFn
		}
		if opt.CopyClipboardFn != nil {
			copyClipboardFn = opt.CopyClipboardFn
		}
		if opt.InstallOptHook != nil {
			installHook = opt.InstallOptHook
		}
		if opt.OpenStoreFn != nil {
			openStoreFn = opt.OpenStoreFn
		}
		if opt.WindowControls != nil {
			windowControls = opt.WindowControls
		}
	}
	if rtMgr == nil {
		rtMgr = runtimeenv.NewManager(st.RuntimeDir())
	}
	if aiMgr == nil {
		aiMgr = ai.NewManager(st, st.RuntimeDir(), ai.ManagerOptions{HTTPClient: httpClient})
	}
	if lectureEngine == nil {
		lectureEngine = func() ai.Engine {
			eng, _ := aiMgr.ActiveEngine()
			return eng
		}
	}

	ctx := context.Background()
	planner := curriculum.NewPlanner(st, lectureEngine)
	var queueOpts []curriculum.QueueOption
	if lectureBackoff > 0 {
		queueOpts = append(queueOpts, curriculum.WithBackoff(lectureBackoff, 3))
	}
	lectureQueue := curriculum.NewQueue(st, lectureEngine, queueOpts...)
	_, _ = lectureQueue.RecoverOnStartup(ctx)

	courses, err := st.ListCourses(ctx)
	if err != nil {
		return nil, fmt.Errorf("initial list courses: %w", err)
	}

	var activeCourseID string
	var initialNodes []model.Node
	var activeNodeID string
	var initialQuickAsks []model.QuickAsk
	var initialExercises []model.Exercise
	initialExerciseCounts := map[string]int{}
	if len(courses) > 0 {
		activeCourseID = courses[0].ID
		initialNodes, err = st.ListNodes(ctx, activeCourseID)
		if err != nil {
			return nil, fmt.Errorf("initial list nodes: %w", err)
		}
		activeNodeID = pickDefaultNodeID(initialNodes)
		if activeNodeID != "" {
			if qas, qErr := st.ListQuickAsks(ctx, activeNodeID); qErr == nil {
				initialQuickAsks = qas
			}
			if exs, eErr := st.ListExercises(ctx, activeCourseID, activeNodeID); eErr == nil {
				initialExercises = exs
			}
		}
		if counts, cErr := st.CountExercisesByNode(ctx, activeCourseID); cErr == nil && counts != nil {
			initialExerciseCounts = counts
		}
	}

	dataDir := st.DataDir()
	if cfgMgr != nil {
		dataDir = cfgMgr.DataDir()
	}

	savedSettings := parserSettings{UseChinaMirror: true}
	if raw, ok, err := st.GetSetting(ctx, parserSettingsKey); err == nil && ok {
		_ = json.Unmarshal([]byte(raw), &savedSettings)
	}
	if savedSettings.PreferredEngineIdx < 0 || savedSettings.PreferredEngineIdx >= len(importEngineLabels) {
		savedSettings.PreferredEngineIdx = 0
	}

	savedLanguage := string(i18n.Set(string(i18n.LanguageZhCN)))
	if raw, ok, err := st.GetSetting(ctx, i18n.SettingKey); err == nil && ok {
		var tag string
		if json.Unmarshal([]byte(raw), &tag) == nil {
			savedLanguage = string(i18n.Set(tag))
		}
	}

	// Scan local CLIs before resolving the initial engine. A persisted CLI selection (e.g. Claude)
	// can only resolve when the scanner statuses are loaded; otherwise the app starts as offline.
	initialClis, initialProvs, initialSel, refreshErr := aiMgr.Refresh(ctx)
	if refreshErr != nil {
		initialClis = nil
		initialProvs, initialSel, _ = aiMgr.ReloadProviders(ctx)
	}
	_, initialEngineLabel := aiMgr.ActiveEngine()

	initialLectureProg := lectureQueue.Progress(activeCourseID)

	a := &App{
		cfgMgr:          cfgMgr,
		store:           st,
		runtimeMgr:      rtMgr,
		aiMgr:           aiMgr,
		agentParser:     agentParser,
		planner:         planner,
		lectureQueue:    lectureQueue,
		mathRenderer:    mathrender.NewRenderer(512),
		dialogs:         dialogs,
		httpClient:      httpClient,
		nodeEnvFn:       nodeEnvFn,
		terminalLoginFn: terminalLoginFn,
		copyClipboardFn: copyClipboardFn,
		installOptHook:  installHook,
		openStoreFn:     openStoreFn,
		windowControls:  windowControls,
		forkChatEngine:  forkChatEngine,
		quizEngine:      quizEngine,
	}
	a.initState(appStateInit{
		courses:            courses,
		activeCourseID:     activeCourseID,
		nodes:              initialNodes,
		activeNodeID:       activeNodeID,
		dataDir:            dataDir,
		exerciseCounts:     initialExerciseCounts,
		quickAsks:          initialQuickAsks,
		exercises:          initialExercises,
		savedSettings:      savedSettings,
		runtimeMgr:         rtMgr,
		initialCLIs:        initialClis,
		initialProviders:   initialProvs,
		initialEngineSel:   initialSel,
		initialEngineLabel: initialEngineLabel,
		initialLectureProg: initialLectureProg,
		language:           savedLanguage,
	})
	if windowControls != nil {
		a.WindowControlsAttached.Set(true)
		a.WindowMaximized.Set(windowControls.IsMaximized())
	}

	a.initMarkdownOptions()
	lectureQueue.SetOnEvent(a.handleCurriculumEvent)

	return a, nil
}

// Store returns the currently active store under read lock.
func (a *App) Store() *store.Store {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.store
}

// RuntimeManager returns the currently active runtimeenv.Manager under read lock.
func (a *App) RuntimeManager() *runtimeenv.Manager {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.runtimeMgr
}

// AIManager returns the currently active ai.Manager under read lock.
func (a *App) AIManager() *ai.Manager {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.aiMgr
}

// Post marshals a UI state mutation back to the main UI thread safely.
func (a *App) Post(fn func()) {
	if fn == nil {
		return
	}
	a.ctxMu.RLock()
	c := a.uiCtx
	a.ctxMu.RUnlock()
	if c != nil {
		c.Post(fn)
		return
	}
	fn()
}

// View mounts the root ForkLearn native UI shell.
func (a *App) View() {
	c := ui.Current()
	a.ctxMu.Lock()
	a.uiCtx = c
	a.ctxMu.Unlock()

	// Global Ctrl/Cmd+K shortcut for full-text search.
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		a.OpenSearch()
	})

	// Reactive search trigger whenever query, scope, or dialog open state changes.
	ui.Watch(func() searchParams {
		return searchParams{
			open:       a.SearchOpen.Get(),
			query:      a.SearchQuery.Get(),
			allCourses: a.SearchAllCourses.Get(),
			courseID:   a.ActiveCourseID.Get(),
		}
	}, func(p, _ searchParams) {
		if !p.open {
			return
		}
		a.runSearchAsync(p.courseID, p.query, p.allCourses)
	})

	root := ui.Column().
		Style(
			rootPageStyle,
			s.When(func() bool { return a.FileDragOver.Get() },
				s.BorderWidth(2),
				s.BorderColor(macAccent),
			),
		).
		OnFileDragOver(func(over bool) {
			a.FileDragOver.Set(over)
		}).
		OnFileDrop(func(files []string) {
			a.FileDragOver.Set(false)
			a.HandleDroppedFiles(files)
		}).
		OnPointer(func(ev ui.PointerEvent) {
			a.recordPointer(ev.Window.X, ev.Window.Y)
		}).
		OnPointerMove(func(x, y float32) {
			a.recordPointer(x, y)
		}).
		Children(func() {
			ui.DynamicOn(a.Language.Get, func(string) {
				a.renderTopBar()
				a.renderDropHintBanner()

				ui.Show(func() bool {
					return a.ErrorMessage.Get() != ""
				}, func() {
					ui.Column().Style(errorBannerWrapStyle).Children(func() {
						ui.Row().Style(errorBannerStyle).Children(func() {
							ui.Box().Style(errorMarkerStyle)
							ui.Text(a.ErrorMessage).Style(
								s.FontSize(12.5),
								s.FontWeight(s.Medium),
								s.TextColor(macTextPrimary),
								s.SingleLine(true),
								s.Grow(1),
								s.MinWidth(0),
							)
							ui.Show(func() bool {
								return a.hasErrorDetails()
							}, func() {
								ui.Button(func() string {
									if a.ErrorDetailOpen.Get() {
										return i18n.T("收起")
									}
									return i18n.T("查看详情")
								}).Style(footerLinkBtnStyle).OnClick(func() {
									a.ErrorDetailOpen.Set(!a.ErrorDetailOpen.Peek())
									if !a.ErrorDetailOpen.Peek() {
										a.ErrorRawOpen.Set(false)
									}
								})
							})
							ui.Show(func() bool {
								return a.errorNeedsMinerUServerStart() && a.MinerUStatus.Get().Installed
							}, func() {
								ui.Button(func() string {
									if a.MinerUServerBusy.Get() {
										return i18n.T("正在启动 MinerU 服务…")
									}
									return i18n.T("启动 MinerU 服务")
								}).Style(footerLinkBtnStyle).Disabled(func() bool {
									return a.MinerUServerBusy.Get()
								}).OnClick(func() {
									a.StartMinerUServerAsync()
								})
							})
							ui.Button(i18n.T("关闭")).Style(footerLinkBtnStyle).OnClick(func() {
								a.clearError()
							})
						})
						ui.Show(func() bool {
							return a.ErrorDetailOpen.Get() && a.hasErrorDetails()
						}, func() {
							a.renderErrorDetails()
						})
					})
				})

				a.renderImportProgressBar()
				a.renderLectureProgressBar()

				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.DynamicOn(a.ViewMode.Get, func(mode int) {
						if mode == ViewModeStudy {
							a.renderStudySplit()
						} else {
							a.renderTreeCanvas()
						}
					})
				})

				a.renderStatusBar()
			})
		})

	ui.DynamicOn(a.Language.Get, func(string) {
		a.renderNewCourseModal()
		a.renderSearchModal()
		a.renderImportModal()
		a.renderSettingsModal()
		a.renderNodeGuideModal()
		a.renderNewForkModal()
		a.renderQuizBatchModal()
		a.renderQuizManualModal()
		a.renderConfirmModal()
	})

	// Track the laid-out window width so the study split can adapt to narrow windows.
	rootSize := root.Size()
	a.windowSize = rootSize
	a.renderSelectionOverlay()

	ui.Watch(func() int {
		if w := rootSize.Get().Width; w > 0 && w < narrowLayoutBreakpoint {
			return 1
		}
		return 0
	}, func(v, _ int) {
		a.LayoutNarrow.Set(v == 1)
	})

	// Footer status hints are view-specific; clear stale action messages when switching views.
	ui.Watch(a.ViewMode.Get, func(mode, prev int) {
		if mode != prev {
			a.StatusMessage.Set("")
			a.ClearSelection()
			a.CloseAnswerBubble()
		}
	})
}

// narrowLayoutBreakpoint is the window width (DIP) below which the study split switches
// to a compact layout (narrower right panel) so the reader keeps a readable column.
const narrowLayoutBreakpoint = 1180

var confirmModalStyle = s.Of(
	s.Width(440),
	s.MaxWidth(480),
	s.Padding(24),
	s.Gap(16),
	s.Radius(8),
	s.Font(uiFontFamily),
	s.Background(macSheetBg),
	s.BorderWidth(1),
	s.BorderColor(macSeparator),
	s.Shadow(modalDialogShadow),
)

// ShowConfirm opens the in-app confirmation dialog and runs onConfirm when the user accepts.
func (a *App) ShowConfirm(title, body, okLabel string, danger bool, onConfirm func()) {
	a.ConfirmTitle.Set(title)
	a.ConfirmBody.Set(body)
	a.ConfirmOKLabel.Set(okLabel)
	a.ConfirmDanger.Set(danger)
	a.confirmAction = onConfirm
	a.ConfirmOpen.Set(true)
}

func (a *App) renderConfirmModal() {
	ui.Dialog(a.ConfirmOpen, func(panel ui.Element) {
		panel.Style(confirmModalStyle)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(a.ConfirmTitle).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.Grow(1))
		})
		ui.Text(a.ConfirmBody).Style(s.FontSize(13), s.TextColor(macTextSecondary), s.LineHeight(1.6), s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() {
				a.confirmAction = nil
				a.ConfirmOpen.Set(false)
			})
			ui.Button(a.ConfirmOKLabel).Style(
				btnPrimaryStyle,
				s.When(func() bool { return a.ConfirmDanger.Get() },
					s.Background(macDanger),
					s.Hover(s.Background(macDanger)),
				),
			).OnClick(func() {
				fn := a.confirmAction
				a.confirmAction = nil
				a.ConfirmOpen.Set(false)
				if fn != nil {
					fn()
				}
			})
		})
	})
}

var (
	rootPageStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Font(uiFontFamily),
		s.Background(macWindowBg),
	)
	statusBarStyle = s.Of(
		s.Width(s.Fill),
		s.Height(32),
		s.PaddingX(16),
		s.Gap(8),
		s.Align(s.Center),
		s.Background(macSidebarBg),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(macSeparator),
	)
	footerLinkBtnStyle = s.Of(
		btnTextStyle,
		s.PaddingX(8),
		s.FontSize(12),
		s.FontWeight(s.Weight(400)),
		s.SingleLine(true),
	)
)
