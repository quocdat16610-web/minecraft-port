package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"crossplay/internal/platform"
	"crossplay/internal/server"
)

// Chạy 24/7: tự khởi động lại khi server sập/treo, sao lưu và khởi động lại theo lịch, chống máy ngủ.

const (
	maxCrashes     = 5 // quá số lần sập trong crashWindow thì dừng thử lại
	fastCrashLimit = 2 // server tắt ngay lúc khởi động (<30 giây) quá số lần liên tiếp này thì không thử lại nữa
	fastCrashTime  = 30 * time.Second
	crashWindow    = 15 * time.Minute // cửa sổ đếm số lần sập
	hangPings      = 6                // số lần ping status hỏng liên tiếp (mỗi 30 giây) thì coi là treo
	warmup         = 3 * time.Minute  // không kiểm tra treo trong 3 phút đầu (đang tải thế giới)
	restartWarning = 60 * time.Second // báo người chơi trước khi khởi động lại theo lịch
)

type always struct {
	mu             sync.Mutex
	crashes        []time.Time // thời điểm các lần sập gần đây
	restarts       int         // tổng số lần tự khởi động lại từ lúc mở app
	lastCrash      string
	lastCrashAt    time.Time
	gaveUp         bool
	lastBackup     time.Time
	lastBackupName string
	lastDaily      string // ngày (YYYY-MM-DD) đã khởi động lại theo lịch
	pingFails      int
	awake          bool
	gen            int // tăng khi người dùng bấm Tắt: huỷ lần tự khởi động lại đang chờ
	fast           int // số lần liên tiếp server tắt ngay lúc khởi động
}

// AutoStats: thông tin hiển thị ở tab 24/7.
type AutoStats struct {
	UptimeSec    int64   `json:"uptimeSec"`
	TPS          float64 `json:"tps"`
	Restarts     int     `json:"restarts"`
	LastCrash    string  `json:"lastCrash"`
	LastCrashAt  string  `json:"lastCrashAt"`
	GaveUp       bool    `json:"gaveUp"`
	LastBackup   string  `json:"lastBackup"`
	LastBackupAt string  `json:"lastBackupAt"`
	NextDaily    string  `json:"nextDaily"`
	Autostart    bool    `json:"autostart"`
	AutostartOK  bool    `json:"autostartSupported"`
	KeepingAwake bool    `json:"keepingAwake"`
}

func (a *App) alwaysStats() AutoStats {
	up, tps := a.srv.Health()
	al := &a.al
	al.mu.Lock()
	defer al.mu.Unlock()
	st := AutoStats{UptimeSec: int64(up.Seconds()), TPS: tps, Restarts: al.restarts, LastCrash: al.lastCrash,
		GaveUp: al.gaveUp, LastBackup: al.lastBackupName, Autostart: platform.AutostartEnabled(),
		AutostartOK: platform.AutostartSupported(), KeepingAwake: al.awake}
	if !al.lastCrashAt.IsZero() {
		st.LastCrashAt = al.lastCrashAt.Format("02/01 15:04")
	}
	if !al.lastBackup.IsZero() {
		st.LastBackupAt = al.lastBackup.Format("02/01 15:04")
	}
	if d := a.Settings().DailyRestart; d != "" {
		st.NextDaily = d
	}
	return st
}

// ------------------------------------------------------ tự khởi động lại

// handleCrash được gọi khi server tắt bất ngờ. Trả true nếu sẽ tự khởi động lại.
func (a *App) handleCrash(reason string) bool {
	s := a.Settings()
	al := &a.al
	al.mu.Lock()
	now := time.Now()
	al.lastCrash, al.lastCrashAt = reason, now
	keep := al.crashes[:0]
	for _, t := range al.crashes {
		if now.Sub(t) < crashWindow {
			keep = append(keep, t)
		}
	}
	al.crashes = append(keep, now)
	n := len(al.crashes)
	give := n > maxCrashes
	// Tắt ngay khi vừa mở (thường là lỗi cấu hình, thử lại cũng vô ích): chỉ thử thêm một lần
	if lr := a.srv.LastRun(); lr > 0 && lr < fastCrashTime {
		al.fast++
	} else {
		al.fast = 0
	}
	fastGive := al.fast >= fastCrashLimit
	if give {
		al.gaveUp = true
	}
	al.mu.Unlock()
	if !s.AutoRestart {
		return false
	}
	if fastGive {
		al.mu.Lock()
		al.gaveUp = true
		al.mu.Unlock()
		a.SrvLog.Addf("[Crossplay] Server tắt ngay khi vừa mở %d lần liên tiếp – dừng tự khởi động lại (thử lại cũng sẽ lỗi y như vậy). %s", fastCrashLimit, reason)
		return false
	}
	if give {
		a.SrvLog.Addf("[Crossplay] Server sập %d lần trong %d phút – dừng tự khởi động lại để tránh lặp vô hạn. Hãy xem nhật ký và bấm Mở server khi đã xử lý.", n, int(crashWindow.Minutes()))
		return false
	}
	al.mu.Lock()
	gen := al.gen
	al.mu.Unlock()
	delay := time.Duration(5*n) * time.Second // 5s, 10s, 15s…
	a.SrvLog.Addf("[Crossplay] Server sập (lần %d/%d gần đây): %s. Tự khởi động lại sau %v…", n, maxCrashes, reason, delay)
	go func() {
		time.Sleep(delay)
		a.al.mu.Lock()
		cancelled := a.al.gen != gen
		a.al.mu.Unlock()
		if cancelled {
			a.SrvLog.Addf("[Crossplay] Đã huỷ tự khởi động lại (bạn đã bấm Tắt).")
			return
		}
		a.mu.Lock()
		if a.phase == "running" || a.phase == "starting" || a.phase == "preparing" {
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
		a.al.mu.Lock()
		a.al.restarts++
		a.al.mu.Unlock()
		if err := a.Start(); err != nil {
			a.SrvLog.Addf("[Crossplay] Không tự khởi động lại được: %v", err)
		}
	}()
	return true
}

// CancelAutoRestart: người dùng bấm Tắt trong lúc đang chờ tự khởi động lại.
func (a *App) CancelAutoRestart() {
	a.al.mu.Lock()
	a.al.gen++
	a.al.mu.Unlock()
}

// resetCrashGiveUp: người dùng bấm Mở server thủ công thì cho phép tự khởi động lại trở lại.
func (a *App) resetCrashGiveUp() {
	a.al.mu.Lock()
	a.al.fast = 0
	a.al.gaveUp = false
	a.al.crashes = nil
	a.al.mu.Unlock()
}

// ----------------------------------------------------------- vòng giám sát

func (a *App) watchdogLoop() {
	tpsTick := 0
	for {
		time.Sleep(30 * time.Second)
		a.mu.Lock()
		phase := a.phase
		a.mu.Unlock()
		a.updateAwake(phase)
		// Tự chữa: giao diện nói "chưa mở/lỗi" nhưng server thật sự đang chạy → đồng bộ lại trạng thái
		if (phase == "idle" || phase == "error") && a.srv.State() == server.Running && !a.cancelled() {
			a.mu.Lock()
			if a.phase == "idle" || a.phase == "error" {
				a.phase, a.detail, a.errMsg = "running", "", ""
				a.SrvLog.Addf("[Crossplay] Đồng bộ lại trạng thái: server đang chạy.")
			}
			a.mu.Unlock()
			phase = "running"
		}
		if phase != "running" {
			a.al.mu.Lock()
			a.al.pingFails = 0
			a.al.mu.Unlock()
			continue
		}
		tpsTick++
		if tpsTick%2 == 0 {
			a.srv.RefreshTPS()
		}
		a.checkHang()
		a.scheduled()
	}
}

// updateAwake: giữ máy không ngủ khi server đang chạy (nếu bật trong cài đặt).
func (a *App) updateAwake(phase string) {
	want := a.Settings().KeepAwake && (phase == "running" || phase == "starting" || phase == "preparing")
	a.al.mu.Lock()
	if a.al.awake == want {
		a.al.mu.Unlock()
		return
	}
	a.al.awake = want
	a.al.mu.Unlock()
	platform.KeepAwake(want)
	if want {
		a.NetLog.Addf("Đã bật chế độ không cho máy ngủ khi server chạy.")
	}
}

// checkHang: server đang "Đang chạy" nhưng không trả lời ping status nhiều lần liên tiếp → buộc dừng để khởi động lại.
func (a *App) checkHang() {
	if !a.Settings().AutoRestart {
		return
	}
	if up, _ := a.srv.Health(); up < warmup {
		return
	}
	err := server.PingJava("127.0.0.1:25565", 8*time.Second)
	a.al.mu.Lock()
	if err == nil {
		a.al.pingFails = 0
		a.al.mu.Unlock()
		return
	}
	a.al.pingFails++
	n := a.al.pingFails
	a.al.mu.Unlock()
	if n < hangPings {
		if n == 1 || n == 3 {
			a.SrvLog.Addf("[Crossplay] Server không trả lời ping (%d/%d): %v", n, hangPings, err)
		}
		return
	}
	a.al.mu.Lock()
	a.al.pingFails = 0
	a.al.mu.Unlock()
	a.SrvLog.Addf("[Crossplay] Server treo (không phản hồi ~%d phút) – buộc dừng để khởi động lại.", hangPings/2)
	a.srv.Kill()
}

// ------------------------------------------------------------ theo lịch

var dailyRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

// dueDaily: đã đến giờ khởi động lại theo lịch (HH:MM) và hôm nay chưa làm chưa?
func dueDaily(now time.Time, hhmm, lastDay string) bool {
	if !dailyRe.MatchString(hhmm) {
		return false
	}
	day := now.Format("2006-01-02")
	if lastDay == day {
		return false
	}
	return now.Format("15:04") >= hhmm && now.Format("15:04") < addMinutes(hhmm, 30)
}

func addMinutes(hhmm string, m int) string {
	var h, mm int
	fmt.Sscanf(hhmm, "%d:%d", &h, &mm)
	t := h*60 + mm + m
	if t >= 24*60 {
		return "99:99" // quá nửa đêm: chỉ cần so sánh >= hhmm
	}
	return fmt.Sprintf("%02d:%02d", t/60, t%60)
}

func (a *App) scheduled() {
	s := a.Settings()
	now := time.Now()
	al := &a.al
	if s.BackupEveryHours > 0 {
		al.mu.Lock()
		last := al.lastBackup
		al.mu.Unlock()
		if last.IsZero() {
			// lần đầu sau khi mở app: tính từ bản sao lưu tự động mới nhất đã có
			last = a.newestAutoBackup(s.Level)
			al.mu.Lock()
			al.lastBackup = last
			if last.IsZero() {
				al.lastBackup = now // chưa từng có: bắt đầu đếm từ bây giờ
			}
			al.mu.Unlock()
		}
		if !last.IsZero() && now.Sub(last) >= time.Duration(s.BackupEveryHours)*time.Hour {
			a.autoBackup(s)
		}
	}
	al.mu.Lock()
	lastDay := al.lastDaily
	al.mu.Unlock()
	if dueDaily(now, s.DailyRestart, lastDay) {
		al.mu.Lock()
		al.lastDaily = now.Format("2006-01-02")
		al.mu.Unlock()
		go a.scheduledRestart()
	}
}

var autoBackupRe = func(level string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(level) + `-\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}\.zip$`)
}

func (a *App) newestAutoBackup(level string) time.Time {
	re := autoBackupRe(level)
	var newest time.Time
	ents, _ := os.ReadDir(a.BackupDir)
	for _, e := range ents {
		if re.MatchString(e.Name()) {
			if info, err := e.Info(); err == nil && info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
	}
	return newest
}

func (a *App) autoBackup(s Settings) {
	name, err := a.BackupNow()
	al := &a.al
	al.mu.Lock()
	al.lastBackup = time.Now() // dù lỗi cũng đợi đến chu kỳ sau, không thử lại mỗi 30 giây
	if err == nil {
		al.lastBackupName = name
	}
	al.mu.Unlock()
	if err != nil {
		a.SrvLog.Addf("[Crossplay] Sao lưu tự động lỗi: %v", err)
		return
	}
	keep := s.BackupKeep
	if keep < 1 {
		keep = 7
	}
	if n := pruneBackups(a.BackupDir, s.Level, keep); n > 0 {
		a.SrvLog.Addf("[Crossplay] Đã xoá %d bản sao lưu tự động cũ (giữ %d bản mới nhất).", n, keep)
	}
}

// pruneBackups xoá các bản sao lưu TỰ ĐỘNG (tên <level>-YYYY-MM-DD_HH-MM-SS.zip) cũ, giữ keep bản mới nhất.
// File người dùng tải lên (tai-len-*.zip) hay đổi tên không bị đụng tới.
func pruneBackups(dir, level string, keep int) int {
	re := autoBackupRe(level)
	var names []string
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && re.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // tên chứa thời gian nên xếp theo thứ tự thời gian
	removed := 0
	for len(names) > keep {
		if os.Remove(filepath.Join(dir, names[0])) == nil {
			removed++
		}
		names = names[1:]
	}
	return removed
}

// scheduledRestart: báo người chơi trước 1 phút rồi tắt (lưu world) và mở lại server.
func (a *App) scheduledRestart() {
	if a.srv.State() != server.Running {
		return
	}
	a.SrvLog.Addf("[Crossplay] Đến giờ khởi động lại theo lịch (%s).", a.Settings().DailyRestart)
	if len(a.srv.Players()) > 0 {
		a.srv.Command("say Server sẽ khởi động lại sau 1 phút (lịch hằng ngày), hãy về chỗ an toàn!")
		time.Sleep(restartWarning)
	}
	a.Restart()
}

// validateAlways kiểm tra các cài đặt 24/7.
func validateAlways(s *Settings) error {
	if s.DailyRestart != "" && !dailyRe.MatchString(s.DailyRestart) {
		return fmt.Errorf("giờ khởi động lại phải có dạng HH:MM, ví dụ 04:30")
	}
	if s.BackupEveryHours < 0 || s.BackupEveryHours > 168 {
		return fmt.Errorf("chu kỳ sao lưu từ 0 đến 168 giờ")
	}
	if s.BackupKeep < 1 || s.BackupKeep > 100 {
		s.BackupKeep = 7
	}
	return nil
}
