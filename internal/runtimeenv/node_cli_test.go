package runtimeenv_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"forklearn/internal/runtimeenv"
)

func TestInstallCLIAgentRequiresNodeOrBun(t *testing.T) {
	mgr := runtimeenv.NewManager(t.TempDir())
	err := mgr.InstallCLIAgent(context.Background(), "pi", runtimeenv.NodeEnvStatus{}, true, nil)
	if !errors.Is(err, runtimeenv.ErrNodeNotInstalled) {
		t.Fatalf("expected ErrNodeNotInstalled, got %v", err)
	}
}

func TestInstallPiPrivateRuntimeAndChinaMirror(t *testing.T) {
	rtDir := t.TempDir()
	mgr := runtimeenv.NewManager(rtDir)

	var gotCmd string
	var gotArgs []string
	var gotDir string
	mgr.CmdRunner = func(ctx context.Context, name string, args []string, _ []string, dir string, onLine func(string)) error {
		gotCmd = name
		gotArgs = append([]string(nil), args...)
		gotDir = dir
		return runtimeenv.SplitProgressLines(strings.NewReader("reify:pi 40%\radded 12 packages\n"), onLine)
	}

	var logs []string
	err := mgr.InstallCLIAgent(context.Background(), "pi", runtimeenv.NodeEnvStatus{
		NodeInstalled: true,
		NodePath:      "/usr/bin/node",
		NpmPath:       "/usr/bin/npm",
	}, true, func(p runtimeenv.InstallProgress) {
		if p.LogLine != "" {
			logs = append(logs, p.LogLine)
		}
	})
	if err != nil {
		t.Fatalf("InstallCLIAgent(pi) error: %v", err)
	}
	if gotCmd != "/usr/bin/npm" {
		t.Fatalf("expected npm command, got %q", gotCmd)
	}
	if gotDir != mgr.PiDir() {
		t.Fatalf("expected private pi dir %q, got %q", mgr.PiDir(), gotDir)
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "--prefix "+mgr.PiDir()) || !strings.Contains(joined, "registry.npmmirror.com") {
		t.Fatalf("expected private prefix and china mirror in args: %v", gotArgs)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "added 12 packages") {
		t.Fatalf("expected streaming install logs, got %v", logs)
	}
}
