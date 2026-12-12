package netmode

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"crossplay/internal/logbuf"
)

// API playit.gg (đọc từ mã nguồn playit-agent v2.1.0, packages/api_client):
//
//	POST https://api.playit.gg/claim/setup     {code, agent_type, version} -> WaitingForUserVisit|WaitingForUser|UserAccepted|UserRejected
//	POST https://api.playit.gg/claim/exchange  {code}                      -> {secret_key}
//	POST https://api.playit.gg/agents/rundata  (Authorization: Agent-Key <secret>) -> {tunnels:[{assigned_domain, port:{from,to}, proto, local_port, tunnel_type}], ...}
//	POST https://api.playit.gg/tunnels/create  {name, tunnel_type, port_type, port_count, origin, enabled, ...}
//
// Phản hồi luôn có dạng {"status":"success"|"fail"|"error", "data": ...}.
const playitAPI = "https://api.playit.gg"

type Tunnel struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Proto     string `json:"proto"`
	Address   string `json:"address"`
	LocalPort int    `json:"localPort"`
	Disabled  bool   `json:"disabled"`
}

type PlayitStatus struct {
	State      string   `json:"state"` // off | need-claim | claiming | starting | online | error
	ClaimURL   string   `json:"claimUrl,omitempty"`
	Message    string   `json:"message,omitempty"`
	Tunnels    []Tunnel `json:"tunnels"`
	JavaAddr   string   `json:"javaAddr,omitempty"`
	BedrockAdr string   `json:"bedrockAddr,omitempty"`
	Pending    int      `json:"pending"`
	Account    string   `json:"account,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
	NeedManual bool     `json:"needManual"`
}

type Playit struct {
	Dir     string // thư mục lưu secret + log
	Binary  func() (string, error)
	Log     *logbuf.Buffer
	Prepare func(*exec.Cmd)

	mu        sync.Mutex
	st        PlayitStatus
	cmd       *exec.Cmd
	stopCh    chan struct{}
	triedMake bool
}

func (p *Playit) secretPath() string { return filepath.Join(p.Dir, "secret.txt") }

func (p *Playit) secret() string {
	b, _ := os.ReadFile(p.secretPath())
	return strings.TrimSpace(string(b))
}

func (p *Playit) Status() PlayitStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.st
	st.Tunnels = append([]Tunnel(nil), p.st.Tunnels...)
	if st.State == "" {
		st.State = "off"
	}
	return st
}

func (p *Playit) set(f func(*PlayitStatus)) {
	p.mu.Lock()
	f(&p.st)
	p.mu.Unlock()
}

func call(path string, body any, secret string, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", playitAPI+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("Authorization", "Agent-Key "+secret)
	}
	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("playit trả về HTTP %d", resp.StatusCode)
	}
	if env.Status != "success" {
		return fmt.Errorf("playit: %s %s", env.Status, strings.Trim(string(env.Data), `"`))
	}
	if out != nil {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// Start bật playit: nếu chưa có secret thì tạo link claim và chờ người dùng xác nhận.
func (p *Playit) Start() {
	p.mu.Lock()
	if p.stopCh != nil {
		p.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	p.stopCh = stop
	p.triedMake = false
	p.mu.Unlock()
	go p.run(stop)
}

func (p *Playit) Stop() {
	p.mu.Lock()
	stop, cmd := p.stopCh, p.cmd
	p.stopCh, p.cmd = nil, nil
	p.st = PlayitStatus{State: "off"}
	p.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
		p.Log.Addf("[playit] Đã tắt tunnel.")
	}
}

// Reset xoá secret để liên kết lại với tài khoản playit khác.
func (p *Playit) Reset() {
	p.Stop()
	os.Remove(p.secretPath())
}

func sleepOrStop(stop chan struct{}, d time.Duration) bool {
	select {
	case <-stop:
		return false
	case <-time.After(d):
		return true
	}
}

func (p *Playit) run(stop chan struct{}) {
	os.MkdirAll(p.Dir, 0o700)
	if p.secret() == "" {
		if !p.claim(stop) {
			return
		}
	}
	bin, err := p.Binary()
	if err != nil {
		p.set(func(s *PlayitStatus) { s.State, s.Message = "error", err.Error() })
		p.Log.Addf("[playit] %v", err)
		return
	}
	go p.pollTunnels(stop)
	for {
		p.set(func(s *PlayitStatus) {
			if s.State != "online" {
				s.State, s.Message = "starting", "Đang kết nối playit.gg…"
			}
		})
		logFile := filepath.Join(p.Dir, "playitd.log")
		args := []string{"--secret-path", p.secretPath(), "-l", logFile}
		if runtime.GOOS == "windows" {
			args = append(args, "--socket-path", `\\.\pipe\crossplay-host-playit`)
		} else {
			args = append(args, "--socket-path", filepath.Join(p.Dir, "playitd.sock"))
		}
		cmd := exec.Command(bin, args...)
		cmd.Dir = p.Dir
		cmd.Env = append(os.Environ(), "NO_COLOR=1")
		if p.Prepare != nil {
			p.Prepare(cmd)
		}
		pr, pw := io.Pipe()
		cmd.Stdout, cmd.Stderr = pw, pw
		if err := cmd.Start(); err != nil {
			p.set(func(s *PlayitStatus) { s.State, s.Message = "error", "Không chạy được playit: "+err.Error() })
			p.Log.Addf("[playit] Không chạy được: %v", err)
			return
		}
		p.mu.Lock()
		p.cmd = cmd
		p.mu.Unlock()
		p.Log.Addf("[playit] Agent đang chạy (%s)", filepath.Base(bin))
		go func() {
			sc := bufio.NewScanner(pr)
			sc.Buffer(make([]byte, 64<<10), 1<<20)
			for sc.Scan() {
				p.Log.Add("[playit] " + sc.Text())
			}
		}()
		tailStop := make(chan struct{})
		go tailFile(logFile, p.Log, tailStop)
		cmd.Wait()
		close(tailStop)
		pw.Close()
		select {
		case <-stop:
			return
		default:
		}
		p.Log.Addf("[playit] Agent dừng bất ngờ – thử lại sau 5 giây.")
		if !sleepOrStop(stop, 5*time.Second) {
			return
		}
	}
}

func (p *Playit) claim(stop chan struct{}) bool {
	buf := make([]byte, 5)
	rand.Read(buf)
	code := hex.EncodeToString(buf)
	url := "https://playit.gg/claim/" + code
	p.set(func(s *PlayitStatus) {
		s.State, s.ClaimURL = "need-claim", url
		s.Message = "Lần đầu: mở link, đăng nhập/tạo tài khoản playit.gg miễn phí rồi bấm xác nhận (Approve)."
	})
	p.Log.Addf("[playit] Mở link sau để liên kết: %s", url)
	for {
		var res string
		err := call("/claim/setup", map[string]string{"code": code, "agent_type": "assignable", "version": "crossplay-host 1.0"}, "", &res)
		if err != nil {
			p.Log.Addf("[playit] claim/setup: %v", err)
		}
		switch res {
		case "WaitingForUser":
			p.set(func(s *PlayitStatus) {
				s.State, s.Message = "claiming", "Đã mở link – hãy bấm xác nhận (Approve) trên trang playit."
			})
		case "UserRejected":
			p.set(func(s *PlayitStatus) {
				s.State, s.Message = "error", "Bạn đã từ chối trên trang playit. Bấm \"Liên kết lại\" để thử lại."
			})
			return false
		case "UserAccepted":
			var key struct {
				SecretKey string `json:"secret_key"`
			}
			for i := 0; i < 30; i++ {
				if err = call("/claim/exchange", map[string]string{"code": code}, "", &key); err == nil && key.SecretKey != "" {
					break
				}
				if !sleepOrStop(stop, 2*time.Second) {
					return false
				}
			}
			if key.SecretKey == "" {
				p.set(func(s *PlayitStatus) {
					s.State, s.Message = "error", fmt.Sprintf("Không lấy được khoá playit: %v", err)
				})
				return false
			}
			os.WriteFile(p.secretPath(), []byte(key.SecretKey), 0o600)
			p.set(func(s *PlayitStatus) { s.ClaimURL, s.Message = "", "Đã liên kết playit.gg." })
			p.Log.Addf("[playit] Đã liên kết tài khoản playit.gg.")
			return true
		}
		if !sleepOrStop(stop, 2*time.Second) {
			return false
		}
	}
}

type rundata struct {
	AccountStatus string `json:"account_status"`
	Tunnels       []struct {
		Name           *string `json:"name"`
		Port           struct{ From, To int }
		Proto          string  `json:"proto"`
		LocalPort      int     `json:"local_port"`
		TunnelType     *string `json:"tunnel_type"`
		AssignedDomain string  `json:"assigned_domain"`
		CustomDomain   *string `json:"custom_domain"`
		Disabled       *string `json:"disabled"`
	} `json:"tunnels"`
	Pending []json.RawMessage `json:"pending"`
}

func (p *Playit) pollTunnels(stop chan struct{}) {
	for {
		p.refreshTunnels()
		if !sleepOrStop(stop, 15*time.Second) {
			return
		}
	}
}

func (p *Playit) refreshTunnels() {
	sec := p.secret()
	if sec == "" {
		return
	}
	var rd rundata
	if err := call("/agents/rundata", struct{}{}, sec, &rd); err != nil {
		p.Log.Addf("[playit] Không đọc được danh sách tunnel: %v", err)
		return
	}
	var tunnels []Tunnel
	var javaAddr, bedAddr string
	for _, t := range rd.Tunnels {
		host := t.AssignedDomain
		if t.CustomDomain != nil && *t.CustomDomain != "" {
			host = *t.CustomDomain
		}
		tt := ""
		if t.TunnelType != nil {
			tt = *t.TunnelType
		}
		name := ""
		if t.Name != nil {
			name = *t.Name
		}
		addr := fmt.Sprintf("%s:%d", host, t.Port.From)
		tu := Tunnel{Name: name, Type: tt, Proto: t.Proto, Address: addr, LocalPort: t.LocalPort, Disabled: t.Disabled != nil}
		tunnels = append(tunnels, tu)
		if tu.Disabled {
			continue
		}
		if javaAddr == "" && (tt == "minecraft-java" || (t.Proto == "tcp" && t.LocalPort == 25565)) {
			javaAddr = addr
		}
		if bedAddr == "" && (tt == "minecraft-bedrock" || (t.Proto == "udp" && t.LocalPort == 19132)) {
			bedAddr = addr
		}
	}
	var warns []string
	for _, t := range rd.Tunnels {
		tt := ""
		if t.TunnelType != nil {
			tt = *t.TunnelType
		}
		if t.Disabled != nil {
			continue
		}
		switch {
		case (tt == "minecraft-java" || (t.Proto == "tcp" && t.LocalPort == 25565)) && t.LocalPort != 25565:
			warns = append(warns, fmt.Sprintf("Tunnel Java đang trỏ về cổng %d của máy này, nhưng server chạy ở cổng 25565. Sửa \"Local Port\" thành 25565 trên playit.gg.", t.LocalPort))
		case (tt == "minecraft-bedrock" || (t.Proto == "udp" && t.LocalPort == 19132)) && t.LocalPort != 19132:
			warns = append(warns, fmt.Sprintf("Tunnel Bedrock đang trỏ về cổng %d của máy này, nhưng Geyser chạy ở cổng 19132. Sửa \"Local Port\" thành 19132 trên playit.gg.", t.LocalPort))
		}
	}
	p.mu.Lock()
	tried := p.triedMake
	p.triedMake = true
	p.mu.Unlock()
	if (javaAddr == "" || bedAddr == "") && !tried && len(rd.Pending) == 0 {
		p.createTunnels(sec, javaAddr == "", bedAddr == "")
	}
	p.set(func(s *PlayitStatus) {
		s.Tunnels, s.JavaAddr, s.BedrockAdr, s.Pending, s.Account = tunnels, javaAddr, bedAddr, len(rd.Pending), rd.AccountStatus
		s.Warnings = warns
		s.NeedManual = (javaAddr == "" || bedAddr == "") && len(rd.Pending) == 0
		switch {
		case javaAddr != "" || bedAddr != "":
			s.State, s.Message = "online", ""
			if s.NeedManual {
				s.Message = "Còn thiếu tunnel – xem hướng dẫn tạo tunnel bên dưới."
			}
		case len(rd.Pending) > 0:
			s.Message = "playit đang cấp địa chỉ cho tunnel, đợi khoảng 1 phút…"
		default:
			s.Message = "Chưa có tunnel. Tạo 2 tunnel trên trang playit.gg theo hướng dẫn bên dưới."
		}
	})
}

// createTunnels thử tự tạo tunnel bằng khoá agent. Nếu playit không cho phép thì người dùng tạo trên web.
func (p *Playit) createTunnels(secret string, java, bedrock bool) {
	mk := func(name, typ, proto string, port int) error {
		body := map[string]any{
			"name": name, "tunnel_type": typ, "port_type": proto, "port_count": 1,
			"origin":  map[string]any{"type": "default", "data": map[string]any{"local_ip": "127.0.0.1", "local_port": port}},
			"enabled": true, "alloc": nil, "firewall_id": nil, "proxy_protocol": nil,
		}
		return call("/tunnels/create", body, secret, nil)
	}
	var errs []string
	if java {
		if err := mk("Crossplay Java", "minecraft-java", "tcp", 25565); err != nil {
			errs = append(errs, err.Error())
		} else {
			p.Log.Addf("[playit] Đã tạo tunnel Java (TCP 25565).")
		}
	}
	if bedrock {
		if err := mk("Crossplay Bedrock", "minecraft-bedrock", "udp", 19132); err != nil {
			errs = append(errs, err.Error())
		} else {
			p.Log.Addf("[playit] Đã tạo tunnel Bedrock (UDP 19132).")
		}
	}
	if len(errs) > 0 {
		p.Log.Addf("[playit] Không tự tạo được tunnel (%s) – hãy tạo trên trang playit.gg.", strings.Join(errs, "; "))
	}
}

var ErrNoSecret = errors.New("chưa liên kết playit")

// tailFile đưa các dòng mới của file log playitd vào nhật ký Mạng.
func tailFile(path string, log *logbuf.Buffer, stop chan struct{}) {
	var off int64
	if st, err := os.Stat(path); err == nil {
		off = st.Size()
	}
	for {
		select {
		case <-stop:
			return
		case <-time.After(time.Second):
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		st, _ := f.Stat()
		if st != nil && st.Size() < off {
			off = 0
		}
		f.Seek(off, io.SeekStart)
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			log.Add("[playit] " + sc.Text())
		}
		off, _ = f.Seek(0, io.SeekCurrent)
		f.Close()
	}
}
