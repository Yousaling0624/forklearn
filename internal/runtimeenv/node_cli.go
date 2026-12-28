package runtimeenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"forklearn/internal/i18n"
)

type localizedError string

func (e localizedError) Error() string { return i18n.T(string(e)) }

// ErrNodeNotInstalled is returned when neither Node.js (npm) nor Bun is available on the system.
var ErrNodeNotInstalled error = localizedError("未检测到本机 Node.js / npm 或 Bun 运行环境")

// NodeEnvStatus describes detected Node.js, npm, and Bun installations.
type NodeEnvStatus struct {
	NodeInstalled bool
	NodePath      string
	NodeVersion   string
	NpmPath       string
	BunInstalled  bool
	BunPath       string
	BunVersion    string
}

// Available reports whether a JavaScript package manager (npm or bun) is ready to install CLI agents.
func (s NodeEnvStatus) Available() bool {
	return (s.NodeInstalled && s.NpmPath != "") || (s.BunInstalled && s.BunPath != "")
}

// NodeInstallGuide holds user-facing installation guidance when Node/Bun is missing.
type NodeInstallGuide struct {
	DownloadURL  string
	QuickCommand string
	PlatformName string
}

// GetNodeInstallGuide returns OS-appropriate Node.js installation links and one-click copy commands.
func GetNodeInstallGuide() NodeInstallGuide {
	switch runtime.GOOS {
	case "windows":
		return NodeInstallGuide{
			DownloadURL:  "https://nodejs.org/zh-cn/download",
			QuickCommand: "winget install OpenJS.NodeJS.LTS",
			PlatformName: "Windows",
		}
	case "darwin":
		return NodeInstallGuide{
			DownloadURL:  "https://nodejs.org/zh-cn/download",
			QuickCommand: "brew install node",
			PlatformName: "macOS",
		}
	default:
		return NodeInstallGuide{
			DownloadURL:  "https://nodejs.org/zh-cn/download",
			QuickCommand: "curl -fsSL https://bun.sh/install | bash",
			PlatformName: "Linux",
		}
	}
}

// CLIInstallSpec defines how a local AI Agent CLI is installed and authenticated.
type CLIInstallSpec struct {
	ID           string
	DisplayName  string
	NpmPackage   string
	PrivateDir   bool // true for Pi: installed privately inside <data_dir>/runtime/pi
	LoginArgs    []string
	LoginCommand string
}

var cliInstallSpecs = map[string]CLIInstallSpec{
	"pi": {
		ID:           "pi",
		DisplayName:  "Pi",
		NpmPackage:   "@mariozechner/pi-coding-agent",
		PrivateDir:   true,
		LoginArgs:    []string{"login"},
		LoginCommand: "pi login",
	},
	"claude": {
		ID:           "claude",
		DisplayName:  "Claude Code",
		NpmPackage:   "@anthropic-ai/claude-code",
		PrivateDir:   false,
		LoginArgs:    []string{"login"},
		LoginCommand: "claude login",
	},
	"codex": {
		ID:           "codex",
		DisplayName:  "Codex CLI",
		NpmPackage:   "@openai/codex",
		PrivateDir:   false,
		LoginArgs:    []string{"login"},
		LoginCommand: "codex login",
	},
	"agy": {
		ID:           "agy",
		DisplayName:  "Antigravity CLI (agy)",
		NpmPackage:   "@antigravity/cli",
		PrivateDir:   false,
		LoginArgs:    []string{"auth", "login"},
		LoginCommand: "agy auth login",
	},
	"gemini": {
		ID:           "gemini",
		DisplayName:  "Gemini CLI",
		NpmPackage:   "@google/gemini-cli",
		PrivateDir:   false,
		LoginArgs:    nil,
		LoginCommand: "gemini",
	},
	"opencode": {
		ID:           "opencode",
		DisplayName:  "OpenCode",
		NpmPackage:   "opencode-ai",
		PrivateDir:   false,
		LoginArgs:    []string{"auth", "login"},
		LoginCommand: "opencode auth login",
	},
}

// LookupCLIInstallSpec returns the install and login specification for a supported CLI agent.
func LookupCLIInstallSpec(cliID string) (CLIInstallSpec, bool) {
	spec, ok := cliInstallSpecs[strings.ToLower(strings.TrimSpace(cliID))]
	return spec, ok
}

// PiDir returns the private installation directory for the built-in Pi kernel.
func (m *Manager) PiDir() string {
	return filepath.Join(m.runtimeDir, "pi")
}

// PiBinPath returns the expected executable path of Pi inside the private runtime directory.
func (m *Manager) PiBinPath() string {
	name := "pi"
	if runtime.GOOS == "windows" {
		name = "pi.cmd"
	}
	return filepath.Join(m.PiDir(), "node_modules", ".bin", name)
}

// DetectNodeEnv probes the system for Node.js, npm, and Bun.
func (m *Manager) DetectNodeEnv(ctx context.Context) NodeEnvStatus {
	lookPath := exec.LookPath
	var st NodeEnvStatus

	if p, err := lookPath("node"); err == nil {
		st.NodeInstalled = true
		st.NodePath = p
		st.NodeVersion = m.quickVersion(ctx, p, "--version")
	}
	if p, err := lookPath("npm"); err == nil {
		st.NpmPath = p
	} else if runtime.GOOS == "windows" {
		if p, err := lookPath("npm.cmd"); err == nil {
			st.NpmPath = p
		}
	}
	if p, err := lookPath("bun"); err == nil {
		st.BunInstalled = true
		st.BunPath = p
		st.BunVersion = m.quickVersion(ctx, p, "--version")
	}
	return st
}

func (m *Manager) quickVersion(ctx context.Context, exe string, arg string) string {
	runner := m.CmdRunner
	if runner == nil {
		runner = defaultRunCommand
	}
	var firstLine string
	_ = runner(ctx, exe, []string{arg}, os.Environ(), "", func(line string) {
		if firstLine == "" && strings.TrimSpace(line) != "" {
			firstLine = strings.TrimSpace(line)
		}
	})
	return firstLine
}

const chinaNPMRegistry = "https://registry.npmmirror.com"

// InstallCLIAgent installs Pi privately into <runtime>/pi or installs another supported Agent CLI globally.
// If neither Node.js/npm nor Bun is detected, it returns ErrNodeNotInstalled so the UI can show installation guidance.
func (m *Manager) InstallCLIAgent(ctx context.Context, cliID string, nodeEnv NodeEnvStatus, useChinaMirror bool, onProgress func(InstallProgress)) error {
	spec, ok := LookupCLIInstallSpec(cliID)
	if !ok {
		return errors.New(i18n.Tf("不支持的 CLI 引擎：%s", cliID))
	}

	emit := func(stage InstallStage, pct float64, line string, errMsg string) {
		if onProgress != nil {
			onProgress(InstallProgress{
				Tool:     ToolID(spec.ID),
				Stage:    stage,
				Percent:  pct,
				LastLine: line,
				LogLine:  line,
				Error:    errMsg,
			})
		}
	}

	emit(StageChecking, 0.05, i18n.Tf("正在检测 Node.js / Bun 环境以安装 %s…", spec.DisplayName), "")
	if !nodeEnv.Available() {
		msg := ErrNodeNotInstalled.Error()
		emit(StageFailed, 0.05, msg, msg)
		return ErrNodeNotInstalled
	}

	var (
		cmdName string
		args    []string
		workDir string
	)

	if spec.PrivateDir {
		piDir := m.PiDir()
		if err := os.MkdirAll(piDir, 0o755); err != nil {
			emit(StageFailed, 0.1, err.Error(), err.Error())
			return fmt.Errorf("create private pi dir: %w", err)
		}
		workDir = piDir
		if nodeEnv.NpmPath != "" {
			cmdName = nodeEnv.NpmPath
			args = []string{"install", "--prefix", piDir, "--no-audit", "--no-fund", spec.NpmPackage}
			if useChinaMirror {
				args = append(args, "--registry="+chinaNPMRegistry)
			}
		} else {
			cmdName = nodeEnv.BunPath
			args = []string{"add", "--cwd", piDir, spec.NpmPackage}
			if useChinaMirror {
				args = append(args, "--registry="+chinaNPMRegistry)
			}
		}
	} else {
		if nodeEnv.NpmPath != "" {
			cmdName = nodeEnv.NpmPath
			args = []string{"install", "-g", "--no-audit", "--no-fund", spec.NpmPackage}
			if useChinaMirror {
				args = append(args, "--registry="+chinaNPMRegistry)
			}
		} else {
			cmdName = nodeEnv.BunPath
			args = []string{"add", "-g", spec.NpmPackage}
			if useChinaMirror {
				args = append(args, "--registry="+chinaNPMRegistry)
			}
		}
	}

	emit(StageInstalling, 0.25, i18n.Tf("执行：%s %s", filepath.Base(cmdName), strings.Join(args, " ")), "")
	runner := m.CmdRunner
	if runner == nil {
		runner = defaultRunCommand
	}

	lineCount := 0
	err := runner(ctx, cmdName, args, os.Environ(), workDir, func(line string) {
		lineCount++
		pct := 0.25 + float64(lineCount)*0.02
		if pct > 0.90 {
			pct = 0.90
		}
		emit(StageInstalling, pct, line, "")
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			emit(StageCanceled, 0, i18n.T("已取消 CLI 安装"), "")
			return context.Canceled
		}
		msg := i18n.Tf("安装 %s 失败：%v", spec.DisplayName, err)
		emit(StageFailed, 0.90, msg, msg)
		return errors.New(msg)
	}

	emit(StageDone, 1.0, i18n.Tf("%s 安装完成", spec.DisplayName), "")
	return nil
}

// LaunchTerminalLogin opens a system terminal window running the CLI's official interactive login command.
func LaunchTerminalLogin(cliID string, executablePath string) error {
	spec, ok := LookupCLIInstallSpec(cliID)
	if !ok {
		return errors.New(i18n.Tf("不支持的 CLI：%s", cliID))
	}

	exe := strings.TrimSpace(executablePath)
	if exe == "" {
		exe = spec.ID
	}

	cmdStr := quoteForShell(exe)
	if len(spec.LoginArgs) > 0 {
		cmdStr += " " + strings.Join(spec.LoginArgs, " ")
	}

	switch runtime.GOOS {
	case "windows":
		// Open a persistent cmd window so the user can complete interactive OAuth/device login.
		c := exec.Command("cmd", "/C", "start", "ForkLearn CLI Login - "+spec.DisplayName, "cmd", "/K", cmdStr)
		return c.Start()
	case "darwin":
		script := fmt.Sprintf(`tell application "Terminal"
activate
do script %q
end tell`, cmdStr)
		return exec.Command("osascript", "-e", script).Start()
	default:
		for _, term := range []struct {
			bin  string
			args []string
		}{
			{"x-terminal-emulator", []string{"-e", "sh", "-c", cmdStr + "; exec sh"}},
			{"gnome-terminal", []string{"--", "sh", "-c", cmdStr + "; exec sh"}},
			{"xterm", []string{"-e", "sh", "-c", cmdStr + "; exec sh"}},
		} {
			if _, err := exec.LookPath(term.bin); err == nil {
				return exec.Command(term.bin, term.args...).Start()
			}
		}
		return errors.New(i18n.Tf("未找到可用的系统终端程序，请手动在终端运行：%s", spec.LoginCommand))
	}
}

func quoteForShell(s string) string {
	if strings.ContainsAny(s, " \t") && !strings.HasPrefix(s, `"`) {
		return `"` + s + `"`
	}
	return s
}
