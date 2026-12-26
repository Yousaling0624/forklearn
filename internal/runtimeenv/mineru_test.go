package runtimeenv

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMain lets the test binary double as a fake `mineru` executable: tests copy the binary into
// <runtime>/tools/bin/mineru(.exe) and set FORKLEARN_FAKE_MINERU_HELPER=1 for the child process.
func TestMain(m *testing.M) {
	if os.Getenv("FORKLEARN_FAKE_MINERU_HELPER") == "1" {
		os.Exit(runFakeMinerU(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeMinerULog(args []string) {
	p := os.Getenv("FORKLEARN_FAKE_MINERU_LOG")
	if p == "" {
		return
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(strings.Join(args, " ") + "\n")
	_ = f.Close()
}

func fakeMinerURunning() bool {
	b, err := os.ReadFile(os.Getenv("FORKLEARN_FAKE_MINERU_STATE"))
	return err == nil && strings.TrimSpace(string(b)) == "running"
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func runFakeMinerU(args []string) int {
	fakeMinerULog(args)
	if len(args) >= 2 && args[0] == "server" {
		switch args[1] {
		case "status":
			// Mirrors MinerU 4.4.x: exit code is 0 even when the server is stopped.
			if hasArg(args[2:], "--json") {
				if fakeMinerURunning() {
					fmt.Print(`{"running": true, "pid": 4242}`)
				} else {
					fmt.Print(`{"running": false}`)
				}
				return 0
			}
			if fakeMinerURunning() {
				fmt.Println("服务正在运行 (PID 4242)")
				return 0
			}
			fmt.Println("服务未在运行。")
			return 0
		case "start":
			_ = os.WriteFile(os.Getenv("FORKLEARN_FAKE_MINERU_STATE"), []byte("running"), 0o644)
			fmt.Println("服务已启动 (PID 4242)")
			return 0
		}
	}
	if len(args) >= 1 && args[0] == "parse" {
		if !fakeMinerURunning() {
			fmt.Fprintln(os.Stderr, "错误: 本地 mineru 服务未运行。请先运行 'mineru server start'。")
			return 1
		}
		if marker := os.Getenv("FORKLEARN_FAKE_MINERU_INPROGRESS_ONCE"); marker != "" {
			if _, err := os.Stat(marker); os.IsNotExist(err) {
				_ = os.WriteFile(marker, []byte("1"), 0o644)
				fmt.Fprintln(os.Stderr, "解析仍在进行中，请稍后重新运行相同命令继续等待。")
				return 1
			}
		}
		tier, out := "", ""
		for i := 0; i < len(args)-1; i++ {
			switch args[i] {
			case "--tier":
				tier = args[i+1]
			case "-o":
				out = args[i+1]
			}
		}
		if os.Getenv("FORKLEARN_FAKE_MINERU_REQUIRE_FLASH") == "1" && tier != "flash" {
			fmt.Fprintln(os.Stderr, "No basic, standard, or advanced engine available. Configure a parse-server or explicitly pass --tier flash.")
			return 1
		}
		if out == "" {
			fmt.Fprintln(os.Stderr, "missing -o")
			return 1
		}
		if err := os.WriteFile(out, []byte("# 解析结果\n\n这是 MinerU 输出的 Markdown。"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("已写入 " + out)
		return 0
	}
	fmt.Fprintf(os.Stderr, "No such command '%s'.\n", strings.Join(args, " "))
	return 1
}

func setupFakeMinerU(t *testing.T) (*Manager, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	mgr := NewManager(t.TempDir())
	if err := os.MkdirAll(mgr.ToolBinDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	name := "mineru"
	if runtime.GOOS == "windows" {
		name = "mineru.exe"
	}
	dst := filepath.Join(mgr.ToolBinDir(), name)
	srcFile, err := os.Open(exe)
	if err != nil {
		t.Fatalf("open test executable: %v", err)
	}
	defer srcFile.Close()
	dstFile, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create fake mineru: %v", err)
	}
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		dstFile.Close()
		t.Fatalf("copy fake mineru: %v", err)
	}
	if err := dstFile.Close(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dst, 0o755)
	}

	state := filepath.Join(t.TempDir(), "mineru-state")
	t.Setenv("FORKLEARN_FAKE_MINERU_HELPER", "1")
	t.Setenv("FORKLEARN_FAKE_MINERU_STATE", state)
	t.Setenv("FORKLEARN_FAKE_MINERU_LOG", filepath.Join(t.TempDir(), "mineru.log"))
	return mgr, state
}

func makeSampleInput(t *testing.T) (string, string) {
	t.Helper()
	tmp := t.TempDir()
	input := filepath.Join(tmp, "chapter.pdf")
	if err := os.WriteFile(input, []byte("%PDF-1.4 sample"), 0o644); err != nil {
		t.Fatal(err)
	}
	return input, filepath.Join(tmp, "out")
}

func readFakeLog(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(os.Getenv("FORKLEARN_FAKE_MINERU_LOG"))
	if err != nil {
		t.Fatalf("read fake mineru log: %v", err)
	}
	var lines []string
	for _, ln := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(ln) != "" {
			lines = append(lines, ln)
		}
	}
	return lines
}

func TestMinerUAutoStartsServerWhenStatusReportsStopped(t *testing.T) {
	mgr, state := setupFakeMinerU(t)
	input, outDir := makeSampleInput(t)

	md, err := mgr.ConvertDocument(context.Background(), ToolMinerU, "", input, outDir)
	if err != nil {
		t.Fatalf("ConvertDocument should auto-start MinerU server, got: %v", err)
	}
	if !strings.Contains(md, "# 解析结果") {
		t.Fatalf("unexpected markdown: %q", md)
	}
	rawState, err := os.ReadFile(state)
	if err != nil || strings.TrimSpace(string(rawState)) != "running" {
		t.Fatalf("expected fake server to be started, state=%q err=%v", string(rawState), err)
	}

	logs := readFakeLog(t)
	started := false
	parsed := false
	for _, ln := range logs {
		if strings.HasPrefix(ln, "server start") {
			started = true
		}
		if strings.HasPrefix(ln, "parse ") {
			parsed = true
			if !strings.Contains(ln, "--wait ") {
				t.Fatalf("expected parse to pass --wait, got: %s", ln)
			}
		}
	}
	if !started || !parsed {
		t.Fatalf("expected server start and parse calls, logs=%v", logs)
	}
}

func TestMinerUAutoRetriesWithFlashTierWhenQualityEngineMissing(t *testing.T) {
	mgr, _ := setupFakeMinerU(t)
	t.Setenv("FORKLEARN_FAKE_MINERU_REQUIRE_FLASH", "1")
	input, outDir := makeSampleInput(t)

	md, err := mgr.ConvertDocument(context.Background(), ToolMinerU, "", input, outDir)
	if err != nil {
		t.Fatalf("expected --tier flash fallback to succeed, got: %v", err)
	}
	if !strings.Contains(md, "解析结果") {
		t.Fatalf("unexpected markdown: %q", md)
	}
	var parseCalls []string
	for _, ln := range readFakeLog(t) {
		if strings.HasPrefix(ln, "parse ") {
			parseCalls = append(parseCalls, ln)
		}
	}
	if len(parseCalls) != 2 {
		t.Fatalf("expected 2 parse attempts (default tier then flash), got %v", parseCalls)
	}
	if strings.Contains(parseCalls[0], "--tier") {
		t.Fatalf("first attempt should not force a tier: %s", parseCalls[0])
	}
	if !strings.Contains(parseCalls[1], "--tier flash") {
		t.Fatalf("second attempt should use --tier flash: %s", parseCalls[1])
	}
}

func TestMinerUParseReattachesWhenStillInProgress(t *testing.T) {
	mgr, _ := setupFakeMinerU(t)
	t.Setenv("FORKLEARN_FAKE_MINERU_INPROGRESS_ONCE", filepath.Join(t.TempDir(), "inprogress.marker"))
	input, outDir := makeSampleInput(t)

	md, err := mgr.ConvertDocument(context.Background(), ToolMinerU, "", input, outDir)
	if err != nil {
		t.Fatalf("expected re-attach after in-progress timeout, got: %v", err)
	}
	if !strings.Contains(md, "解析结果") {
		t.Fatalf("unexpected markdown: %q", md)
	}
	parseCount := 0
	for _, ln := range readFakeLog(t) {
		if strings.HasPrefix(ln, "parse ") {
			parseCount++
		}
	}
	if parseCount != 2 {
		t.Fatalf("expected parse to be re-run once after in-progress notice, got %d calls", parseCount)
	}
}

func TestMinerUServerStatusJSONAndErrorClassifiers(t *testing.T) {
	if running, ok := parseMinerUServerRunningJSON(`{"running": false}`); !ok || running {
		t.Fatalf("expected running=false parsed, got running=%v ok=%v", running, ok)
	}
	if running, ok := parseMinerUServerRunningJSON("log line\n{\"running\": true, \"pid\": 1}\n"); !ok || !running {
		t.Fatalf("expected running=true parsed, got running=%v ok=%v", running, ok)
	}
	if _, ok := parseMinerUServerRunningJSON("服务未在运行。"); ok {
		t.Fatalf("plain text should not parse as JSON status")
	}

	if !isMinerUServerNotRunning("错误: 本地 mineru 服务未运行。请先运行 'mineru server start'。") {
		t.Fatalf("expected server-not-running detection")
	}
	if !isMinerUQualityTierUnavailable("No basic, standard, or advanced engine available") ||
		!isMinerUQualityTierUnavailable("Local parse-server is disabled. Use --tier flash or --remote.") {
		t.Fatalf("expected quality tier unavailable detection")
	}
	if !isMinerUParseStillInProgress("解析仍在进行中，请稍后重新运行相同命令继续等待。") {
		t.Fatalf("expected in-progress detection")
	}
	if !isMinerUParseUnsupported("No such command 'parse'.") {
		t.Fatalf("expected parse-unsupported detection")
	}
	if isMinerUCommandUnsupported("No such option: --json") {
		t.Fatalf("unknown --json option must not be treated as unsupported server subcommand")
	}
}
