//go:build windows

package runtimeenv

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// HideCommandWindow prevents Windows GUI applications from flashing a visible
// console/terminal window when spawning background CLI subprocesses.
func HideCommandWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
