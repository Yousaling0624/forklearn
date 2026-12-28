//go:build windows

package ai

import (
	"context"
	"os/exec"
	"strconv"
	"time"

	"forklearn/internal/runtimeenv"
)

func prepareProcessCommand(_ *exec.Cmd) {}

// terminateProcessTree force-kills the CLI and every child it spawned. Windows' Process.Kill
// only terminates the direct child, which can leave descendants holding stdout open and make
// stream cancellation hang forever.
func terminateProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	killCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	killer := exec.CommandContext(killCtx, "taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	runtimeenv.HideCommandWindow(killer)
	_ = killer.Run()
	_ = cmd.Process.Kill()
}
