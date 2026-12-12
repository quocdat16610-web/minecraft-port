//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

// HideWindow: tiến trình con (Java, playit) không bật cửa sổ console riêng.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// KillChildrenOnExit: đóng cửa sổ Crossplay Host thì mọi tiến trình con cũng tắt theo.
func KillChildrenOnExit() {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return
	}
	windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

func findEdge() string {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		p := filepath.Join(os.Getenv(env), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// OpenAppWindow mở giao diện như một cửa sổ app riêng (Edge --app), không có thanh địa chỉ.
func OpenAppWindow(url, profileDir string) {
	if edge := findEdge(); edge != "" {
		cmd := exec.Command(edge, "--app="+url, "--user-data-dir="+profileDir,
			"--no-first-run", "--disable-features=Translate", "--window-size=1180,860")
		// Edge không thuộc job: tắt Crossplay Host thì cửa sổ báo "mất kết nối".
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
		if cmd.Start() == nil {
			return
		}
		cmd = exec.Command(edge, "--app="+url, "--user-data-dir="+profileDir, "--no-first-run")
		if cmd.Start() == nil {
			return
		}
	}
	OpenURL(url)
}

func OpenFolder(path string) { exec.Command("explorer", path).Start() }

// OpenFirewall thêm luật Windows Firewall (Windows sẽ hỏi quyền Admin một lần).
func OpenFirewall(dataDir, appExe, javaExe, playitExe string) error {
	rule := func(args string) string {
		return "netsh advfirewall firewall add rule name=\"Crossplay Host\" dir=in action=allow " + args + " profile=any\r\n"
	}
	s := "@echo off\r\nnetsh advfirewall firewall delete rule name=\"Crossplay Host\" >nul 2>&1\r\n" +
		rule("protocol=TCP localport=25565,19132,25600") +
		rule("protocol=UDP localport=19132,19133,25601") +
		rule(fmt.Sprintf("program=\"%s\"", appExe))
	for _, p := range []string{javaExe, playitExe} {
		if p == "" {
			continue
		}
		// Xoá cả luật CHẶN do lỡ bấm Cancel ở hộp thoại tường lửa trước đó.
		s += fmt.Sprintf("netsh advfirewall firewall delete rule name=all program=\"%s\" >nul 2>&1\r\n", p) + rule(fmt.Sprintf("program=\"%s\"", p))
	}
	script := filepath.Join(dataDir, "mo-tuong-lua.cmd")
	if err := os.WriteFile(script, []byte(s), 0o644); err != nil {
		return err
	}
	ps := fmt.Sprintf("Start-Process -FilePath '%s' -Verb RunAs -Wait -WindowStyle Hidden", script)
	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps)
	HideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("không mở được tường lửa (bạn đã bấm \"No\"?): %v %s", err, out)
	}
	return nil
}
