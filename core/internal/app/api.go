package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"crossplay/internal/datadir"
	"crossplay/internal/mods"
	"crossplay/internal/platform"
	"crossplay/internal/plugins"
	"crossplay/internal/setup"
)

// ------------------------------------------------------------- xác thực

type auth struct {
	mu       sync.Mutex
	sessions map[string]time.Time
	fails    int
	lockTill time.Time
}

func isLoopback(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (a *App) pinOK(pin string) bool {
	want := a.Settings().RemotePIN
	return len(pin) == len(want) && subtle.ConstantTimeCompare([]byte(pin), []byte(want)) == 1
}

// Handler trả về toàn bộ HTTP API + giao diện. Truy cập từ máy khác (điều khiển từ xa) cần mã PIN.
func (a *App) Handler(ui http.Handler) http.Handler {
	au := &auth{sessions: map[string]time.Time{}}
	mux := http.NewServeMux()
	a.routes(mux, au)
	mux.Handle("/", ui)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		local := isLoopback(r)
		if local {
			// chặn trang web lạ gọi API (DNS rebinding / CSRF)
			host, _, _ := net.SplitHostPort(r.Host)
			if host != "127.0.0.1" && host != "localhost" {
				http.Error(w, "forbidden", 403)
				return
			}
		}
		if r.Method == http.MethodPost {
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				http.Error(w, "forbidden", 403)
				return
			}
		}
		if !local && strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/login" && r.URL.Path != "/api/ping" {
			c, err := r.Cookie("cxh_session")
			au.mu.Lock()
			exp, ok := time.Time{}, false
			if err == nil {
				exp, ok = au.sessions[c.Value]
			}
			au.mu.Unlock()
			if !ok || time.Now().After(exp) {
				writeErr(w, 401, errors.New("cần mã PIN"))
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func ok(w http.ResponseWriter) { writeJSON(w, map[string]bool{"ok": true}) }

func post(h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, 405, errors.New("POST only"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		h(w, r)
	}
}

func decode(r *http.Request, v any) error { return json.NewDecoder(r.Body).Decode(v) }

func (a *App) routes(mux *http.ServeMux, au *auth) {
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"app": "crossplay-host", "version": Version, "local": isLoopback(r)})
	})
	mux.HandleFunc("/api/login", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ PIN string }
		decode(r, &b)
		au.mu.Lock()
		defer au.mu.Unlock()
		if time.Now().Before(au.lockTill) {
			writeErr(w, 429, errors.New("nhập sai nhiều lần – thử lại sau 1 phút"))
			return
		}
		if !a.Settings().RemoteEnabled || !a.pinOK(strings.TrimSpace(b.PIN)) {
			au.fails++
			if au.fails >= 5 {
				au.fails, au.lockTill = 0, time.Now().Add(time.Minute)
			}
			writeErr(w, 401, errors.New("mã PIN không đúng (hoặc PC chưa bật điều khiển từ xa)"))
			return
		}
		au.fails = 0
		tok := make([]byte, 24)
		rand.Read(tok)
		t := hex.EncodeToString(tok)
		au.sessions[t] = time.Now().Add(30 * 24 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "cxh_session", Value: t, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 30 * 86400})
		ok(w)
	}))
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		sv, _ := strconv.Atoi(r.URL.Query().Get("srv"))
		nt, _ := strconv.Atoi(r.URL.Query().Get("net"))
		st := a.Status(sv, nt)
		st["local"] = isLoopback(r)
		if !isLoopback(r) {
			s := st["settings"].(Settings)
			s.RemotePIN = "******"
			st["settings"] = s
		}
		writeJSON(w, st)
	})
	mux.HandleFunc("/api/versions", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Versions(r.URL.Query().Get("force") == "1")
		if err != nil {
			writeErr(w, 502, err)
			return
		}
		writeJSON(w, map[string]any{"versions": v})
	})
	mux.HandleFunc("/api/start", post(func(w http.ResponseWriter, r *http.Request) {
		if err := a.StartManual(); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/stop", post(func(w http.ResponseWriter, r *http.Request) {
		a.CancelAutoRestart()
		go a.Stop()
		ok(w)
	}))
	mux.HandleFunc("/api/netmode", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Mode string }
		decode(r, &b)
		if err := a.SetNetMode(b.Mode); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/settings", post(func(w http.ResponseWriter, r *http.Request) {
		var s Settings
		if err := decode(r, &s); err != nil {
			writeErr(w, 400, err)
			return
		}
		if !isLoopback(r) { // từ xa không được đổi PIN / tắt điều khiển từ xa
			cur := a.Settings()
			s.RemotePIN, s.RemoteEnabled = cur.RemotePIN, cur.RemoteEnabled
		}
		if err := a.UpdateSettings(s); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/command", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Command string }
		decode(r, &b)
		if err := a.Command(b.Command); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/player", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Action, Name string
			Bedrock      bool
		}
		decode(r, &b)
		if err := a.PlayerAction(b.Action, b.Name, b.Bedrock); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/whitelist", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ On bool }
		decode(r, &b)
		if err := a.SetWhitelist(b.On); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/playit/link", post(func(w http.ResponseWriter, r *http.Request) { a.PlayitLinkNow(); ok(w) }))
	mux.HandleFunc("/api/data/old", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		writeJSON(w, map[string]any{"current": a.Base, "found": datadir.Find(a.AppExe, a.Base)})
	})
	mux.HandleFunc("/api/data/use", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		var b struct{ Path string }
		decode(r, &b)
		okPath := false
		for _, o := range datadir.Find(a.AppExe, a.Base) {
			if o.Path == b.Path {
				okPath = true
			}
		}
		if !okPath {
			writeErr(w, 400, errors.New("thư mục không nằm trong danh sách dữ liệu cũ tìm thấy"))
			return
		}
		if err := datadir.WritePointer(a.AppExe, b.Path); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
		go a.RestartApp()
	}))
	mux.HandleFunc("/api/data/default", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		datadir.ClearPointer(a.AppExe)
		ok(w)
		go a.RestartApp()
	}))
	mux.HandleFunc("/api/playit/existing", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		writeJSON(w, map[string]any{"found": a.playit.FindExisting()})
	})
	mux.HandleFunc("/api/playit/use", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		var b struct{ Path, Secret string }
		decode(r, &b)
		if err := a.PlayitUseSecret(b.Path, b.Secret); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/playit/reset", post(func(w http.ResponseWriter, r *http.Request) { a.PlayitReset(); ok(w) }))
	mux.HandleFunc("/api/direct/check", post(func(w http.ResponseWriter, r *http.Request) { go a.CheckPorts(); ok(w) }))
	mux.HandleFunc("/api/firewall", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		if err := a.OpenFirewall(); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/open-folder", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		var b struct{ Which string }
		decode(r, &b)
		dir := a.Base
		switch b.Which {
		case "server":
			dir = a.ServerDir
		case "backups":
			os.MkdirAll(a.BackupDir, 0o755)
			dir = a.BackupDir
		case "clientmods":
			os.MkdirAll(a.Mods.ClientDir, 0o755)
			dir = a.Mods.ClientDir
		case "minecraft":
			if d := mods.MinecraftDir(); d != "" {
				os.MkdirAll(filepath.Join(d, "mods"), 0o755)
				dir = filepath.Join(d, "mods")
			}
		}
		platform.OpenFolder(dir)
		ok(w)
	}))
	mux.HandleFunc("/api/open-url", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ URL string }
		decode(r, &b)
		if isLoopback(r) && (strings.HasPrefix(b.URL, "https://playit.gg/") || strings.HasPrefix(b.URL, "https://aka.ms/")) {
			platform.OpenURL(b.URL)
		}
		ok(w)
	}))
	mux.HandleFunc("/api/world/select", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Level string }
		decode(r, &b)
		if err := a.SelectWorld(b.Level); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/backup", post(func(w http.ResponseWriter, r *http.Request) {
		name, err := a.BackupNow()
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, map[string]string{"name": name})
	}))
	mux.HandleFunc("/api/backup/restore", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Name string }
		decode(r, &b)
		level, err := a.RestoreBackup(b.Name)
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, map[string]string{"level": level})
	}))
	mux.HandleFunc("/api/backup/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, 405, errors.New("POST only"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<30)
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		defer f.Close()
		name := filepath.Base(hdr.Filename)
		if !strings.HasSuffix(strings.ToLower(name), ".zip") {
			writeErr(w, 400, errors.New("chỉ nhận file .zip"))
			return
		}
		name = "tai-len-" + time.Now().Format("2006-01-02_15-04-05") + ".zip"
		os.MkdirAll(a.BackupDir, 0o755)
		out, err := os.Create(filepath.Join(a.BackupDir, name))
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		_, err = io.Copy(out, f)
		out.Close()
		if err != nil {
			os.Remove(filepath.Join(a.BackupDir, name))
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, map[string]string{"name": name})
	})
	mux.HandleFunc("/api/backup/download", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.BackupPath(r.URL.Query().Get("name"))
		if err != nil {
			writeErr(w, 404, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(p)+`"`)
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("/api/autostart", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		var b struct{ On bool }
		decode(r, &b)
		if err := platform.SetAutostart(b.On, a.AppExe); err != nil {
			writeErr(w, 400, err)
			return
		}
		ok(w)
	}))
	mux.HandleFunc("/api/quit", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính"))
			return
		}
		ok(w)
		go func() {
			a.CancelAutoRestart()
			a.Stop()
			a.NetLog.Addf("Crossplay Host đã thoát.")
			time.Sleep(500 * time.Millisecond)
			os.Exit(0)
		}()
	}))
	mux.HandleFunc("/api/mods", func(w http.ResponseWriter, r *http.Request) {
		mc := mods.MinecraftDir()
		_, mcErr := os.Stat(mc)
		writeJSON(w, map[string]any{
			"server": a.Mods.List("server"), "client": a.Mods.List("client"), "suggested": mods.Suggested,
			"gameVersion": a.GameVersion(), "serverType": a.Settings().ServerType, "needRestart": a.NeedRestart(),
			"minecraftDir": mc, "minecraftDirOK": mc != "" && mcErr == nil, "canInstallLocal": isLoopback(r) && mc != "",
		})
	})
	mux.HandleFunc("/api/mods/search", func(w http.ResponseWriter, r *http.Request) {
		hits, err := a.Mods.Search(r.URL.Query().Get("q"), a.GameVersion(), r.URL.Query().Get("target"))
		if err != nil {
			writeErr(w, 502, err)
			return
		}
		writeJSON(w, map[string]any{"hits": hits})
	})
	mux.HandleFunc("/api/mods/install", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Target, ID string }
		decode(r, &b)
		done, err := a.Mods.Install(b.Target, strings.TrimSpace(b.ID), a.GameVersion())
		if len(done) > 0 && b.Target == "server" {
			a.PluginsChanged()
		}
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"installed": done})
	}))
	mux.HandleFunc("/api/mods/remove", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Target, File string }
		decode(r, &b)
		if err := a.Mods.Remove(b.Target, b.File); err != nil {
			writeErr(w, 400, err)
			return
		}
		if b.Target == "server" {
			a.PluginsChanged()
		}
		ok(w)
	}))
	mux.HandleFunc("/api/mods/enable", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Target, File string
			On           bool
		}
		decode(r, &b)
		if err := a.Mods.SetEnabled(b.Target, b.File, b.On); err != nil {
			writeErr(w, 400, err)
			return
		}
		if b.Target == "server" {
			a.PluginsChanged()
		}
		ok(w)
	}))
	mux.HandleFunc("/api/mods/pack.zip", func(w http.ResponseWriter, r *http.Request) {
		tmp := filepath.Join(a.Base, "downloads", "crossplay-modpack.zip")
		os.MkdirAll(filepath.Dir(tmp), 0o755)
		if err := a.Mods.ExportPack(tmp, a.GameVersion()); err != nil {
			writeErr(w, 400, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="crossplay-modpack.zip"`)
		http.ServeFile(w, r, tmp)
	})
	mux.HandleFunc("/api/mods/install-launcher", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính của bạn"))
			return
		}
		n, err := a.Mods.InstallToLauncher(mods.MinecraftDir())
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		a.NetLog.Addf("Đã chép %d mod vào %s", n, filepath.Join(mods.MinecraftDir(), "mods"))
		writeJSON(w, map[string]any{"count": n, "dir": filepath.Join(mods.MinecraftDir(), "mods")})
	}))
	mux.HandleFunc("/api/mods/install-fabric-client", post(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			writeErr(w, 403, errors.New("chỉ làm được trên chính máy tính của bạn"))
			return
		}
		game := a.GameVersion()
		if game == "" {
			writeErr(w, 400, errors.New("chưa biết phiên bản Minecraft của server"))
			return
		}
		id, body, err := setup.FabricClientProfile(game)
		if err == nil {
			err = mods.InstallFabricProfile(mods.MinecraftDir(), id, body)
		}
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		a.NetLog.Addf("Đã cài Fabric cho TLauncher: %s", id)
		writeJSON(w, map[string]string{"id": id})
	}))
	mux.HandleFunc("/api/latency", post(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.MeasureLatency()) }))
	mux.HandleFunc("/api/restart", post(func(w http.ResponseWriter, r *http.Request) { go a.Restart(); ok(w) }))
	mux.HandleFunc("/api/plugins", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"installed": a.Plugins.List(), "suggested": plugins.Suggested,
			"gameVersion": a.PluginGameVersion(), "needRestart": a.NeedRestart()})
	})
	mux.HandleFunc("/api/plugins/search", func(w http.ResponseWriter, r *http.Request) {
		hits, err := a.Plugins.Search(r.URL.Query().Get("q"), a.PluginGameVersion())
		if err != nil {
			writeErr(w, 502, err)
			return
		}
		writeJSON(w, map[string]any{"hits": hits})
	})
	mux.HandleFunc("/api/plugins/install", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ ID string }
		decode(r, &b)
		done, err := a.Plugins.Install(strings.TrimSpace(b.ID), a.PluginGameVersion())
		if len(done) > 0 {
			a.PluginsChanged()
		}
		if err != nil {
			writeErr(w, 400, err)
			return
		}
		writeJSON(w, map[string]any{"installed": done})
	}))
	mux.HandleFunc("/api/plugins/remove", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ File string }
		decode(r, &b)
		if err := a.Plugins.Remove(b.File); err != nil {
			writeErr(w, 400, err)
			return
		}
		a.PluginsChanged()
		ok(w)
	}))
	mux.HandleFunc("/api/plugins/enable", post(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			File string
			On   bool
		}
		decode(r, &b)
		if err := a.Plugins.SetEnabled(b.File, b.On); err != nil {
			writeErr(w, 400, err)
			return
		}
		a.PluginsChanged()
		ok(w)
	}))
	mux.HandleFunc("/api/qr", func(w http.ResponseWriter, r *http.Request) {
		t := r.URL.Query().Get("text")
		if t == "" || len(t) > 300 {
			writeErr(w, 400, errors.New("text"))
			return
		}
		png, err := qrcode.Encode(t, qrcode.Medium, 256)
		if err != nil {
			writeErr(w, 500, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	})
}
