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

// Các hàm 24/7 chỉ có ý nghĩa trên Windows (Android dùng WakeLock trong HostService).
func KeepAwake(on bool)                      {}
func SetAutostart(on bool, exe string) error { return errors.New("chỉ hỗ trợ trên Windows") }
func AutostartEnabled() bool                 { return false }
func HideConsole()                           {}
func AutostartSupported() bool               { return false }

// RestartSelf chạy lại chương trình (tiến trình mới thoát khỏi nhóm tiến trình của bản đang chạy).
func RestartSelf(exe string, args, env []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	return cmd.Start()
}
