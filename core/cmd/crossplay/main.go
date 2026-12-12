// Crossplay Host – một nút bấm để Minecraft Java (TLauncher) và Bedrock chơi chung.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"crossplay/internal/app"
	"crossplay/internal/datadir"
	"crossplay/internal/platform"
	"crossplay/web"
)

const uiAddr = "127.0.0.1:25599"
const remoteAddr = "0.0.0.0:25600"
const discoverAddr = "0.0.0.0:25601"

func main() {
	exe, _ := os.Executable()
	base := datadir.Resolve(exe)
	if err := os.MkdirAll(base, 0o755); err != nil {
		fatal("Không tạo được thư mục dữ liệu: " + err.Error())
	}
	background := false
	for _, arg := range os.Args[1:] {
		if arg == "--background" {
			background = true // chạy ngầm: ẩn cửa sổ đen, không mở giao diện (dùng khi Windows tự khởi động)
		}
	}
	url := "http://" + uiAddr
	ln, err := net.Listen("tcp", uiAddr)
	if err != nil && os.Getenv("CROSSPLAY_RESTART_WAIT") != "" {
		// vừa tự khởi động lại: đợi bản cũ nhả cổng
		for i := 0; i < 40 && err != nil; i++ {
			time.Sleep(500 * time.Millisecond)
			ln, err = net.Listen("tcp", uiAddr)
		}
	}
	if err != nil {
		if alreadyRunning() {
			fmt.Println("Crossplay Host đang chạy rồi – mở lại cửa sổ.")
			platform.OpenAppWindow(url, filepath.Join(base, "ui-profile"))
			time.Sleep(time.Second)
			return
		}
		fatal("Cổng 25599 đang bị chương trình khác dùng: " + err.Error())
	}
	platform.KillChildrenOnExit()

	a := app.New(base, exe, func(s string) { fmt.Println(s) })
	if background {
		platform.HideConsole()
	}
	a.AutoStartIfEnabled()
	h := a.Handler(web.Handler())

	fmt.Println("==========================================================")
	fmt.Println("  Crossplay Host " + app.Version + " – Minecraft Java + Bedrock chơi chung")
	fmt.Println("==========================================================")
	fmt.Println("Giao diện: " + url)
	fmt.Println("Hãy bấm \"Tắt server\" trong giao diện trước khi đóng cửa sổ này")
	fmt.Println("(đóng cửa sổ = tắt luôn server và tunnel).")
	fmt.Println("Chạy 24/7: vào tab 🕒 24/7 để bật tự khởi động lại, chạy khi mở Windows, sao lưu theo lịch.")
	fmt.Println()

	go remoteListener(a, h)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("Đang lưu world và tắt server…")
		a.Stop()
		os.Exit(0)
	}()
	if os.Getenv("CROSSPLAY_NO_WINDOW") == "" && !background {
		go func() {
			time.Sleep(300 * time.Millisecond)
			platform.OpenAppWindow(url, filepath.Join(base, "ui-profile"))
		}()
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fatal(err.Error())
	}
}

// remoteListener mở cổng 25600 cho điện thoại điều khiển từ xa khi người dùng bật (cần mã PIN),
// kèm cổng UDP 25601 để app Android tự tìm thấy máy tính trong mạng.
func remoteListener(a *app.App, h http.Handler) {
	var srv *http.Server
	var disc net.PacketConn
	for {
		on := a.Settings().RemoteEnabled
		if on && srv == nil {
			ln, err := net.Listen("tcp", remoteAddr)
			if err == nil {
				srv = &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
				go srv.Serve(ln)
				a.NetLog.Addf("Điều khiển từ xa: bật ở cổng 25600 (cần mã PIN).")
			}
			if pc, err := net.ListenPacket("udp4", discoverAddr); err == nil {
				disc = pc
				go answerDiscovery(a, pc)
			}
		} else if !on && srv != nil {
			srv.Close()
			srv = nil
			if disc != nil {
				disc.Close()
				disc = nil
			}
			a.NetLog.Addf("Điều khiển từ xa: đã tắt.")
		}
		time.Sleep(2 * time.Second)
	}
}

// answerDiscovery trả lời gói "CROSSPLAY_DISCOVER" (broadcast từ app Android) bằng thông tin máy chủ.
func answerDiscovery(a *app.App, pc net.PacketConn) {
	buf := make([]byte, 256)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if string(buf[:n]) != "CROSSPLAY_DISCOVER" {
			continue
		}
		host, _ := os.Hostname()
		st := a.Status(1<<30, 1<<30)
		b, _ := json.Marshal(map[string]any{
			"app": "crossplay-host", "version": app.Version, "port": 25600,
			"name": a.Settings().Motd, "host": host, "phase": st["phase"],
		})
		pc.WriteTo(b, from)
	}
}

func alreadyRunning() bool {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + uiAddr + "/api/ping")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v map[string]any
	return json.NewDecoder(resp.Body).Decode(&v) == nil && v["app"] == "crossplay-host"
}

func fatal(msg string) {
	fmt.Println("LỖI: " + msg)
	fmt.Println("Nhấn Enter để thoát…")
	fmt.Scanln()
	os.Exit(1)
}
