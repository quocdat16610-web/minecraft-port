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
	"crossplay/internal/platform"
	"crossplay/web"
)

const uiAddr = "127.0.0.1:25599"
const remoteAddr = "0.0.0.0:25600"

func main() {
	exe, _ := os.Executable()
	base := filepath.Join(filepath.Dir(exe), "CrossplayHost-data")
	if d := os.Getenv("CROSSPLAY_DATA"); d != "" {
		base = d
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		fatal("Không tạo được thư mục dữ liệu: " + err.Error())
	}
	url := "http://" + uiAddr
	ln, err := net.Listen("tcp", uiAddr)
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
	h := a.Handler(web.Handler())

	fmt.Println("==========================================================")
	fmt.Println("  Crossplay Host " + app.Version + " – Minecraft Java + Bedrock chơi chung")
	fmt.Println("==========================================================")
	fmt.Println("Giao diện: " + url)
	fmt.Println("Hãy bấm \"Tắt server\" trong giao diện trước khi đóng cửa sổ này")
	fmt.Println("(đóng cửa sổ = tắt luôn server và tunnel).")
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
	if os.Getenv("CROSSPLAY_NO_WINDOW") == "" {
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

// remoteListener mở cổng 25600 cho điện thoại điều khiển từ xa khi người dùng bật (cần mã PIN).
func remoteListener(a *app.App, h http.Handler) {
	var srv *http.Server
	for {
		on := a.Settings().RemoteEnabled
		if on && srv == nil {
			ln, err := net.Listen("tcp", remoteAddr)
			if err == nil {
				srv = &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
				go srv.Serve(ln)
				a.NetLog.Addf("Điều khiển từ xa: bật ở cổng 25600 (cần mã PIN).")
			}
		} else if !on && srv != nil {
			srv.Close()
			srv = nil
			a.NetLog.Addf("Điều khiển từ xa: đã tắt.")
		}
		time.Sleep(2 * time.Second)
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
