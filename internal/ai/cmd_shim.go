package ai

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// Matches npm/pnpm/yarn Windows .cmd shim target script paths such as:
	//   "%_prog%"  "%dp0%\node_modules\...\cli.js" %*
	//   node "%~dp0\..\pkg\bin.mjs" %*
	//   "%basedir%\node.exe" "%basedir%\node_modules\...\index.js" %*
	cmdShimScriptRe = regexp.MustCompile(`(?i)"?%(?:~?dp0|basedir)%\\?([^"\r\n]+?\.(?:m?c?js))"?`)
	cmdShimNodeRe   = regexp.MustCompile(`(?i)(?:^|[\s"])(?:node(?:\.exe)?|%_prog%)`)
)

// ResolveWindowsCommand unwraps Windows npm/Node .cmd/.bat shims into a direct
// (node.exe, [script.js, args...]) invocation so Go launches Node directly via
// CreateProcessW without spawning cmd.exe. This completely eliminates:
//  1. cmd.exe truncating multi-line CLI prompt arguments at the first newline;
//  2. cmd.exe mangling shell metacharacters (& | < > % ^);
//  3. cmd.exe flashing a visible console window in Windows GUI builds.
//
// When exe is not a .cmd/.bat file or cannot be unwrapped, it returns (exe, args, isBatch).
func ResolveWindowsCommand(exe string, args []string) (resolvedExe string, resolvedArgs []string, isBatch bool) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(exe)))
	if ext != ".cmd" && ext != ".bat" {
		return exe, args, false
	}

	raw, err := os.ReadFile(exe)
	if err != nil {
		return exe, args, true
	}
	content := string(raw)
	if !cmdShimNodeRe.MatchString(content) {
		return exe, args, true
	}

	m := cmdShimScriptRe.FindStringSubmatch(content)
	if len(m) < 2 {
		return exe, args, true
	}

	shimDir := filepath.Dir(exe)
	relScript := strings.TrimLeft(strings.ReplaceAll(m[1], "/", `\`), `\`)
	scriptPath := filepath.Clean(filepath.Join(shimDir, relScript))
	if info, statErr := os.Stat(scriptPath); statErr != nil || info.IsDir() {
		return exe, args, true
	}

	nodeExe := findNodeExecutable(shimDir)
	if nodeExe == "" {
		return exe, args, true
	}

	outArgs := make([]string, 0, len(args)+1)
	outArgs = append(outArgs, scriptPath)
	outArgs = append(outArgs, args...)
	return nodeExe, outArgs, false
}

// SanitizeBatchArgs flattens embedded newlines in CLI arguments when falling back
// to a raw .cmd/.bat batch wrapper so cmd.exe cannot truncate the prompt at '\n'.
func SanitizeBatchArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, "\r\n") {
			s := strings.ReplaceAll(a, "\r\n", "\n")
			s = strings.ReplaceAll(s, "\r", "\n")
			lines := strings.Split(s, "\n")
			cleaned := make([]string, 0, len(lines))
			for _, ln := range lines {
				if t := strings.TrimSpace(ln); t != "" {
					cleaned = append(cleaned, t)
				}
			}
			out[i] = strings.Join(cleaned, " | ")
		} else {
			out[i] = a
		}
	}
	return out
}

func findNodeExecutable(shimDir string) string {
	// Prefer a bundled node.exe sitting next to the shim (e.g. portable Node / nvm).
	localNode := filepath.Join(shimDir, "node.exe")
	if info, err := os.Stat(localNode); err == nil && !info.IsDir() {
		return localNode
	}
	for _, cand := range []string{"node.exe", "node"} {
		if p, err := exec.LookPath(cand); err == nil && p != "" {
			return p
		}
	}
	return ""
}
