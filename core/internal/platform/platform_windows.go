//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	createNoWindow      = 0x08000000
	aboveNormalPriority = 0x00008000 // ABOVE_NORMAL_PRIORITY_CLASS
)

// HideWindow: tiến trình con (Java, playit) không bật cửa sổ console riêng.
func HideWindow(cmd *exec.Cmd) {
	// Ưu tiên cao hơn bình thường: server/tunnel không bị giật khi máy vừa host vừa chơi game hay chạy chương trình khác.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | aboveNormalPriority}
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

// ---------------------------------------------------------------- 24/7

var awakeCh chan bool

// KeepAwake: bật/tắt chế độ không cho Windows tự ngủ khi server đang chạy (màn hình vẫn được tắt).
// SetThreadExecutionState chỉ có tác dụng trong thời gian luồng gọi nó còn sống, nên dùng một luồng riêng.
func KeepAwake(on bool) {
	if awakeCh == nil {
		awakeCh = make(chan bool, 4)
		go func() {
			runtime.LockOSThread()
			k32 := windows.NewLazySystemDLL("kernel32.dll")
			set := k32.NewProc("SetThreadExecutionState")
			const esContinuous, esSystemRequired = 0x80000000, 0x00000001
			for v := range awakeCh {
				if v {
					set.Call(uintptr(esContinuous | esSystemRequired))
				} else {
					set.Call(uintptr(esContinuous))
				}
			}
		}()
	}
	awakeCh <- on
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// SetAutostart: chạy Crossplay Host (chế độ ngầm) mỗi khi đăng nhập Windows.
func SetAutostart(on bool, exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("CrossplayHost"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	return k.SetStringValue("CrossplayHost", `"`+exe+`" --background`)
}

func AutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("CrossplayHost")
	return err == nil
}

// HideConsole ẩn cửa sổ đen (chế độ chạy ngầm). Mở lại giao diện bằng cách chạy lại CrossplayHost.exe.
func HideConsole() {
	k32 := windows.NewLazySystemDLL("kernel32.dll")
	u32 := windows.NewLazySystemDLL("user32.dll")
	hwnd, _, _ := k32.NewProc("GetConsoleWindow").Call()
	if hwnd != 0 {
		u32.NewProc("ShowWindow").Call(hwnd, 0) // SW_HIDE
	}
}

func AutostartSupported() bool { return true }

// RestartSelf chạy lại chương trình, tách khỏi job (job của bản cũ sẽ tắt khi bản cũ thoát).
func RestartSelf(exe string, args, env []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
	return cmd.Start()
}
