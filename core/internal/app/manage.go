package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"crossplay/internal/netmode"
	"crossplay/internal/server"
)

var nameRe = regexp.MustCompile(`^\.?[A-Za-z0-9_ ]{2,32}$`)

func cleanName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if !nameRe.MatchString(n) {
		return "", errors.New("tên người chơi không hợp lệ")
	}
	return n, nil
}

func (a *App) requireRunning() error {
	if a.srv.State() != server.Running {
		return errors.New("hãy bật server trước (lệnh cần server đang chạy)")
	}
	return nil
}

// PlayerAction: whitelist-add, whitelist-remove, op, deop, kick, ban, pardon.
// bedrock=true: tên là gamertag Xbox, dùng lệnh fwhitelist của Floodgate.
func (a *App) PlayerAction(action, name string, bedrock bool) error {
	if err := a.requireRunning(); err != nil {
		return err
	}
	n, err := cleanName(name)
	if err != nil {
		return err
	}
	if strings.Contains(n, " ") && !bedrock {
		return errors.New("tên Java không có dấu cách")
	}
	quoted := n
	if strings.Contains(n, " ") {
		quoted = `"` + n + `"`
	}
	// Server Fabric (Minecraft gốc) ở chế độ offline hạ tên về chữ thường khi tra UUID → sai với người chơi TLauncher có chữ hoa.
	if a.Settings().ServerType == "fabric" && !bedrock && !strings.HasPrefix(n, ".") {
		switch action {
		case "whitelist-add", "whitelist-remove":
			if err := server.WhitelistEdit(a.ServerDir, n, action == "whitelist-add"); err != nil {
				return err
			}
			a.SrvLog.Add("> whitelist reload (" + action + " " + n + ")")
			return a.srv.Command("whitelist reload")
		case "op", "deop", "ban", "pardon":
			online := false
			for _, p := range a.srv.Players() {
				if p.Name == n {
					online = true
				}
			}
			if !online {
				return fmt.Errorf("trên server Fabric, lệnh này chỉ dùng được khi %s đang online trong game (để lấy đúng tài khoản). Hãy nhờ họ vào server rồi bấm lại", n)
			}
		}
	}
	var cmd string
	switch action {
	case "whitelist-add":
		if bedrock {
			cmd = "fwhitelist add " + strings.TrimPrefix(quoted, ".")
		} else {
			cmd = "whitelist add " + n
		}
	case "whitelist-remove":
		if bedrock || strings.HasPrefix(n, ".") {
			cmd = "fwhitelist remove " + strings.TrimPrefix(quoted, ".")
		} else {
			cmd = "whitelist remove " + n
		}
	case "op":
		cmd = "op " + quoted
	case "deop":
		cmd = "deop " + quoted
	case "kick":
		cmd = "kick " + quoted + " Bị chủ server mời ra"
	case "ban":
		cmd = "ban " + quoted
	case "pardon":
		cmd = "pardon " + quoted
	default:
		return errors.New("thao tác không hợp lệ")
	}
	a.SrvLog.Add("> " + cmd)
	if err := a.srv.Command(cmd); err != nil {
		return err
	}
	if strings.HasPrefix(action, "whitelist") {
		time.Sleep(1500 * time.Millisecond) // đợi server ghi whitelist.json
	}
	return nil
}

func (a *App) Command(c string) error {
	a.SrvLog.Add("> " + c)
	return a.srv.Command(c)
}

func (a *App) SetWhitelist(on bool) error {
	if err := a.requireRunning(); err != nil {
		return err
	}
	if on {
		return a.srv.Command("whitelist on")
	}
	return a.srv.Command("whitelist off")
}

// --------------------------------------------------------------- world

type Backup struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time string `json:"time"`
}

func (a *App) Backups() []Backup {
	ents, _ := os.ReadDir(a.BackupDir)
	out := []Backup{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Backup{e.Name(), info.Size(), info.ModTime().Format("02/01/2006 15:04")})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// BackupPath trả đường dẫn file backup (chặn ../).
func (a *App) BackupPath(name string) (string, error) {
	if name == "" || name != filepath.Base(name) || !strings.HasSuffix(name, ".zip") {
		return "", errors.New("tên file không hợp lệ")
	}
	p := filepath.Join(a.BackupDir, name)
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("không có file này")
	}
	return p, nil
}

// BackupNow sao lưu world đang dùng; nếu server đang chạy thì tạm tắt lưu tự động cho an toàn.
func (a *App) BackupNow() (string, error) {
	level := a.Settings().Level
	running := a.srv.State() == server.Running
	if running {
		a.srv.Command("save-off")
		a.srv.Command("save-all flush")
		time.Sleep(4 * time.Second)
		defer a.srv.Command("save-on")
	}
	p, err := server.BackupWorld(a.ServerDir, level, a.BackupDir)
	if err != nil {
		return "", err
	}
	a.SrvLog.Addf("[Crossplay] Đã sao lưu world vào %s", filepath.Base(p))
	return filepath.Base(p), nil
}

// RestoreBackup khôi phục world từ file backup (server phải tắt). World được chọn làm world chính.
func (a *App) RestoreBackup(name string) (string, error) {
	if a.srv.State() != server.Stopped {
		return "", errors.New("hãy tắt server trước khi khôi phục world")
	}
	p, err := a.BackupPath(name)
	if err != nil {
		return "", err
	}
	level, err := server.RestoreWorld(a.ServerDir, p)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.settings.Level = level
	a.saveSettings()
	a.mu.Unlock()
	a.SrvLog.Addf("[Crossplay] Đã khôi phục world \"%s\" từ %s", level, name)
	return level, nil
}

func (a *App) SelectWorld(level string) error {
	if !levelRe.MatchString(level) {
		return errors.New("tên world không hợp lệ")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings.Level = level
	a.saveSettings()
	return nil
}

// ----------------------------------------------------------- trạng thái

type Address struct {
	Label   string `json:"label"`
	Java    string `json:"java"`
	Bedrock string `json:"bedrock"`
	BedPort string `json:"bedrockPort"`
	Note    string `json:"note"`
}

func splitHostPort(addr string) (string, string) {
	if i := strings.LastIndex(addr, ":"); i > 0 {
		return addr[:i], addr[i+1:]
	}
	return addr, ""
}

func (a *App) Status(srvSince, netSince int) map[string]any {
	a.mu.Lock()
	phase, detail, pct, errMsg := a.phase, a.detail, a.pct, a.errMsg
	s := a.settings
	ver, java, activeNet := a.activeVer, a.javaExe, a.activeNet
	a.mu.Unlock()
	lanIP := netmode.BestLANIP()
	pl := a.playit.Status()
	dr := a.direct.Status()

	addrs := []Address{{Label: "Cùng Wi-Fi", Java: lanIP, Bedrock: lanIP, BedPort: "19132",
		Note: "TLauncher trên chính máy này dùng: localhost"}}
	switch s.NetMode {
	case "playit":
		ad := Address{Label: "Khác mạng (playit.gg)"}
		if pl.JavaAddr != "" {
			ad.Java = pl.JavaAddr
		}
		if pl.BedrockAdr != "" {
			ad.Bedrock, ad.BedPort = splitHostPort(pl.BedrockAdr)
		}
		addrs = append(addrs, ad)
	case "direct":
		if dr.PublicIP != "" {
			addrs = append(addrs, Address{Label: "Khác mạng (IP công cộng)", Java: dr.PublicIP, Bedrock: dr.PublicIP, BedPort: "19132"})
		}
	}
	wlOn := server.ReadProperty(filepath.Join(a.ServerDir, "server.properties"), "white-list") == "true"
	ram := totalRAMMB()
	return map[string]any{
		"version":     Version,
		"phase":       phase,
		"detail":      detail,
		"pct":         pct,
		"error":       errMsg,
		"settings":    s,
		"activeVer":   ver,
		"javaOK":      java != "",
		"activeNet":   activeNet,
		"geyser":      a.srv.Geyser(),
		"players":     a.srv.Players(),
		"whitelist":   server.ReadNameList(a.ServerDir, "whitelist.json"),
		"ops":         server.ReadNameList(a.ServerDir, "ops.json"),
		"whitelistOn": wlOn,
		"worlds":      server.ListWorlds(a.ServerDir),
		"backups":     a.Backups(),
		"lanIP":       lanIP,
		"ips":         netmode.LocalIPs(),
		"addresses":   addrs,
		"playit":      pl,
		"direct":      dr,
		"srvLog":      a.SrvLog.Since(srvSince),
		"netLog":      a.NetLog.Since(netSince),
		"dataDir":     a.Base,
		"systemRAM":   ram,
		"platform":    runtime.GOOS,
		"fresh":       a.fresh,
		"always":      a.alwaysStats(),
	}
}

func fmtSize(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }
