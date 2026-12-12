package netmode

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// ExistingSecret: khoá playit tìm thấy trên máy (từ app playit đã cài hoặc bản cũ), kèm các tunnel của khoá đó.
type ExistingSecret struct {
	Path    string   `json:"path"`
	Valid   bool     `json:"valid"`
	Tunnels []string `json:"tunnels"`
	Error   string   `json:"error,omitempty"`
	Current bool     `json:"current"` // đang là khoá Crossplay Host dùng
}

// candidatePaths: nơi playit (service, portable, bản cũ) lưu khoá – theo mã nguồn playit-agent v2.1.0
// (packages/playitd/src/paths.rs, packages/playit-ipc/src/paths.rs).
func candidatePaths() []string {
	var out []string
	add := func(dir ...string) {
		p := filepath.Join(dir...)
		for _, x := range out {
			if x == p {
				return
			}
		}
		out = append(out, p)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("PROGRAMDATA"); d != "" {
			add(d, "playit_gg", "playit.toml") // service
		}
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			add(d, "playit_gg", "playit.toml") // portable / playit 0.17
		}
		if d := os.Getenv("APPDATA"); d != "" {
			add(d, "playit_gg", "playit.toml")
		}
	case "darwin":
		if home != "" {
			add(home, "Library", "Application Support", "playit_gg", "playit.toml")
		}
	default:
		add("/etc/playit/playit.toml")
		if home != "" {
			add(home, ".config", "playit_gg", "playit.toml")
		}
	}
	if home != "" { // người dùng từng chạy playit.exe trong thư mục Downloads / Desktop
		for _, d := range []string{"Downloads", "Desktop", "Documents"} {
			add(home, d, "playit.toml")
			add(home, d, "playit", "playit.toml")
		}
	}
	return out
}

var secretLineRe = regexp.MustCompile(`(?m)^\s*secret_key\s*=\s*"([0-9a-fA-F]+)"`)

// ParseSecret đọc nội dung file khoá: một chuỗi hex, hoặc TOML có dòng secret_key = "…".
func ParseSecret(content string) (string, error) {
	t := strings.TrimSpace(content)
	if t != "" && isHex(t) {
		return t, nil
	}
	if m := secretLineRe.FindStringSubmatch(content); m != nil {
		return m[1], nil
	}
	return "", errors.New("file không chứa khoá playit hợp lệ")
}

func isHex(s string) bool {
	if len(s) < 16 || len(s) > 256 || len(s)%2 != 0 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// FindExisting liệt kê khoá playit có sẵn trên máy và kiểm tra từng khoá còn dùng được không.
func (p *Playit) FindExisting() []ExistingSecret {
	cur := p.secret()
	res := []ExistingSecret{}
	seen := map[string]bool{}
	for _, path := range candidatePaths() {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		es := ExistingSecret{Path: path, Tunnels: []string{}}
		sec, err := ParseSecret(string(b))
		if err != nil {
			es.Error = err.Error()
			res = append(res, es)
			continue
		}
		if seen[sec] {
			continue
		}
		seen[sec] = true
		es.Current = sec == cur
		var rd rundata
		if err := call("/agents/rundata", struct{}{}, sec, &rd); err != nil {
			es.Error = "khoá không còn hợp lệ hoặc không kết nối được playit.gg"
		} else {
			es.Valid = true
			for _, t := range rd.Tunnels {
				host := t.AssignedDomain
				if t.CustomDomain != nil && *t.CustomDomain != "" {
					host = *t.CustomDomain
				}
				es.Tunnels = append(es.Tunnels, fmt.Sprintf("%s:%d (%s → máy này cổng %d)", host, t.Port.From, t.Proto, t.LocalPort))
			}
		}
		res = append(res, es)
	}
	return res
}

// ImportFrom dùng lại khoá ở một đường dẫn trong danh sách FindExisting (không đọc file tuỳ ý).
func (p *Playit) ImportFrom(path string) error {
	ok := false
	for _, c := range candidatePaths() {
		if c == path {
			ok = true
		}
	}
	if !ok {
		return errors.New("đường dẫn không nằm trong danh sách khoá playit tìm thấy")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sec, err := ParseSecret(string(b))
	if err != nil {
		return err
	}
	return p.SetSecret(sec)
}

// SetSecret kiểm tra khoá với playit.gg rồi lưu để Crossplay Host dùng (vd. dán từ playit.gg).
func (p *Playit) SetSecret(sec string) error {
	sec = strings.TrimSpace(sec)
	if !isHex(sec) {
		return errors.New("khoá phải là chuỗi chữ số/chữ a–f (hex), vd. 3f9a…")
	}
	var rd rundata
	if err := call("/agents/rundata", struct{}{}, sec, &rd); err != nil {
		return fmt.Errorf("playit.gg không chấp nhận khoá này: %w", err)
	}
	os.MkdirAll(p.Dir, 0o700)
	if err := os.WriteFile(p.secretPath(), []byte(sec), 0o600); err != nil {
		return err
	}
	if p.Log != nil {
		p.Log.Addf("[playit] Đã dùng lại khoá playit có sẵn (%d tunnel).", len(rd.Tunnels))
	}
	return nil
}
