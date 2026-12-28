package runtimeenv

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"forklearn/internal/i18n"
)

// ToolID identifies an optional isolated Python document conversion tool.
type ToolID string

const (
	ToolMinerU     ToolID = "mineru"
	ToolMarkItDown ToolID = "markitdown"
)

// InstallStage represents the current lifecycle stage of a tool installation.
type InstallStage string

const (
	StageIdle          InstallStage = "idle"
	StageChecking      InstallStage = "checking"
	StageDownloadingUV InstallStage = "downloading_uv"
	StageInstalling    InstallStage = "installing"
	StageVerifying     InstallStage = "verifying"
	StageDone          InstallStage = "done"
	StageCanceled      InstallStage = "canceled"
	StageFailed        InstallStage = "failed"
)

// StageLabel returns a concise localized display label for an install stage.
func StageLabel(st InstallStage) string {
	switch st {
	case StageChecking:
		return i18n.T("检查运行环境与磁盘空间")
	case StageDownloadingUV:
		return i18n.T("下载便携版 uv")
	case StageInstalling:
		return i18n.T("在隔离 Python 环境中安装工具")
	case StageVerifying:
		return i18n.T("验证可执行文件")
	case StageDone:
		return i18n.T("安装完成")
	case StageCanceled:
		return i18n.T("已取消安装")
	case StageFailed:
		return i18n.T("安装失败")
	default:
		return i18n.T("未开始")
	}
}

// InstallProgress reports streaming installation progress back to the caller/UI.
type InstallProgress struct {
	Tool     ToolID
	Stage    InstallStage
	Percent  float64
	LastLine string
	LogLine  string
	Error    string
}

// InstallOptions controls mirror acceleration, disk thresholds, and test overrides.
type InstallOptions struct {
	UseChinaMirror bool
	MinFreeBytes   uint64
	UVDownloadURL  string
}

// ToolStatus describes whether an optional converter is installed and ready.
type ToolStatus struct {
	Tool           ToolID
	Installed      bool
	ExecutablePath string
	Version        string
}

const (
	chinaPyPIIndex      = "https://pypi.tuna.tsinghua.edu.cn/simple"
	chinaUVPythonMirror = "https://gh-proxy.com/https://github.com/astral-sh/python-build-standalone/releases/download"
	defaultMinerUBytes  = 2 * 1024 * 1024 * 1024 // 2 GiB
	defaultMarkItBytes  = 512 * 1024 * 1024      // 512 MiB
)

// CommandRunner executes a subprocess and streams split \r/\n output lines.
type CommandRunner func(ctx context.Context, name string, args []string, env []string, dir string, onLine func(string)) error

// Manager manages the isolated portable runtime directory (<data_dir>/runtime)
// for uv, MinerU, and MarkItDown without polluting the user's system Python.
type Manager struct {
	runtimeDir string

	mineruServerMu sync.Mutex

	DiskFreeFn func(dir string) (uint64, error)
	HTTPClient *http.Client
	CmdRunner  CommandRunner
}

// NewManager creates a runtime Manager anchored to runtimeDir.
func NewManager(runtimeDir string) *Manager {
	return &Manager{
		runtimeDir: runtimeDir,
		DiskFreeFn: freeDiskBytes,
		HTTPClient: &http.Client{Timeout: 10 * time.Minute},
		CmdRunner:  defaultRunCommand,
	}
}

func (m *Manager) RuntimeDir() string { return m.runtimeDir }
func (m *Manager) BinDir() string     { return filepath.Join(m.runtimeDir, "bin") }
func (m *Manager) ToolsDir() string   { return filepath.Join(m.runtimeDir, "tools") }
func (m *Manager) ToolBinDir() string { return filepath.Join(m.runtimeDir, "tools", "bin") }
func (m *Manager) PythonDir() string  { return filepath.Join(m.runtimeDir, "python") }
func (m *Manager) CacheDir() string   { return filepath.Join(m.runtimeDir, "cache") }

// UVPath returns the expected path to the portable uv binary inside runtime/bin.
func (m *Manager) UVPath() string {
	name := "uv"
	if runtime.GOOS == "windows" {
		name = "uv.exe"
	}
	return filepath.Join(m.BinDir(), name)
}

func (m *Manager) ensureDirs() error {
	for _, d := range []string{m.runtimeDir, m.BinDir(), m.ToolsDir(), m.ToolBinDir(), m.PythonDir(), m.CacheDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create runtime dir %s: %w", d, err)
		}
	}
	return nil
}

// ToolExecutableCandidates returns binary names to look for for a given ToolID.
func ToolExecutableCandidates(tool ToolID) []string {
	var base []string
	switch tool {
	case ToolMinerU:
		base = []string{"mineru", "magic-pdf"}
	case ToolMarkItDown:
		base = []string{"markitdown"}
	default:
		base = []string{string(tool)}
	}
	if runtime.GOOS == "windows" {
		out := make([]string, 0, len(base)*2)
		for _, b := range base {
			out = append(out, b+".exe", b+".cmd", b)
		}
		return out
	}
	return base
}

// CheckStatus checks whether the requested tool is available in the isolated runtime or system PATH.
func (m *Manager) CheckStatus(tool ToolID) ToolStatus {
	st := ToolStatus{Tool: tool}
	for _, cand := range ToolExecutableCandidates(tool) {
		p := filepath.Join(m.ToolBinDir(), cand)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			st.Installed = true
			st.ExecutablePath = p
			return st
		}
	}
	for _, cand := range ToolExecutableCandidates(tool) {
		if p, err := exec.LookPath(cand); err == nil {
			st.Installed = true
			st.ExecutablePath = p
			return st
		}
	}
	return st
}

// BuildUVEnv constructs the isolated environment variables for uv tool installation.
func (m *Manager) BuildUVEnv(useChinaMirror bool) []string {
	env := append([]string(nil), os.Environ()...)
	env = append(env,
		"UV_TOOL_DIR="+m.ToolsDir(),
		"UV_TOOL_BIN_DIR="+m.ToolBinDir(),
		"UV_PYTHON_INSTALL_DIR="+m.PythonDir(),
		"UV_CACHE_DIR="+m.CacheDir(),
		"UV_NO_PROGRESS=0",
		"PYTHONUTF8=1",
	)
	if useChinaMirror {
		env = append(env,
			"UV_DEFAULT_INDEX="+chinaPyPIIndex,
			"PIP_INDEX_URL="+chinaPyPIIndex,
			"UV_PYTHON_INSTALL_MIRROR="+chinaUVPythonMirror,
		)
	}
	return env
}

// Install downloads portable uv if needed and installs MinerU or MarkItDown in an isolated Python 3.11 environment.
func (m *Manager) Install(ctx context.Context, tool ToolID, opts InstallOptions, onProgress func(InstallProgress)) error {
	emit := func(p InstallProgress) {
		p.Tool = tool
		if onProgress != nil {
			onProgress(p)
		}
	}

	if tool != ToolMinerU && tool != ToolMarkItDown {
		err := fmt.Errorf("unsupported tool: %s", tool)
		emit(InstallProgress{Stage: StageFailed, Error: err.Error(), LastLine: err.Error(), LogLine: err.Error()})
		return err
	}

	if err := m.ensureDirs(); err != nil {
		emit(InstallProgress{Stage: StageFailed, Error: err.Error(), LastLine: err.Error(), LogLine: err.Error()})
		return err
	}

	// 1. Disk space pre-check.
	minFree := opts.MinFreeBytes
	if minFree == 0 {
		if tool == ToolMinerU {
			minFree = defaultMinerUBytes
		} else {
			minFree = defaultMarkItBytes
		}
	}
	checkingLine := i18n.T("正在检查剩余磁盘空间…")
	emit(InstallProgress{Stage: StageChecking, Percent: 0.05, LastLine: checkingLine, LogLine: checkingLine})
	if m.DiskFreeFn != nil {
		freeBytes, err := m.DiskFreeFn(m.runtimeDir)
		if err == nil && freeBytes < minFree {
			msg := i18n.Tf("磁盘空间不足：可用 %.2f GB，安装 %s 至少需要 %.2f GB",
				float64(freeBytes)/(1024*1024*1024), tool, float64(minFree)/(1024*1024*1024))
			emit(InstallProgress{Stage: StageFailed, Percent: 0.05, Error: msg, LastLine: msg, LogLine: msg})
			return errors.New(msg)
		}
	}

	if ctx.Err() != nil {
		canceledLine := i18n.T("安装已取消")
		emit(InstallProgress{Stage: StageCanceled, LastLine: canceledLine, LogLine: canceledLine})
		return ctx.Err()
	}

	// 2. Ensure portable uv binary exists.
	uvPath := m.UVPath()
	if _, err := os.Stat(uvPath); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			emit(InstallProgress{Stage: StageFailed, Error: err.Error(), LastLine: err.Error(), LogLine: err.Error()})
			return err
		}
		downloadLine := i18n.T("正在下载便携版 uv…")
		emit(InstallProgress{Stage: StageDownloadingUV, Percent: 0.12, LastLine: downloadLine, LogLine: downloadLine})
		dlURL := strings.TrimSpace(opts.UVDownloadURL)
		if dlURL == "" {
			dlURL = defaultUVDownloadURL(opts.UseChinaMirror)
		}
		if err := m.downloadPortableUV(ctx, dlURL, uvPath, func(pct float64, line string) {
			emit(InstallProgress{
				Stage:    StageDownloadingUV,
				Percent:  0.12 + pct*0.23,
				LastLine: line,
				LogLine:  line,
			})
		}); err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				uvCanceled := i18n.T("下载便携 uv 已取消")
				emit(InstallProgress{Stage: StageCanceled, LastLine: uvCanceled, LogLine: uvCanceled})
				return context.Canceled
			}
			emit(InstallProgress{Stage: StageFailed, Error: err.Error(), LastLine: err.Error(), LogLine: err.Error()})
			return err
		}
	} else {
		foundUV := i18n.T("已检测到本地便携 uv：") + uvPath
		emit(InstallProgress{Stage: StageDownloadingUV, Percent: 0.35, LastLine: foundUV, LogLine: foundUV})
	}

	if ctx.Err() != nil {
		canceledLine := i18n.T("安装已取消")
		emit(InstallProgress{Stage: StageCanceled, LastLine: canceledLine, LogLine: canceledLine})
		return ctx.Err()
	}

	// 3. Install tool into isolated Python 3.11 environment via uv tool install.
	pkgSpec := "markitdown[all]"
	if tool == ToolMinerU {
		pkgSpec = "mineru"
	}
	args := []string{"tool", "install", "--python", "3.11", "--force", pkgSpec}
	if opts.UseChinaMirror {
		args = append(args, "--default-index", chinaPyPIIndex)
	}

	startMsg := i18n.Tf("执行：%s %s", filepath.Base(uvPath), strings.Join(args, " "))
	emit(InstallProgress{Stage: StageInstalling, Percent: 0.38, LastLine: startMsg, LogLine: startMsg})

	currentPct := 0.38
	runner := m.CmdRunner
	if runner == nil {
		runner = defaultRunCommand
	}
	runErr := runner(ctx, uvPath, args, m.BuildUVEnv(opts.UseChinaMirror), m.runtimeDir, func(line string) {
		if pct, ok := ParsePercent(line); ok {
			mapped := 0.38 + pct*0.56
			if mapped > currentPct {
				currentPct = mapped
			}
		} else if currentPct < 0.90 {
			currentPct += 0.01
		}
		emit(InstallProgress{
			Stage:    StageInstalling,
			Percent:  currentPct,
			LastLine: line,
			LogLine:  line,
		})
	})
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) || ctx.Err() != nil {
			canceledLine := i18n.T("安装已取消")
			emit(InstallProgress{Stage: StageCanceled, Percent: currentPct, LastLine: canceledLine, LogLine: canceledLine})
			return context.Canceled
		}
		errMsg := i18n.Tf("安装 %s 失败：%v", tool, runErr)
		emit(InstallProgress{Stage: StageFailed, Percent: currentPct, Error: errMsg, LastLine: errMsg, LogLine: errMsg})
		return errors.New(errMsg)
	}

	// 4. Verify installed binary.
	verifyingLine := i18n.T("正在验证安装结果…")
	emit(InstallProgress{Stage: StageVerifying, Percent: 0.96, LastLine: verifyingLine, LogLine: verifyingLine})
	doneMsg := i18n.Tf("%s 安装完成", tool)
	if st := m.CheckStatus(tool); st.Installed {
		doneMsg = i18n.Tf("%s 安装完成：%s", tool, st.ExecutablePath)
	}
	emit(InstallProgress{Stage: StageDone, Percent: 1.0, LastLine: doneMsg, LogLine: doneMsg})
	return nil
}

// ConvertDocument converts a local file to Markdown using MinerU, MarkItDown, or a user-supplied custom command.
func (m *Manager) ConvertDocument(ctx context.Context, tool ToolID, customCmd string, inputPath string, outDir string) (string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", fmt.Errorf("create converter outDir: %w", err)
	}

	if strings.TrimSpace(customCmd) != "" {
		return m.runCustomCommand(ctx, customCmd, inputPath, outDir)
	}

	st := m.CheckStatus(tool)
	if !st.Installed {
		return "", errors.New(i18n.Tf("未检测到 %s，请先在设置中一键安装", tool))
	}

	switch tool {
	case ToolMarkItDown:
		outFile := filepath.Join(outDir, "output.md")
		var outBuf bytes.Buffer
		cmd := exec.CommandContext(ctx, st.ExecutablePath, inputPath, "-o", outFile)
		HideCommandWindow(cmd)
		cmd.Env = m.BuildUVEnv(false)
		cmd.Stdout = &outBuf
		var errBuf bytes.Buffer
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			return "", errors.New(i18n.Tf("markitdown 执行失败: %v (%s)", err, strings.TrimSpace(errBuf.String())))
		}
		if raw, err := os.ReadFile(outFile); err == nil && strings.TrimSpace(string(raw)) != "" {
			return strings.TrimSpace(string(raw)), nil
		}
		md := strings.TrimSpace(outBuf.String())
		if md == "" {
			return "", errors.New(i18n.T("markitdown 返回空内容"))
		}
		return md, nil

	case ToolMinerU:
		// MinerU v4+ (`mineru parse ...`) requires its local doclib server to be running.
		// Start it automatically when needed; fall back to legacy magic-pdf (`-p/-o`) for older binaries.
		if err := m.ensureMinerUServerStarted(ctx, st.ExecutablePath); err != nil {
			if errors.Is(err, errMinerUServerUnsupported) || isMinerUParseUnsupported(err.Error()) {
				// Older MinerU builds without a background server can still run `parse` directly.
				md, errText, pErr := m.parseWithMinerU(ctx, st.ExecutablePath, inputPath, outDir)
				if pErr == nil {
					return md, nil
				}
				if isMinerUParseUnsupported(errText) {
					return m.runMinerULegacy(ctx, st.ExecutablePath, inputPath, outDir)
				}
				return "", errors.New(i18n.Tf("mineru 执行失败: %v (%s)", pErr, errText))
			}
			return "", errors.New(i18n.Tf("mineru 本地服务启动失败: %v", err))
		}
		md, errText, err := m.parseWithMinerU(ctx, st.ExecutablePath, inputPath, outDir)
		if err == nil {
			return md, nil
		}
		// The server may have stopped between the status check and parse; restart once and retry.
		if isMinerUServerNotRunning(errText) {
			if startErr := m.ensureMinerUServerStarted(ctx, st.ExecutablePath); startErr == nil {
				md, errText, err = m.parseWithMinerU(ctx, st.ExecutablePath, inputPath, outDir)
				if err == nil {
					return md, nil
				}
			} else if errors.Is(startErr, errMinerUServerUnsupported) || isMinerUParseUnsupported(startErr.Error()) {
				return m.runMinerULegacy(ctx, st.ExecutablePath, inputPath, outDir)
			} else {
				return "", errors.New(i18n.Tf("mineru 本地服务启动失败: %v", startErr))
			}
		}
		// Fall back to legacy `-p <path> -o <dir>` only when the binary does not recognize `parse`.
		if isMinerUParseUnsupported(errText) ||
			strings.Contains(strings.ToLower(filepath.Base(st.ExecutablePath)), "magic-pdf") {
			return m.runMinerULegacy(ctx, st.ExecutablePath, inputPath, outDir)
		}
		return "", errors.New(i18n.Tf("mineru 执行失败: %v (%s)", err, errText))

	default:
		return "", fmt.Errorf("unsupported converter tool: %s", tool)
	}
}

// parseWithMinerU runs `mineru parse`, automatically retrying with `--tier flash` when the
// default quality tier needs a parse-server that is not configured on this machine.
func (m *Manager) parseWithMinerU(ctx context.Context, execPath, inputPath, outDir string) (string, string, error) {
	md, errText, err := m.runMinerUParse(ctx, execPath, inputPath, outDir, "")
	if err == nil {
		return md, "", nil
	}
	// MinerU 4.4+ only exposes basic/standard/advanced tiers when a parse-server is configured
	// (local managed or mineru.net remote). Fall back to `--tier flash` so text-layer documents
	// still parse out of the box instead of failing outright.
	if isMinerUQualityTierUnavailable(errText) {
		return m.runMinerUParse(ctx, execPath, inputPath, outDir, "flash")
	}
	return md, errText, err
}

const (
	mineruServerStatusTimeout = 10 * time.Second
	mineruServerStartTimeout  = 90 * time.Second
	mineruServerReadyTimeout  = 45 * time.Second
	mineruParseWaitSeconds    = 300
	mineruParseTotalBudget    = 15 * time.Minute
)

var errMinerUServerUnsupported error = localizedError("当前 MinerU 版本不支持 server 子命令")

// ensureMinerUServerStarted guarantees the local MinerU doclib server is running and ready
// to accept `mineru parse` requests. It is safe for concurrent callers.
func (m *Manager) ensureMinerUServerStarted(ctx context.Context, execPath string) error {
	m.mineruServerMu.Lock()
	defer m.mineruServerMu.Unlock()

	running, raw, err := m.queryMinerUServerStatus(ctx, execPath)
	if errors.Is(err, errMinerUServerUnsupported) || isMinerUCommandUnsupported(raw) {
		return errMinerUServerUnsupported
	}
	if running {
		return nil
	}

	startCtx, startCancel := context.WithTimeout(ctx, mineruServerStartTimeout)
	defer startCancel()
	startCmd := exec.CommandContext(startCtx, execPath, "server", "start")
	HideCommandWindow(startCmd)
	startCmd.Env = m.BuildUVEnv(false)
	var out bytes.Buffer
	startCmd.Stdout = &out
	startCmd.Stderr = &out
	if startErr := startCmd.Run(); startErr != nil {
		startOut := strings.TrimSpace(out.String())
		if isMinerUCommandUnsupported(startOut) {
			return errMinerUServerUnsupported
		}
		if startOut != "" {
			return fmt.Errorf("%v (%s)", startErr, startOut)
		}
		return startErr
	}

	// `mineru server start` returns once the background process is spawned, before it is ready.
	deadline := time.Now().Add(mineruServerReadyTimeout)
	for {
		running, _, err = m.queryMinerUServerStatus(ctx, execPath)
		if err == nil && running {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	detail := strings.TrimSpace(out.String())
	if detail != "" {
		return errors.New(i18n.Tf("服务启动后未就绪：%s", detail))
	}
	return errors.New(i18n.T("服务启动后未就绪"))
}

// StartMinerUServer starts the local MinerU doclib server if it is not already running.
// It is called from the UI ("启动 MinerU 服务") so users can recover without a terminal.
func (m *Manager) StartMinerUServer(ctx context.Context) error {
	st := m.CheckStatus(ToolMinerU)
	if !st.Installed {
		return errors.New(i18n.T("未检测到 MinerU，请先在设置中一键安装"))
	}
	if err := m.ensureMinerUServerStarted(ctx, st.ExecutablePath); err != nil {
		if errors.Is(err, errMinerUServerUnsupported) {
			return errors.New(i18n.T("当前 MinerU 版本无需单独启动本地服务，请直接重新解析"))
		}
		return errors.New(i18n.Tf("MinerU 本地服务启动失败：%v", err))
	}
	return nil
}

// queryMinerUServerStatus checks whether the MinerU local server is running.
// Note: MinerU 4.4.x `mineru server status` exits with code 0 even when the server is stopped
// (printing "服务未在运行。"), so exit code alone must never be trusted.
func (m *Manager) queryMinerUServerStatus(ctx context.Context, execPath string) (bool, string, error) {
	stCtx, cancel := context.WithTimeout(ctx, mineruServerStatusTimeout)
	cmd := exec.CommandContext(stCtx, execPath, "server", "status", "--json")
	HideCommandWindow(cmd)
	cmd.Env = m.BuildUVEnv(false)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	runErr := cmd.Run()
	cancel()
	raw := strings.TrimSpace(out.String())
	if runErr == nil {
		if running, ok := parseMinerUServerRunningJSON(raw); ok {
			return running, raw, nil
		}
	}
	if isMinerUCommandUnsupported(raw) {
		return false, raw, errMinerUServerUnsupported
	}

	// Fallback for versions without `--json`: run plain `server status` and inspect the text.
	stCtx2, cancel2 := context.WithTimeout(ctx, mineruServerStatusTimeout)
	defer cancel2()
	plainCmd := exec.CommandContext(stCtx2, execPath, "server", "status")
	HideCommandWindow(plainCmd)
	plainCmd.Env = m.BuildUVEnv(false)
	var plainOut bytes.Buffer
	plainCmd.Stdout = &plainOut
	plainCmd.Stderr = &plainOut
	plainErr := plainCmd.Run()
	plainRaw := strings.TrimSpace(plainOut.String())
	if plainRaw == "" {
		plainRaw = raw
	}
	if isMinerUCommandUnsupported(plainRaw) {
		return false, plainRaw, errMinerUServerUnsupported
	}
	if isMinerUServerNotRunning(plainRaw) {
		return false, plainRaw, nil
	}
	if plainErr == nil && plainRaw != "" {
		return true, plainRaw, nil
	}
	if plainErr != nil {
		return false, plainRaw, plainErr
	}
	if runErr != nil {
		return false, plainRaw, runErr
	}
	return false, plainRaw, nil
}

// parseMinerUServerRunningJSON extracts the `running` boolean from `mineru server status --json`.
func parseMinerUServerRunningJSON(raw string) (bool, bool) {
	s := strings.TrimSpace(raw)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return false, false
	}
	var payload struct {
		Running *bool `json:"running"`
	}
	if err := json.Unmarshal([]byte(s[start:end+1]), &payload); err != nil || payload.Running == nil {
		return false, false
	}
	return *payload.Running, true
}

func isMinerUServerNotRunning(text string) bool {
	lower := strings.ToLower(text)
	for _, marker := range []string{"服务未在运行", "未在运行", "未运行", "not running", "is stopped", "not started"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func isMinerUCommandUnsupported(text string) bool {
	lower := strings.ToLower(text)
	for _, marker := range []string{"no such command", "unknown command", "unrecognized command", "invalid choice"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func isMinerUParseUnsupported(text string) bool {
	if isMinerUCommandUnsupported(text) {
		return true
	}
	lower := strings.ToLower(text)
	return strings.Contains(lower, "unrecognized arguments")
}

func isMinerUQualityTierUnavailable(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "no basic, standard, or advanced engine available") ||
		strings.Contains(lower, "no basic, standard, or advanced tier available") ||
		strings.Contains(lower, "quality_tier_unavailable") ||
		strings.Contains(lower, "no_engine") ||
		strings.Contains(lower, "local parse-server is disabled")
}

func isMinerUParseStillInProgress(text string) bool {
	return strings.Contains(text, "解析仍在进行中") ||
		strings.Contains(text, "Parse still in progress") ||
		strings.Contains(text, "解析未在") ||
		strings.Contains(text, "did not finish within") ||
		strings.Contains(text, "parse_wait_timeout")
}

// runMinerUParse invokes MinerU v4+ `mineru parse` with a generous wait budget and automatically
// re-attaches when MinerU returns early with "still in progress" (it suggests re-running the same command).
func (m *Manager) runMinerUParse(ctx context.Context, execPath, inputPath, outDir, tier string) (string, string, error) {
	outFile := filepath.Join(outDir, "output.md")
	deadline := time.Now().Add(mineruParseTotalBudget)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	waitSeconds := mineruParseWaitSeconds
	omitWait := false
	omitTier := false

	for {
		args := []string{
			"parse", inputPath,
			"--pages", "all",
			"--format", "markdown",
			"--no-marker",
			"-o", outFile,
		}
		if !omitWait {
			wait := waitSeconds
			if remain := int(time.Until(deadline).Seconds()); remain > 0 && remain < wait {
				wait = remain
			}
			if wait < 1 {
				wait = 1
			}
			args = append(args, "--wait", strconv.Itoa(wait))
		}
		if tier = strings.TrimSpace(tier); tier != "" && !omitTier {
			args = append(args, "--tier", tier)
		}

		cmd := exec.CommandContext(ctx, execPath, args...)
		HideCommandWindow(cmd)
		cmd.Env = m.BuildUVEnv(false)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err := cmd.Run()

		outText := strings.TrimSpace(outBuf.String())
		errText := strings.TrimSpace(errBuf.String())
		if errText == "" {
			errText = outText
		} else if outText != "" {
			errText = errText + "\n" + outText
		}

		if err == nil {
			if raw, rErr := os.ReadFile(outFile); rErr == nil && strings.TrimSpace(string(raw)) != "" {
				return strings.TrimSpace(string(raw)), "", nil
			}
			if md, fErr := findGeneratedMarkdown(outDir); fErr == nil && strings.TrimSpace(md) != "" {
				return strings.TrimSpace(md), "", nil
			}
			if outText != "" && !isMinerUParseStillInProgress(outText) &&
				!strings.HasPrefix(outText, "已写入") && !strings.HasPrefix(outText, "Written to") {
				return outText, "", nil
			}
			err = errors.New(i18n.T("mineru 执行完成但未输出 Markdown 内容"))
		}

		if ctx.Err() != nil {
			return "", errText, ctx.Err()
		}
		lowerErr := strings.ToLower(errText)
		// Compatibility with older v3 builds that don't recognize --wait / --tier.
		if !omitWait && strings.Contains(lowerErr, "--wait") &&
			(strings.Contains(lowerErr, "unrecognized") || strings.Contains(lowerErr, "no such option") || strings.Contains(lowerErr, "unexpected")) {
			omitWait = true
			continue
		}
		if !omitTier && strings.Contains(lowerErr, "--tier") &&
			(strings.Contains(lowerErr, "unrecognized") || strings.Contains(lowerErr, "no such option") || strings.Contains(lowerErr, "unexpected")) {
			omitTier = true
			continue
		}
		if isMinerUParseStillInProgress(errText) && time.Now().Before(deadline) {
			continue
		}
		return "", errText, err
	}
}

func (m *Manager) runMinerULegacy(ctx context.Context, execPath, inputPath, outDir string) (string, error) {
	legacyCmd := exec.CommandContext(ctx, execPath, "-p", inputPath, "-o", outDir)
	HideCommandWindow(legacyCmd)
	legacyCmd.Env = m.BuildUVEnv(false)
	var combined bytes.Buffer
	legacyCmd.Stdout = &combined
	legacyCmd.Stderr = &combined
	if legErr := legacyCmd.Run(); legErr != nil {
		return "", errors.New(i18n.Tf("mineru 执行失败: %v (%s)", legErr, strings.TrimSpace(combined.String())))
	}
	return findGeneratedMarkdown(outDir)
}

func (m *Manager) runCustomCommand(ctx context.Context, customCmd, inputPath, outDir string) (string, error) {
	outFile := filepath.Join(outDir, "output.md")
	expanded := strings.NewReplacer(
		"{input}", inputPath,
		"{output_dir}", outDir,
		"{output}", outFile,
	).Replace(customCmd)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", expanded)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", expanded)
	}
	HideCommandWindow(cmd)
	cmd.Dir = outDir
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", errors.New(i18n.Tf("自定义解析命令执行失败: %v (%s)", err, strings.TrimSpace(errBuf.String())))
	}
	if raw, err := os.ReadFile(outFile); err == nil && strings.TrimSpace(string(raw)) != "" {
		return string(raw), nil
	}
	if md, err := findGeneratedMarkdown(outDir); err == nil && strings.TrimSpace(md) != "" {
		return md, nil
	}
	if stdoutMD := strings.TrimSpace(outBuf.String()); stdoutMD != "" {
		return stdoutMD, nil
	}
	return "", errors.New(i18n.T("自定义解析命令未输出 Markdown 内容"))
}

func findGeneratedMarkdown(dir string) (string, error) {
	var bestPath string
	var bestSize int64 = -1
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			if info, err := d.Info(); err == nil && info.Size() > bestSize {
				bestSize = info.Size()
				bestPath = path
			}
		}
		return nil
	})
	if bestPath == "" {
		return "", errors.New(i18n.T("未在输出目录中找到生成的 Markdown 文件"))
	}
	raw, err := os.ReadFile(bestPath)
	if err != nil {
		return "", fmt.Errorf("read generated markdown: %w", err)
	}
	return string(raw), nil
}

func defaultUVDownloadURL(useChinaMirror bool) string {
	var asset string
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "arm64" {
			asset = "uv-aarch64-pc-windows-msvc.zip"
		} else {
			asset = "uv-x86_64-pc-windows-msvc.zip"
		}
	case "darwin":
		if runtime.GOARCH == "arm64" {
			asset = "uv-aarch64-apple-darwin.tar.gz"
		} else {
			asset = "uv-x86_64-apple-darwin.tar.gz"
		}
	default:
		if runtime.GOARCH == "arm64" {
			asset = "uv-aarch64-unknown-linux-gnu.tar.gz"
		} else {
			asset = "uv-x86_64-unknown-linux-gnu.tar.gz"
		}
	}
	base := "https://github.com/astral-sh/uv/releases/latest/download/" + asset
	if useChinaMirror {
		return "https://gh-proxy.com/" + base
	}
	return base
}

func (m *Manager) downloadPortableUV(ctx context.Context, dlURL, destPath string, onChunk func(pct float64, line string)) error {
	client := m.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return fmt.Errorf("build uv download request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download uv: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download uv HTTP %d", resp.StatusCode)
	}

	tmpArchive := destPath + ".download"
	defer os.Remove(tmpArchive)

	out, err := os.Create(tmpArchive)
	if err != nil {
		return fmt.Errorf("create temp uv file: %w", err)
	}
	total := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	lastReport := time.Time{}

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return fmt.Errorf("write temp uv archive: %w", werr)
			}
			downloaded += int64(n)
			if onChunk != nil && time.Since(lastReport) >= 120*time.Millisecond {
				lastReport = time.Now()
				pct := 0.5
				if total > 0 {
					pct = float64(downloaded) / float64(total)
				}
				onChunk(pct, i18n.Tf("下载 uv 中… %.1f MB", float64(downloaded)/(1024*1024)))
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				break
			}
			_ = out.Close()
			return fmt.Errorf("read uv download stream: %w", rerr)
		}
	}
	if err := out.Close(); err != nil {
		return err
	}

	if strings.HasSuffix(strings.ToLower(dlURL), ".zip") {
		return extractBinaryFromZip(tmpArchive, filepath.Base(destPath), destPath)
	}
	if strings.HasSuffix(strings.ToLower(dlURL), ".tar.gz") || strings.HasSuffix(strings.ToLower(dlURL), ".tgz") {
		return extractBinaryFromTarGz(tmpArchive, filepath.Base(destPath), destPath)
	}
	// Raw binary fallback (useful for tests or direct binary mirrors).
	if err := os.Rename(tmpArchive, destPath); err != nil {
		return fmt.Errorf("move uv binary: %w", err)
	}
	_ = os.Chmod(destPath, 0o755)
	return nil
}

func extractBinaryFromZip(archivePath, targetName, destPath string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open uv zip: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Base(f.Name), targetName) {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return writeExecutable(destPath, rc)
		}
	}
	return fmt.Errorf("binary %q not found in uv zip", targetName)
}

func extractBinaryFromTarGz(archivePath, targetName, destPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open uv gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read uv tar: %w", err)
		}
		if hdr.Typeflag == tar.TypeReg && strings.EqualFold(filepath.Base(hdr.Name), targetName) {
			return writeExecutable(destPath, tr)
		}
	}
	return fmt.Errorf("binary %q not found in uv tar.gz", targetName)
}

func writeExecutable(destPath string, r io.Reader) error {
	tmp := destPath + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, destPath)
}

func defaultRunCommand(ctx context.Context, name string, args []string, env []string, dir string, onLine func(string)) error {
	cmd := exec.CommandContext(ctx, name, args...)
	HideCommandWindow(cmd)
	cmd.Dir = dir
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var mu sync.Mutex
	safeEmit := func(line string) {
		if onLine == nil {
			return
		}
		mu.Lock()
		onLine(line)
		mu.Unlock()
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = SplitProgressLines(stdout, safeEmit)
	}()
	go func() {
		defer wg.Done()
		_ = SplitProgressLines(stderr, safeEmit)
	}()

	wg.Wait()
	return cmd.Wait()
}
