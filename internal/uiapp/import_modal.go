package uiapp

import (
	"fmt"
	"path/filepath"
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/importer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	importModalStyle = s.Of(
		s.Width(600),
		s.MaxWidth(660),
		s.Padding(24),
		s.Gap(16),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.Background(macSheetBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(modalDialogShadow),
	)
	importBannerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(8),
		s.Background(macSidebarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
	dropOverlayBannerStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(macSelectionBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macAccent),
	)
	importFilePillStyle = s.Of(
		s.PaddingX(8),
		s.PaddingY(4),
		s.Radius(8),
		s.FontSize(12),
		s.TextColor(macTextSecondary),
		s.Background(macControlBg),
	)
	engineChipStyle = s.Of(
		s.Height(28),
		s.PaddingX(12),
		s.PaddingY(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(macTextPrimary),
		s.Background(macControlBg),
		s.BorderWidth(0),
		s.Hover(s.Background(macControlHover)),
	)
)

// renderImportEngineChips renders the parser engine picker as wrapping chips so all
// six options stay visible even in narrow dialogs (a segmented control overflows).
func (a *App) renderImportEngineChips() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
		for i, label := range importEngineLabels {
			idx, text := i, i18n.T(label)
			ui.Button(text).Label(i18n.Tf("解析引擎：%s", text)).Style(
				engineChipStyle,
				s.When(func() bool { return a.ImportEngineIdx.Get() == idx },
					s.Background(macAccent),
					s.TextColor(s.Hex("#FFFFFF")),
				),
			).OnClick(func() {
				a.ImportEngineIdx.Set(idx)
			})
		}
	})
}

var importEngineLabels = []string{
	"智能极速（默认）",
	"AI Agent",
	"纯 Go 内置",
	"MarkItDown",
	"MinerU",
	"自定义命令",
}

func importEngineByIndex(idx int) importer.EnginePreference {
	switch idx {
	case 0:
		return importer.EngineAuto
	case 1:
		return importer.EngineAgent
	case 2:
		return importer.EngineBuiltin
	case 3:
		return importer.EngineMarkItDown
	case 4:
		return importer.EngineMinerU
	case 5:
		return importer.EngineCustom
	default:
		return importer.EngineAuto
	}
}

func (a *App) renderDropHintBanner() {
	ui.Show(func() bool {
		return a.FileDragOver.Get()
	}, func() {
		ui.Row().Style(dropOverlayBannerStyle).Children(func() {
			ui.Text(i18n.T("松开鼠标即可异步导入资料（支持 PDF / PPTX / DOCX / Markdown / TXT，自动按自然序合并）")).
				Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macAccent))
		})
	})
}

func (a *App) renderImportProgressBar() {
	ui.Show(func() bool {
		return a.ImportBannerVisible.Get()
	}, func() {
		ui.Column().Style(importBannerStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(a.ImportStatusText).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1), s.SingleLine(true), s.MinWidth(0))

				ui.Show(func() bool {
					return a.ImportEngineLabel.Get() != ""
				}, func() {
					ui.Text(func() string {
						return i18n.Tf("引擎：%s", a.ImportEngineLabel.Get())
					}).Style(importFilePillStyle)
				})

				ui.Show(func() bool {
					return a.ImportBusy.Get()
				}, func() {
					ui.Button(i18n.T("取消")).Style(dangerBtnStyle).OnClick(func() {
						a.CancelImportOrRescan()
					})
				})

				ui.Show(func() bool {
					return !a.ImportBusy.Get()
				}, func() {
					ui.Button(i18n.T("隐藏")).Style(compactBtnStyle).OnClick(func() {
						a.ImportBannerVisible.Set(false)
					})
				})
			})

			ui.Show(func() bool { return a.ImportBusy.Get() }, func() {
				ui.ProgressBar(a.ImportProgressRatio).Style(s.Width(s.Fill), s.Height(4), s.Radius(2))
			})

			ui.Show(func() bool {
				return a.ImportBusy.Get() && len(a.ImportFilesStatus.Get()) > 0
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					ui.For(a.ImportFilesStatus, func(f importer.FileStatus) string { return f.FileName + ":" + f.Status }, func(f importer.FileStatus) {
						label := fmt.Sprintf("✓ %s", f.FileName)
						if f.Fallback {
							label = fmt.Sprintf("⚠ %s", f.FileName)
						}
						ui.Text(label).Style(importFilePillStyle)
					})
				})
				ui.Show(func() bool {
					for _, f := range a.ImportFilesStatus.Get() {
						if f.Fallback && strings.TrimSpace(f.Error) != "" {
							return true
						}
					}
					return false
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(errorFileMarkerStyle)
						ui.Text(func() string {
							for _, f := range a.ImportFilesStatus.Get() {
								if f.Fallback && strings.TrimSpace(f.Error) != "" {
									return i18n.Tf("%s 解析失败：%s", f.FileName, humanizeImportError(f.Error))
								}
							}
							return ""
						}).Style(s.FontSize(12), s.TextColor(macTextSecondary), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
					})
				})
			})
		})
	})
}

func (a *App) renderImportModal() {
	ui.Dialog(a.ImportModalOpen, func(panel ui.Element) {
		panel.Style(importModalStyle)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(i18n.T("导入课程资料")).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.Grow(1))
			ui.Segmented(a.ImportTab, i18n.T("多文件导入"), i18n.T("粘贴文本建课")).Label(i18n.T("导入方式"))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.ImportModalOpen.Set(false)
			})
		})

		ui.DynamicOn(a.ImportTab.Get, func(tab int) {
			if tab == 1 {
				a.renderPasteImportTab()
			} else {
				a.renderFileImportTab()
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Checkbox(a.ImportCreateNewCourse, i18n.T("创建为新课程"))
			ui.Show(func() bool {
				return a.ImportCreateNewCourse.Get()
			}, func() {
				ui.TextInput(a.ImportNewCourseTitle).
					Placeholder(i18n.T("输入新课程名称（留空则按首文件名命名）")).
					Style(s.Grow(1))
			})
		})

		ui.Show(func() bool {
			return a.ImportModalError.Get() != ""
		}, func() {
			ui.Text(a.ImportModalError).Style(s.FontSize(12), s.TextColor(macDanger))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() {
				a.ImportModalOpen.Set(false)
			})
			primaryButton(i18n.T("开始导入")).
				Disabled(func() bool { return a.ImportBusy.Get() }).
				OnClick(func() {
					a.SubmitImportModal()
				})
		})
	})
}

func (a *App) renderFileImportTab() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button(i18n.T("选择本地文件…")).Style(topActionBtnStyle).OnClick(func() {
				a.PickImportFiles()
			})
			ui.Text(func() string {
				files := a.ImportSelectedFiles.Get()
				if len(files) == 0 {
					return i18n.T("尚未选择文件")
				}
				return i18n.Tf("已选择 %d 份文件（将按文件名自然序合并）", len(files))
			}).Style(s.FontSize(12), s.TextColor(macTextSecondary), s.Grow(1), s.SingleLine(true))
		})
		ui.Text(i18n.T("支持 PDF、PPTX、PPT、DOCX、DOC、Markdown、TXT；也可以直接把文件拖入主窗口导入。")).
			Style(s.FontSize(11), s.TextColor(macTextTertiary), s.Wrap(true), s.Width(s.Fill))

		ui.Show(func() bool {
			return len(a.ImportSelectedFiles.Get()) > 0
		}, func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(110), s.Radius(8), s.BorderWidth(1), s.BorderColor(macSeparator), s.Background(macSidebarBg), s.Padding(8)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.For(a.ImportSelectedFiles, func(p string) string { return p }, func(p string) {
						ui.Text(filepath.Base(p)).Style(s.FontSize(12))
					})
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(i18n.T("首选解析引擎（Markdown/TXT 始终无损直读）")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			a.renderImportEngineChips()
		})
	})
}

func (a *App) renderPasteImportTab() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("章节或资料标题")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextInput(a.ImportPasteTitle).
				Placeholder(i18n.T("例如：第一章 词法分析大纲")).
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(i18n.T("课程大纲或 Markdown 正文")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
			ui.TextArea(a.ImportPasteContent).
				Placeholder(i18n.T("直接粘贴 Markdown 讲义或 # 章 / ## 节 大纲文本…")).
				Lines(7, 12).
				Style(s.Width(s.Fill))
		})
	})
}

func formatImportSummary(res *importer.ImportResult) string {
	if res == nil {
		return i18n.T("导入完成")
	}
	parts := []string{
		i18n.Tf("已导入 %d 份文件", len(res.Files)),
		i18n.Tf("新增 %d 个节点", len(res.CreatedNodes)),
	}
	if res.FallbackCount > 0 {
		parts = append(parts, i18n.Tf("%d 份未能解析（已保留原文件）", res.FallbackCount))
	}
	return strings.Join(parts, " · ")
}
