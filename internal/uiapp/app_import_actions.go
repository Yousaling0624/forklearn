package uiapp

import (
	"context"
	"errors"
	"strings"
	"sync"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"
)

func (a *App) CancelImportOrRescan() {
	a.importCancelMu.Lock()
	cancel := a.importCancel
	a.importCancelMu.Unlock()
	if cancel != nil {
		a.ImportStatusText.Set(i18n.T("正在取消扫描/导入…"))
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
	a.ImportStatusText.Set(i18n.T("正在准备导入任务…"))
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
			statusText := humanProgressStatus(p, i18n.T("导入"))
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
					a.ImportStatusText.Set(i18n.T("已取消导入"))
					return
				}
				a.ImportBannerVisible.Set(false)
				summary := errorSummaryFor(err.Error(), i18n.T("导入失败"))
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
				a.setErrorDetail(i18n.Tf("%d 份文件未能解析", failed), rescanFailureHint(fileDetails, failed == len(res.Files)), fileDetails, rawLog)
			}
			if listErr == nil {
				a.Courses.Set(courses)
			}
			a.ActiveCourseID.Set(res.Course.ID)
			if nodesErr == nil {
				a.Nodes.Set(nodes)
				activeID := pickDefaultNodeID(nodes)
				if len(res.CreatedNodes) > 0 {
					activeID = res.CreatedNodes[0].ID
				}
				a.ActiveNodeID.Set(activeID)
				a.applyDefaultCollapse(nodes, activeID)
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
		a.ErrorMessage.Set(i18n.T("请先选择一门课程"))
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
		a.ImportStatusText.Set(i18n.T("正在重解析未解析的文件…"))
	} else {
		a.ImportStatusText.Set(i18n.T("正在重新扫描并解析课程原始文件…"))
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
			statusText := humanProgressStatus(p, i18n.T("重新扫描"))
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
					a.ImportStatusText.Set(i18n.T("已取消扫描"))
					return
				}
				a.ImportBannerVisible.Set(false)
				summary := errorSummaryFor(err.Error(), i18n.T("重新扫描失败"))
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
			summary := i18n.Tf("已重新扫描 %d 份文件 · 成功 %d 份", res.TotalFiles, res.SuccessCount)
			if res.FallbackCount > 0 {
				summary += i18n.Tf(" · 仍有 %d 份未能解析", res.FallbackCount)
			}
			failed, fileDetails := buildFileErrorDetails(res.Files)
			if failed == 0 && res.FallbackCount > 0 {
				failed = res.FallbackCount
			}
			if failed > 0 {
				a.ImportBannerVisible.Set(false)
				hint := rescanFailureHint(fileDetails, res.SuccessCount == 0)
				a.setErrorDetail(i18n.Tf("%d 份文件未能解析", failed), hint, fileDetails, rawLog)
			}
			a.ImportStatusText.Set(summary)
			a.ImportFilesStatus.Set(res.Files)
			a.StatusMessage.Set(summary)
			if nodesErr == nil {
				a.Nodes.Set(nodes)
				activeID := a.ActiveNodeID.Peek()
				if req.OnlyNodeID != "" {
					activeID = req.OnlyNodeID
					a.ActiveNodeID.Set(activeID)
				} else if res.UpdatedNodeID != "" {
					activeID = res.UpdatedNodeID
					a.ActiveNodeID.Set(activeID)
				}
				a.applyDefaultCollapse(nodes, activeID)
			}
			a.RefreshLectureProgressAsync(res.Course.ID)
		})
	}()
}
