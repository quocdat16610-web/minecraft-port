//go:build !windows

package platform

import (
	"errors"
	"os/exec"
)

func HideWindow(cmd *exec.Cmd)             { setPdeathsig(cmd) }
func KillChildrenOnExit()                  {}
func OpenAppWindow(url, profileDir string) { OpenURL(url) }
func OpenFolder(path string)               { exec.Command("xdg-open", path).Start() }
func OpenFirewall(_, _, _, _ string) error { return errors.New("chỉ cần trên Windows") }
