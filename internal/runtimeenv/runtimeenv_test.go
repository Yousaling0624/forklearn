package runtimeenv

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestSplitProgressLinesCarriageReturnAndANSI(t *testing.T) {
	raw := "\x1b[32mDownloading wheel\x1b[0m 10%\rDownloading wheel 45%\rDownloading wheel 100%\r\nInstalled mineru\n\r  \rDone!\r"
	var lines []string
	if err := SplitProgressLines(strings.NewReader(raw), func(line string) {
		lines = append(lines, line)
	}); err != nil {
		t.Fatalf("SplitProgressLines error: %v", err)
	}

	want := []string{
		"Downloading wheel 10%",
		"Downloading wheel 45%",
		"Downloading wheel 100%",
		"Installed mineru",
		"Done!",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("got lines %#v, want %#v", lines, want)
	}

	if pct, ok := ParsePercent("Downloading wheel 45%"); !ok || pct != 0.45 {
		t.Fatalf("expected 0.45, got %v (ok=%v)", pct, ok)
	}
}

func TestInstallFailsWhenDiskSpaceInsufficient(t *testing.T) {
	mgr := NewManager(t.TempDir())
	mgr.DiskFreeFn = func(string) (uint64, error) {
		return 100 * 1024 * 1024, nil // 100 MiB
	}

	var stages []InstallStage
	err := mgr.Install(context.Background(), ToolMinerU, InstallOptions{
		MinFreeBytes: 2 * 1024 * 1024 * 1024,
	}, func(p InstallProgress) {
		stages = append(stages, p.Stage)
	})
	if err == nil || !strings.Contains(err.Error(), "磁盘空间不足") {
		t.Fatalf("expected insufficient disk space error, got: %v", err)
	}
	if len(stages) == 0 || stages[len(stages)-1] != StageFailed {
		t.Fatalf("expected final stage StageFailed, got %v", stages)
	}
}

func TestInstallDownloadsUVAndStreamsProgressWithChinaMirror(t *testing.T) {
	// Build a minimal zip containing uv(.exe)
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	binName := "uv"
	if runtime.GOOS == "windows" {
		binName = "uv.exe"
	}
	fw, err := zw.Create("uv-pkg/" + binName)
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	_, _ = fw.Write([]byte("fake-uv-binary"))
	_ = zw.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(zipBuf.Bytes())
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir())
	mgr.DiskFreeFn = func(string) (uint64, error) { return 20 * 1024 * 1024 * 1024, nil }
	mgr.HTTPClient = srv.Client()

	var capturedEnv []string
	var capturedArgs []string
	mgr.CmdRunner = func(ctx context.Context, name string, args []string, env []string, dir string, onLine func(string)) error {
		capturedArgs = append([]string(nil), args...)
		capturedEnv = append([]string(nil), env...)
		// Simulate uv emitting \r-separated progress through SplitProgressLines
		return SplitProgressLines(strings.NewReader("Resolving 20%\rDownloading 80%\rInstalled markitdown\n"), onLine)
	}

	var progress []InstallProgress
	err = mgr.Install(context.Background(), ToolMarkItDown, InstallOptions{
		UseChinaMirror: true,
		UVDownloadURL:  srv.URL + "/uv.zip",
	}, func(p InstallProgress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	if _, err := os.Stat(mgr.UVPath()); err != nil {
		t.Fatalf("expected portable uv binary at %s: %v", mgr.UVPath(), err)
	}

	joinedArgs := strings.Join(capturedArgs, " ")
	if !strings.Contains(joinedArgs, "markitdown[all]") || !strings.Contains(joinedArgs, "tuna.tsinghua.edu.cn") {
		t.Fatalf("unexpected uv args: %q", joinedArgs)
	}
	hasMirrorEnv := false
	for _, kv := range capturedEnv {
		if strings.HasPrefix(kv, "UV_DEFAULT_INDEX=") && strings.Contains(kv, "tuna.tsinghua.edu.cn") {
			hasMirrorEnv = true
			break
		}
	}
	if !hasMirrorEnv {
		t.Fatalf("expected UV_DEFAULT_INDEX mirror in env")
	}

	foundCRLine := false
	for _, p := range progress {
		if p.LogLine == "Downloading 80%" {
			foundCRLine = true
		}
	}
	if !foundCRLine {
		t.Fatalf("expected carriage-return progress line in emitted progress, got %+v", progress)
	}
	if last := progress[len(progress)-1]; last.Stage != StageDone || last.Percent != 1.0 {
		t.Fatalf("expected final StageDone 100%%, got %+v", last)
	}
}

func TestInstallCancellation(t *testing.T) {
	mgr := NewManager(t.TempDir())
	mgr.DiskFreeFn = func(string) (uint64, error) { return 20 * 1024 * 1024 * 1024, nil }
	// Pre-create uv binary so we jump straight to CmdRunner.
	if err := os.MkdirAll(mgr.BinDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mgr.UVPath(), []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	mgr.CmdRunner = func(ctx context.Context, _ string, _ []string, _ []string, _ string, _ func(string)) error {
		cancel()
		return ctx.Err()
	}

	var lastStage InstallStage
	err := mgr.Install(ctx, ToolMinerU, InstallOptions{}, func(p InstallProgress) {
		lastStage = p.Stage
	})
	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if lastStage != StageCanceled {
		t.Fatalf("expected StageCanceled, got %s", lastStage)
	}
}

func TestConvertDocumentCustomCommand(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "sample.txt")
	if err := os.WriteFile(input, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(tmp, "out")
	mgr := NewManager(filepath.Join(tmp, "runtime"))

	var cmdStr string
	if runtime.GOOS == "windows" {
		cmdStr = `echo # Custom Output`
	} else {
		cmdStr = `echo "# Custom Output" > "{output}"`
	}
	md, err := mgr.ConvertDocument(context.Background(), "", cmdStr, input, outDir)
	if err != nil {
		t.Fatalf("ConvertDocument custom command failed: %v", err)
	}
	if !strings.Contains(md, "# Custom Output") {
		t.Fatalf("unexpected custom output: %q", md)
	}
}
