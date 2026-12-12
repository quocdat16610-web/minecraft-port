// Package platform chứa phần khác nhau giữa Windows / Linux / Android.
package platform

import (
	"os/exec"
	"runtime"
)

// OpenURL mở link bằng trình duyệt mặc định.
func OpenURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
