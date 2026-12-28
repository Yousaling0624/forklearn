package uiapp

import (
	"strings"

	"forklearn/internal/i18n"
	"forklearn/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	modalPanelStyle = s.Of(
		s.Width(440),
		s.MaxWidth(520),
		s.Padding(24),
		s.Gap(16),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.Background(macSheetBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(modalDialogShadow),
	)
	searchModalStyle = s.Of(
		s.Width(580),
		s.MaxWidth(640),
		s.Padding(0),
		s.Gap(0),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.Background(macSheetBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(modalDialogShadow),
	)
	spotlightHeaderStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
	spotlightFooterStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Align(s.Center),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(macSeparator),
	)
	searchHitRowStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingX(16),
		s.PaddingY(8),
		s.Gap(4),
		s.Radius(8),
		s.Hover(s.Background(macHoverBg)),
	)
)

func (a *App) renderNewCourseModal() {
	ui.Dialog(a.NewCourseOpen, func(panel ui.Element) {
		panel.Style(modalPanelStyle)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("新建课程")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.NewCourseOpen.Set(false)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("课程名称")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextInput(a.NewCourseTitle).
				Placeholder(i18n.T("例如：编译原理精读")).
				OnSubmit(func() {
					a.SubmitNewCourse()
				}).
				AutoFocus().
				Style(s.Width(s.Fill))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			ui.Text(i18n.T("课程简介（可选）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextSecondary))
			ui.TextInput(a.NewCourseDesc).
				Placeholder(i18n.T("简要描述学习目标或参考教材")).
				OnSubmit(func() {
					a.SubmitNewCourse()
				}).
				Style(s.Width(s.Fill))
		})

		ui.Show(func() bool {
			return a.NewCourseError.Get() != ""
		}, func() {
			ui.Text(a.NewCourseError).Style(s.FontSize(12), s.TextColor(macDanger))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Button(i18n.T("取消")).Style(btnSecondaryStyle).OnClick(func() {
				a.NewCourseOpen.Set(false)
			})
			primaryButton(i18n.T("创建课程")).OnClick(func() {
				a.SubmitNewCourse()
			})
		})
	})
}

func (a *App) renderSearchModal() {
	ui.Dialog(a.SearchOpen, func(panel ui.Element) {
		panel.Style(searchModalStyle)

		ui.Column().Style(spotlightHeaderStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("全局搜索")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary), s.Grow(1))
				ui.Checkbox(a.SearchAllCourses, i18n.T("跨全部课程"))
			})

			ui.SearchField(a.SearchQuery).
				Placeholder(i18n.T("搜索节点标题、摘要或讲义正文…")).
				AutoFocus().
				Style(s.Width(s.Fill))
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Height(320)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.PaddingBottom(16), s.Gap(2)).Children(func() {
				ui.Show(func() bool {
					return a.SearchQuery.Get() == ""
				}, func() {
					ui.Text(i18n.T("输入至少 1 个字，即可搜索节点标题、摘要与讲义正文。")).
						Style(s.FontSize(12), s.TextColor(macTextTertiary), s.PaddingX(8), s.PaddingY(14))
				}, func() {
					ui.Show(func() bool {
						return len(a.SearchHits.Get()) > 0
					}, func() {
						ui.For(a.SearchHits, func(h model.SearchHit) string { return h.CourseID + ":" + h.NodeID }, func(h model.SearchHit) {
							hit := h
							ui.Column().Style(searchHitRowStyle).OnClick(func() {
								a.SelectSearchHit(hit)
							}).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.Text(nodeKindLabel(hit.Kind)).Style(
										s.Width(34),
										s.FontSize(11),
										s.FontWeight(s.Medium),
										s.TextColor(macTextTertiary),
										s.NoShrink(true),
									)
									ui.Text(cleanDisplayTitle(hit.Title)).Style(
										s.FontSize(13),
										s.FontWeight(s.Medium),
										s.TextColor(macTextPrimary),
										s.Grow(1),
									)
								})
								if snip := cleanSearchSnippet(hit.Snippet); snip != "" {
									ui.Text(snip).Style(
										s.FontSize(12),
										s.TextColor(macTextSecondary),
										s.PaddingLeft(42),
										s.MaxLines(2),
									)
								}
							})
						})
					}, func() {
						ui.Text(func() string {
							if a.SearchBusy.Get() {
								return i18n.T("正在检索…")
							}
							return i18n.Tf("未找到包含“%s”的节点", a.SearchQuery.Get())
						}).Style(s.FontSize(13), s.TextColor(macTextSecondary), s.PaddingX(8), s.PaddingY(14))
					})
				})
			})
		})

		ui.Row().Style(spotlightFooterStyle).Children(func() {
			ui.Text(i18n.T("点击结果直接定位至讲义阅读器")).Style(s.FontSize(11), s.TextColor(macTextTertiary), s.Grow(1))
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.SearchOpen.Set(false)
			})
		})
	})
}

// cleanSearchSnippet turns a raw Markdown snippet from the search index into a
// single-line plain-text preview.
func cleanSearchSnippet(raw string) string {
	r := strings.NewReplacer(
		"\r", " ",
		"\n", " ",
		"\t", " ",
		"#", " ",
		">", " ",
		"`", "",
		"**", "",
		"[待整理]", "",
	)
	s := r.Replace(raw)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSpace(strings.TrimLeft(s, "·-—:："))
	return s
}
