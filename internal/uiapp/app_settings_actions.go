package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/runtimeenv"
)

// SetLanguage applies and persists the process-wide UI language.
func (a *App) SetLanguage(tag string) {
	lang := string(i18n.Set(tag))
	a.Language.Set(lang)
	st := a.Store()
	if st == nil {
		return
	}
	raw, err := json.Marshal(lang)
	if err != nil {
		return
	}
	_ = st.SetSetting(context.Background(), i18n.SettingKey, string(raw))
}

// StartMinerUServerAsync starts the local MinerU doclib server from the UI and reports the result.
func (a *App) StartMinerUServerAsync() {
	if a.MinerUServerBusy.Peek() {
		return
	}
	rt := a.RuntimeManager()
	a.MinerUServerBusy.Set(true)
	a.StatusMessage.Set(i18n.T("正在启动本地 MinerU 服务…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		err := rt.StartMinerUServer(ctx)
		a.Post(func() {
			a.MinerUServerBusy.Set(false)
			if err != nil {
				a.setErrorDetail(i18n.T("启动本地 MinerU 服务失败"), err.Error(), nil, err.Error())
				return
			}
			a.StatusMessage.Set(i18n.T("本地 MinerU 服务已启动，现在可以重新解析失败文件"))
			if a.ErrorMessage.Peek() != "" {
				a.clearError()
			}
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
	a.InstallLastLine.Set(i18n.T("准备启动安装任务…"))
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
					a.StatusMessage.Set(i18n.T("已取消工具安装"))
				} else {
					a.ErrorMessage.Set(err.Error())
				}
			} else {
				a.StatusMessage.Set(i18n.Tf("%s 安装完成", tool))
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
