package ai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveWindowsCommandUnwrapsNpmCmdShim(t *testing.T) {
	tmp := t.TempDir()

	// Create a fake bundled node.exe next to the shim so the test does not depend on host PATH.
	fakeNode := filepath.Join(tmp, "node.exe")
	if err := os.WriteFile(fakeNode, []byte("fake-node"), 0o755); err != nil {
		t.Fatalf("write fake node: %v", err)
	}

	scriptDir := filepath.Join(tmp, "node_modules", "@mariozechner", "pi-coding-agent", "dist")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatalf("mkdir scriptDir: %v", err)
	}
	scriptPath := filepath.Join(scriptDir, "cli.js")
	if err := os.WriteFile(scriptPath, []byte("console.log('ok')"), 0o644); err != nil {
		t.Fatalf("write cli.js: %v", err)
	}

	shimPath := filepath.Join(tmp, "pi.cmd")
	shimContent := `@ECHO off
GOTO start
:find_dp0
SET dp0=%~dp0
EXIT /b
:start
SETLOCAL
CALL :find_dp0
IF EXIST "%dp0%\node.exe" (
  SET "_prog=%dp0%\node.exe"
) ELSE (
  SET "_prog=node"
)
endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "%_prog%"  "%dp0%\node_modules\@mariozechner\pi-coding-agent\dist\cli.js" %*
`
	if err := os.WriteFile(shimPath, []byte(shimContent), 0o644); err != nil {
		t.Fatalf("write pi.cmd: %v", err)
	}

	origArgs := []string{"-p", "line1\nline2", "--no-session"}
	exe, args, isBatch := ResolveWindowsCommand(shimPath, origArgs)
	if isBatch {
		t.Fatalf("expected shim to be unwrapped, got isBatch=true")
	}
	if exe != fakeNode {
		t.Fatalf("expected exe=%q, got %q", fakeNode, exe)
	}
	if len(args) != len(origArgs)+1 {
		t.Fatalf("expected %d args, got %d: %v", len(origArgs)+1, len(args), args)
	}
	if args[0] != scriptPath {
		t.Fatalf("expected args[0]=%q, got %q", scriptPath, args[0])
	}
	if args[2] != "line1\nline2" {
		t.Fatalf("expected multi-line prompt preserved verbatim, got %q", args[2])
	}
}

func TestSanitizeBatchArgsFlattensNewlines(t *testing.T) {
	in := []string{"-p", "第一行\r\n\r\n第二行\n第三行", "--flag"}
	out := SanitizeBatchArgs(in)
	if strings.ContainsAny(out[1], "\r\n") {
		t.Fatalf("expected newlines removed, got %q", out[1])
	}
	if out[1] != "第一行 | 第二行 | 第三行" {
		t.Fatalf("unexpected sanitized arg: %q", out[1])
	}
	if out[0] != "-p" || out[2] != "--flag" {
		t.Fatalf("unexpected non-multiline args: %v", out)
	}
}

func TestNormalizePromptTextOmitsHeaderForSinglePrompt(t *testing.T) {
	got := NormalizePromptText(ChatRequest{Prompt: "  请提取 PDF 内容  "})
	if got != "请提取 PDF 内容" {
		t.Fatalf("expected bare prompt without header, got %q", got)
	}

	withSys := NormalizePromptText(ChatRequest{
		SystemPrompt: "你是助教",
		Prompt:       "解释词法分析",
	})
	if !strings.Contains(withSys, "你是助教") || !strings.Contains(withSys, "## 当前问题\n解释词法分析") {
		t.Fatalf("expected structured sections when system prompt is present, got %q", withSys)
	}
}
