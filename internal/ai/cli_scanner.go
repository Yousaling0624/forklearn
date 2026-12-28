package ai

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"forklearn/internal/i18n"
	"forklearn/internal/runtimeenv"
)

// CLIStatus describes the detected installation and authentication state of a local Agent CLI.
type CLIStatus struct {
	Kind           CLIID
	Name           string
	Installed      bool
	ExecutablePath string
	Version        string
	LoggedIn       bool
	LoginDetail    string
	LoginCommand   string
}

type cliMeta struct {
	Kind             CLIID
	Name             string
	BinNames         []string
	LoginCommand     string
	EnvKeys          []string
	AuthFiles        []string // relative to user home dir
	AppDataAuthFiles []string // relative to APPDATA / LOCALAPPDATA on Windows
}

var cliMetas = map[CLIID]cliMeta{
	CLIPi: {
		Kind:         CLIPi,
		Name:         "Pi",
		BinNames:     []string{"pi"},
		LoginCommand: "pi login",
		EnvKeys:      []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "PI_API_KEY"},
		AuthFiles:    []string{".pi/agent/auth.json", ".pi/agent/models.json", ".pi/agent/settings.json", ".pi/auth.json", ".config/pi/auth.json"},
	},
	CLIClaude: {
		Kind:         CLIClaude,
		Name:         "Claude Code",
		BinNames:     []string{"claude"},
		LoginCommand: "claude login",
		EnvKeys:      []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"},
		AuthFiles:    []string{".claude/.credentials.json", ".claude/credentials.json", ".claude.json", ".claude/settings.json", ".claude/settings.local.json", ".config/claude/credentials.json"},
	},
	CLICodex: {
		Kind:         CLICodex,
		Name:         "Codex CLI",
		BinNames:     []string{"codex"},
		LoginCommand: "codex login",
		EnvKeys:      []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
		AuthFiles:    []string{".codex/auth.json", ".codex/credentials.json", ".codex/config.toml", ".config/codex/auth.json"},
	},
	CLIAgy: {
		Kind:             CLIAgy,
		Name:             "Antigravity CLI (agy)",
		BinNames:         []string{"agy"},
		LoginCommand:     "agy auth login",
		EnvKeys:          []string{"AGY_API_KEY", "ANTIGRAVITY_API_KEY", "GEMINI_API_KEY"},
		AuthFiles:        []string{".agy/auth.json", ".config/agy/auth.json", ".antigravity/auth.json", ".gemini/antigravity/auth.json", ".gemini/antigravity/oauth_creds.json", ".gemini/antigravity/settings.json"},
		AppDataAuthFiles: []string{"Antigravity/auth.json", "Antigravity/User/globalStorage/storage.json", "agy/auth.json"},
	},
	CLIGemini: {
		Kind:         CLIGemini,
		Name:         "Gemini CLI",
		BinNames:     []string{"gemini"},
		LoginCommand: "gemini",
		EnvKeys:      []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
		AuthFiles:    []string{".gemini/oauth_creds.json", ".gemini/google_accounts.json", ".gemini/settings.json", ".gemini/.env"},
	},
	CLIOpenCode: {
		Kind:             CLIOpenCode,
		Name:             "OpenCode",
		BinNames:         []string{"opencode"},
		LoginCommand:     "opencode auth login",
		EnvKeys:          []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "OPENCODE_API_KEY"},
		AuthFiles:        []string{".local/share/opencode/auth.json", ".config/opencode/auth.json", ".config/opencode/opencode.json", ".opencode/auth.json"},
		AppDataAuthFiles: []string{"opencode/auth.json"},
	},
}

// CLIScanner probes the local machine and private runtime directory for all 6 supported Agent CLIs.
type CLIScanner struct {
	RuntimeDir   string
	HomeDir      string
	LookPathFn   func(file string) (string, error)
	StatFn       func(name string) (os.FileInfo, error)
	GetenvFn     func(key string) string
	RunVersionFn func(ctx context.Context, exe string) string
}

// NewCLIScanner creates a CLIScanner anchored to runtimeDir.
func NewCLIScanner(runtimeDir string) *CLIScanner {
	home, _ := os.UserHomeDir()
	return &CLIScanner{
		RuntimeDir:   runtimeDir,
		HomeDir:      home,
		LookPathFn:   exec.LookPath,
		StatFn:       os.Stat,
		GetenvFn:     os.Getenv,
		RunVersionFn: defaultProbeCLIVersion,
	}
}

// ScanAll probes all 6 supported CLIs concurrently while preserving canonical order.
func (s *CLIScanner) ScanAll(ctx context.Context) []CLIStatus {
	out := make([]CLIStatus, len(AllCLIIDs))
	var wg sync.WaitGroup
	wg.Add(len(AllCLIIDs))
	for i, kind := range AllCLIIDs {
		go func(idx int, k CLIID) {
			defer wg.Done()
			out[idx] = s.ScanOne(ctx, k)
		}(i, kind)
	}
	wg.Wait()
	return out
}

// ScanOne probes a single CLI for installation path, version, and non-blocking login state.
func (s *CLIScanner) ScanOne(ctx context.Context, kind CLIID) CLIStatus {
	meta, ok := cliMetas[kind]
	if !ok {
		return CLIStatus{Kind: kind, Name: string(kind)}
	}
	st := CLIStatus{
		Kind:         kind,
		Name:         meta.Name,
		LoginCommand: meta.LoginCommand,
	}

	exePath := s.findExecutable(kind, meta.BinNames)
	if exePath == "" {
		st.LoginDetail = i18n.T("未安装")
		return st
	}
	st.Installed = true
	st.ExecutablePath = exePath

	if s.RunVersionFn != nil {
		vCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		st.Version = s.RunVersionFn(vCtx, exePath)
		cancel()
	}

	loggedIn, detail := s.detectLogin(meta)
	st.LoggedIn = loggedIn
	st.LoginDetail = detail
	return st
}

func (s *CLIScanner) findExecutable(kind CLIID, binNames []string) string {
	statFn := s.StatFn
	if statFn == nil {
		statFn = os.Stat
	}
	lookPath := s.LookPathFn
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	// 1. Check private runtime directory first for Pi (<data_dir>/runtime/pi/node_modules/.bin/pi).
	if kind == CLIPi && strings.TrimSpace(s.RuntimeDir) != "" {
		candidates := platformBinCandidates("pi")
		for _, cand := range candidates {
			for _, dir := range []string{
				filepath.Join(s.RuntimeDir, "pi", "node_modules", ".bin"),
				filepath.Join(s.RuntimeDir, "bin"),
			} {
				p := filepath.Join(dir, cand)
				if info, err := statFn(p); err == nil && !info.IsDir() {
					return p
				}
			}
		}
	}

	// 2. Check system PATH.
	for _, name := range binNames {
		for _, cand := range platformBinCandidates(name) {
			if p, err := lookPath(cand); err == nil && p != "" {
				return p
			}
		}
	}

	// 3. On Windows, GUI launches often have a reduced PATH omitting user CLI directories.
	if runtime.GOOS == "windows" {
		getenv := s.GetenvFn
		if getenv == nil {
			getenv = os.Getenv
		}
		for _, dir := range windowsCLISearchDirs(s.HomeDir, getenv) {
			for _, name := range binNames {
				for _, cand := range platformBinCandidates(name) {
					p := filepath.Join(dir, cand)
					if info, err := statFn(p); err == nil && !info.IsDir() {
						return p
					}
				}
			}
		}
	}
	return ""
}

func windowsCLISearchDirs(homeDir string, getenv func(string) string) []string {
	var dirs []string
	seen := make(map[string]struct{})
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(dir))
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		dirs = append(dirs, dir)
	}

	if strings.TrimSpace(homeDir) != "" {
		add(filepath.Join(homeDir, ".local", "bin"))
		add(filepath.Join(homeDir, ".gemini", "antigravity", "bin"))
		add(filepath.Join(homeDir, ".bun", "bin"))
		add(filepath.Join(homeDir, "scoop", "shims"))
		add(filepath.Join(homeDir, ".opencode", "bin"))
	}
	if getenv != nil {
		if appData := strings.TrimSpace(getenv("APPDATA")); appData != "" {
			add(filepath.Join(appData, "npm"))
			add(filepath.Join(appData, "Antigravity", "bin"))
		}
		if localAppData := strings.TrimSpace(getenv("LOCALAPPDATA")); localAppData != "" {
			add(filepath.Join(localAppData, "Programs", "OpenAI", "Codex", "bin"))
			add(filepath.Join(localAppData, "agy", "bin"))
			add(filepath.Join(localAppData, "pnpm"))
		}
	}
	return dirs
}

func (s *CLIScanner) detectLogin(meta cliMeta) (bool, string) {
	getenv := s.GetenvFn
	if getenv == nil {
		getenv = os.Getenv
	}
	statFn := s.StatFn
	if statFn == nil {
		statFn = os.Stat
	}

	for _, envKey := range meta.EnvKeys {
		if strings.TrimSpace(getenv(envKey)) != "" {
			return true, i18n.T("已配置环境变量 ") + envKey
		}
	}

	if strings.TrimSpace(s.HomeDir) != "" {
		for _, rel := range meta.AuthFiles {
			p := filepath.Join(s.HomeDir, filepath.FromSlash(rel))
			if info, err := statFn(p); err == nil && !info.IsDir() && info.Size() > 2 {
				return true, i18n.T("已检测到本机登录凭证")
			}
		}
	}

	if runtime.GOOS == "windows" && len(meta.AppDataAuthFiles) > 0 {
		for _, envKey := range []string{"APPDATA", "LOCALAPPDATA"} {
			base := strings.TrimSpace(getenv(envKey))
			if base == "" {
				continue
			}
			for _, rel := range meta.AppDataAuthFiles {
				p := filepath.Join(base, filepath.FromSlash(rel))
				if info, err := statFn(p); err == nil && !info.IsDir() && info.Size() > 2 {
					return true, i18n.T("已检测到本机登录凭证")
				}
			}
		}
	}
	return false, i18n.T("未检测到登录凭证，可点击「终端登录」完成授权")
}

func platformBinCandidates(base string) []string {
	if runtime.GOOS == "windows" {
		return []string{base + ".exe", base + ".cmd", base + ".bat", base}
	}
	return []string{base}
}

func defaultProbeCLIVersion(ctx context.Context, exe string) string {
	resolvedExe, resolvedArgs, isBatch := ResolveWindowsCommand(exe, []string{"--version"})
	if isBatch {
		// Never spawn cmd.exe during background version probing on Windows.
		return ""
	}
	cmd := exec.CommandContext(ctx, resolvedExe, resolvedArgs...)
	runtimeenv.HideCommandWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(out.String(), "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			return truncateRunes(line, 48)
		}
	}
	return ""
}
