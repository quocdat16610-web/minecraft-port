// Package server chạy và điều khiển tiến trình Paper (kèm Geyser/Floodgate).
package server

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"crossplay/internal/logbuf"
)

type State string

const (
	Stopped  State = "stopped"
	Starting State = "starting"
	Running  State = "running"
	Stopping State = "stopping"
)

// GeyserInfo: kết quả kiểm tra Geyser sau khi server chạy.
type GeyserInfo struct {
	OK          bool   `json:"ok"`
	Checked     bool   `json:"checked"`
	Version     string `json:"version"`
	JavaRange   string `json:"javaRange"`
	BedrockFrom string `json:"bedrockFrom"`
	BedrockTo   string `json:"bedrockTo"`
	Problem     string `json:"problem"`
}

type Player struct {
	Name    string `json:"name"`
	Bedrock bool   `json:"bedrock"`
}

// Options cho một lần khởi động.
type Options struct {
	Dir        string
	Java       string
	Jar        string
	RAMMB      int
	Props      map[string]string
	GeyserCfg  GeyserConfig
	ExtraFlags []string
	Fabric     bool     // server Fabric (mod) thay vì Paper (plugin)
	JVMFlags   []string // tham số GC do PaperMC khuyến nghị; rỗng = dùng cấu hình G1 mặc định của app
	Env        []string // biến môi trường thêm (Android: LD_LIBRARY_PATH, TMPDIR…)
}

type Server struct {
	Log *logbuf.Buffer

	mu         sync.Mutex
	state      State
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	done       chan struct{}
	stopReq    bool
	exitErr    string
	players    map[string]Player
	geyser     GeyserInfo
	opts       Options
	reloadSent bool
	startedAt  time.Time     // lúc tiến trình Java bắt đầu chạy
	lastRun    time.Duration // thời gian chạy của lần chạy gần nhất (đã kết thúc)
	tail       []string      // các dòng nhật ký cuối, dùng để chẩn đoán khi server tắt bất ngờ
	tps        float64       // TPS 1 phút gần nhất (0 = chưa biết)
	tpsAt      time.Time

	// OnReady được gọi (trong goroutine riêng) khi server báo "Done".
	OnReady func()
	// OnExit được gọi khi tiến trình kết thúc.
	OnExit func(unexpected bool)
	// HideWindow tuỳ nền tảng.
	Prepare func(*exec.Cmd)
}

func New(log *logbuf.Buffer) *Server {
	if log == nil {
		log = logbuf.New(100, nil)
	}
	return &Server{Log: log, state: Stopped, players: map[string]Player{}}
}

func (s *Server) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Server) Geyser() GeyserInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.geyser
}

func (s *Server) LastExitError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

func (s *Server) Players() []Player {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Player, 0, len(s.players))
	for _, p := range s.players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Start chuẩn bị file cấu hình và chạy Paper. Trả lỗi ngay nếu không chạy được.
func (s *Server) Start(o Options) error {
	s.mu.Lock()
	if s.state != Stopped {
		s.mu.Unlock()
		return errors.New("server đang chạy")
	}
	s.state = Starting
	s.stopReq, s.exitErr, s.reloadSent = false, "", false
	s.players = map[string]Player{}
	s.geyser = GeyserInfo{}
	s.opts = o
	s.done = make(chan struct{})
	s.mu.Unlock()

	fail := func(err error) error {
		s.mu.Lock()
		s.state = Stopped
		close(s.done)
		s.mu.Unlock()
		return err
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return fail(err)
	}
	os.WriteFile(filepath.Join(o.Dir, "eula.txt"), []byte("# https://aka.ms/MinecraftEULA\neula=true\n"), 0o644)
	if err := WriteProperties(filepath.Join(o.Dir, "server.properties"), o.Props); err != nil {
		return fail(err)
	}
	// Nếu Geyser đã có config (từ lần trước) thì chỉnh luôn trước khi chạy.
	if PatchGeyserConfig(o.Dir, o.GeyserCfg) {
		s.mu.Lock()
		s.reloadSent = true // không cần reload sau khi chạy
		s.mu.Unlock()
	}

	args := []string{"-Xms512M", fmt.Sprintf("-Xmx%dM", o.RAMMB)}
	if len(o.JVMFlags) > 0 {
		args = append(args, o.JVMFlags...)
	} else {
		args = append(args, "-XX:+UseG1GC", "-XX:+ParallelRefProcEnabled", "-XX:MaxGCPauseMillis=200")
	}
	args = append(args, "-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8",
		"-Dterminal.jline=false", "-Dterminal.ansi=false")
	args = append(args, o.ExtraFlags...)
	args = append(args, "-jar", filepath.Base(o.Jar), "--nogui")
	cmd := exec.Command(o.Java, args...)
	cmd.Dir = o.Dir
	if len(o.Env) > 0 {
		cmd.Env = append(os.Environ(), o.Env...)
	}
	if s.Prepare != nil {
		s.Prepare(cmd)
	}
	stdin, _ := cmd.StdinPipe()
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	s.Log.Addf("[Crossplay] Khởi động: java -Xmx%dM -jar %s", o.RAMMB, filepath.Base(o.Jar))
	if err := cmd.Start(); err != nil {
		return fail(fmt.Errorf("không chạy được Java: %w", err))
	}
	s.mu.Lock()
	s.cmd, s.stdin = cmd, stdin
	s.startedAt, s.tps = time.Now(), 0
	s.mu.Unlock()

	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			s.mu.Lock()
			s.tail = append(s.tail, line)
			if len(s.tail) > 60 {
				s.tail = s.tail[len(s.tail)-40:]
			}
			s.mu.Unlock()
			if s.inspect(line) {
				s.Log.Add(line)
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		s.mu.Lock()
		unexpected := !s.stopReq
		s.lastRun = time.Since(s.startedAt)
		if unexpected {
			msg := "server đã tắt bất ngờ"
			if err != nil {
				msg += " (" + err.Error() + ")"
			}
			if d := Diagnose(s.tail); d != "" {
				s.exitErr = msg + ". " + d
			} else {
				s.exitErr = msg + ". Xem nhật ký Server để biết lý do."
			}
		}
		s.tail = nil
		s.state = Stopped
		s.cmd, s.stdin = nil, nil
		s.players = map[string]Player{}
		close(s.done)
		cb := s.OnExit
		s.mu.Unlock()
		s.Log.Addf("[Crossplay] Server đã tắt.")
		if cb != nil {
			cb(unexpected)
		}
	}()
	return nil
}

var (
	doneRe      = regexp.MustCompile(`\]: Done \([0-9.,]+s\)! For help`)
	joinRe      = regexp.MustCompile(`\]: (?:\[[^\]]*\] )?([.\w*-]{1,32}) joined the game`)
	leftRe      = regexp.MustCompile(`\]: (?:\[[^\]]*\] )?([.\w*-]{1,32}) left the game`)
	listRe      = regexp.MustCompile(`There are (\d+) of a max of (\d+) players online:(.*)$`)
	tickRe      = regexp.MustCompile(`Average time per tick: ([0-9.]+)ms`)
	tpsRe       = regexp.MustCompile(`TPS from last [^:]*: (.*)$`)
	geyserVerRe = regexp.MustCompile(`running Geyser version (\S+).*\(Java: ([^,]+), Bedrock: ([0-9.]+)(?: - ([0-9.]+))?\)`)
)

// inspect đọc từng dòng log; trả false nếu dòng nên ẩn khỏi nhật ký (lệnh "list" tự động).
func (s *Server) inspect(line string) bool {
	switch {
	case doneRe.MatchString(line):
		s.mu.Lock()
		first := s.state == Starting
		if first {
			s.state = Running
		}
		needReload := !s.reloadSent
		s.reloadSent = true
		cfg := s.opts.GeyserCfg
		dir := s.opts.Dir
		cb := s.OnReady
		s.mu.Unlock()
		if first {
			go func() {
				if needReload && PatchGeyserConfig(dir, cfg) {
					// Lần đầu: Geyser vừa tạo config mặc định → chỉnh rồi reload.
					s.Log.Addf("[Crossplay] Cấu hình Geyser lần đầu (Floodgate, RakNet + NetherNet) rồi reload.")
					s.Command("geyser reload")
					time.Sleep(4 * time.Second)
				}
				s.Command("geyser version")
				if cb != nil {
					cb()
				}
			}()
		}
	case strings.Contains(line, "Started Geyser on UDP port"):
		s.mu.Lock()
		s.geyser.OK, s.geyser.Problem = true, ""
		s.mu.Unlock()
	case strings.Contains(line, "Unable to set up encryption"):
		s.setGeyserProblem("Geyser không kết nối được dịch vụ Microsoft nên đã tắt (máy cần có Internet khi bật server). Người chơi Bedrock sẽ không vào được.")
	case strings.Contains(line, "Disabling Geyser") || strings.Contains(line, "[Geyser-Spigot] Shutting down Geyser"):
		s.mu.Lock()
		running := s.state == Starting
		s.mu.Unlock()
		if running {
			s.setGeyserProblem("Geyser không chạy được với phiên bản server này nên người chơi Bedrock sẽ không vào được. Hãy chọn phiên bản có chữ \"khuyên dùng\".")
		}
	case strings.Contains(line, "Loading a newer configuration than is supported"):
		os.WriteFile(filepath.Join(s.opts.Dir, ".reset-config"), []byte("1"), 0o644)
	}
	if m := geyserVerRe.FindStringSubmatch(line); m != nil {
		s.mu.Lock()
		s.geyser.Checked = true
		s.geyser.Version, s.geyser.JavaRange, s.geyser.BedrockFrom, s.geyser.BedrockTo = m[1], strings.TrimSpace(m[2]), m[3], m[4]
		if s.geyser.BedrockTo == "" {
			s.geyser.BedrockTo = m[3]
		}
		s.mu.Unlock()
	}
	if m := joinRe.FindStringSubmatch(line); m != nil {
		s.mu.Lock()
		s.players[m[1]] = Player{Name: m[1], Bedrock: strings.HasPrefix(m[1], ".")}
		s.mu.Unlock()
	}
	if m := leftRe.FindStringSubmatch(line); m != nil {
		s.mu.Lock()
		delete(s.players, m[1])
		s.mu.Unlock()
	}
	// Minecraft gốc (ServerGamePacketListenerImpl.forceSendPlayerSupportBlocks) ghi dòng này mỗi 10 giây
	// cho người đang bay/lơ lửng. Chỉ là thông tin, không phải lỗi – ẩn đi cho đỡ rối nhật ký.
	if strings.Contains(line, "standing on air - force-sending blocks below") {
		return false
	}
	if m := tickRe.FindStringSubmatch(line); m != nil { // lệnh "tick query" của Minecraft gốc/Fabric
		var ms float64
		if _, err := fmt.Sscanf(m[1], "%f", &ms); err == nil && ms > 0 {
			tps := 1000 / ms
			if tps > 20 {
				tps = 20
			}
			s.mu.Lock()
			s.tps, s.tpsAt = tps, time.Now()
			s.mu.Unlock()
			return false
		}
	}
	if m := tpsRe.FindStringSubmatch(line); m != nil {
		if v, ok := ParseTPS(m[1]); ok {
			s.mu.Lock()
			s.tps, s.tpsAt = v, time.Now()
			s.mu.Unlock()
			return false
		}
	}
	if m := listRe.FindStringSubmatch(line); m != nil {
		ps := map[string]Player{}
		for _, n := range strings.Split(m[3], ",") {
			n = strings.TrimSpace(n)
			if n != "" {
				ps[n] = Player{Name: n, Bedrock: strings.HasPrefix(n, ".")}
			}
		}
		s.mu.Lock()
		s.players = ps
		s.mu.Unlock()
		return false
	}
	return true
}

func (s *Server) setGeyserProblem(p string) {
	s.mu.Lock()
	s.geyser.OK, s.geyser.Problem = false, p
	s.mu.Unlock()
	s.Log.Addf("[Crossplay] CẢNH BÁO: %s", p)
}

// Command gửi lệnh vào console server.
func (s *Server) Command(c string) error {
	c = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c), "/"))
	if c == "" || strings.ContainsAny(c, "\r\n") {
		return errors.New("lệnh không hợp lệ")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stdin == nil {
		return errors.New("server chưa chạy")
	}
	_, err := io.WriteString(s.stdin, c+"\n")
	return err
}

// ParseTPS đọc dòng "*20.0, *20.0, 19.8, 19.9" của lệnh /tps (Paper: 5s, 1m, 5m, 15m) và trả về
// giá trị 1 phút (số thứ hai; nếu chỉ có 3 số thì lấy số đầu).
func ParseTPS(list string) (float64, bool) {
	var vals []float64
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimLeft(strings.TrimSpace(f), "*")
		var v float64
		if _, err := fmt.Sscanf(f, "%f", &v); err == nil {
			vals = append(vals, v)
		}
	}
	switch {
	case len(vals) >= 4:
		return vals[1], true
	case len(vals) >= 1:
		return vals[0], true
	}
	return 0, false
}

// Health: thời gian chạy và TPS (0 nếu chưa đọc được hoặc quá cũ).
func (s *Server) Health() (uptime time.Duration, tps float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == Stopped || s.startedAt.IsZero() {
		return 0, 0
	}
	if time.Since(s.tpsAt) < 3*time.Minute {
		tps = s.tps
	}
	return time.Since(s.startedAt), tps
}

// LastRun: thời gian chạy của lần chạy vừa kết thúc.
func (s *Server) LastRun() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastRun
}

// Kill buộc dừng ngay (không lưu world) – chỉ dùng khi server treo. OnExit sẽ báo "bất ngờ" để bộ giám sát khởi động lại.
func (s *Server) Kill() {
	s.mu.Lock()
	cmd := s.cmd
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
	}
}

// PingJava kiểm tra server Java trả lời lệnh status (TCP) – dùng để phát hiện server treo.
func PingJava(addr string, timeout time.Duration) error {
	_, err := pingJava(addr, timeout, false)
	return err
}

// PingJavaRTT làm giống danh sách server của Minecraft: status rồi gói ping/pong. Trả về thời gian ping→pong
// (đúng con số người chơi thấy ở cột "ping"; qua tunnel là cả đường khách → máy chủ tunnel → máy bạn → quay lại).
func PingJavaRTT(addr string, timeout time.Duration) (time.Duration, error) {
	return pingJava(addr, timeout, true)
}

func pingJava(addr string, timeout time.Duration, pong bool) (time.Duration, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(timeout))
	vi := func(v int) []byte {
		var o []byte
		for {
			b := byte(v & 0x7f)
			v >>= 7
			if v != 0 {
				o = append(o, b|0x80)
			} else {
				return append(o, b)
			}
		}
	}
	host := []byte("localhost")
	hs := append(vi(0), vi(775)...)
	hs = append(hs, vi(len(host))...)
	hs = append(hs, host...)
	hs = append(hs, 0x63, 0xdd, 0x01) // cổng 25565, next state = status
	pkt := append(vi(len(hs)), hs...)
	pkt = append(pkt, 0x01, 0x00) // status request
	if _, err := c.Write(pkt); err != nil {
		return 0, err
	}
	buf := make([]byte, 4096)
	var got []byte
	for !strings.Contains(string(got), `"version"`) {
		if len(got) > 16384 {
			return 0, errors.New("phản hồi status không hợp lệ")
		}
		n, err := c.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil && !strings.Contains(string(got), `"version"`) {
			return 0, fmt.Errorf("không có phản hồi status: %w", err)
		}
	}
	if !pong {
		return 0, nil
	}
	// gói ping (id 0x01 + 8 byte) → server trả pong có cùng 8 byte
	payload := []byte{0, 0, 0, 0, 0, 0, 0x2a, 0x2a}
	t0 := time.Now()
	if _, err := c.Write(append([]byte{9, 0x01}, payload...)); err != nil {
		return 0, err
	}
	for {
		n, err := c.Read(buf)
		if n > 0 && strings.Contains(string(buf[:n]), string(payload)) {
			return time.Since(t0), nil
		}
		if err != nil {
			return 0, fmt.Errorf("không nhận được pong: %w", err)
		}
	}
}

// RefreshPlayers gửi "list" (kết quả được đọc trong inspect, không hiện ra log).
func (s *Server) RefreshPlayers() {
	if s.State() == Running {
		s.Command("list")
	}
}

// RefreshTPS gửi "tps" (Paper); dòng kết quả được đọc trong inspect và ẩn khỏi nhật ký.
func (s *Server) RefreshTPS() {
	if s.State() != Running {
		return
	}
	s.mu.Lock()
	fabric := s.opts.Fabric
	s.mu.Unlock()
	if fabric {
		s.Command("tick query") // Fabric/Minecraft gốc không có /tps
	} else {
		s.Command("tps")
	}
}

// Stop gửi "stop" để lưu world, chờ tối đa timeout rồi mới buộc dừng.
func (s *Server) Stop(timeout time.Duration) {
	s.mu.Lock()
	if s.state == Stopped {
		s.mu.Unlock()
		return
	}
	s.stopReq = true
	s.state = Stopping
	cmd, stdin, done := s.cmd, s.stdin, s.done
	s.mu.Unlock()
	if stdin != nil {
		io.WriteString(stdin, "stop\n")
	}
	select {
	case <-done:
	case <-time.After(timeout):
		s.Log.Addf("[Crossplay] Server không tự tắt sau %v – buộc dừng.", timeout)
		if cmd != nil && cmd.Process != nil {
			cmd.Process.Kill()
		}
		<-done
	}
}

func (s *Server) Wait() {
	s.mu.Lock()
	d := s.done
	s.mu.Unlock()
	if d != nil {
		<-d
	}
}

// ----------------------------------------------------------- whitelist/op

type NamedEntry struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

func ReadNameList(dir, file string) []NamedEntry {
	out := []NamedEntry{}
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err == nil {
		json.Unmarshal(b, &out)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// ------------------------------------------------------------- properties

func WriteProperties(path string, set map[string]string) error {
	var lines []string
	if b, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	}
	done := map[string]bool{}
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		k, _, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if v, ok := set[k]; ok {
			lines[i] = k + "=" + escapeProp(v)
			done[k] = true
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		if !done[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		lines = append(lines, k+"="+escapeProp(set[k]))
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func ReadProperty(path, key string) string {
	b, _ := os.ReadFile(path)
	for _, l := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimRight(l, "\r"), "=")
		if ok && strings.TrimSpace(k) == key {
			return unescapeProp(v)
		}
	}
	return ""
}

func escapeProp(v string) string {
	var sb strings.Builder
	for _, r := range v {
		switch {
		case r == '\\':
			sb.WriteString(`\\`)
		case r < 0x20 || r > 0x7e:
			if r > 0xffff {
				r = '?'
			}
			fmt.Fprintf(&sb, `\u%04x`, r)
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func unescapeProp(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var sb strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+5 < len(v)+0 && v[i+1] == 'u' && i+6 <= len(v) {
			if n, err := strconv.ParseUint(v[i+2:i+6], 16, 32); err == nil {
				sb.WriteRune(rune(n))
				i += 5
				continue
			}
		}
		if v[i] == '\\' && i+1 < len(v) {
			i++
		}
		sb.WriteByte(v[i])
	}
	return sb.String()
}
