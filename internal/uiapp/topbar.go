package uiapp

import (
	"forklearn/internal/ai"
	"forklearn/internal/i18n"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	topBarStyle = s.Of(
		s.Width(s.Fill),
		s.Height(56),
		s.PaddingX(16),
		s.Gap(8),
		s.Align(s.Center),
		s.Background(macToolbarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(macSeparator),
	)
	brandMarkStyle = s.Of(
		s.Width(24),
		s.Height(24),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(macPrimaryBg),
		s.NoShrink(true),
	)
	brandStyle = s.Of(
		s.FontSize(15),
		s.FontWeight(s.Semibold),
		s.TextColor(macTextPrimary),
		s.NoShrink(true),
	)
	courseMenuBtnStyle = s.Of(
		btnTextStyle,
		s.TextColor(macTextPrimary),
		s.MaxWidth(260),
	)
	searchTriggerBtnStyle = s.Of(
		btnSecondaryStyle,
		s.TextColor(macTextSecondary),
		s.FontWeight(s.Weight(400)),
	)
	engineMenuBtnStyle = s.Of(
		btnTextStyle,
		s.MaxWidth(210),
	)
)

func (a *App) renderTopBar() {
	ui.Row().Style(topBarStyle).Children(func() {
		// Left: Brand mark + Course switcher + Quick New/Import.
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Box().Style(brandMarkStyle).Children(func() {
				ui.Text("✦").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(macPrimaryText))
			})
			ui.Text("ForkLearn").Style(brandStyle)
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.Background(macSeparator))

		ui.Button(func() string {
			c := a.ActiveCourse.Get()
			if c.ID == "" {
				return i18n.T("暂无课程 ▾")
			}
			return c.Title + " ▾"
		}).Label(i18n.T("切换课程")).Style(courseMenuBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
			courses := a.Courses.Get()
			activeID := a.ActiveCourseID.Get()
			if len(courses) == 0 {
				m.Item(i18n.T("暂无课程")).Disabled(true)
			} else {
				for _, course := range courses {
					c := course
					m.Item(c.Title).
						Checked(c.ID == activeID).
						OnClick(func() {
							a.SelectCourse(c.ID, "")
						})
				}
			}
			m.Separator()
			failedCnt := countFailedCourseNodes(a.Nodes.Get())
			m.Item(i18n.Tf("一键重解析失败文件 (%d)", failedCnt)).
				Disabled(activeID == "" || a.ImportBusy.Get() || failedCnt == 0).
				OnClick(func() {
					a.RescanActiveCourseRawFiles(true)
				})
			m.Item(i18n.T("重新扫描全部课程资料")).
				Disabled(activeID == "" || a.ImportBusy.Get()).
				OnClick(func() {
					a.RescanActiveCourseRawFiles(false)
				})
			m.Item(i18n.T("导入资料…")).OnClick(func() {
				a.OpenImportModal()
			})
			m.Item(i18n.T("新建课程…")).OnClick(func() {
				a.OpenNewCourseModal()
			})
			m.Item(i18n.T("删除当前课程…")).
				Danger().
				Disabled(activeID == "").
				OnClick(func() {
					a.ConfirmDeleteActiveCourse()
				})
		})

		ui.Button(i18n.T("+ 新建")).Label(i18n.T("新建课程")).Style(ghostBtnStyle).OnClick(func() {
			a.OpenNewCourseModal()
		})

		ui.Button(i18n.T("导入资料")).Style(ghostBtnStyle).OnClick(func() {
			a.OpenImportModal()
		})

		ui.Box().Style(s.Grow(1))

		// Center: View mode segmented switch (Tree Topology / Immersive Split Study).
		ui.Segmented(a.ViewMode, i18n.T("学习树拓扑"), i18n.T("沉浸分屏研读")).Label(i18n.T("视图模式"))

		ui.Box().Style(s.Grow(1))

		// Right: Spotlight search pill, AI engine pill, Settings.
		searchLabel := i18n.Tf("搜索  %s", ui.ShortcutText(ui.Cmd, ui.KeyK))
		ui.Button(searchLabel).Label(i18n.T("全局搜索")).Style(searchTriggerBtnStyle).OnClick(func() {
			a.OpenSearch()
		})

		ui.Button(func() string {
			lbl := a.ActiveEngineLabel.Get()
			if lbl == "" {
				lbl = i18n.T("离线检索模式")
			}
			return "● " + lbl + " ▾"
		}).Label(i18n.T("切换 AI 引擎")).Style(engineMenuBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
			sel := a.ActiveEngineSel.Get()
			m.Item(i18n.T("自动选择最佳引擎")).
				Checked(sel.Kind == ai.SelectionAuto || sel.Kind == "").
				OnClick(func() {
					a.SelectActiveEngine(ai.EngineSelection{Kind: ai.SelectionAuto})
				})
			clis := a.CLIStatuses.Get()
			if len(clis) > 0 {
				m.Separator()
				for _, cli := range clis {
					c := cli
					statusSuffix := cliEngineMenuSuffix(c)
					m.Item(c.Name + statusSuffix).
						Checked(sel.Kind == ai.SelectionCLI && sel.CLI == c.Kind).
						Disabled(!c.Installed).
						OnClick(func() {
							a.SelectActiveEngine(ai.EngineSelection{
								Kind: ai.SelectionCLI,
								CLI:  c.Kind,
							})
						})
				}
			}

			provs := a.AIProviders.Get()
			if len(provs) > 0 {
				m.Separator()
				for _, prov := range provs {
					p := prov
					models := ai.ParseProviderModels(p.ModelsJSON)
					if len(models) == 0 {
						m.Item(i18n.Tf("%s（无模型）", p.Name)).Disabled(true)
						continue
					}
					for _, mod := range models {
						modelID := mod
						m.Item(p.Name + " · " + modelID).
							Checked(sel.Kind == ai.SelectionProvider && sel.ProviderID == p.ID && sel.Model == modelID).
							OnClick(func() {
								a.SelectActiveEngine(ai.EngineSelection{
									Kind:       ai.SelectionProvider,
									ProviderID: p.ID,
									Model:      modelID,
								})
							})
					}
				}
			}

			m.Separator()
			m.Item(i18n.T("仅用离线检索（不调用 AI）")).
				Checked(sel.Kind == ai.SelectionOffline).
				OnClick(func() {
					a.SelectActiveEngine(ai.EngineSelection{Kind: ai.SelectionOffline})
				})
			m.Separator()
			m.Item(i18n.T("重新扫描本地引擎")).OnClick(func() {
				a.RescanAIEnginesAsync()
			})
			m.Item(i18n.T("配置本地 CLI 引擎…")).OnClick(func() {
				a.OpenSettingsModalTab(1)
			})
			m.Item(i18n.T("配置自定义模型源…")).OnClick(func() {
				a.OpenSettingsModalTab(2)
			})
		})

		ui.Button(i18n.T("设置")).Style(ghostBtnStyle).OnClick(func() {
			a.OpenSettingsModal()
		})
	})
}

// cliEngineMenuSuffix uses the same status wording as the settings CLI list
// ("已登录" / "未登录" / "未安装") so the engine menu and settings never disagree.
func cliEngineMenuSuffix(c ai.CLIStatus) string {
	switch {
	case !c.Installed:
		return i18n.T("（未安装）")
	case c.LoggedIn:
		return i18n.T("（已登录）")
	default:
		return i18n.T("（未登录）")
	}
}
