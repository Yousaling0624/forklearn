package uiapp

import (
	"forklearn/internal/ai"
	"forklearn/internal/curriculum"
	"forklearn/internal/i18n"
	"forklearn/internal/importer"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"
	"forklearn/internal/tree"

	"github.com/egoist/mygo/ui"
)

type appCoreState struct {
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
	WindowMaximized *ui.Signal[bool]
	// WindowControlsAttached becomes true once AttachWindow or
	// SetWindowControls provides window controls, so the top bar renders the
	// custom minimize / maximize-restore / close buttons even when the
	// controls are attached after the view has already mounted.
	WindowControlsAttached *ui.Signal[bool]

	WebServerRunning *ui.Signal[bool]
	WebServerPort    *ui.Signal[string]
	WebServerURL     *ui.Signal[string]
	WebServerError   *ui.Signal[string]
	WebPopoverOpen   *ui.Signal[bool]

	ActiveCourse *ui.Memo[model.Course]
	ActiveNode   *ui.Memo[model.Node]
}

// In-app confirmation modal and lightweight form/search modal state.
type appModalState struct {
	ConfirmOpen    *ui.Signal[bool]
	ConfirmTitle   *ui.Signal[string]
	ConfirmBody    *ui.Signal[string]
	ConfirmOKLabel *ui.Signal[string]
	ConfirmDanger  *ui.Signal[bool]
	confirmAction  func()

	NewCourseOpen  *ui.Signal[bool]
	NewCourseTitle *ui.Signal[string]
	NewCourseDesc  *ui.Signal[string]
	NewCourseError *ui.Signal[string]

	SearchOpen       *ui.Signal[bool]
	SearchQuery      *ui.Signal[string]
	SearchAllCourses *ui.Signal[bool]
	SearchHits       *ui.Signal[[]model.SearchHit]
	SearchBusy       *ui.Signal[bool]
}

// Import modal and background import/rescan progress state.
type appImportState struct {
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
}

// Settings modal and parser/tool installer state.
type appSettingsState struct {
	SettingsOpen        *ui.Signal[bool]
	SettingsTab         *ui.Signal[int]
	SettingsDetailsOpen map[string]*ui.Signal[bool]
	Language            *ui.Signal[string]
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
}

// AI engine selection, local CLI installation, and custom provider form state.
type appAIState struct {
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
}

// Outline planner and streaming lecture state.
type appCurriculumState struct {
	LectureProgress   *ui.Signal[curriculum.ProgressSnapshot]
	LectureBannerDone *ui.Signal[bool]
	OutlinePlanning   *ui.Signal[bool]
	StreamingNodeID   *ui.Signal[string]
	StreamingPreview  *ui.Signal[string]
	StreamingDone     *ui.Signal[bool]
}

// Learning tree canvas and Fork branch workspace state.
type appTreeForkState struct {
	TreeCollapsed        *ui.Signal[map[string]bool]
	OutlineCollapsed     *ui.Signal[map[string]bool]
	TreeOrientation      *ui.Signal[tree.TreeOrientation]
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

	// 3D exploration mode: orbit camera goal signals, hover/detail card anchor, and view state.
	Tree3DMode          *ui.Signal[bool]
	Tree3DYaw           *ui.Signal[float32]
	Tree3DPitch         *ui.Signal[float32]
	Tree3DDist          *ui.Signal[float32]
	Tree3DTargetX       *ui.Signal[float32]
	Tree3DTargetY       *ui.Signal[float32]
	Tree3DTargetZ       *ui.Signal[float32]
	Tree3DOrbit         *ui.Signal[bool]
	Tree3DDetailID      *ui.Signal[string]
	Tree3DCardAnchorOn  *ui.Signal[bool]
	Tree3DCardAnchorX   *ui.Signal[float32]
	Tree3DCardAnchorTop *ui.Signal[float32]
	Tree3DCardAnchorBot *ui.Signal[float32]
	tree3D              tree3DViewState
}

// QuickAsk annotations, streaming answers, and right-panel selection state.
type appQuickAskState struct {
	QuickAsks              *ui.Signal[[]model.QuickAsk]
	QuickAskDraft          *ui.Signal[string]
	QuickAskInputFocusSeq  *ui.Signal[int]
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

	// M6 bubble UX: compact floating selection action pill and read-only answer bubble.
	SelectionPillOpen *ui.Signal[bool]
	SelectionAnchorX  *ui.Signal[float32]
	SelectionAnchorY  *ui.Signal[float32]
	AnswerBubbleOpen  *ui.Signal[bool]
	AnswerBubbleQAID  *ui.Signal[string]
	AnswerAnchorX     *ui.Signal[float32]
	AnswerAnchorY     *ui.Signal[float32]
}

// Exercise extraction, grading, batch generation, and manual-entry state.
type appQuizState struct {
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
}

type appStateInit struct {
	courses            []model.Course
	activeCourseID     string
	nodes              []model.Node
	activeNodeID       string
	dataDir            string
	exerciseCounts     map[string]int
	quickAsks          []model.QuickAsk
	exercises          []model.Exercise
	savedSettings      parserSettings
	runtimeMgr         *runtimeenv.Manager
	initialCLIs        []ai.CLIStatus
	initialProviders   []model.AIProvider
	initialEngineSel   ai.EngineSelection
	initialEngineLabel string
	initialLectureProg curriculum.ProgressSnapshot
	language           string
}

func (a *App) initState(in appStateInit) {
	defaultCollapsed := tree.DefaultCollapsedChapters(in.nodes)
	a.appCoreState = appCoreState{
		Courses:                ui.NewSignalFunc(in.courses, coursesEqual),
		ActiveCourseID:         ui.NewSignal(in.activeCourseID),
		Nodes:                  ui.NewSignalFunc(in.nodes, nodesEqual),
		ActiveNodeID:           ui.NewSignal(in.activeNodeID),
		ViewMode:               ui.NewSignal(ViewModeTree),
		SidebarWidth:           ui.NewSignal[float32](272),
		DataDir:                ui.NewSignal(in.dataDir),
		StatusMessage:          ui.NewSignal(""),
		ErrorMessage:           ui.NewSignal(""),
		ErrorDetailFor:         ui.NewSignal(""),
		ErrorHint:              ui.NewSignal(""),
		ErrorFiles:             ui.NewSignalFunc([]uiErrorFile(nil), nil),
		ErrorRawLog:            ui.NewSignal(""),
		ErrorDetailOpen:        ui.NewSignal(false),
		ErrorRawOpen:           ui.NewSignal(false),
		FileDragOver:           ui.NewSignal(false),
		LayoutNarrow:           ui.NewSignal(false),
		WindowMaximized:        ui.NewSignal(false),
		WindowControlsAttached: ui.NewSignal(false),
		WebServerRunning:       ui.NewSignal(false),
		WebServerPort:          ui.NewSignal(defaultWebServerPort),
		WebServerURL:           ui.NewSignal(""),
		WebServerError:         ui.NewSignal(""),
		WebPopoverOpen:         ui.NewSignal(false),
	}
	a.appModalState = appModalState{
		ConfirmOpen:      ui.NewSignal(false),
		ConfirmTitle:     ui.NewSignal(""),
		ConfirmBody:      ui.NewSignal(""),
		ConfirmOKLabel:   ui.NewSignal(i18n.T("确认")),
		ConfirmDanger:    ui.NewSignal(true),
		NewCourseOpen:    ui.NewSignal(false),
		NewCourseTitle:   ui.NewSignal(""),
		NewCourseDesc:    ui.NewSignal(""),
		NewCourseError:   ui.NewSignal(""),
		SearchOpen:       ui.NewSignal(false),
		SearchQuery:      ui.NewSignal(""),
		SearchAllCourses: ui.NewSignal(false),
		SearchHits:       ui.NewSignalFunc([]model.SearchHit(nil), searchHitsEqual),
		SearchBusy:       ui.NewSignal(false),
	}
	a.appImportState = appImportState{
		ImportModalOpen:       ui.NewSignal(false),
		ImportTab:             ui.NewSignal(0),
		ImportSelectedFiles:   ui.NewSignalFunc([]string(nil), stringsEqual),
		ImportEngineIdx:       ui.NewSignal(in.savedSettings.PreferredEngineIdx),
		ImportCreateNewCourse: ui.NewSignal(false),
		ImportNewCourseTitle:  ui.NewSignal(""),
		ImportPasteTitle:      ui.NewSignal(""),
		ImportPasteContent:    ui.NewSignal(""),
		ImportModalError:      ui.NewSignal(""),
		ImportBusy:            ui.NewSignal(false),
		ImportBannerVisible:   ui.NewSignal(false),
		ImportProgressRatio:   ui.NewSignal(0.0),
		ImportStatusText:      ui.NewSignal(""),
		ImportEngineLabel:     ui.NewSignal(""),
		ImportFilesStatus:     ui.NewSignalFunc([]importer.FileStatus(nil), fileStatusesEqual),
	}
	a.appSettingsState = appSettingsState{
		SettingsOpen:     ui.NewSignal(false),
		SettingsTab:      ui.NewSignal(0),
		Language:         ui.NewSignal(in.language),
		UseChinaMirror:   ui.NewSignal(in.savedSettings.UseChinaMirror),
		CustomParserCmd:  ui.NewSignal(in.savedSettings.CustomParserCmd),
		MinerUStatus:     ui.NewSignal(in.runtimeMgr.CheckStatus(runtimeenv.ToolMinerU)),
		MarkItDownStatus: ui.NewSignal(in.runtimeMgr.CheckStatus(runtimeenv.ToolMarkItDown)),
		MinerUServerBusy: ui.NewSignal(false),
		InstallBusy:      ui.NewSignal(false),
		InstallTool:      ui.NewSignal(runtimeenv.ToolMinerU),
		InstallStage:     ui.NewSignal(runtimeenv.StageIdle),
		InstallPercent:   ui.NewSignal(0.0),
		InstallLastLine:  ui.NewSignal(""),
		InstallLogs:      ui.NewSignal(""),
		InstallError:     ui.NewSignal(""),
	}
	a.appAIState = appAIState{
		CLIStatuses:         ui.NewSignalFunc(in.initialCLIs, cliStatusesEqual),
		AIProviders:         ui.NewSignalFunc(in.initialProviders, aiProvidersEqual),
		ActiveEngineSel:     ui.NewSignal(in.initialEngineSel),
		ActiveEngineLabel:   ui.NewSignal(in.initialEngineLabel),
		NodeEnv:             ui.NewSignal(runtimeenv.NodeEnvStatus{}),
		NodeGuideOpen:       ui.NewSignal(false),
		NodeGuideTargetCLI:  ui.NewSignal(""),
		CLIInstallBusy:      ui.NewSignal(false),
		CLIInstallTarget:    ui.NewSignal(""),
		CLIInstallPercent:   ui.NewSignal(0.0),
		CLIInstallLastLine:  ui.NewSignal(""),
		CLIInstallLogs:      ui.NewSignal(""),
		ProviderEditingID:   ui.NewSignal(""),
		ProviderFormName:    ui.NewSignal(""),
		ProviderFormBaseURL: ui.NewSignal(""),
		ProviderFormAPIKey:  ui.NewSignal(""),
		ProviderFormModels:  ui.NewSignalFunc([]string(nil), stringsEqual),
		ProviderManualModel: ui.NewSignal(""),
		ProviderFormBusy:    ui.NewSignal(false),
		ProviderFormStatus:  ui.NewSignal(""),
		ProviderFormError:   ui.NewSignal(""),
	}
	a.appCurriculumState = appCurriculumState{
		LectureProgress:   ui.NewSignal(in.initialLectureProg),
		LectureBannerDone: ui.NewSignal(false),
		OutlinePlanning:   ui.NewSignal(false),
		StreamingNodeID:   ui.NewSignal(""),
		StreamingPreview:  ui.NewSignal(""),
		StreamingDone:     ui.NewSignal(true),
	}
	a.appTreeForkState = appTreeForkState{
		TreeCollapsed:        ui.NewSignalFunc(cloneBoolMap(defaultCollapsed), boolMapEqual),
		OutlineCollapsed:     ui.NewSignalFunc(cloneBoolMap(defaultCollapsed), boolMapEqual),
		TreeOrientation:      ui.NewSignal(tree.OrientationHorizontal),
		TreePanX:             ui.NewSignal[float32](0),
		TreePanY:             ui.NewSignal[float32](0),
		TreeZoom:             ui.NewSignal[float32](1.0),
		TreeHoverNodeID:      ui.NewSignal(""),
		TreeHoverX:           ui.NewSignal[float32](0),
		TreeHoverY:           ui.NewSignal[float32](0),
		ExerciseCounts:       ui.NewSignalFunc(in.exerciseCounts, intMapEqual),
		ForkMessages:         ui.NewSignalFunc([]model.Message(nil), messagesEqual),
		ForkDraft:            ui.NewSignal(""),
		ForkStreaming:        ui.NewSignal(false),
		ForkStreamPreview:    ui.NewSignal(""),
		ForkStreamDone:       ui.NewSignal(true),
		ForkStreamEngine:     ui.NewSignal(""),
		ForkModalOpen:        ui.NewSignal(false),
		ForkModalParentID:    ui.NewSignal(""),
		ForkModalOriginType:  ui.NewSignal("node"),
		ForkModalOriginRefID: ui.NewSignal(""),
		ForkModalTitle:       ui.NewSignal(""),
		ForkModalQuote:       ui.NewSignal(""),
		ForkModalQuestion:    ui.NewSignal(""),
		ForkModalError:       ui.NewSignal(""),
		ForkDrawerOpen:       ui.NewSignal(false),
		ForkDrawerWidth:      ui.NewSignal[float32](280),
		Tree3DMode:           ui.NewSignal(false),
		Tree3DYaw:            ui.NewSignal(float32(tree.DefaultCameraYaw3D)),
		Tree3DPitch:          ui.NewSignal(float32(tree.DefaultCameraPitch3D)),
		Tree3DDist:           ui.NewSignal[float32](1200),
		Tree3DTargetX:        ui.NewSignal[float32](0),
		Tree3DTargetY:        ui.NewSignal[float32](0),
		Tree3DTargetZ:        ui.NewSignal[float32](0),
		Tree3DOrbit:          ui.NewSignal(false),
		Tree3DDetailID:       ui.NewSignal(""),
		Tree3DCardAnchorOn:   ui.NewSignal(false),
		Tree3DCardAnchorX:    ui.NewSignal[float32](0),
		Tree3DCardAnchorTop:  ui.NewSignal[float32](0),
		Tree3DCardAnchorBot:  ui.NewSignal[float32](0),
	}
	a.appQuickAskState = appQuickAskState{
		QuickAsks:              ui.NewSignalFunc(in.quickAsks, quickAsksEqual),
		QuickAskDraft:          ui.NewSignal(""),
		QuickAskInputFocusSeq:  ui.NewSignal(0),
		QuickAskStreaming:      ui.NewSignal(false),
		QuickAskStreamPreview:  ui.NewSignal(""),
		QuickAskStreamDone:     ui.NewSignal(true),
		QuickAskStreamQuestion: ui.NewSignal(""),
		QuickAskStreamQuote:    ui.NewSignal(""),
		QuickAskStreamEngine:   ui.NewSignal(""),
		RightPanelTab:          ui.NewSignal(RightTabQuickAsk),
		RightPanelOpen:         ui.NewSignal(true),
		SelectedQuote:          ui.NewSignal(""),
		SelectedPrefix:         ui.NewSignal(""),
		SelectedSuffix:         ui.NewSignal(""),
		SelectedOccurrence:     ui.NewSignal(1),
		SelectedTargetType:     ui.NewSignal("lesson"),
		SelectedTargetID:       ui.NewSignal(""),
		HighlightedAnchor:      ui.NewSignal(model.QuickAsk{}),
		SelectionPillOpen:      ui.NewSignal(false),
		SelectionAnchorX:       ui.NewSignal[float32](0),
		SelectionAnchorY:       ui.NewSignal[float32](0),
		AnswerBubbleOpen:       ui.NewSignal(false),
		AnswerBubbleQAID:       ui.NewSignal(""),
		AnswerAnchorX:          ui.NewSignal[float32](0),
		AnswerAnchorY:          ui.NewSignal[float32](0),
	}
	a.appQuizState = appQuizState{
		Exercises:            ui.NewSignalFunc(in.exercises, exercisesEqual),
		QuizIncludeSubtree:   ui.NewSignal(false),
		QuizFilterOrigin:     ui.NewSignal(""),
		QuizFilterType:       ui.NewSignal(""),
		QuizFilterStatus:     ui.NewSignal(""),
		QuizBusy:             ui.NewSignal(false),
		QuizBusyText:         ui.NewSignal(""),
		QuizDraftAnswers:     ui.NewSignalFunc(map[string]string{}, stringMapEqual),
		QuizShowAnalysis:     ui.NewSignalFunc(map[string]bool{}, boolMapEqual),
		QuizBatchOpen:        ui.NewSignal(false),
		QuizBatchCount:       ui.NewSignal(3),
		QuizBatchSubtree:     ui.NewSignal(false),
		QuizBatchType:        ui.NewSignal("mixed"),
		QuizBatchDifficulty:  ui.NewSignal("medium"),
		QuizBatchFocus:       ui.NewSignal(""),
		QuizBatchError:       ui.NewSignal(""),
		QuizManualOpen:       ui.NewSignal(false),
		QuizManualOrigin:     ui.NewSignal("manual"),
		QuizManualType:       ui.NewSignal("single_choice"),
		QuizManualDifficulty: ui.NewSignal("medium"),
		QuizManualStem:       ui.NewSignal(""),
		QuizManualOptions:    ui.NewSignal(""),
		QuizManualAnswer:     ui.NewSignal(""),
		QuizManualAnalysis:   ui.NewSignal(""),
		QuizManualError:      ui.NewSignal(""),
	}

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
}
