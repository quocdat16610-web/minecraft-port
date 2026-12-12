//go:build !linux && !windows

package platform

import "os/exec"

func setPdeathsig(cmd *exec.Cmd) {}
