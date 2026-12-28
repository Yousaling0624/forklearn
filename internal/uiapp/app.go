package uiapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/config"
	"forklearn/internal/curriculum"
	"forklearn/internal/importer"
	"forklearn/internal/mathrender"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/store"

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
		Title:              "删除课程",
		Message:            fmt.Sprintf("确定要永久删除课程“%s”吗？", course.Title),
		Detail:             "该操作将级联删除该课程的全部学习节点、对话分支、批注、习题以及磁盘上的课程目录，且无法撤销。",
		Buttons:            []string{"取消", "永久删除"},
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
		Title:             "选择 ForkLearn 数据存储目录",
		DefaultPath:       currentDir,
		ButtonLabel:       "选择此目录",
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
		Title:       "选择要导入的课程资料",
		ButtonLabel: "导入所选文件",
		Multiple:    true,
		Filters: []mygo.FileFilter{
			{
				Name:       "支持的文档 (PDF / PPTX / PPT / DOCX / DOC / Markdown / TXT)",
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

	ctxMu sync.RWMutex
	uiCtx *ui.Context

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

	// Core reactive state (main-thread owned).
	Courses         *ui.Signal[[]model.Course]
	ActiveCourseID  *ui.Signal[string]
	Nodes           *ui.Signal[[]model.Node]
	ActiveNodeID    *ui.Signal[string]
	ViewMode        *ui.Signal[int]
	SidebarWidth    *ui.Signal[float32]
	DataDir         *ui.Signal[string]
	StatusMessage   *ui.Signal[string]
	ErrorMessage    *ui.Signal[string]
	ErrorDetailFor  *ui.Signal[string]
	ErrorHint       *ui.Signal[string]
	ErrorFiles      *ui.Signal[[]uiErrorFile]
	ErrorRawLog     *ui.Signal[string]
	ErrorDetailOpen *ui.Signal[bool]
	ErrorRawOpen    *ui.Signal[bool]
	FileDragOver    *ui.Signal[bool]
	LayoutNarrow    *ui.Signal[bool]

	// In-app confirmation modal (destructive / outline-rewriting actions).
	ConfirmOpen    *ui.Signal[bool]
	ConfirmTitle   *ui.Signal[string]
	ConfirmBody    *ui.Signal[string]
	ConfirmOKLabel *ui.Signal[string]
	ConfirmDanger  *ui.Signal[bool]
	confirmAction  func()

	// New course modal state.
	NewCourseOpen  *ui.Signal[bool]
	NewCourseTitle *ui.Signal[string]
	NewCourseDesc  *ui.Signal[string]
	NewCourseError *ui.Signal[string]

	// Global search modal state.
	SearchOpen       *ui.Signal[bool]
	SearchQuery      *ui.Signal[string]
	SearchAllCourses *ui.Signal[bool]
	SearchHits       *ui.Signal[[]model.SearchHit]
	SearchBusy       *ui.Signal[bool]

	// Import modal & background async import progress state.
	ImportModalOpen       *ui.Signal[bool]
	ImportTab             *ui.Signal[int]
	ImportSelectedFiles   *ui.Signal[[]string]
	ImportEngineIdx       *ui.Signal[int]
	ImportCreateNewCourse *ui.Signal[bool]
	ImportNewCourseTitle  *ui.Signal[string]
	ImportPasteTitle      *ui.Signal[string]
	ImportPasteContent    *ui.Signal[string]
	ImportModalError      *ui.Signal[string]
	ImportBusy            *ui.Signal[bool]
	ImportBannerVisible   *ui.Signal[bool]
	ImportProgressRatio   *ui.Signal[float64]
	ImportStatusText      *ui.Signal[string]
	ImportEngineLabel     *ui.Signal[string]
	ImportFilesStatus     *ui.Signal[[]importer.FileStatus]

	// Settings modal & MinerU/MarkItDown one-click installer state.
	SettingsOpen        *ui.Signal[bool]
	SettingsTab         *ui.Signal[int]
	SettingsDetailsOpen map[string]*ui.Signal[bool]
	UseChinaMirror      *ui.Signal[bool]
	CustomParserCmd     *ui.Signal[string]
	MinerUStatus        *ui.Signal[runtimeenv.ToolStatus]
	MarkItDownStatus    *ui.Signal[runtimeenv.ToolStatus]
	MinerUServerBusy    *ui.Signal[bool]
	InstallBusy         *ui.Signal[bool]
	InstallTool         *ui.Signal[runtimeenv.ToolID]
	InstallStage        *ui.Signal[runtimeenv.InstallStage]
	InstallPercent      *ui.Signal[float64]
	InstallLastLine     *ui.Signal[string]
	InstallLogs         *ui.Signal[string]
	InstallError        *ui.Signal[string]

	// M3: AI engines, 6 local CLIs, Node/Bun guidance & custom OpenAI-compatible providers.
	CLIStatuses         *ui.Signal[[]ai.CLIStatus]
	AIProviders         *ui.Signal[[]model.AIProvider]
	ActiveEngineSel     *ui.Signal[ai.EngineSelection]
	ActiveEngineLabel   *ui.Signal[string]
	NodeEnv             *ui.Signal[runtimeenv.NodeEnvStatus]
	NodeGuideOpen       *ui.Signal[bool]
	NodeGuideTargetCLI  *ui.Signal[string]
	CLIInstallBusy      *ui.Signal[bool]
	CLIInstallTarget    *ui.Signal[string]
	CLIInstallPercent   *ui.Signal[float64]
	CLIInstallLastLine  *ui.Signal[string]
	CLIInstallLogs      *ui.Signal[string]
	ProviderEditingID   *ui.Signal[string]
	ProviderFormName    *ui.Signal[string]
	ProviderFormBaseURL *ui.Signal[string]
	ProviderFormAPIKey  *ui.Signal[string]
	ProviderFormModels  *ui.Signal[[]string]
	ProviderManualModel *ui.Signal[string]
	ProviderFormBusy    *ui.Signal[bool]
	ProviderFormStatus  *ui.Signal[string]
	ProviderFormError   *ui.Signal[string]

	// M4: AI two-stage outline planner & priority-preemptible streaming lecture queue.
	LectureProgress *ui.Signal[curriculum.ProgressSnapshot]
	// LectureBannerDone tracks whether the completed "精讲已完成 x/y" banner should
	// stay visible. Historical completions loaded at startup or on course refresh
	// leave it false so the banner doesn't permanently shrink the reading area.
	LectureBannerDone *ui.Signal[bool]
	OutlinePlanning   *ui.Signal[bool]
	StreamingNodeID   *ui.Signal[string]
	StreamingPreview  *ui.Signal[string]
	StreamingDone     *ui.Signal[bool]

	// M5: Learning tree canvas state & Fork Q&A branching workspace.
	TreeCollapsed        *ui.Signal[map[string]bool]
	TreePanX             *ui.Signal[float32]
	TreePanY             *ui.Signal[float32]
	TreeZoom             *ui.Signal[float32]
	TreeHoverNodeID      *ui.Signal[string]
	TreeHoverX           *ui.Signal[float32]
	TreeHoverY           *ui.Signal[float32]
	ExerciseCounts       *ui.Signal[map[string]int]
	ForkMessages         *ui.Signal[[]model.Message]
	ForkDraft            *ui.Signal[string]
	ForkStreaming        *ui.Signal[bool]
	ForkStreamPreview    *ui.Signal[string]
	ForkStreamDone       *ui.Signal[bool]
	ForkStreamEngine     *ui.Signal[string]
	ForkModalOpen        *ui.Signal[bool]
	ForkModalParentID    *ui.Signal[string]
	ForkModalOriginType  *ui.Signal[string]
	ForkModalOriginRefID *ui.Signal[string]
	ForkModalTitle       *ui.Signal[string]
	ForkModalQuote       *ui.Signal[string]
	ForkModalQuestion    *ui.Signal[string]
	ForkModalError       *ui.Signal[string]
	ForkDrawerOpen       *ui.Signal[bool]
	ForkDrawerWidth      *ui.Signal[float32]

	// M6: Pure-Go math cache, selectable QuickAsk annotations, and persistent right Ask & Fork panel.
	QuickAsks              *ui.Signal[[]model.QuickAsk]
	QuickAskDraft          *ui.Signal[string]
	QuickAskStreaming      *ui.Signal[bool]
	QuickAskStreamPreview  *ui.Signal[string]
	QuickAskStreamDone     *ui.Signal[bool]
	QuickAskStreamQuestion *ui.Signal[string]
	QuickAskStreamQuote    *ui.Signal[string]
	QuickAskStreamEngine   *ui.Signal[string]
	RightPanelTab          *ui.Signal[int]
	RightPanelOpen         *ui.Signal[bool]
	SelectedQuote          *ui.Signal[string]
	SelectedPrefix         *ui.Signal[string]
	SelectedSuffix         *ui.Signal[string]
	SelectedOccurrence     *ui.Signal[int]
	SelectedTargetType     *ui.Signal[string]
	SelectedTargetID       *ui.Signal[string]
	HighlightedAnchor      *ui.Signal[model.QuickAsk]

	// M6 bubble UX: floating selection bubble, inline ask, and clickable answer bubble.
	SelectionBubbleAsk       *ui.Signal[bool]
	SelectionBubbleDraft     *ui.Signal[string]
	SelectionBubbleStreaming *ui.Signal[bool]
	SelectionAnchorX         *ui.Signal[float32]
	SelectionAnchorY         *ui.Signal[float32]
	AnswerBubbleOpen         *ui.Signal[bool]
	AnswerBubbleQAID         *ui.Signal[string]
	AnswerAnchorX            *ui.Signal[float32]
	AnswerAnchorY            *ui.Signal[float32]

	// Bubble positioning inputs (main-thread only).
	lastPointerX, lastPointerY float32
	lastPointerValid           bool
	windowSize                 ui.Reader[ui.Size]
	readerElement              ui.Element

	// M7: Textbook example/exercise extraction, AI batch & variant generation, grading, and exercise-to-Fork.
	Exercises            *ui.Signal[[]model.Exercise]
	QuizIncludeSubtree   *ui.Signal[bool]
	QuizFilterOrigin     *ui.Signal[string]
	QuizFilterType       *ui.Signal[string]
	QuizFilterStatus     *ui.Signal[string]
	QuizBusy             *ui.Signal[bool]
	QuizBusyText         *ui.Signal[string]
	QuizDraftAnswers     *ui.Signal[map[string]string]
	QuizShowAnalysis     *ui.Signal[map[string]bool]
	QuizBatchOpen        *ui.Signal[bool]
	QuizBatchCount       *ui.Signal[int]
	QuizBatchSubtree     *ui.Signal[bool]
	QuizBatchType        *ui.Signal[string]
	QuizBatchDifficulty  *ui.Signal[string]
	QuizBatchFocus       *ui.Signal[string]
	QuizBatchError       *ui.Signal[string]
	QuizManualOpen       *ui.Signal[bool]
	QuizManualOrigin     *ui.Signal[string]
	QuizManualType       *ui.Signal[string]
	QuizManualDifficulty *ui.Signal[string]
	QuizManualStem       *ui.Signal[string]
	QuizManualOptions    *ui.Signal[string]
	QuizManualAnswer     *ui.Signal[string]
	QuizManualAnalysis   *ui.Signal[string]
	QuizManualError      *ui.Signal[string]

	// Derived memos.
	ActiveCourse *ui.Memo[model.Course]
	ActiveNode   *ui.Memo[model.Node]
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

	initialProvs, initialSel, _ := aiMgr.ReloadProviders(ctx)
	_, initialEngineLabel := aiMgr.ActiveEngine()

	initialLectureProg := lectureQueue.Progress(activeCourseID)

	a := &App{
		cfgMgr:                   cfgMgr,
		store:                    st,
		runtimeMgr:               rtMgr,
		aiMgr:                    aiMgr,
		agentParser:              agentParser,
		planner:                  planner,
		lectureQueue:             lectureQueue,
		mathRenderer:             mathrender.NewRenderer(512),
		dialogs:                  dialogs,
		httpClient:               httpClient,
		nodeEnvFn:                nodeEnvFn,
		terminalLoginFn:          terminalLoginFn,
		copyClipboardFn:          copyClipboardFn,
		installOptHook:           installHook,
		forkChatEngine:           forkChatEngine,
		quizEngine:               quizEngine,
		Courses:                  ui.NewSignalFunc(courses, coursesEqual),
		ActiveCourseID:           ui.NewSignal(activeCourseID),
		Nodes:                    ui.NewSignalFunc(initialNodes, nodesEqual),
		ActiveNodeID:             ui.NewSignal(activeNodeID),
		ViewMode:                 ui.NewSignal(ViewModeTree),
		SidebarWidth:             ui.NewSignal[float32](272),
		DataDir:                  ui.NewSignal(dataDir),
		StatusMessage:            ui.NewSignal(""),
		ErrorMessage:             ui.NewSignal(""),
		ErrorDetailFor:           ui.NewSignal(""),
		ErrorHint:                ui.NewSignal(""),
		ErrorFiles:               ui.NewSignalFunc([]uiErrorFile(nil), nil),
		ErrorRawLog:              ui.NewSignal(""),
		ErrorDetailOpen:          ui.NewSignal(false),
		ErrorRawOpen:             ui.NewSignal(false),
		FileDragOver:             ui.NewSignal(false),
		NewCourseOpen:            ui.NewSignal(false),
		NewCourseTitle:           ui.NewSignal(""),
		NewCourseDesc:            ui.NewSignal(""),
		NewCourseError:           ui.NewSignal(""),
		SearchOpen:               ui.NewSignal(false),
		SearchQuery:              ui.NewSignal(""),
		SearchAllCourses:         ui.NewSignal(false),
		SearchHits:               ui.NewSignalFunc([]model.SearchHit(nil), searchHitsEqual),
		SearchBusy:               ui.NewSignal(false),
		ImportModalOpen:          ui.NewSignal(false),
		ImportTab:                ui.NewSignal(0),
		ImportSelectedFiles:      ui.NewSignalFunc([]string(nil), stringsEqual),
		ImportEngineIdx:          ui.NewSignal(savedSettings.PreferredEngineIdx),
		ImportCreateNewCourse:    ui.NewSignal(false),
		ImportNewCourseTitle:     ui.NewSignal(""),
		ImportPasteTitle:         ui.NewSignal(""),
		ImportPasteContent:       ui.NewSignal(""),
		ImportModalError:         ui.NewSignal(""),
		ImportBusy:               ui.NewSignal(false),
		ImportBannerVisible:      ui.NewSignal(false),
		ImportProgressRatio:      ui.NewSignal(0.0),
		ImportStatusText:         ui.NewSignal(""),
		ImportEngineLabel:        ui.NewSignal(""),
		ImportFilesStatus:        ui.NewSignalFunc([]importer.FileStatus(nil), fileStatusesEqual),
		SettingsOpen:             ui.NewSignal(false),
		SettingsTab:              ui.NewSignal(0),
		UseChinaMirror:           ui.NewSignal(savedSettings.UseChinaMirror),
		CustomParserCmd:          ui.NewSignal(savedSettings.CustomParserCmd),
		MinerUStatus:             ui.NewSignal(rtMgr.CheckStatus(runtimeenv.ToolMinerU)),
		MarkItDownStatus:         ui.NewSignal(rtMgr.CheckStatus(runtimeenv.ToolMarkItDown)),
		MinerUServerBusy:         ui.NewSignal(false),
		LayoutNarrow:             ui.NewSignal(false),
		ConfirmOpen:              ui.NewSignal(false),
		ConfirmTitle:             ui.NewSignal(""),
		ConfirmBody:              ui.NewSignal(""),
		ConfirmOKLabel:           ui.NewSignal("确认"),
		ConfirmDanger:            ui.NewSignal(true),
		InstallBusy:              ui.NewSignal(false),
		InstallTool:              ui.NewSignal(runtimeenv.ToolMinerU),
		InstallStage:             ui.NewSignal(runtimeenv.StageIdle),
		InstallPercent:           ui.NewSignal(0.0),
		InstallLastLine:          ui.NewSignal(""),
		InstallLogs:              ui.NewSignal(""),
		InstallError:             ui.NewSignal(""),
		CLIStatuses:              ui.NewSignalFunc([]ai.CLIStatus(nil), cliStatusesEqual),
		AIProviders:              ui.NewSignalFunc(initialProvs, aiProvidersEqual),
		ActiveEngineSel:          ui.NewSignal(initialSel),
		ActiveEngineLabel:        ui.NewSignal(initialEngineLabel),
		NodeEnv:                  ui.NewSignal(runtimeenv.NodeEnvStatus{}),
		NodeGuideOpen:            ui.NewSignal(false),
		NodeGuideTargetCLI:       ui.NewSignal(""),
		CLIInstallBusy:           ui.NewSignal(false),
		CLIInstallTarget:         ui.NewSignal(""),
		CLIInstallPercent:        ui.NewSignal(0.0),
		CLIInstallLastLine:       ui.NewSignal(""),
		CLIInstallLogs:           ui.NewSignal(""),
		ProviderEditingID:        ui.NewSignal(""),
		ProviderFormName:         ui.NewSignal(""),
		ProviderFormBaseURL:      ui.NewSignal(""),
		ProviderFormAPIKey:       ui.NewSignal(""),
		ProviderFormModels:       ui.NewSignalFunc([]string(nil), stringsEqual),
		ProviderManualModel:      ui.NewSignal(""),
		ProviderFormBusy:         ui.NewSignal(false),
		ProviderFormStatus:       ui.NewSignal(""),
		ProviderFormError:        ui.NewSignal(""),
		LectureProgress:          ui.NewSignal(initialLectureProg),
		LectureBannerDone:        ui.NewSignal(false),
		OutlinePlanning:          ui.NewSignal(false),
		StreamingNodeID:          ui.NewSignal(""),
		StreamingPreview:         ui.NewSignal(""),
		StreamingDone:            ui.NewSignal(true),
		TreeCollapsed:            ui.NewSignalFunc(map[string]bool{}, boolMapEqual),
		TreePanX:                 ui.NewSignal[float32](0),
		TreeHoverNodeID:          ui.NewSignal(""),
		TreeHoverX:               ui.NewSignal[float32](0),
		TreeHoverY:               ui.NewSignal[float32](0),
		TreePanY:                 ui.NewSignal[float32](0),
		TreeZoom:                 ui.NewSignal[float32](1.0),
		ExerciseCounts:           ui.NewSignalFunc(initialExerciseCounts, intMapEqual),
		ForkMessages:             ui.NewSignalFunc([]model.Message(nil), messagesEqual),
		ForkDraft:                ui.NewSignal(""),
		ForkStreaming:            ui.NewSignal(false),
		ForkStreamPreview:        ui.NewSignal(""),
		ForkStreamDone:           ui.NewSignal(true),
		ForkStreamEngine:         ui.NewSignal(""),
		ForkModalOpen:            ui.NewSignal(false),
		ForkModalParentID:        ui.NewSignal(""),
		ForkModalOriginType:      ui.NewSignal("node"),
		ForkModalOriginRefID:     ui.NewSignal(""),
		ForkModalTitle:           ui.NewSignal(""),
		ForkModalQuote:           ui.NewSignal(""),
		ForkModalQuestion:        ui.NewSignal(""),
		ForkModalError:           ui.NewSignal(""),
		ForkDrawerOpen:           ui.NewSignal(false),
		ForkDrawerWidth:          ui.NewSignal[float32](280),
		QuickAsks:                ui.NewSignalFunc(initialQuickAsks, quickAsksEqual),
		QuickAskDraft:            ui.NewSignal(""),
		QuickAskStreaming:        ui.NewSignal(false),
		QuickAskStreamPreview:    ui.NewSignal(""),
		QuickAskStreamDone:       ui.NewSignal(true),
		QuickAskStreamQuestion:   ui.NewSignal(""),
		QuickAskStreamQuote:      ui.NewSignal(""),
		QuickAskStreamEngine:     ui.NewSignal(""),
		RightPanelTab:            ui.NewSignal(RightTabQuickAsk),
		RightPanelOpen:           ui.NewSignal(true),
		SelectedQuote:            ui.NewSignal(""),
		SelectedPrefix:           ui.NewSignal(""),
		SelectedSuffix:           ui.NewSignal(""),
		SelectedOccurrence:       ui.NewSignal(1),
		SelectedTargetType:       ui.NewSignal("lesson"),
		SelectedTargetID:         ui.NewSignal(""),
		HighlightedAnchor:        ui.NewSignal(model.QuickAsk{}),
		SelectionBubbleAsk:       ui.NewSignal(false),
		SelectionBubbleDraft:     ui.NewSignal(""),
		SelectionBubbleStreaming: ui.NewSignal(false),
		SelectionAnchorX:         ui.NewSignal[float32](0),
		SelectionAnchorY:         ui.NewSignal[float32](0),
		AnswerBubbleOpen:         ui.NewSignal(false),
		AnswerBubbleQAID:         ui.NewSignal(""),
		AnswerAnchorX:            ui.NewSignal[float32](0),
		AnswerAnchorY:            ui.NewSignal[float32](0),
		Exercises:                ui.NewSignalFunc(initialExercises, exercisesEqual),
		QuizIncludeSubtree:       ui.NewSignal(false),
		QuizFilterOrigin:         ui.NewSignal(""),
		QuizFilterType:           ui.NewSignal(""),
		QuizFilterStatus:         ui.NewSignal(""),
		QuizBusy:                 ui.NewSignal(false),
		QuizBusyText:             ui.NewSignal(""),
		QuizDraftAnswers:         ui.NewSignalFunc(map[string]string{}, stringMapEqual),
		QuizShowAnalysis:         ui.NewSignalFunc(map[string]bool{}, boolMapEqual),
		QuizBatchOpen:            ui.NewSignal(false),
		QuizBatchCount:           ui.NewSignal(3),
		QuizBatchSubtree:         ui.NewSignal(false),
		QuizBatchType:            ui.NewSignal("mixed"),
		QuizBatchDifficulty:      ui.NewSignal("medium"),
		QuizBatchFocus:           ui.NewSignal(""),
		QuizBatchError:           ui.NewSignal(""),
		QuizManualOpen:           ui.NewSignal(false),
		QuizManualOrigin:         ui.NewSignal("manual"),
		QuizManualType:           ui.NewSignal("single_choice"),
		QuizManualDifficulty:     ui.NewSignal("medium"),
		QuizManualStem:           ui.NewSignal(""),
		QuizManualOptions:        ui.NewSignal(""),
		QuizManualAnswer:         ui.NewSignal(""),
		QuizManualAnalysis:       ui.NewSignal(""),
		QuizManualError:          ui.NewSignal(""),
	}

	a.initMarkdownOptions()
	lectureQueue.SetOnEvent(a.handleCurriculumEvent)

	a.ActiveCourse = ui.NewMemo(func() model.Course {
		id := a.ActiveCourseID.Get()
		for _, c := range a.Courses.Get() {
			if c.ID == id {
				return c
			}
		}
		return model.Course{}
	})

	a.ActiveNode = ui.NewMemo(func() model.Node {
		id := a.ActiveNodeID.Get()
		for _, n := range a.Nodes.Get() {
			if n.ID == id {
				return n
			}
		}
		return model.Node{}
	})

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
									return "收起"
								}
								return "查看详情"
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
									return "正在启动 MinerU 服务…"
								}
								return "启动 MinerU 服务"
							}).Style(footerLinkBtnStyle).Disabled(func() bool {
								return a.MinerUServerBusy.Get()
							}).OnClick(func() {
								a.StartMinerUServerAsync()
							})
						})
						ui.Button("关闭").Style(footerLinkBtnStyle).OnClick(func() {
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

	a.renderNewCourseModal()
	a.renderSearchModal()
	a.renderImportModal()
	a.renderSettingsModal()
	a.renderNodeGuideModal()
	a.renderNewForkModal()
	a.renderQuizBatchModal()
	a.renderQuizManualModal()
	a.renderConfirmModal()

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
			if a.SelectionBubbleStreaming.Peek() {
				a.CancelQuickAskStream()
			}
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
			ui.Button("取消").Style(btnSecondaryStyle).OnClick(func() {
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

// StartMinerUServerAsync starts the local MinerU doclib server from the UI and reports the result.
func (a *App) StartMinerUServerAsync() {
	if a.MinerUServerBusy.Peek() {
		return
	}
	rt := a.RuntimeManager()
	a.MinerUServerBusy.Set(true)
	a.StatusMessage.Set("正在启动本地 MinerU 服务…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := rt.StartMinerUServer(ctx)
		a.Post(func() {
			a.MinerUServerBusy.Set(false)
			if err != nil {
				a.setErrorDetail("启动本地 MinerU 服务失败", err.Error(), nil, err.Error())
				return
			}
			a.StatusMessage.Set("本地 MinerU 服务已启动，现在可以重新解析失败文件")
			if a.ErrorMessage.Peek() != "" {
				a.clearError()
			}
		})
	}()
}

type searchParams struct {
	open       bool
	query      string
	allCourses bool
	courseID   string
}

func (a *App) renderStatusBar() {
	ui.Row().Style(statusBarStyle).Children(func() {
		ui.Button(func() string {
			return "数据目录：" + shortDataDirLabel(a.DataDir.Get())
		}).Label("数据目录").
			Tooltip(a.DataDir).
			Style(footerLinkBtnStyle).
			OnClick(func() {
				a.ChooseDataDir()
			})

		ui.Box().Style(s.Grow(1))

		ui.Text(func() string {
			if msg := a.StatusMessage.Get(); msg != "" {
				return msg
			}
			if a.ViewMode.Get() == ViewModeTree {
				return "奇数章排在上方、偶数章排在下方 · 拖拽平移 · 滚轮缩放"
			}
			c := a.ActiveCourse.Get()
			if c.ID == "" {
				return "就绪"
			}
			return fmt.Sprintf("共 %d 个节点 · %s 搜索", len(a.Nodes.Get()), ui.ShortcutText(ui.Cmd, ui.KeyK))
		}).Style(s.FontSize(12), s.TextColor(macTextTertiary), s.SingleLine(true))
	})
}

// OpenNewCourseModal resets inputs and opens the new-course dialog.
func (a *App) OpenNewCourseModal() {
	a.NewCourseTitle.Set("")
	a.NewCourseDesc.Set("")
	a.NewCourseError.Set("")
	a.NewCourseOpen.Set(true)
}

// OpenImportModal resets transient form errors and opens the multi-format import dialog.
func (a *App) OpenImportModal() {
	a.ImportModalError.Set("")
	a.ImportSelectedFiles.Set(nil)
	a.ImportPasteTitle.Set("")
	a.ImportPasteContent.Set("")
	a.ImportCreateNewCourse.Set(a.ActiveCourseID.Peek() == "")
	a.ImportNewCourseTitle.Set("")
	a.ImportModalOpen.Set(true)
}

// OpenSettingsModal opens the settings & one-click installer dialog and refreshes tool status.
func (a *App) OpenSettingsModal() {
	a.SettingsOpen.Set(true)
	a.RefreshRuntimeToolsAsync()
	a.RefreshAIEnginesAsync()
}

// PickImportFiles opens the native multi-file picker in a background goroutine.
func (a *App) PickImportFiles() {
	dialogs := a.dialogs
	go func() {
		files, err := dialogs.PickImportFiles()
		if err != nil {
			if errors.Is(err, mygo.ErrCanceled) {
				return
			}
			a.Post(func() {
				a.ImportModalError.Set("选择文件失败：" + err.Error())
			})
			return
		}
		if len(files) == 0 {
			return
		}
		a.Post(func() {
			a.ImportModalError.Set("")
			a.ImportSelectedFiles.Set(importer.SortAndDedupFiles(files))
		})
	}()
}

// HandleDroppedFiles starts an asynchronous multi-file import for files dropped onto the main window.
func (a *App) HandleDroppedFiles(files []string) {
	if len(files) == 0 {
		return
	}
	if a.ImportBusy.Peek() {
		a.ErrorMessage.Set("当前已有导入任务正在进行，请等待完成后再拖入文件")
		return
	}
	req := importer.ImportRequest{
		CourseID:        a.ActiveCourseID.Peek(),
		FilePaths:       files,
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	}
	a.startImportAsync(req, false)
}

// SubmitImportModal validates the import modal inputs and starts an asynchronous file or pasted-text import.
func (a *App) SubmitImportModal() {
	if a.ImportBusy.Peek() {
		return
	}
	tab := a.ImportTab.Peek()
	createNew := a.ImportCreateNewCourse.Peek() || a.ActiveCourseID.Peek() == ""
	targetCourseID := ""
	if !createNew {
		targetCourseID = a.ActiveCourseID.Peek()
	}

	req := importer.ImportRequest{
		CourseID:        targetCourseID,
		CourseTitle:     strings.TrimSpace(a.ImportNewCourseTitle.Peek()),
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	}

	if tab == 1 {
		pasteContent := strings.TrimSpace(a.ImportPasteContent.Peek())
		if pasteContent == "" {
			a.ImportModalError.Set("请先粘贴课程大纲或 Markdown 正文")
			return
		}
		req.PastedTitle = strings.TrimSpace(a.ImportPasteTitle.Peek())
		req.PastedMarkdown = pasteContent
		a.ImportModalError.Set("")
		a.ImportModalOpen.Set(false)
		a.startImportAsync(req, true)
		return
	}

	files := a.ImportSelectedFiles.Peek()
	if len(files) == 0 {
		a.ImportModalError.Set("请先选择至少一份要导入的文件")
		return
	}
	req.FilePaths = append([]string(nil), files...)
	a.ImportModalError.Set("")
	a.ImportModalOpen.Set(false)
	a.startImportAsync(req, false)
}

func countFailedCourseNodes(nodes []model.Node) int {
	cnt := 0
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot || n.Kind == model.NodeKindFork {
			continue
		}
		// Only files that actually failed to parse count as "解析失败文件";
		// lecture-generation failures are handled per node instead.
		if n.IsFallbackNode {
			cnt++
		}
	}
	return cnt
}

// effectiveNodeSummary returns the summary to display for a node, repairing legacy
// root summaries ("已导入 0 个章节…") and legacy fallback summaries with raw errors.
func effectiveNodeSummary(nodes []model.Node, n model.Node) string {
	if n.IsFallbackNode {
		return importer.CleanFallbackSummary(true, n.Summary)
	}
	if n.Kind == model.NodeKindRoot && strings.HasPrefix(strings.TrimSpace(n.Summary), "已导入 ") {
		parsed, fallback := 0, 0
		for _, other := range nodes {
			if other.ID == n.ID || other.Kind == model.NodeKindRoot || other.Kind == model.NodeKindFork {
				continue
			}
			if other.IsFallbackNode {
				fallback++
			} else if other.Kind == model.NodeKindChapter {
				parsed++
			}
		}
		return importer.RootSummary(parsed, fallback)
	}
	return n.Summary
}

// CancelImportOrRescan cancels any in-flight import or rescan operation.
func (a *App) CancelImportOrRescan() {
	a.importCancelMu.Lock()
	cancel := a.importCancel
	a.importCancelMu.Unlock()
	if cancel != nil {
		a.ImportStatusText.Set("正在取消扫描/导入…")
		cancel()
	}
}

func (a *App) startImportAsync(req importer.ImportRequest, isPasted bool) {
	ctx, cancel := context.WithCancel(context.Background())
	a.importCancelMu.Lock()
	if a.importCancel != nil {
		a.importCancel()
	}
	a.importCancel = cancel
	a.importCancelMu.Unlock()

	a.ImportBusy.Set(true)
	a.ImportBannerVisible.Set(true)
	a.ImportProgressRatio.Set(0.05)
	a.ImportStatusText.Set("正在准备导入任务…")
	a.ImportEngineLabel.Set(string(req.PreferredEngine))
	a.ImportFilesStatus.Set(nil)
	a.clearError()

	st := a.Store()
	rt := a.RuntimeManager()
	injectedAgentParser := a.agentParser
	aiMgr := a.aiMgr

	go func() {
		defer func() {
			cancel()
			a.importCancelMu.Lock()
			a.importCancel = nil
			a.importCancelMu.Unlock()
		}()
		agentParser := injectedAgentParser
		if agentParser == nil && aiMgr != nil {
			if clis, _, _ := aiMgr.Snapshot(); len(clis) == 0 {
				if freshClis, provs, sel, rErr := aiMgr.Refresh(ctx); rErr == nil {
					_, label := aiMgr.ActiveEngine()
					a.Post(func() {
						a.CLIStatuses.Set(freshClis)
						a.AIProviders.Set(provs)
						a.ActiveEngineSel.Set(sel)
						a.ActiveEngineLabel.Set(label)
					})
				}
			}
			agentParser = aiMgr.BuildImporterAgentParser()
		}
		pipe := importer.NewPipeline(st, rt, agentParser)
		var rawLogs []string
		onProg := func(p importer.ImportProgress) {
			rawLogs = appendRawLog(rawLogs, p.LogLine)
			ratio := 0.1
			if p.TotalFiles > 0 {
				ratio = float64(p.DoneFiles) / float64(p.TotalFiles)
				if ratio < 0.08 {
					ratio = 0.08
				}
			}
			statusText := humanProgressStatus(p, "导入")
			a.Post(func() {
				a.ImportProgressRatio.Set(ratio)
				a.ImportStatusText.Set(statusText)
				if p.EngineUsed != "" {
					a.ImportEngineLabel.Set(p.EngineUsed)
				}
				a.ImportFilesStatus.Set(p.Files)
			})
		}

		var (
			res *importer.ImportResult
			err error
		)
		if isPasted {
			res, err = pipe.ImportPastedText(ctx, req, onProg)
		} else {
			res, err = pipe.ImportFiles(ctx, req, onProg)
		}
		if err != nil {
			rawLog := joinRawLog(rawLogs, err.Error())
			a.Post(func() {
				a.ImportBusy.Set(false)
				if errors.Is(err, context.Canceled) {
					a.ImportStatusText.Set("已取消导入")
					return
				}
				a.ImportBannerVisible.Set(false)
				summary := errorSummaryFor(err.Error(), "导入失败")
				if isPlainUserError(err.Error()) {
					a.ErrorMessage.Set(summary)
				} else {
					a.setErrorDetail(summary, humanizeImportError(err.Error()), nil, rawLog)
				}
			})
			return
		}

		courses, listErr := st.ListCourses(ctx)
		nodes, nodesErr := st.ListNodes(ctx, res.Course.ID)
		rawLog := joinRawLog(rawLogs, "")
		a.Post(func() {
			a.ImportBusy.Set(false)
			a.ImportProgressRatio.Set(1.0)
			summary := formatImportSummary(res)
			a.ImportStatusText.Set(summary)
			a.ImportFilesStatus.Set(res.Files)
			a.StatusMessage.Set(summary)
			failed, fileDetails := buildFileErrorDetails(res.Files)
			if failed == 0 && res.FallbackCount > 0 {
				failed = res.FallbackCount
			}
			if failed > 0 {
				a.ImportBannerVisible.Set(false)
				a.setErrorDetail(fmt.Sprintf("%d 份文件未能解析", failed), rescanFailureHint(fileDetails, failed == len(res.Files)), fileDetails, rawLog)
			}
			if listErr == nil {
				a.Courses.Set(courses)
			}
			a.ActiveCourseID.Set(res.Course.ID)
			if nodesErr == nil {
				a.Nodes.Set(nodes)
				if len(res.CreatedNodes) > 0 {
					a.ActiveNodeID.Set(res.CreatedNodes[0].ID)
				} else {
					a.ActiveNodeID.Set(pickDefaultNodeID(nodes))
				}
			}
			a.RefreshLectureProgressAsync(res.Course.ID)
			// Auto-trigger Stage-1 AI outline planning after a clean import when an online AI engine is ready,
			// so multi-file / unstructured materials automatically gain AI-organized chapters, sections, and objectives.
			if res.FallbackCount == 0 && len(res.Files) > 0 && a.planner != nil && a.planner.EngineResolver != nil && a.planner.EngineResolver() != nil {
				a.PlanCourseOutlineAsync()
			}
		})
	}()
}

// RescanActiveCourseRawFiles re-scans and re-parses archived raw/ files for the active course in place.
func (a *App) RescanActiveCourseRawFiles(onlyFallback bool) {
	courseID := a.ActiveCourseID.Peek()
	if courseID == "" {
		a.ErrorMessage.Set("请先选择一门课程")
		return
	}
	a.startRescanAsync(importer.RescanRequest{
		CourseID:        courseID,
		OnlyFallback:    onlyFallback,
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	})
}

// RescanNodeRawFile re-scans and re-parses the archived raw/ file for a single node in place.
func (a *App) RescanNodeRawFile(nodeID string) {
	courseID := a.ActiveCourseID.Peek()
	if courseID == "" || strings.TrimSpace(nodeID) == "" {
		return
	}
	a.startRescanAsync(importer.RescanRequest{
		CourseID:        courseID,
		OnlyNodeID:      nodeID,
		PreferredEngine: importEngineByIndex(a.ImportEngineIdx.Peek()),
		CustomCommand:   strings.TrimSpace(a.CustomParserCmd.Peek()),
	})
}

func (a *App) startRescanAsync(req importer.RescanRequest) {
	if a.ImportBusy.Peek() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.importCancelMu.Lock()
	if a.importCancel != nil {
		a.importCancel()
	}
	a.importCancel = cancel
	a.importCancelMu.Unlock()

	a.ImportBusy.Set(true)
	a.ImportBannerVisible.Set(true)
	a.ImportProgressRatio.Set(0.05)
	if req.OnlyFallback {
		a.ImportStatusText.Set("正在重解析未解析的文件…")
	} else {
		a.ImportStatusText.Set("正在重新扫描并解析课程原始文件…")
	}
	a.ImportEngineLabel.Set(string(req.PreferredEngine))
	a.ImportFilesStatus.Set(nil)
	a.clearError()

	st := a.Store()
	rt := a.RuntimeManager()
	injectedAgentParser := a.agentParser
	aiMgr := a.aiMgr

	go func() {
		defer func() {
			cancel()
			a.importCancelMu.Lock()
			a.importCancel = nil
			a.importCancelMu.Unlock()
		}()
		agentParser := injectedAgentParser
		if agentParser == nil && aiMgr != nil {
			if clis, _, _ := aiMgr.Snapshot(); len(clis) == 0 {
				if freshClis, provs, sel, rErr := aiMgr.Refresh(ctx); rErr == nil {
					_, label := aiMgr.ActiveEngine()
					a.Post(func() {
						a.CLIStatuses.Set(freshClis)
						a.AIProviders.Set(provs)
						a.ActiveEngineSel.Set(sel)
						a.ActiveEngineLabel.Set(label)
					})
				}
			}
			agentParser = aiMgr.BuildImporterAgentParser()
		}
		pipe := importer.NewPipeline(st, rt, agentParser)
		var (
			rawLogsMu sync.Mutex
			rawLogs   []string
		)
		appendLog := func(line string) {
			if strings.TrimSpace(line) == "" {
				return
			}
			rawLogsMu.Lock()
			rawLogs = appendRawLog(rawLogs, line)
			rawLogsMu.Unlock()
		}
		onProg := func(p importer.ImportProgress) {
			appendLog(p.LogLine)
			ratio := 0.1
			if p.TotalFiles > 0 {
				ratio = float64(p.DoneFiles) / float64(p.TotalFiles)
				if ratio < 0.08 {
					ratio = 0.08
				}
			}
			statusText := humanProgressStatus(p, "重新扫描")
			a.Post(func() {
				a.ImportProgressRatio.Set(ratio)
				a.ImportStatusText.Set(statusText)
				if p.EngineUsed != "" {
					a.ImportEngineLabel.Set(p.EngineUsed)
				}
				a.ImportFilesStatus.Set(p.Files)
			})
		}

		res, err := pipe.RescanCourseFiles(ctx, req, onProg)
		if err != nil {
			rawLogsMu.Lock()
			rawLog := joinRawLog(rawLogs, err.Error())
			rawLogsMu.Unlock()
			a.Post(func() {
				a.ImportBusy.Set(false)
				if errors.Is(err, context.Canceled) {
					a.ImportStatusText.Set("已取消扫描")
					return
				}
				a.ImportBannerVisible.Set(false)
				summary := errorSummaryFor(err.Error(), "重新扫描失败")
				if isPlainUserError(err.Error()) {
					a.ErrorMessage.Set(summary)
				} else {
					a.setErrorDetail(summary, humanizeImportError(err.Error()), nil, rawLog)
				}
			})
			return
		}

		nodes, nodesErr := st.ListNodes(ctx, res.Course.ID)
		rawLogsMu.Lock()
		rawLog := joinRawLog(rawLogs, "")
		rawLogsMu.Unlock()
		a.Post(func() {
			a.ImportBusy.Set(false)
			a.ImportProgressRatio.Set(1.0)
			summary := fmt.Sprintf("已重新扫描 %d 份文件 · 成功 %d 份", res.TotalFiles, res.SuccessCount)
			if res.FallbackCount > 0 {
				summary += fmt.Sprintf(" · 仍有 %d 份未能解析", res.FallbackCount)
			}
			failed, fileDetails := buildFileErrorDetails(res.Files)
			if failed == 0 && res.FallbackCount > 0 {
				failed = res.FallbackCount
			}
			if failed > 0 {
				a.ImportBannerVisible.Set(false)
				hint := rescanFailureHint(fileDetails, res.SuccessCount == 0)
				a.setErrorDetail(fmt.Sprintf("%d 份文件未能解析", failed), hint, fileDetails, rawLog)
			}
			a.ImportStatusText.Set(summary)
			a.ImportFilesStatus.Set(res.Files)
			a.StatusMessage.Set(summary)
			if nodesErr == nil {
				a.Nodes.Set(nodes)
				if req.OnlyNodeID != "" {
					a.ActiveNodeID.Set(req.OnlyNodeID)
				} else if res.UpdatedNodeID != "" {
					a.ActiveNodeID.Set(res.UpdatedNodeID)
				}
			}
			a.RefreshLectureProgressAsync(res.Course.ID)
		})
	}()
}

// RefreshRuntimeToolsAsync checks installed MinerU and MarkItDown binaries off the UI thread.
func (a *App) RefreshRuntimeToolsAsync() {
	rt := a.RuntimeManager()
	go func() {
		mu := rt.CheckStatus(runtimeenv.ToolMinerU)
		md := rt.CheckStatus(runtimeenv.ToolMarkItDown)
		a.Post(func() {
			a.MinerUStatus.Set(mu)
			a.MarkItDownStatus.Set(md)
		})
	}()
}

// StartToolInstall runs the one-click isolated uv installer for MinerU or MarkItDown in a goroutine.
func (a *App) StartToolInstall(tool runtimeenv.ToolID) {
	if a.InstallBusy.Peek() {
		return
	}
	opts := runtimeenv.InstallOptions{
		UseChinaMirror: a.UseChinaMirror.Peek(),
	}
	if a.installOptHook != nil {
		opts = a.installOptHook(tool, opts)
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.installCancelMu.Lock()
	a.installCancel = cancel
	a.installCancelMu.Unlock()

	a.InstallBusy.Set(true)
	a.InstallTool.Set(tool)
	a.InstallStage.Set(runtimeenv.StageChecking)
	a.InstallPercent.Set(0.02)
	a.InstallLastLine.Set("准备启动安装任务…")
	a.InstallLogs.Set("")
	a.InstallError.Set("")

	rt := a.RuntimeManager()
	go func() {
		var logLines []string
		err := rt.Install(ctx, tool, opts, func(p runtimeenv.InstallProgress) {
			if p.LogLine != "" {
				logLines = append(logLines, p.LogLine)
				if len(logLines) > 200 {
					logLines = logLines[len(logLines)-200:]
				}
			}
			fullLogs := strings.Join(logLines, "\n")
			a.Post(func() {
				a.InstallStage.Set(p.Stage)
				a.InstallPercent.Set(p.Percent)
				if p.LastLine != "" {
					a.InstallLastLine.Set(p.LastLine)
				}
				a.InstallLogs.Set(fullLogs)
				if p.Error != "" {
					a.InstallError.Set(p.Error)
				}
			})
		})

		mu := rt.CheckStatus(runtimeenv.ToolMinerU)
		md := rt.CheckStatus(runtimeenv.ToolMarkItDown)

		a.installCancelMu.Lock()
		a.installCancel = nil
		a.installCancelMu.Unlock()

		a.Post(func() {
			a.InstallBusy.Set(false)
			a.MinerUStatus.Set(mu)
			a.MarkItDownStatus.Set(md)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.StatusMessage.Set("已取消工具安装")
				} else {
					a.ErrorMessage.Set(err.Error())
				}
			} else {
				a.StatusMessage.Set(fmt.Sprintf("%s 安装完成", tool))
			}
		})
	}()
}

// CancelToolInstall cancels an in-flight MinerU or MarkItDown installation.
func (a *App) CancelToolInstall() {
	a.installCancelMu.Lock()
	cancel := a.installCancel
	a.installCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SaveParserSettingsAsync persists mirror preference, default parser engine, and custom command to SQLite app_settings.
func (a *App) SaveParserSettingsAsync() {
	cfg := parserSettings{
		UseChinaMirror:     a.UseChinaMirror.Peek(),
		CustomParserCmd:    strings.TrimSpace(a.CustomParserCmd.Peek()),
		PreferredEngineIdx: a.ImportEngineIdx.Peek(),
	}
	st := a.Store()
	go func() {
		if raw, err := json.Marshal(cfg); err == nil {
			_ = st.SetSetting(context.Background(), parserSettingsKey, string(raw))
		}
	}()
}

// OpenSearch opens the global Ctrl/Cmd+K search dialog.
func (a *App) OpenSearch() {
	a.SearchOpen.Set(true)
	if q := strings.TrimSpace(a.SearchQuery.Peek()); q != "" {
		a.runSearchAsync(a.ActiveCourseID.Peek(), q, a.SearchAllCourses.Peek())
	}
}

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
				a.ErrorMessage.Set("加载课程节点失败：" + err.Error())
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
		a.NewCourseError.Set("请输入课程名称")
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
				a.ErrorMessage.Set("创建课程失败：" + err.Error())
			})
			return
		}

		rootID := "node_" + randomHex(6)
		rootSummary := desc
		if rootSummary == "" {
			rootSummary = "课程总纲，等待导入教材或手动补充讲义。"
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
				a.ErrorMessage.Set("创建课程根节点失败：" + err.Error())
			})
			return
		}

		courses, err := st.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set("刷新课程列表失败：" + err.Error())
			})
			return
		}
		nodes, err := st.ListNodes(ctx, courseID)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set("加载新课程节点失败：" + err.Error())
			})
			return
		}

		a.Post(func() {
			a.Courses.Set(courses)
			a.ActiveCourseID.Set(courseID)
			a.Nodes.Set(nodes)
			a.ActiveNodeID.Set(rootID)
			a.StatusMessage.Set("已创建课程：" + title)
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
				a.ErrorMessage.Set("删除确认弹窗失败：" + err.Error())
			})
			return
		}
		if !confirmed {
			return
		}

		ctx := context.Background()
		if err := st.DeleteCourse(ctx, course.ID); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set("删除课程失败：" + err.Error())
			})
			return
		}

		courses, err := st.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set("刷新课程列表失败：" + err.Error())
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
			a.StatusMessage.Set("已删除课程：" + course.Title)
			a.ErrorMessage.Set("")
		})
	}()
}

// ChooseDataDir opens a directory picker in a goroutine, migrates data, reopens SQLite, and refreshes UI state.
func (a *App) ChooseDataDir() {
	if a.cfgMgr == nil {
		a.ErrorMessage.Set("当前实例未配置数据目录管理器")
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
				a.ErrorMessage.Set("选择数据目录失败：" + err.Error())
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
			if reopened, err := store.Open(context.Background(), currentDir); err == nil {
				a.store = reopened
			}
			a.mu.Unlock()
			a.Post(func() {
				a.ErrorMessage.Set("切换数据目录失败：" + switchErr.Error())
			})
			return
		}

		ctx := context.Background()
		newStore, openErr := store.Open(ctx, newDir)
		if openErr != nil {
			a.mu.Unlock()
			a.Post(func() {
				a.ErrorMessage.Set("打开新数据目录数据库失败：" + openErr.Error())
			})
			return
		}
		_, _ = newStore.EnsureBuiltinSeed(ctx)
		a.store = newStore
		a.runtimeMgr = runtimeenv.NewManager(newStore.RuntimeDir())
		if a.aiMgr != nil {
			a.aiMgr.RebindStore(newStore, newStore.RuntimeDir())
		}
		if a.planner != nil {
			a.planner.Store = newStore
		}
		if a.lectureQueue != nil {
			a.lectureQueue.RebindStore(newStore)
		}
		a.mu.Unlock()

		courses, err := newStore.ListCourses(ctx)
		if err != nil {
			a.Post(func() {
				a.ErrorMessage.Set("读取新目录课程失败：" + err.Error())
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
			a.StatusMessage.Set("数据目录已切换至：" + newDir)
			a.ErrorMessage.Set("")
		})
	}()
}

// SelectSearchHit closes the search modal, activates the matched course & node, and opens Study view.
func (a *App) SelectSearchHit(hit model.SearchHit) {
	a.SearchOpen.Set(false)
	a.ViewMode.Set(ViewModeStudy)
	if hit.CourseID == a.ActiveCourseID.Peek() {
		a.SelectNode(hit.NodeID)
		a.StatusMessage.Set("已定位节点：" + cleanDisplayTitle(hit.Title))
		return
	}
	a.SelectCourse(hit.CourseID, hit.NodeID)
	a.StatusMessage.Set("已切换并定位节点：" + cleanDisplayTitle(hit.Title))
}

func (a *App) runSearchAsync(activeCourseID, query string, allCourses bool) {
	seq := a.searchSeq.Add(1)
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		a.SearchBusy.Set(false)
		a.SearchHits.Set(nil)
		return
	}

	a.SearchBusy.Set(true)
	scopeCourseID := activeCourseID
	if allCourses {
		scopeCourseID = ""
	}
	st := a.Store()

	go func() {
		hits, err := st.SearchNodes(context.Background(), scopeCourseID, trimmed, 30)
		a.Post(func() {
			if a.searchSeq.Load() != seq {
				return
			}
			a.SearchBusy.Set(false)
			if err != nil {
				a.ErrorMessage.Set("全文检索失败：" + err.Error())
				return
			}
			a.SearchHits.Set(hits)
		})
	}()
}

func pickDefaultNodeID(nodes []model.Node) string {
	for _, n := range nodes {
		if n.Kind == model.NodeKindRoot {
			return n.ID
		}
	}
	if len(nodes) > 0 {
		return nodes[0].ID
	}
	return ""
}

func hasNodeID(nodes []model.Node, id string) bool {
	for _, n := range nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

func coursesEqual(a, b []model.Course) bool {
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

func nodesEqual(a, b []model.Node) bool {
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

func searchHitsEqual(a, b []model.SearchHit) bool {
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

func stringsEqual(a, b []string) bool {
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

func fileStatusesEqual(a, b []importer.FileStatus) bool {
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

func boolMapEqual(a, b map[string]bool) bool {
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

func intMapEqual(a, b map[string]int) bool {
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

func messagesEqual(a, b []model.Message) bool {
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

func quickAsksEqual(a, b []model.QuickAsk) bool {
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

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", os.Getpid())
	}
	return hex.EncodeToString(buf)
}

func sameCleanPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func nodeKindLabel(kind model.NodeKind) string {
	switch kind {
	case model.NodeKindRoot:
		return "总纲"
	case model.NodeKindChapter:
		return "章"
	case model.NodeKindSection:
		return "节"
	case model.NodeKindFork:
		return "分支"
	default:
		return string(kind)
	}
}

func learnStatusLabel(st model.LearnStatus) string {
	switch st {
	case model.LearnStatusMastered:
		return "已掌握"
	case model.LearnStatusLearning:
		return "学习中"
	default:
		return "待学习"
	}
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
