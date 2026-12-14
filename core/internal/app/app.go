// Package app điều phối: tải thành phần, chạy server, đổi chế độ mạng, quản lý người chơi và world.
package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"crossplay/internal/logbuf"
	"crossplay/internal/mods"
	"crossplay/internal/netmode"
	"crossplay/internal/platform"
	"crossplay/internal/plugins"
	"crossplay/internal/server"
	"crossplay/internal/setup"
)

const Version = "1.0.0"

type Settings struct {
	Version         string `json:"version"` // "" = tự chọn bản khuyên dùng
	RAMMB           int    `json:"ramMB"`
	Motd            string `json:"motd"`
	Level           string `json:"level"`
	Gamemode        string `json:"gamemode"`
	Difficulty      string `json:"difficulty"`
	ViewDistance    int    `json:"viewDistance"`
	MaxPlayers      int    `json:"maxPlayers"`
	NetMode         string `json:"netMode"` // lan | playit | direct
	WhitelistLAN    bool   `json:"whitelistLan"`
	WhitelistRemote bool   `json:"whitelistRemote"`
	LoginPlugin     bool   `json:"loginPlugin"`
	// BedrockCompat: "" = Geyser mới nhất; "26.30" = Geyser 2.12.0-b1272 cho điện thoại chưa cập nhật (Bedrock 26.30–26.52)
	BedrockCompat string `json:"bedrockCompat"`
	RemoteEnabled bool   `json:"remoteEnabled"`
	RemotePIN     string `json:"remotePin"`
	// Loại server: "paper" (plugin) hoặc "fabric" (mod). Hydraulic: cho điện thoại thấy khối/vật phẩm của mod (thử nghiệm).
	ServerType string `json:"serverType"`
	Hydraulic  bool   `json:"hydraulic"`
	// Chạy 24/7
	AutoRestart      bool   `json:"autoRestart"`      // tự khởi động lại khi server sập hoặc treo
	AutoStartServer  bool   `json:"autoStartServer"`  // tự mở server khi chạy Crossplay Host
	KeepAwake        bool   `json:"keepAwake"`        // không cho máy ngủ khi server đang chạy (Windows)
	DailyRestart     string `json:"dailyRestart"`     // "HH:MM" hoặc rỗng
	BackupEveryHours int    `json:"backupEveryHours"` // 0 = tắt
	BackupKeep       int    `json:"backupKeep"`       // số bản sao lưu tự động giữ lại
}

func defaults() Settings {
	if runtime.GOOS == "android" {
		// Điện thoại: RAM và tầm nhìn thấp để không bị hệ điều hành giết, máy đỡ nóng.
		ram := 1024
		if totalRAMMB() >= 6000 {
			ram = 1536
		}
		return Settings{RAMMB: ram, Motd: "Server dien thoai", Level: "world", Gamemode: "survival", Difficulty: "easy",
			ViewDistance: 5, MaxPlayers: 5, NetMode: "lan", WhitelistRemote: true, RemotePIN: randomPIN()}
	}
	return Settings{RAMMB: 2048, Motd: "Server cua toi", Level: "world", Gamemode: "survival", Difficulty: "easy",
		ViewDistance: 8, MaxPlayers: 10, NetMode: "lan", WhitelistRemote: true, RemotePIN: randomPIN()}
}

func randomPIN() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return fmt.Sprintf("%06d", n.Int64())
}

type App struct {
	Base      string
	ServerDir string
	BackupDir string
	AppExe    string

	SrvLog *logbuf.Buffer
	NetLog *logbuf.Buffer

	Plugins *plugins.Manager
	Mods    *mods.Manager

	al always

	stopMu    sync.Mutex // tuần tự hoá các lần Tắt
	restartMu sync.Mutex // chặn hai lần Khởi động lại chồng nhau

	srv    *server.Server
	inst   *setup.Installer
	playit *netmode.Playit
	direct *netmode.Direct
	lan    *netmode.LANAnnouncer

	mu          sync.Mutex
	settings    Settings
	phase       string // idle | preparing | starting | running | stopping | error
	detail      string
	pct         int
	errMsg      string
	javaExe     string
	playitExe   string
	activeVer   string
	activeNet   string
	versions    []setup.VersionInfo
	versType    string
	versAt      time.Time
	stopping    bool
	needRestart bool // đã đổi plugin khi server đang chạy
	fresh       bool // thư mục dữ liệu vừa được tạo mới (chưa có settings.json)
}

func New(base, appExe string, echo func(string)) *App {
	_, serr := os.Stat(filepath.Join(base, "settings.json"))
	fresh := serr != nil
	a := &App{Base: base, ServerDir: filepath.Join(base, "server"), BackupDir: filepath.Join(base, "backups"), AppExe: appExe,
		SrvLog: logbuf.New(2000, nil), NetLog: logbuf.New(800, echo), phase: "idle", pct: -1}
	a.fresh = fresh
	a.settings = defaults()
	a.settings.AutoRestart, a.settings.KeepAwake, a.settings.BackupKeep = true, true, 7
	a.settings.ServerType = "paper"
	if b, err := os.ReadFile(filepath.Join(base, "settings.json")); err == nil {
		json.Unmarshal(b, &a.settings)
	}
	if a.settings.RemotePIN == "" {
		a.settings.RemotePIN = randomPIN()
	}
	a.saveSettings()

	a.inst = &setup.Installer{Base: base, Log: func(f string, v ...any) { a.SrvLog.Addf("[Crossplay] "+f, v...) },
		Status: func(label string, pct int) {
			a.mu.Lock()
			a.detail, a.pct = label, pct
			a.mu.Unlock()
		}}
	a.Plugins = &plugins.Manager{Dir: filepath.Join(a.ServerDir, "plugins"), Log: func(f string, v ...any) { a.SrvLog.Addf("[Crossplay] "+f, v...) }}
	os.MkdirAll(a.Plugins.Dir, 0o755)
	a.Mods = &mods.Manager{ServerDir: filepath.Join(a.ServerDir, "mods"), ClientDir: filepath.Join(base, "clientmods"),
		Log: func(f string, v ...any) { a.SrvLog.Addf("[Crossplay] "+f, v...) }}
	a.srv = server.New(a.SrvLog)
	a.srv.Prepare = platform.HideWindow
	a.srv.OnReady = a.onServerReady
	a.srv.OnExit = a.onServerExit
	a.playit = &netmode.Playit{Dir: filepath.Join(base, "playit"), Log: a.NetLog, Prepare: platform.HideWindow,
		Binary: func() (string, error) {
			p, err := a.inst.EnsurePlayit()
			a.mu.Lock()
			a.playitExe = p
			a.mu.Unlock()
			return p, err
		}}
	a.direct = &netmode.Direct{Log: a.NetLog}
	a.lan = &netmode.LANAnnouncer{}
	go a.lan.Run()
	go a.playerLoop()
	go a.watchdogLoop()
	return a
}

func (a *App) saveSettings() {
	b, _ := json.MarshalIndent(a.settings, "", "  ")
	os.WriteFile(filepath.Join(a.Base, "settings.json"), b, 0o600)
}

func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

var levelRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,40}$`)

// UpdateSettings lưu cài đặt (phần lớn có hiệu lực ở lần bật server sau).
func (a *App) UpdateSettings(s Settings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.RAMMB < 512 || s.RAMMB > 32768 {
		return errors.New("RAM không hợp lệ")
	}
	if !levelRe.MatchString(s.Level) {
		return errors.New("tên thế giới chỉ dùng chữ không dấu, số, _ hoặc -")
	}
	s.Motd = strings.TrimSpace(s.Motd)
	if s.Motd == "" {
		s.Motd = "Server cua toi"
	}
	if len([]rune(s.Motd)) > 60 {
		return errors.New("MOTD tối đa 60 ký tự")
	}
	if s.ViewDistance < 3 || s.ViewDistance > 32 {
		s.ViewDistance = 8
	}
	if s.MaxPlayers < 1 || s.MaxPlayers > 200 {
		s.MaxPlayers = 10
	}
	if !regexp.MustCompile(`^\d{6}$`).MatchString(s.RemotePIN) {
		return errors.New("mã PIN phải gồm 6 chữ số")
	}
	if s.ServerType == "" {
		s.ServerType = "paper"
	}
	if s.ServerType != "paper" && s.ServerType != "fabric" {
		return errors.New("loại server không hợp lệ")
	}
	if err := validateAlways(&s); err != nil {
		return err
	}
	if s.BedrockCompat != "" && s.BedrockCompat != "26.30" {
		return errors.New("lựa chọn phiên bản Bedrock không hợp lệ")
	}
	s.NetMode = a.settings.NetMode // đổi chế độ mạng dùng SetNetMode
	a.settings = s
	a.saveSettings()
	return nil
}

func (a *App) setPhase(p, detail string) {
	a.mu.Lock()
	a.phase, a.detail, a.pct = p, detail, -1
	if p != "error" {
		a.errMsg = ""
	}
	a.mu.Unlock()
}

func (a *App) fail(err error) {
	// Nếu server thật sự đang chạy (vd. báo lỗi "đang chạy" do hai yêu cầu trùng nhau) thì chỉ ghi log,
	// không đổi trạng thái sang lỗi kẻo giao diện nói sai về server đang chạy tốt.
	if st := a.srv.State(); st == server.Running || st == server.Starting {
		a.SrvLog.Addf("[Crossplay] Bỏ qua: %v (server đang chạy bình thường)", err)
		return
	}
	a.mu.Lock()
	a.phase, a.errMsg, a.detail = "error", err.Error(), ""
	a.mu.Unlock()
	a.SrvLog.Addf("[Crossplay] LỖI: %v", err)
}

// Versions có cache 20 phút.
func (a *App) Versions(force bool) ([]setup.VersionInfo, error) {
	a.mu.Lock()
	typ := a.settings.ServerType
	if !force && a.versions != nil && a.versType == typ && time.Since(a.versAt) < 20*time.Minute {
		v := a.versions
		a.mu.Unlock()
		return v, nil
	}
	a.mu.Unlock()
	var v []setup.VersionInfo
	var err error
	if typ == "fabric" {
		v, err = setup.FabricVersions()
	} else {
		v, err = setup.Versions()
	}
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.versions, a.versType, a.versAt = v, typ, time.Now()
	a.mu.Unlock()
	return v, nil
}

// --------------------------------------------------------------- bật/tắt

func (a *App) busy() bool {
	return a.phase == "preparing" || a.phase == "starting" || a.phase == "running" || a.phase == "stopping"
}

func (a *App) Start() error {
	a.mu.Lock()
	if a.busy() {
		a.mu.Unlock()
		return errors.New("server đang chạy")
	}
	a.phase, a.detail, a.pct, a.errMsg = "preparing", "Đang chuẩn bị…", -1, ""
	a.stopping = false
	s := a.settings
	a.mu.Unlock()
	go a.prepareAndStart(s)
	return nil
}

func (a *App) cancelled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopping
}

func (a *App) prepareAndStart(s Settings) {
	in := a.inst
	in.Status("Kiểm tra phiên bản", -1)
	vs, err := a.Versions(false)
	if err != nil {
		a.fail(fmt.Errorf("không lấy được danh sách phiên bản (máy có Internet không?): %w", err))
		return
	}
	ver := s.Version
	var info setup.VersionInfo
	found := false
	for _, v := range vs {
		if v.Version == ver {
			info, found = v, true
		}
	}
	if ver == "" || !found {
		rec, ok := setup.Recommended(vs)
		if !ok {
			a.fail(errors.New("không tìm được phiên bản nào vừa ổn định vừa được Geyser hỗ trợ"))
			return
		}
		info = rec
	}
	if s.BedrockCompat == "26.30" && info.Version != setup.GeyserLegacyJava {
		found = false
		for _, v := range vs {
			if v.Version == setup.GeyserLegacyJava {
				info, found = v, true
			}
		}
		if !found {
			a.fail(fmt.Errorf("chế độ Bedrock cũ cần server Minecraft %s nhưng không tìm thấy bản này", setup.GeyserLegacyJava))
			return
		}
		a.SrvLog.Addf("[Crossplay] Chế độ Bedrock cũ chỉ chạy với server %s – tự chuyển sang bản này.", setup.GeyserLegacyJava)
	}
	if !info.Stable {
		a.fail(fmt.Errorf("Minecraft %s mới có bản thử nghiệm. Hãy chọn bản có chữ \"khuyên dùng\"", info.Version))
		return
	}
	if !info.Geyser && s.BedrockCompat == "" {
		a.SrvLog.Addf("[Crossplay] Lưu ý: Geyser chưa ghi là hỗ trợ %s – người chơi Bedrock có thể không vào được.", info.Version)
	}
	java, err := in.EnsureJava(info.JavaMajor)
	if err != nil {
		a.fail(err)
		return
	}
	if a.cancelled() {
		a.setPhase("idle", "")
		return
	}
	var jar string
	if s.ServerType == "fabric" {
		jar, err = a.prepareFabric(in, s, info)
	} else {
		jar, err = a.preparePaper(in, s, info)
	}
	if err != nil {
		a.fail(err)
		return
	}
	if a.cancelled() {
		a.setPhase("idle", "")
		return
	}

	server.ProtectDowngrade(a.ServerDir, s.Level, info.Version, func(f string, v ...any) { a.SrvLog.Addf("[Crossplay] "+f, v...) })
	wl := s.WhitelistLAN
	if s.NetMode != "lan" {
		wl = wl || s.WhitelistRemote
	}
	sim := s.ViewDistance
	if sim > 6 {
		sim = 6
	}
	props := map[string]string{
		"online-mode":            "false", // TLauncher dùng tài khoản offline
		"enforce-secure-profile": "false",
		"server-port":            "25565",
		"motd":                   s.Motd,
		"level-name":             s.Level,
		"gamemode":               s.Gamemode,
		"difficulty":             s.Difficulty,
		"view-distance":          fmt.Sprint(s.ViewDistance),
		"simulation-distance":    fmt.Sprint(sim),
		"max-players":            fmt.Sprint(s.MaxPlayers),
		"spawn-protection":       "0",
		"white-list":             fmt.Sprint(wl),
		"enforce-whitelist":      fmt.Sprint(wl),
		"enable-status":          "true",
	}
	a.mu.Lock()
	a.needRestart = false
	a.javaExe, a.activeVer = java, info.Version
	a.phase, a.detail, a.pct = "starting", "Server đang khởi động (lần đầu mất 1–2 phút)…", -1
	a.mu.Unlock()
	opts := server.Options{Dir: a.ServerDir, Java: java, Jar: jar, RAMMB: s.RAMMB, Props: props,
		Fabric:    s.ServerType == "fabric",
		GeyserCfg: server.GeyserConfig{ServerName: s.Motd, Motd: s.Motd, Fabric: s.ServerType == "fabric"}}
	if runtime.GOOS != "android" && s.ServerType != "fabric" && len(info.Flags) > 0 {
		opts.JVMFlags = info.Flags // cờ GC do PaperMC khuyến nghị: ít khựng (GC pause) hơn cấu hình chung
		a.SrvLog.Addf("[Crossplay] Dùng %d tham số JVM khuyến nghị của PaperMC cho %s.", len(info.Flags), info.Version)
	}
	if runtime.GOOS == "android" {
		opts.Env = setup.AndroidJavaEnv(java, a.Base)
		opts.ExtraFlags = []string{"-Djava.io.tmpdir=" + filepath.Join(a.Base, "tmp"),
			// JRE Android tự build có java.version dạng "25.0.6-internal"; Paper từ chối bản không phải GA trừ khi có cờ này
			"-DPaper.IgnoreJavaVersion=true"}
	}
	for i := 0; i < 60 && a.srv.State() != server.Stopped; i++ { // tiến trình cũ có thể đang tắt nốt
		time.Sleep(500 * time.Millisecond)
	}
	err = a.srv.Start(opts)
	if err != nil {
		a.fail(err)
		return
	}
	a.applyNet(s.NetMode, false)
}

func (a *App) onServerReady() {
	a.mu.Lock()
	if a.phase == "starting" {
		a.phase, a.detail = "running", ""
	}
	motd := a.settings.Motd
	a.mu.Unlock()
	a.lan.Set(true, motd, server.JavaPort)
	a.SrvLog.Addf("[Crossplay] Server đã sẵn sàng.")
	a.srv.RefreshPlayers()
}

func (a *App) onServerExit(unexpected bool) {
	a.lan.Set(false, "", 0)
	a.mu.Lock()
	stopping := a.stopping
	a.mu.Unlock()
	if unexpected && !stopping {
		reason := a.srv.LastExitError()
		if a.handleCrash(reason) {
			a.setPhase("idle", "Server vừa sập – đang tự khởi động lại…")
			return // giữ nguyên tunnel/port, chỉ khởi động lại server
		}
		a.stopNet()
		a.fail(errors.New(reason))
		return
	}
	if !stopping {
		a.setPhase("idle", "")
	}
}

// Stop: gửi "stop" để lưu world, chờ server tắt hẳn rồi mới tắt tunnel/port.
func (a *App) Stop() {
	a.mu.Lock()
	if !a.busy() {
		a.mu.Unlock()
		return
	}
	a.stopping = true
	a.phase, a.detail = "stopping", "Đang lưu world và tắt server…"
	a.mu.Unlock()
	a.stopMu.Lock() // hai lần Tắt cùng lúc: lần sau đợi lần trước xong rồi thấy server đã tắt, không đụng gì thêm
	defer a.stopMu.Unlock()
	a.srv.Stop(90 * time.Second)
	a.lan.Set(false, "", 0)
	a.mu.Lock()
	stillStopping := a.phase == "stopping"
	a.mu.Unlock()
	if stillStopping { // nếu trong lúc đó đã có lần Mở mới (trạng thái khác) thì không được ghi đè
		a.stopNet()
		a.setPhaseIf("stopping", "idle")
	}
}

// setPhaseIf chỉ đổi trạng thái nếu đang đúng ở trạng thái "from".
func (a *App) setPhaseIf(from, to string) {
	a.mu.Lock()
	if a.phase == from {
		a.phase, a.detail, a.pct, a.errMsg = to, "", -1, ""
	}
	a.mu.Unlock()
}

func (a *App) playerLoop() {
	for {
		time.Sleep(10 * time.Second)
		a.srv.RefreshPlayers()
	}
}

// ------------------------------------------------------------ chế độ mạng

func validMode(m string) bool { return m == "lan" || m == "playit" || m == "direct" }

// SetNetMode đổi chế độ mạng; nếu server đang chạy chỉ khởi động lại phần mạng.
func (a *App) SetNetMode(mode string) error {
	if !validMode(mode) {
		return errors.New("chế độ mạng không hợp lệ")
	}
	a.mu.Lock()
	a.settings.NetMode = mode
	a.saveSettings()
	running := a.busy() && a.phase != "stopping"
	a.mu.Unlock()
	if running {
		a.applyNet(mode, true)
	}
	return nil
}

func (a *App) applyNet(mode string, live bool) {
	a.mu.Lock()
	prev := a.activeNet
	a.activeNet = mode
	s := a.settings
	a.mu.Unlock()
	if prev != mode {
		switch prev {
		case "playit":
			a.playit.Stop()
		case "direct":
			a.direct.Stop()
		}
	}
	a.NetLog.Addf("Chế độ mạng: %s", map[string]string{"lan": "Cùng mạng (LAN)", "playit": "Khác mạng – playit.gg", "direct": "Khác mạng – mở port"}[mode])
	switch mode {
	case "playit":
		a.playit.Start()
	case "direct":
		a.direct.Start()
	}
	if live && a.srv.State() == server.Running {
		if mode != "lan" && s.WhitelistRemote {
			a.srv.Command("whitelist on")
			a.NetLog.Addf("Đã bật whitelist vì server mở ra Internet. Thêm bạn bè ở mục Người chơi.")
		} else if mode == "lan" && !s.WhitelistLAN {
			a.srv.Command("whitelist off")
		}
	}
}

func (a *App) stopNet() {
	a.mu.Lock()
	a.activeNet = ""
	a.mu.Unlock()
	a.playit.Stop()
	a.direct.Stop()
}

func (a *App) PlayitReset() {
	a.playit.Reset()
	a.mu.Lock()
	mode, running := a.activeNet, a.busy()
	a.mu.Unlock()
	if mode == "playit" && running {
		a.playit.Start()
	}
}

// PlayitLinkNow cho phép liên kết playit trước khi bật server.
func (a *App) PlayitLinkNow() { a.playit.Start() }

func (a *App) CheckPorts() { a.direct.CheckPorts() }

func (a *App) OpenFirewall() error {
	a.mu.Lock()
	java, pl := a.javaExe, a.playitExe
	a.mu.Unlock()
	if java == "" {
		java = setup.FindJava(filepath.Join(a.Base, "runtime"))
	}
	if err := platform.OpenFirewall(a.Base, a.AppExe, java, pl); err != nil {
		return err
	}
	a.NetLog.Addf("Đã mở tường lửa Windows: TCP 25565, TCP+UDP 19132, UDP 19133, TCP 25600 + UDP 25601 (điều khiển từ xa).")
	return nil
}

// PluginGameVersion: phiên bản server để chọn bản plugin phù hợp.
func (a *App) PluginGameVersion() string {
	a.mu.Lock()
	v, set := a.activeVer, a.settings.Version
	compat := a.settings.BedrockCompat
	a.mu.Unlock()
	if v != "" {
		return v
	}
	if compat == "26.30" {
		return setup.GeyserLegacyJava
	}
	if set != "" {
		return set
	}
	if vs, err := a.Versions(false); err == nil {
		if r, ok := setup.Recommended(vs); ok {
			return r.Version
		}
	}
	return ""
}

// PluginsChanged đánh dấu cần khởi động lại server nếu đang chạy.
func (a *App) PluginsChanged() {
	a.mu.Lock()
	if a.busy() {
		a.needRestart = true
	}
	a.mu.Unlock()
}

func (a *App) NeedRestart() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.needRestart
}

// Restart tắt server (lưu world) rồi bật lại.
func (a *App) Restart() {
	if !a.restartMu.TryLock() { // bấm Khởi động lại hai lần: bỏ qua lần trùng
		a.SrvLog.Addf("[Crossplay] Server đang khởi động lại, bỏ qua yêu cầu trùng.")
		return
	}
	defer a.restartMu.Unlock()
	a.Stop()
	if err := a.Start(); err != nil {
		a.SrvLog.Addf("[Crossplay] Không mở lại được server: %v", err)
	}
}

// StartManual: người dùng bấm Mở server – cho phép tự khởi động lại trở lại nếu trước đó đã bỏ cuộc.
func (a *App) StartManual() error {
	a.resetCrashGiveUp()
	return a.Start()
}

// AutoStartIfEnabled: gọi khi mở Crossplay Host (vd. sau khi Windows khởi động).
func (a *App) AutoStartIfEnabled() {
	if a.Settings().AutoStartServer {
		a.SrvLog.Addf("[Crossplay] Tự động mở server theo cài đặt.")
		a.Start()
	}
}

// preparePaper tải Paper + Geyser/Floodgate/Via (+AuthMe); trả về đường dẫn jar.
func (a *App) preparePaper(in *setup.Installer, s Settings, info setup.VersionInfo) (string, error) {
	plugins := filepath.Join(a.ServerDir, "plugins")
	os.MkdirAll(plugins, 0o755)
	jar, err := in.EnsurePaper(info.Version, a.ServerDir)
	if err == nil {
		if s.BedrockCompat == "26.30" {
			a.SrvLog.Addf("[Crossplay] Chế độ Bedrock cũ: dùng Geyser %s-b%s (Bedrock 26.30 – 26.52).", setup.GeyserLegacyVersion, setup.GeyserLegacyBuild)
			err = in.EnsureGeyserBuild("geyser", "spigot", filepath.Join(plugins, "Geyser-Spigot.jar"), setup.GeyserLegacyVersion, setup.GeyserLegacyBuild)
		} else {
			err = in.EnsureGeyserProject("geyser", "spigot", filepath.Join(plugins, "Geyser-Spigot.jar"))
		}
	}
	if err == nil {
		err = in.EnsureGeyserProject("floodgate", "spigot", filepath.Join(plugins, "floodgate-spigot.jar"))
	}
	if err != nil {
		return "", err
	}
	for _, p := range []struct{ slug, file string }{{"viaversion", "ViaVersion.jar"}, {"viabackwards", "ViaBackwards.jar"}} {
		if err := in.EnsureModrinth(p.slug, filepath.Join(plugins, p.file), 24*time.Hour); err != nil {
			a.SrvLog.Addf("[Crossplay] Bỏ qua %s: %v", p.file, err)
		}
	}
	authme := filepath.Join(plugins, "AuthMe.jar")
	if s.LoginPlugin {
		if err := in.EnsureModrinth("authmereloaded", authme, 72*time.Hour); err != nil {
			a.SrvLog.Addf("[Crossplay] Không tải được AuthMe: %v", err)
		}
	} else if setup.Exists(authme) {
		os.Rename(authme, authme+".disabled")
	}
	return jar, nil
}

// prepareFabric tải server Fabric + Fabric API + Geyser/Floodgate (+ViaFabric, +Hydraulic). Mod của người dùng nằm cùng thư mục mods.
func (a *App) prepareFabric(in *setup.Installer, s Settings, info setup.VersionInfo) (string, error) {
	game := info.Version
	modsDir := filepath.Join(a.ServerDir, "mods")
	os.MkdirAll(modsDir, 0o755)
	jar, err := in.EnsureFabricServer(game, a.ServerDir)
	if err != nil {
		return "", err
	}
	fab := []string{"fabric"}
	if err := in.EnsureModrinthFor("fabric-api", fab, game, filepath.Join(modsDir, "fabric-api.jar")); err != nil {
		return "", fmt.Errorf("Fabric API: %w", err)
	}
	gdst := filepath.Join(modsDir, "Geyser-Fabric.jar")
	if s.BedrockCompat == "26.30" {
		a.SrvLog.Addf("[Crossplay] Chế độ Bedrock cũ: dùng Geyser %s-b%s (Bedrock 26.30 – 26.52).", setup.GeyserLegacyVersion, setup.GeyserLegacyBuild)
		err = in.EnsureGeyserBuild("geyser", "fabric", gdst, setup.GeyserLegacyVersion, setup.GeyserLegacyBuild)
	} else {
		err = in.EnsureGeyserProject("geyser", "fabric", gdst)
	}
	if err != nil {
		return "", err
	}
	// Floodgate cho Fabric lấy từ Modrinth (trang tải của GeyserMC chỉ có bản Spigot/Bungee/Velocity)
	if err := in.EnsureModrinthFor("floodgate", fab, game, filepath.Join(modsDir, "floodgate-fabric.jar")); err != nil {
		return "", fmt.Errorf("Floodgate: %w", err)
	}
	if err := in.EnsureModrinthFor("viafabric", fab, game, filepath.Join(modsDir, "ViaFabric.jar")); err != nil {
		a.SrvLog.Addf("[Crossplay] Bỏ qua ViaFabric: %v", err)
	}
	hyd := filepath.Join(modsDir, "Hydraulic.jar")
	switch {
	case s.Hydraulic && setup.CmpVersion(game, "26.3") >= 0:
		if err := in.EnsureGeyserProject("hydraulic", "fabric", hyd); err != nil {
			a.SrvLog.Addf("[Crossplay] Không tải được Hydraulic: %v", err)
		}
		os.Remove(hyd + ".disabled")
	default:
		if s.Hydraulic {
			a.SrvLog.Addf("[Crossplay] Hydraulic cần Minecraft 26.3 trở lên – bỏ qua với bản %s.", game)
		}
		if setup.Exists(hyd) {
			os.Rename(hyd, hyd+".disabled")
		}
	}
	return jar, nil
}

// GameVersion: phiên bản Minecraft của server (đang chạy, hoặc sắp chạy).
func (a *App) GameVersion() string { return a.PluginGameVersion() }

// PlayitUseSecret dùng lại khoá playit có sẵn (path trong danh sách tìm thấy, hoặc khoá dán vào).
// Dừng agent đang chạy/đang chờ liên kết, đổi khoá rồi bật lại nếu đang ở chế độ playit.
func (a *App) PlayitUseSecret(path, secret string) error {
	a.playit.Stop()
	var err error
	if path != "" {
		err = a.playit.ImportFrom(path)
	} else {
		err = a.playit.SetSecret(secret)
	}
	a.mu.Lock()
	mode, running := a.activeNet, a.busy()
	a.mu.Unlock()
	if err == nil && mode == "playit" && running {
		a.playit.Start()
	}
	return err
}

// RestartApp lưu world, tắt server rồi chạy lại Crossplay Host (dùng sau khi đổi thư mục dữ liệu).
func (a *App) RestartApp() {
	a.CancelAutoRestart()
	a.Stop()
	a.stopNet()
	env := append(os.Environ(), "CROSSPLAY_RESTART_WAIT=1", "CROSSPLAY_NO_WINDOW=1")
	// biến CROSSPLAY_DATA do người dùng đặt sẽ ghi đè datadir.txt – bỏ qua khi tự khởi động lại thì không đúng ý họ, nên giữ nguyên
	if err := platform.RestartSelf(a.AppExe, os.Args[1:], env); err != nil {
		a.NetLog.Addf("Không tự khởi động lại được: %v – hãy đóng và mở lại CrossplayHost.exe.", err)
		return
	}
	time.Sleep(300 * time.Millisecond)
	os.Exit(0)
}
