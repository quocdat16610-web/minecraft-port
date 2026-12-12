//go:build linux

package platform

import (
	"os/exec"
	"syscall"
)

// setPdeathsig: nếu lõi Crossplay bị tắt đột ngột (Android giết app) thì Java/playit con cũng tắt theo.
func setPdeathsig(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}
