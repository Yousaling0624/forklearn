package uiapp

import (
	"fmt"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/runtimeenv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	settingsModalStyle = s.Of(
		s.Width(700),
		s.MaxWidth(760),
		s.Height(680),
		s.MaxHeight(740),
		s.Padding(24),
		s.Gap(16),
		s.Radius(8),
		s.Font(uiFontFamily),
		s.Background(macSheetBg),
		s.BorderWidth(1),
		s.BorderColor(macSeparator),
		s.Shadow(modalDialogShadow),
	)
	settingsCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(8),
		s.Radius(8),
		s.Background(macSidebarBg),
	)
	installLogBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Height(120),
		s.Padding(8),
		s.Radius(8),
		s.Background(macCardBg),
	)
	aiScrollAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
		s.PaddingRight(4),
	)
	modelChipStyle = s.Of(
		btnSecondaryStyle,
		s.PaddingX(8),
		s.FontSize(12),
	)
	engineRowStyle = s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(8),
		s.PaddingY(4),
	)
	engineStatusBadgeStyle = s.Of(
		s.Height(24),
		s.PaddingX(8),
		s.Radius(8),
		s.Background(macControlBg),
		s.Align(s.Center),
		s.Gap(8),
		s.NoShrink(true),
	)
	engineDetailPanelStyle = s.Of(
		s.Width(s.Fill),
		s.PaddingTop(4),
		s.PaddingBottom(4),
		s.Gap(4),
	)
	engineDetailTextStyle = s.Of(
		s.FontSize(12),
		s.TextColor(macTextSecondary),
	)
)

func (a *App) settingsDetailsOpen(key string) *ui.Signal[bool] {
	if a.SettingsDetailsOpen == nil {
		a.SettingsDetailsOpen = map[string]*ui.Signal[bool]{}
	}
	sig, ok := a.SettingsDetailsOpen[key]
	if !ok {
		sig = ui.NewSignal(false)
		a.SettingsDetailsOpen[key] = sig
	}
	return sig
}

func settingsStatusBadge(label string, dotColor s.Color) ui.Element {
	return ui.Row().Style(engineStatusBadgeStyle).Children(func() {
		ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(dotColor), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(macTextSecondary), s.SingleLine(true))
	})
}

func settingsDetailLine(label, value string) ui.Element {
	return ui.Text(label + value).Style(engineDetailTextStyle)
}

func (a *App) renderParserEngineRow(key, name, desc string, status *ui.Signal[runtimeenv.ToolStatus], tool runtimeenv.ToolID) {
	ui.Dynamic(func() {
		st := status.Get()
		installed := st.Installed
		btnLabel := i18n.Tf("一键安装 %s", name)
		if installed {
			btnLabel = i18n.Tf("重新安装 %s", name)
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Row().Style(engineRowStyle).Children(func() {
				ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
				if installed {
					settingsStatusBadge(i18n.T("已安装"), macTextPrimary)
				} else {
					settingsStatusBadge(i18n.T("未安装"), macFallbackDot)
				}
				ui.Button(btnLabel).
					Style(compactBtnStyle).
					Disabled(func() bool { return a.InstallBusy.Get() }).
					OnClick(func() {
						a.StartToolInstall(tool)
					})
				ui.Show(func() bool {
					return tool == runtimeenv.ToolMinerU && installed
				}, func() {
					ui.Button(func() string {
						if a.MinerUServerBusy.Get() {
							return i18n.T("正在启动…")
						}
						return i18n.T("启动服务")
					}).Label(i18n.T("启动 MinerU 本地服务")).Style(compactBtnStyle).
						Disabled(func() bool { return a.MinerUServerBusy.Get() }).
						OnClick(func() {
							a.StartMinerUServerAsync()
						})
				})
			})
			ui.Collapsible(i18n.T("路径与版本"), a.settingsDetailsOpen(key), func() {
				ui.Column().Style(engineDetailPanelStyle).Children(func() {
					path := st.ExecutablePath
					if path == "" {
						path = i18n.T("未安装")
					}
					version := st.Version
					if version == "" {
						if installed {
							version = i18n.T("未检测到版本")
						} else {
							version = "—"
						}
					}
					settingsDetailLine(i18n.T("路径："), path)
					settingsDetailLine(i18n.T("版本："), version)
					if desc != "" {
						settingsDetailLine(i18n.T("说明："), desc)
					}
				})
			})
		})
	})
}

func (a *App) renderCLIEngineRow(cli ai.CLIStatus, isActive bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(engineRowStyle).Children(func() {
			ui.Text(cli.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
			switch {
			case isActive:
				settingsStatusBadge(i18n.T("当前"), macAccent)
			case !cli.Installed:
				settingsStatusBadge(i18n.T("未安装"), macTextTertiary)
			case cli.LoggedIn:
				settingsStatusBadge(i18n.T("已登录"), macAccent)
			default:
				settingsStatusBadge(i18n.T("未登录"), macWarning)
			}
			switch {
			case !cli.Installed:
				ui.Button(i18n.T("安装")).
					Label(i18n.Tf("安装 %s", cli.Name)).
					Style(compactBtnStyle).
					Disabled(func() bool { return a.CLIInstallBusy.Get() }).
					OnClick(func() {
						a.StartCLIInstall(cli.Kind)
					})
			case !cli.LoggedIn:
				ui.Button(i18n.T("登录")).
					Label(i18n.Tf("登录 %s", cli.Name)).
					Style(compactBtnStyle).
					OnClick(func() {
						a.LaunchCLITerminalLogin(cli)
					})
			default:
				ui.Button(i18n.T("设为当前")).
					Label(i18n.Tf("激活 %s", cli.Name)).
					Style(compactBtnStyle).
					Disabled(isActive).
					OnClick(func() {
						a.SelectActiveEngine(ai.EngineSelection{
							Kind: ai.SelectionCLI,
							CLI:  cli.Kind,
						})
					})
			}
		})
		ui.Collapsible(i18n.T("路径与版本"), a.settingsDetailsOpen("cli-"+string(cli.Kind)), func() {
			ui.Column().Style(engineDetailPanelStyle).Children(func() {
				path := cli.ExecutablePath
				if path == "" {
					path = i18n.T("未安装")
				}
				version := cli.Version
				if version == "" {
					if cli.Installed {
						version = i18n.T("未检测到版本")
					} else {
						version = "—"
					}
				}
				settingsDetailLine(i18n.T("路径："), path)
				settingsDetailLine(i18n.T("版本："), version)
				if cli.LoginDetail != "" {
					settingsDetailLine(i18n.T("登录状态："), cli.LoginDetail)
				}
			})
		})
	})
}

func (a *App) renderSettingsModal() {
	ui.Dialog(a.SettingsOpen, func(panel ui.Element) {
		panel.Style(settingsModalStyle)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("设置")).Style(s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Segmented(a.SettingsTab, i18n.T("文档解析与存储"), i18n.T("本地 CLI 引擎"), i18n.T("自定义模型源")).Label(i18n.T("设置分类"))
			ui.Box().Style(s.Grow(1))
			ui.Button(i18n.T("刷新状态")).Style(compactBtnStyle).OnClick(func() {
				a.RefreshRuntimeToolsAsync()
				a.RefreshAIEnginesAsync()
			})
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.SaveParserSettingsAsync()
				a.SettingsOpen.Set(false)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(a.SettingsTab.Get, func(tab int) {
				switch tab {
				case 1:
					a.renderCLISettingsTab()
				case 2:
					a.renderProvidersSettingsTab()
				default:
					a.renderParserSettingsTab()
				}
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			primaryButton(i18n.T("完成")).OnClick(func() {
				a.SaveParserSettingsAsync()
				a.SettingsOpen.Set(false)
			})
		})
	})
}

func (a *App) renderParserSettingsTab() {
	ui.ScrollView().Style(aiScrollAreaStyle).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.PaddingRight(4)).Children(func() {
			a.renderParserSettingsTabContent()
		})
	})
}

func (a *App) renderParserSettingsTabContent() {
	// Section 1: Data directory quick info
	ui.Row().Style(settingsCardStyle, s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(i18n.T("本地数据目录")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.Text(a.DataDir).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.SingleLine(true))
		})
		ui.Button(i18n.T("更改目录…")).Style(compactBtnStyle).OnClick(func() {
			a.ChooseDataDir()
		})
	})

	// Section 1.25: Interface language
	ui.Row().Style(settingsCardStyle, s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(i18n.T("界面语言")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.Text(i18n.T("切换后立即应用，并保存到当前数据目录。")).
				Style(s.FontSize(11), s.TextColor(macTextSecondary))
		})
		ui.Button(func() string {
			if a.Language.Get() == string(i18n.LanguageEn) {
				return "English"
			}
			return i18n.T("简体中文")
		}).Label(i18n.T("选择界面语言")).Style(compactBtnStyle).PopoverMenuButton(func(m *ui.Menu) {
			m.Item("简体中文").Checked(a.Language.Get() == string(i18n.LanguageZhCN)).OnClick(func() {
				a.SetLanguage(string(i18n.LanguageZhCN))
			})
			m.Item("English").Checked(a.Language.Get() == string(i18n.LanguageEn)).OnClick(func() {
				a.SetLanguage(string(i18n.LanguageEn))
			})
		})
	})

	// Section 1.5: Default document parser engine selector (shared with import & rescan)
	ui.Column().Style(settingsCardStyle).Children(func() {
		ui.Text(i18n.T("默认文档解析引擎")).Style(s.FontSize(13), s.FontWeight(s.Medium))
		ui.Text(i18n.T("导入资料、重新扫描和单文件重新解析均使用此处选定的引擎（公式/扫描件推荐 MinerU，普通文字 PDF/PPT 推荐 MarkItDown）。")).
			Style(s.FontSize(11), s.TextColor(macTextSecondary))
		a.renderImportEngineChips()
	})

	// Section 2: MinerU & MarkItDown One-Click Installer
	ui.Column().Style(settingsCardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(i18n.T("离线文档解析增强（隔离 Python 3.11 环境，自动下载便携 uv）")).
				Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
			ui.Checkbox(a.UseChinaMirror, i18n.T("国内镜像源加速"))
		})

		// MinerU row
		a.renderParserEngineRow("parser-mineru", "MinerU", i18n.T("学术 PDF / 公式排版增强（可选，默认优先使用 AI Agent 解析）"), a.MinerUStatus, runtimeenv.ToolMinerU)

		// MarkItDown row
		a.renderParserEngineRow("parser-markitdown", "MarkItDown", i18n.T("Office / PDF 离线增强（可选，DOCX/PPTX 已内置纯 Go 保底引擎）"), a.MarkItDownStatus, runtimeenv.ToolMarkItDown)

		// Live install progress section
		ui.Show(func() bool {
			return a.InstallStage.Get() != runtimeenv.StageIdle
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(func() string {
						tool := a.InstallTool.Get()
						stage := runtimeenv.StageLabel(a.InstallStage.Get())
						pct := int(a.InstallPercent.Get() * 100)
						return fmt.Sprintf("[%s] %s (%d%%)", tool, stage, pct)
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.Grow(1))

					ui.Show(func() bool {
						return a.InstallBusy.Get()
					}, func() {
						ui.Button(i18n.T("取消安装")).Style(dangerBtnStyle).OnClick(func() {
							a.CancelToolInstall()
						})
					})

					ui.Show(func() bool {
						st := a.InstallStage.Get()
						return !a.InstallBusy.Get() && (st == runtimeenv.StageFailed || st == runtimeenv.StageCanceled)
					}, func() {
						ui.Button(i18n.T("重试安装")).Style(compactBtnStyle).OnClick(func() {
							a.StartToolInstall(a.InstallTool.Peek())
						})
					})
				})

				ui.Show(func() bool {
					return a.InstallBusy.Get()
				}, func() {
					ui.ProgressBar(a.InstallPercent).Style(s.Width(s.Fill), s.Height(6))
					ui.Text(func() string {
						line := a.InstallLastLine.Get()
						if line == "" {
							return i18n.T("等待输出…")
						}
						return i18n.Tf("最近日志：%s", line)
					}).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.SingleLine(true))
				})

				ui.Show(func() bool {
					return a.InstallLogs.Get() != ""
				}, func() {
					ui.Collapsible(i18n.T("安装日志"), a.settingsDetailsOpen("parser-install-logs"), func() {
						ui.ScrollView().Style(installLogBoxStyle).Children(func() {
							ui.Text(a.InstallLogs).Style(s.FontSize(11), s.TextColor(macTextSecondary))
						})
					})
				})
			})
		})
	})

	// Section 2.5: Embedded Web server (start/stop, port, browser URL)
	a.renderWebSettingsCard()

	// Section 3: Advanced Custom Parser Command
	ui.Column().Style(settingsCardStyle).Children(func() {
		ui.Text(i18n.T("高级自定义解析命令（可选）")).Style(s.FontSize(13), s.FontWeight(s.Medium))
		ui.Text(i18n.T("支持占位符：{input}（输入文件路径）、{output}（输出 Markdown 路径）、{output_dir}（输出目录）。")).
			Style(s.FontSize(11), s.TextColor(macTextSecondary))
		ui.TextInput(a.CustomParserCmd).
			Placeholder(i18n.T(`例如：markitdown "{input}" > "{output}"`)).
			Style(s.Width(s.Fill))
	})
}

func (a *App) renderCLISettingsTab() {
	ui.ScrollView().Style(aiScrollAreaStyle).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			// Active engine summary bar
			ui.Row().Style(settingsCardStyle, s.Align(s.Center)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(func() string {
						return i18n.Tf("当前激活引擎：%s", a.ActiveEngineLabel.Get())
					}).Style(s.FontSize(13), s.FontWeight(s.Medium))
					ui.Text(func() string {
						env := a.NodeEnv.Get()
						if env.Available() {
							if env.NodeInstalled {
								return i18n.Tf("已检测到 Node.js %s（支持一键安装本地 CLI）", env.NodeVersion)
							}
							return i18n.Tf("已检测到 Bun %s（支持一键安装本地 CLI）", env.BunVersion)
						}
						return i18n.T("未检测到 Node.js / Bun（安装本地 CLI 时将弹出引导）")
					}).Style(s.FontSize(11), s.TextColor(macTextSecondary))
				})
				ui.Button(i18n.T("仅用离线检索")).Style(compactBtnStyle).OnClick(func() {
					a.SelectActiveEngine(ai.EngineSelection{Kind: ai.SelectionOffline})
				})
				ui.Button(i18n.T("自动选择")).Style(compactBtnStyle).OnClick(func() {
					a.SelectActiveEngine(ai.EngineSelection{Kind: ai.SelectionAuto})
				})
			})

			// Section A: 6 Local Agent CLIs
			ui.Column().Style(settingsCardStyle).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(i18n.T("本机 AI Agent CLI（自动锁定只读 materials/ 沙箱）")).
						Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
					ui.Button(i18n.T("重新扫描")).
						Label(i18n.T("重新扫描本地 CLI")).
						Style(compactBtnStyle).
						OnClick(func() {
							a.RescanAIEnginesAsync()
						})
				})

				ui.Dynamic(func() {
					clis := a.CLIStatuses.Get()
					if len(clis) == 0 {
						ui.Text(i18n.T("正在扫描本机 CLI…")).Style(s.FontSize(12), s.TextColor(macTextSecondary))
						return
					}
					sel := a.ActiveEngineSel.Get()
					for _, item := range clis {
						cli := item
						isActive := sel.Kind == ai.SelectionCLI && sel.CLI == cli.Kind
						a.renderCLIEngineRow(cli, isActive)
					}
				})

				ui.Show(func() bool {
					return a.CLIInstallBusy.Get() || a.CLIInstallLogs.Get() != ""
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(func() string {
								return i18n.Tf("CLI 安装 [%s]：%s", a.CLIInstallTarget.Get(), a.CLIInstallLastLine.Get())
							}).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.Grow(1), s.SingleLine(true))
							ui.Show(func() bool { return a.CLIInstallBusy.Get() }, func() {
								ui.Button(i18n.T("取消 CLI 安装")).Style(dangerBtnStyle).OnClick(func() {
									a.CancelCLIInstall()
								})
							})
						})
						ui.Show(func() bool { return a.CLIInstallBusy.Get() }, func() {
							ui.ProgressBar(a.CLIInstallPercent).Style(s.Width(s.Fill), s.Height(5))
						})
						ui.Show(func() bool { return a.CLIInstallLogs.Get() != "" }, func() {
							ui.Collapsible(i18n.T("安装日志"), a.settingsDetailsOpen("cli-install-logs"), func() {
								ui.ScrollView().Style(installLogBoxStyle).Children(func() {
									ui.Text(a.CLIInstallLogs).Style(s.FontSize(11), s.TextColor(macTextSecondary))
								})
							})
						})
					})
				})
			})

		})
	})
}

func (a *App) renderProvidersSettingsTab() {
	ui.ScrollView().Style(aiScrollAreaStyle).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			// Custom OpenAI-Compatible Providers CRUD
			ui.Column().Style(settingsCardStyle).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(i18n.T("自定义 OpenAI 兼容模型源")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
					ui.Text(func() string {
						return i18n.Tf("当前引擎：%s", a.ActiveEngineLabel.Get())
					}).Style(s.FontSize(11), s.TextColor(macTextSecondary))
				})

				// Saved providers list
				ui.Dynamic(func() {
					provs := a.AIProviders.Get()
					if len(provs) == 0 {
						ui.Text(i18n.T("暂未添加自定义模型源，可在下方新建。")).
							Style(s.FontSize(11), s.TextColor(macTextSecondary))
						return
					}
					sel := a.ActiveEngineSel.Get()
					for _, item := range provs {
						p := item
						models := ai.ParseProviderModels(p.ModelsJSON)
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(8),
							s.Gap(6),
							s.Radius(6),
							s.BorderWidth(1),
							s.BorderColor(macSeparator),
							s.Background(macCardBg),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(p.Name).Style(s.FontSize(12), s.FontWeight(s.Medium))
									ui.Text(p.BaseURL).Style(s.FontSize(11), s.TextColor(macTextSecondary), s.SingleLine(true))
								})
								ui.Button(i18n.T("编辑")).
									Label(i18n.Tf("编辑 %s", p.Name)).
									Style(compactBtnStyle).
									OnClick(func() {
										a.EditAIProvider(p)
									})
								ui.Button(i18n.T("删除")).
									Label(i18n.Tf("删除 %s", p.Name)).
									Style(dangerBtnStyle).
									OnClick(func() {
										a.DeleteAIProviderAsync(p.ID)
									})
							})
							if len(models) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
									for _, mod := range models {
										modelID := mod
										active := sel.Kind == ai.SelectionProvider && sel.ProviderID == p.ID && sel.Model == modelID
										btnText := modelID
										if active {
											btnText = "✓ " + modelID
										}
										ui.Button(btnText).
											Label(i18n.Tf("激活 %s %s", p.Name, modelID)).
											Style(modelChipStyle).
											OnClick(func() {
												a.SelectActiveEngine(ai.EngineSelection{
													Kind:       ai.SelectionProvider,
													ProviderID: p.ID,
													Model:      modelID,
												})
											})
									}
								})
							}
						})
					}
				})

				// Add / Edit Provider form
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.PaddingTop(6)).Children(func() {
					ui.Text(func() string {
						if a.ProviderEditingID.Get() != "" {
							return i18n.T("编辑自定义模型源")
						}
						return i18n.T("新增自定义模型源")
					}).Style(s.FontSize(12), s.FontWeight(s.Medium))

					ui.TextInput(a.ProviderFormName).
						Placeholder(i18n.T("模型源名称（例如：DeepSeek / OpenRouter / 本地 Ollama）")).
						Label(i18n.T("模型源名称")).
						Style(s.Width(s.Fill))

					ui.TextInput(a.ProviderFormBaseURL).
						Placeholder(i18n.T("Base URL（例如：https://api.openai.com/v1）")).
						Label(i18n.T("模型源 Base URL")).
						Style(s.Width(s.Fill))

					ui.TextInput(a.ProviderFormAPIKey).
						Placeholder(i18n.T("API Key（本地 Ollama 可留空）")).
						Label(i18n.T("模型源 API Key")).
						Style(s.Width(s.Fill))

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.TextInput(a.ProviderManualModel).
							Placeholder(i18n.T("手动输入模型 ID（如 deepseek-chat，多个可用逗号分隔）")).
							Label(i18n.T("手动模型 ID")).
							Style(s.Grow(1))
						ui.Button(i18n.T("添加模型")).Style(compactBtnStyle).OnClick(func() {
							a.AddManualProviderModel()
						})
						ui.Button(i18n.T("拉取模型")).
							Style(compactBtnStyle).
							Disabled(func() bool { return a.ProviderFormBusy.Get() }).
							OnClick(func() {
								a.FetchProviderModelsAsync()
							})
					})

					ui.Dynamic(func() {
						models := a.ProviderFormModels.Get()
						if len(models) == 0 {
							return
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
							for _, mod := range models {
								modelID := mod
								ui.Button(modelID + " ×").
									Label(i18n.Tf("移除模型 %s", modelID)).
									Style(modelChipStyle).
									OnClick(func() {
										a.RemoveProviderModel(modelID)
									})
							}
						})
					})

					ui.Show(func() bool { return a.ProviderFormError.Get() != "" }, func() {
						ui.Text(a.ProviderFormError).Style(s.FontSize(11), s.TextColor(macDanger))
					})
					ui.Show(func() bool { return a.ProviderFormStatus.Get() != "" }, func() {
						ui.Text(a.ProviderFormStatus).Style(s.FontSize(11), s.TextColor(macTextSecondary))
					})

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Button(i18n.T("测试连通")).
							Style(compactBtnStyle).
							Disabled(func() bool { return a.ProviderFormBusy.Get() }).
							OnClick(func() {
								a.TestProviderConnectionAsync()
							})
						ui.Button(i18n.T("重置表单")).Style(compactBtnStyle).OnClick(func() {
							a.ResetProviderForm()
						})
						ui.Box().Style(s.Grow(1))
						primaryButton(i18n.T("保存模型源")).OnClick(func() {
							a.SaveAIProviderAsync()
						})
					})
				})
			})
		})
	})
}

func (a *App) renderNodeGuideModal() {
	guide := runtimeenv.GetNodeInstallGuide()
	ui.Dialog(a.NodeGuideOpen, func(panel ui.Element) {
		panel.Style(s.Of(
			s.Width(480),
			s.Padding(20),
			s.Gap(12),
			s.Radius(14),
			s.Background(macSheetBg),
			s.BorderWidth(1),
			s.BorderColor(macSeparator),
			s.Shadow(modalDialogShadow),
		))

		ui.Text(i18n.T("需要先安装 Node.js 或 Bun")).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(macTextPrimary))
		ui.Text(i18n.T("安装本地 AI Agent CLI 依赖 npm 或 Bun。请先任选以下一种方式安装，装完点击「重新检测」即可继续：")).
			Style(s.FontSize(12), s.TextColor(macTextSecondary))

		ui.Column().Style(settingsCardStyle).Children(func() {
			ui.Text(i18n.T("1. 官网图形安装包（推荐新手）")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
			ui.Text(guide.DownloadURL).Style(s.FontSize(11), s.TextColor(macAccent))
			ui.Text(i18n.Tf("2. %s 命令行一键安装", guide.PlatformName)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(macTextPrimary))
			ui.Text(guide.QuickCommand).Style(s.FontSize(12), s.TextColor(macTextPrimary))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(i18n.T("复制安装命令")).Style(compactBtnStyle).OnClick(func() {
				a.CopyNodeInstallCommand()
			})
			primaryButton(i18n.T("重新检测")).OnClick(func() {
				a.RecheckNodeAndRetryCLI()
			})
			ui.Button(i18n.T("关闭")).Style(compactBtnStyle).OnClick(func() {
				a.NodeGuideOpen.Set(false)
			})
		})
	})
}
