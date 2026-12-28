package uiapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"forklearn/internal/ai"
	"forklearn/internal/i18n"
	"forklearn/internal/model"
	"forklearn/internal/runtimeenv"

	"github.com/egoist/mygo"
)

// OpenSettingsModalTab opens the settings modal directly on the requested tab
// (0 = 文档解析与存储, 1 = AI 引擎与模型源).
func (a *App) OpenSettingsModalTab(tab int) {
	a.SettingsTab.Set(tab)
	a.SettingsOpen.Set(true)
	a.RefreshRuntimeToolsAsync()
	a.RefreshAIEnginesAsync()
}

// RefreshAIEnginesAsync rescans the 6 local Agent CLIs, reloads custom providers,
// updates active engine selection, and probes Node.js/Bun availability off the UI thread.
func (a *App) RefreshAIEnginesAsync() {
	a.refreshAIEnginesAsync(false)
}

// RescanAIEnginesAsync performs a user-initiated rescan of local Agent CLIs with explicit status feedback.
func (a *App) RescanAIEnginesAsync() {
	a.StatusMessage.Set(i18n.T("正在扫描本机 AI 引擎…"))
	a.refreshAIEnginesAsync(true)
}

func (a *App) refreshAIEnginesAsync(reportStatus bool) {
	aiMgr := a.AIManager()
	rt := a.RuntimeManager()
	nodeProbe := a.nodeEnvFn
	if nodeProbe == nil {
		nodeProbe = rt.DetectNodeEnv
	}

	go func() {
		ctx := context.Background()
		var (
			clis   []ai.CLIStatus
			provs  []model.AIProvider
			sel    ai.EngineSelection
			err    error
			label  string
			nodeSt runtimeenv.NodeEnvStatus
			wg     sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			clis, provs, sel, err = aiMgr.Refresh(ctx)
			_, label = aiMgr.ActiveEngine()
		}()
		go func() {
			defer wg.Done()
			nodeSt = nodeProbe(ctx)
		}()
		wg.Wait()
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("刷新 AI 引擎失败：%s", err.Error()))
				return
			}
			a.CLIStatuses.Set(clis)
			a.AIProviders.Set(provs)
			a.ActiveEngineSel.Set(sel)
			a.ActiveEngineLabel.Set(label)
			a.NodeEnv.Set(nodeSt)
			if reportStatus {
				installedCount := 0
				loggedInCount := 0
				for _, c := range clis {
					if c.Installed {
						installedCount++
						if c.LoggedIn {
							loggedInCount++
						}
					}
				}
				a.StatusMessage.Set(i18n.Tf("已扫描本机引擎：检测到 %d 个已安装（%d 个已登录），当前：%s", installedCount, loggedInCount, label))
			}
		})
	}()
}

// SelectActiveEngine switches the active AI engine (CLI, custom provider model, auto, or offline)
// and persists the choice in SQLite app_settings.
func (a *App) SelectActiveEngine(sel ai.EngineSelection) {
	aiMgr := a.AIManager()
	go func() {
		ctx := context.Background()
		if err := aiMgr.SetSelection(ctx, sel); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("保存激活引擎失败：%s", err.Error()))
			})
			return
		}
		_, label := aiMgr.ActiveEngine()
		a.Post(func() {
			a.ActiveEngineSel.Set(sel)
			a.ActiveEngineLabel.Set(label)
			a.StatusMessage.Set(i18n.Tf("已切换当前 AI 引擎：%s", label))
		})
	}()
}

// StartCLIInstall checks Node.js/Bun availability; if missing, opens the Node/Bun installation guidance modal.
// Otherwise installs Pi into private <data_dir>/runtime/pi or installs other CLIs globally with streaming logs.
func (a *App) StartCLIInstall(cliID ai.CLIID) {
	if a.CLIInstallBusy.Peek() {
		return
	}
	rt := a.RuntimeManager()
	useChina := a.UseChinaMirror.Peek()
	nodeProbe := a.nodeEnvFn
	if nodeProbe == nil {
		nodeProbe = rt.DetectNodeEnv
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cliInstallCancelMu.Lock()
	a.cliInstallCancel = cancel
	a.cliInstallCancelMu.Unlock()

	a.CLIInstallBusy.Set(true)
	a.CLIInstallTarget.Set(string(cliID))
	a.CLIInstallPercent.Set(0.05)
	a.CLIInstallLastLine.Set(i18n.T("正在检测 Node.js / Bun 运行环境…"))
	a.CLIInstallLogs.Set("")
	a.ErrorMessage.Set("")

	go func() {
		nodeSt := nodeProbe(ctx)
		if !nodeSt.Available() {
			a.cliInstallCancelMu.Lock()
			a.cliInstallCancel = nil
			a.cliInstallCancelMu.Unlock()
			a.Post(func() {
				a.CLIInstallBusy.Set(false)
				a.NodeEnv.Set(nodeSt)
				a.NodeGuideTargetCLI.Set(string(cliID))
				a.NodeGuideOpen.Set(true)
				a.CLIInstallLastLine.Set(runtimeenv.ErrNodeNotInstalled.Error())
			})
			return
		}

		var logLines []string
		err := rt.InstallCLIAgent(ctx, string(cliID), nodeSt, useChina, func(p runtimeenv.InstallProgress) {
			if p.LogLine != "" {
				logLines = append(logLines, p.LogLine)
				if len(logLines) > 200 {
					logLines = logLines[len(logLines)-200:]
				}
			}
			fullLogs := strings.Join(logLines, "\n")
			a.Post(func() {
				a.CLIInstallPercent.Set(p.Percent)
				if p.LastLine != "" {
					a.CLIInstallLastLine.Set(p.LastLine)
				}
				a.CLIInstallLogs.Set(fullLogs)
			})
		})

		a.cliInstallCancelMu.Lock()
		a.cliInstallCancel = nil
		a.cliInstallCancelMu.Unlock()

		a.Post(func() {
			a.CLIInstallBusy.Set(false)
			a.NodeEnv.Set(nodeSt)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.StatusMessage.Set(i18n.T("已取消 CLI 安装"))
				} else {
					a.ErrorMessage.Set(err.Error())
				}
			} else {
				a.StatusMessage.Set(i18n.Tf("%s CLI 安装完成", cliID))
			}
		})
		a.RefreshAIEnginesAsync()
	}()
}

// CancelCLIInstall cancels an in-flight CLI installation.
func (a *App) CancelCLIInstall() {
	a.cliInstallCancelMu.Lock()
	cancel := a.cliInstallCancel
	a.cliInstallCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// RecheckNodeAndRetryCLI re-detects Node.js/Bun from the guidance modal and resumes installation if found.
func (a *App) RecheckNodeAndRetryCLI() {
	rt := a.RuntimeManager()
	nodeProbe := a.nodeEnvFn
	if nodeProbe == nil {
		nodeProbe = rt.DetectNodeEnv
	}
	targetCLI := a.NodeGuideTargetCLI.Peek()

	go func() {
		st := nodeProbe(context.Background())
		a.Post(func() {
			a.NodeEnv.Set(st)
			if st.Available() {
				a.NodeGuideOpen.Set(false)
				a.StatusMessage.Set(i18n.T("已检测到 Node.js / Bun 环境，继续安装 CLI"))
				if targetCLI != "" {
					a.StartCLIInstall(ai.CLIID(targetCLI))
				}
			} else {
				a.StatusMessage.Set(i18n.T("仍未检测到 Node.js / Bun，安装完成后请重启终端或重试检测"))
			}
		})
	}()
}

// CopyNodeInstallCommand copies the OS-specific winget/brew Node.js install command to the clipboard.
func (a *App) CopyNodeInstallCommand() {
	guide := runtimeenv.GetNodeInstallGuide()
	if a.copyClipboardFn != nil {
		a.copyClipboardFn(guide.QuickCommand)
	} else {
		mygo.Clipboard.WriteText(guide.QuickCommand)
	}
	a.StatusMessage.Set(i18n.Tf("已复制安装命令：%s", guide.QuickCommand))
}

// LaunchCLITerminalLogin opens the system terminal to run the CLI's official login command.
func (a *App) LaunchCLITerminalLogin(cli ai.CLIStatus) {
	launcher := a.terminalLoginFn
	if launcher == nil {
		launcher = runtimeenv.LaunchTerminalLogin
	}
	go func() {
		err := launcher(string(cli.Kind), cli.ExecutablePath)
		a.Post(func() {
			if err != nil {
				a.ErrorMessage.Set(i18n.Tf("拉起终端登录失败：%s", err.Error()))
				return
			}
			a.StatusMessage.Set(i18n.Tf("已拉起系统终端执行 %s 登录，完成后请点击「刷新状态」", cli.Name))
		})
	}()
}

// ResetProviderForm clears the custom model provider form back to "create new" mode.
func (a *App) ResetProviderForm() {
	a.ProviderEditingID.Set("")
	a.ProviderFormName.Set("")
	a.ProviderFormBaseURL.Set("")
	a.ProviderFormAPIKey.Set("")
	a.ProviderFormModels.Set(nil)
	a.ProviderManualModel.Set("")
	a.ProviderFormStatus.Set("")
	a.ProviderFormError.Set("")
}

// EditAIProvider populates the custom provider form with an existing provider for editing.
func (a *App) EditAIProvider(p model.AIProvider) {
	a.ProviderEditingID.Set(p.ID)
	a.ProviderFormName.Set(p.Name)
	a.ProviderFormBaseURL.Set(p.BaseURL)
	a.ProviderFormAPIKey.Set(p.APIKey)
	a.ProviderFormModels.Set(ai.ParseProviderModels(p.ModelsJSON))
	a.ProviderManualModel.Set("")
	a.ProviderFormStatus.Set("")
	a.ProviderFormError.Set("")
}

// AddManualProviderModel appends one or more comma/space-separated manual model IDs to the form.
func (a *App) AddManualProviderModel() {
	raw := strings.TrimSpace(a.ProviderManualModel.Peek())
	if raw == "" {
		a.ProviderFormError.Set(i18n.T("请输入要手动添加的模型 ID"))
		return
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n'
	})
	current := append([]string(nil), a.ProviderFormModels.Peek()...)
	current = append(current, parts...)
	deduped := ai.DedupeModelIDs(current)
	a.ProviderFormModels.Set(deduped)
	a.ProviderManualModel.Set("")
	a.ProviderFormError.Set("")
	a.ProviderFormStatus.Set(i18n.Tf("已添加模型，当前共 %d 个模型", len(deduped)))
}

// RemoveProviderModel removes a single model ID from the custom provider form list.
func (a *App) RemoveProviderModel(modelID string) {
	var next []string
	for _, m := range a.ProviderFormModels.Peek() {
		if m != modelID {
			next = append(next, m)
		}
	}
	a.ProviderFormModels.Set(next)
}

// FetchProviderModelsAsync queries <base_url>/models and merges discovered model IDs into the form.
func (a *App) FetchProviderModelsAsync() {
	if a.ProviderFormBusy.Peek() {
		return
	}
	baseURL := strings.TrimSpace(a.ProviderFormBaseURL.Peek())
	apiKey := strings.TrimSpace(a.ProviderFormAPIKey.Peek())
	if baseURL == "" {
		a.ProviderFormError.Set(i18n.T("请先填写 Base URL"))
		return
	}
	a.ProviderFormBusy.Set(true)
	a.ProviderFormError.Set("")
	a.ProviderFormStatus.Set(i18n.T("正在从 /v1/models 拉取模型列表…"))

	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	existing := append([]string(nil), a.ProviderFormModels.Peek()...)

	go func() {
		fetched, err := ai.FetchProviderModels(context.Background(), client, baseURL, apiKey)
		a.Post(func() {
			a.ProviderFormBusy.Set(false)
			if err != nil {
				a.ProviderFormError.Set(i18n.Tf("拉取模型失败：%s", err.Error()))
				a.ProviderFormStatus.Set("")
				return
			}
			merged := ai.DedupeModelIDs(append(existing, fetched...))
			a.ProviderFormModels.Set(merged)
			a.ProviderFormStatus.Set(i18n.Tf("已拉取 %d 个模型（列表共 %d 个）", len(fetched), len(merged)))
		})
	}()
}

// TestProviderConnectionAsync runs a connectivity test against the provider form's Base URL, API Key, and first model.
func (a *App) TestProviderConnectionAsync() {
	if a.ProviderFormBusy.Peek() {
		return
	}
	baseURL := strings.TrimSpace(a.ProviderFormBaseURL.Peek())
	apiKey := strings.TrimSpace(a.ProviderFormAPIKey.Peek())
	if baseURL == "" {
		a.ProviderFormError.Set(i18n.T("请先填写 Base URL"))
		return
	}
	models := a.ProviderFormModels.Peek()
	testModel := ""
	if len(models) > 0 {
		testModel = models[0]
	}

	a.ProviderFormBusy.Set(true)
	a.ProviderFormError.Set("")
	a.ProviderFormStatus.Set(i18n.T("正在测试模型源连通性…"))

	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	go func() {
		_, summary, err := ai.TestProviderConnection(context.Background(), client, baseURL, apiKey, testModel)
		a.Post(func() {
			a.ProviderFormBusy.Set(false)
			if err != nil {
				a.ProviderFormError.Set(i18n.Tf("连通性测试失败：%s", err.Error()))
				a.ProviderFormStatus.Set("")
				return
			}
			a.ProviderFormStatus.Set(summary)
		})
	}()
}

// SaveAIProviderAsync validates and persists a new or edited custom OpenAI-compatible provider.
func (a *App) SaveAIProviderAsync() {
	name := strings.TrimSpace(a.ProviderFormName.Peek())
	baseURL := strings.TrimSpace(a.ProviderFormBaseURL.Peek())
	apiKey := strings.TrimSpace(a.ProviderFormAPIKey.Peek())
	models := append([]string(nil), a.ProviderFormModels.Peek()...)
	// Also include any unsubmitted manual model ID typed in the input box.
	if manual := strings.TrimSpace(a.ProviderManualModel.Peek()); manual != "" {
		models = append(models, manual)
	}
	models = ai.DedupeModelIDs(models)

	if name == "" {
		a.ProviderFormError.Set(i18n.T("请填写模型源名称"))
		return
	}
	if baseURL == "" {
		a.ProviderFormError.Set(i18n.T("请填写 Base URL"))
		return
	}

	editingID := strings.TrimSpace(a.ProviderEditingID.Peek())
	a.ProviderFormError.Set("")
	st := a.Store()
	aiMgr := a.AIManager()

	go func() {
		ctx := context.Background()
		p := model.AIProvider{
			ID:         editingID,
			Name:       name,
			BaseURL:    ai.NormalizeOpenAIBaseURL(baseURL),
			APIKey:     apiKey,
			ModelsJSON: ai.EncodeProviderModels(models),
		}
		var err error
		if editingID == "" {
			p.ID = "prov_" + randomHex(6)
			err = st.CreateAIProvider(ctx, p)
		} else {
			err = st.UpdateAIProvider(ctx, p)
		}
		if err != nil {
			a.Post(func() {
				a.ProviderFormError.Set(i18n.Tf("保存模型源失败：%s", err.Error()))
			})
			return
		}
		provs, sel, _ := aiMgr.ReloadProviders(ctx)
		_, label := aiMgr.ActiveEngine()
		a.Post(func() {
			a.AIProviders.Set(provs)
			a.ActiveEngineSel.Set(sel)
			a.ActiveEngineLabel.Set(label)
			a.ResetProviderForm()
			a.ProviderFormStatus.Set(i18n.Tf("已保存模型源：%s", name))
			a.StatusMessage.Set(i18n.Tf("已保存自定义模型源：%s", name))
		})
	}()
}

// DeleteAIProviderAsync removes a custom provider from SQLite and refreshes active selection if needed.
func (a *App) DeleteAIProviderAsync(providerID string) {
	st := a.Store()
	aiMgr := a.AIManager()
	editingID := a.ProviderEditingID.Peek()

	go func() {
		ctx := context.Background()
		if err := st.DeleteAIProvider(ctx, providerID); err != nil {
			a.Post(func() {
				a.ErrorMessage.Set(i18n.Tf("删除模型源失败：%s", err.Error()))
			})
			return
		}
		provs, sel, _ := aiMgr.ReloadProviders(ctx)
		if sel.Kind == ai.SelectionProvider && sel.ProviderID == providerID {
			sel = ai.EngineSelection{Kind: ai.SelectionAuto}
			_ = aiMgr.SetSelection(ctx, sel)
		}
		_, label := aiMgr.ActiveEngine()
		a.Post(func() {
			a.AIProviders.Set(provs)
			a.ActiveEngineSel.Set(sel)
			a.ActiveEngineLabel.Set(label)
			if editingID == providerID {
				a.ResetProviderForm()
			}
			a.StatusMessage.Set(i18n.T("已删除自定义模型源"))
		})
	}()
}

func cliStatusesEqual(a, b []ai.CLIStatus) bool {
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

func aiProvidersEqual(a, b []model.AIProvider) bool {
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
