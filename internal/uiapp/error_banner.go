package uiapp

import (
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// uiErrorFile is one humanized entry in the expanded error details panel.
type uiErrorFile struct {
	FileName string
	Hint     string
	Raw      string
}

func (a *App) hasErrorDetails() bool {
	summary := a.ErrorMessage.Get()
	if summary == "" || a.ErrorDetailFor.Get() != summary {
		return false
	}
	return a.ErrorHint.Get() != "" || len(a.ErrorFiles.Get()) > 0 || strings.TrimSpace(a.ErrorRawLog.Get()) != ""
}

func (a *App) clearError() {
	a.ErrorDetailOpen.Set(false)
	a.ErrorRawOpen.Set(false)
	a.ErrorDetailFor.Set("")
	a.ErrorHint.Set("")
	a.ErrorFiles.Set(nil)
	a.ErrorRawLog.Set("")
	a.ErrorMessage.Set("")
}

func (a *App) setErrorDetail(summary, hint string, files []uiErrorFile, rawLog string) {
	a.ErrorDetailOpen.Set(false)
	a.ErrorRawOpen.Set(false)
	a.ErrorDetailFor.Set(summary)
	a.ErrorHint.Set(hint)
	a.ErrorFiles.Set(files)
	a.ErrorRawLog.Set(rawLog)
	a.ErrorMessage.Set(summary)
}

func (a *App) renderErrorDetails() {
	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.MaxHeight(320),
	).Children(func() {
		ui.Column().Style(errorDetailPanelStyle).Children(func() {
			ui.Show(func() bool {
				return a.ErrorHint.Get() != ""
			}, func() {
				ui.Text(a.ErrorHint).Style(
					s.FontSize(12),
					s.TextColor(macTextSecondary),
					s.LineHeight(1.6),
					s.Width(s.Fill),
				)
			})

			ui.Show(func() bool {
				return len(a.ErrorFiles.Get()) > 0
			}, func() {
				groups := groupFileErrors(a.ErrorFiles.Peek())
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					if len(groups) == 1 {
						// All files failed for the same reason (already shown above): list file names once.
						ui.Text(func() string {
							return i18n.Tf("涉及 %d 份文件：%s", len(groups[0].Files), strings.Join(groups[0].Files, i18n.T("、")))
						}).Style(
							s.FontSize(12),
							s.TextColor(macTextSecondary),
							s.LineHeight(1.6),
							s.Width(s.Fill),
						)
						return
					}
					ui.For(a.ErrorFiles, func(f uiErrorFile) string { return f.FileName + ":" + f.Hint }, func(f uiErrorFile) {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
							ui.Box().Style(errorFileMarkerStyle)
							ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(f.FileName).Style(
									s.FontSize(12),
									s.FontWeight(s.Semibold),
									s.TextColor(macTextPrimary),
									s.SingleLine(true),
								)
								ui.Text(f.Hint).Style(
									s.FontSize(12),
									s.TextColor(macTextSecondary),
									s.LineHeight(1.5),
									s.Wrap(true),
								)
							})
						})
					})
				})
			})

			ui.Show(func() bool {
				return strings.TrimSpace(a.ErrorRawLog.Get()) != ""
			}, func() {
				ui.Collapsible(i18n.T("原始日志"), a.ErrorRawOpen, func() {
					ui.Text(a.ErrorRawLog).Style(
						s.FontSize(11),
						s.TextColor(macTextTertiary),
						s.LineHeight(1.55),
						s.Width(s.Fill),
						s.Wrap(true),
					)
				})
			})
		})
	})
}

// humanizeImportError translates raw importer / engine errors into plain-language hints.
func humanizeImportError(raw string) string {
	return importer.HumanizeParseError(raw)
}

// isMinerUServiceNotRunning reports whether raw indicates the local MinerU service is stopped.
func isMinerUServiceNotRunning(raw string) bool {
	return importer.IsMinerUServiceNotRunning(raw)
}

// errorNeedsMinerUServerStart reports whether the current error can be fixed by starting
// the local MinerU service from within the app.
func (a *App) errorNeedsMinerUServerStart() bool {
	if a.MinerUServerBusy.Get() {
		return true
	}
	for _, f := range a.ErrorFiles.Get() {
		if isMinerUServiceNotRunning(f.Raw) || isMinerUServiceNotRunning(f.Hint) {
			return true
		}
	}
	if isMinerUServiceNotRunning(a.ErrorHint.Get()) || isMinerUServiceNotRunning(a.ErrorRawLog.Get()) {
		return true
	}
	return false
}

// fileHintGroups groups failed files by their humanized hint, preserving order.
type fileHintGroup struct {
	Hint  string
	Files []string
}

func groupFileErrors(files []uiErrorFile) []fileHintGroup {
	var groups []fileHintGroup
	idx := map[string]int{}
	for _, f := range files {
		i, ok := idx[f.Hint]
		if !ok {
			i = len(groups)
			idx[f.Hint] = i
			groups = append(groups, fileHintGroup{Hint: f.Hint})
		}
		groups[i].Files = append(groups[i].Files, f.FileName)
	}
	return groups
}

// rescanFailureHint picks the top-level hint shown for a rescan/import that left failed files.
func rescanFailureHint(files []uiErrorFile, allFailed bool) string {
	groups := groupFileErrors(files)
	if len(groups) == 0 {
		if allFailed {
			return i18n.T("所有文件都未能解析，原文件已保留。可展开「原始日志」查看原因后重试。")
		}
		return i18n.T("部分文件未能解析，原文件已保留。可重试解析，或展开「原始日志」查看原因。")
	}
	for _, g := range groups {
		if isMinerUServiceNotRunning(g.Hint) {
			return g.Hint
		}
	}
	if len(groups) == 1 {
		if allFailed {
			return i18n.Tf("所有文件都未能解析：%s", groups[0].Hint)
		}
		return i18n.Tf("部分文件未能解析：%s", groups[0].Hint)
	}
	if allFailed {
		return i18n.T("所有文件都未能解析，不同文件的原因见下方列表。请按提示处理后重试。")
	}
	return i18n.T("部分文件未能解析，原因见下方列表。可按提示处理后重试。")
}

func containsAnyText(s string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

// isPlainUserError reports validation-style errors that are already written
// for the user and need no raw-log detail.
func isPlainUserError(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	return containsAnyText(trimmed,
		"请至少选择", "请先选择", "不能为空", "没有解析失败", "没有可重新扫描",
		"当前已有导入任务", "当前课程没有", "未在课程", "未指定要", "未找到目标节点",
		"仅支持在分支", "未找到对应", "仅支持删除", "当前实例未配置", "当前为离线模式",
	)
}

// errorSummaryFor picks the one-line top summary for a hard failure.
func errorSummaryFor(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if isPlainUserError(trimmed) && trimmed != "" {
		return trimmed
	}
	return fallback
}

// buildFileErrorDetails converts failed file statuses into humanized detail rows.
func buildFileErrorDetails(files []importer.FileStatus) (int, []uiErrorFile) {
	failed := 0
	var out []uiErrorFile
	for _, f := range files {
		isFailed := f.Fallback || f.Status == "fallback" || f.Status == "failed" || (f.Status != "done" && strings.TrimSpace(f.Error) != "")
		if !isFailed {
			continue
		}
		failed++
		out = append(out, uiErrorFile{
			FileName: f.FileName,
			Hint:     humanizeImportError(f.Error),
			Raw:      f.Error,
		})
	}
	return failed, out
}

// humanProgressStatus turns raw progress log lines into a short readable status.
func humanProgressStatus(p importer.ImportProgress, verb string) string {
	name := strings.TrimSpace(p.CurrentFile)
	line := p.LogLine
	switch {
	case name != "" && (strings.Contains(line, "解析失败") || strings.Contains(line, "仍失败")):
		return i18n.Tf("%s 解析失败，已保留原文件", name)
	case name != "" && strings.Contains(line, "归档失败"):
		return i18n.Tf("%s 归档失败，已保留原文件", name)
	}
	if name != "" {
		if p.TotalFiles > 0 {
			return i18n.Tf("正在%s (%d/%d) %s", verb, p.DoneFiles, p.TotalFiles, name)
		}
		return i18n.Tf("正在%s %s", verb, name)
	}
	if p.TotalFiles > 0 {
		return i18n.Tf("正在%s (%d/%d)", verb, p.DoneFiles, p.TotalFiles)
	}
	return i18n.Tf("正在%s…", verb)
}

func appendRawLog(lines []string, line string) []string {
	if trimmed := strings.TrimSpace(line); trimmed != "" {
		return append(lines, trimmed)
	}
	return lines
}

func joinRawLog(lines []string, extraErr string) string {
	all := append([]string(nil), lines...)
	if e := strings.TrimSpace(extraErr); e != "" {
		found := false
		for _, l := range all {
			if strings.Contains(l, e) {
				found = true
				break
			}
		}
		if !found {
			all = append(all, i18n.Tf("错误：%s", e))
		}
	}
	return strings.Join(all, "\n")
}

var (
	errorBannerWrapStyle = s.Of(
		s.Width(s.Fill),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
	errorBannerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Align(s.Center),
	)
	errorMarkerStyle = s.Of(
		s.Width(3),
		s.Height(14),
		s.Radius(2),
		s.Background(macFallbackDot),
		s.NoShrink(true),
	)
	errorFileMarkerStyle = s.Of(
		s.Width(5),
		s.Height(5),
		s.Radius(3),
		s.Background(macFallbackDot),
		s.NoShrink(true),
		s.MarginTop(6),
	)
	errorDetailPanelStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(32),
		s.PaddingBottom(16),
		s.PaddingTop(4),
		s.Gap(8),
	)
)
