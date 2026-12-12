package netmode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crossplay/internal/logbuf"
)

func TestParseSecret(t *testing.T) {
	hex := "3f9a0c1d2e4b5a6978879695a4b3c2d1e0f1a2b3c4d5e6f708192a3b4c5d6e7f"
	cases := map[string]bool{
		hex:                                    true,
		hex + "\r\n":                           true,
		"secret_key = \"" + hex + "\"\n":       true,
		"# playit\nsecret_key=\"" + hex + "\"": true,
		"":                                     false,
		"khong-phai-hex":                       false,
		"abc":                                  false,
	}
	for in, want := range cases {
		got, err := ParseSecret(in)
		if (err == nil) != want || (want && got != hex) {
			t.Errorf("%q → %q %v", in, got, err)
		}
	}
}

func TestImportRestrictions(t *testing.T) {
	d := t.TempDir()
	p := &Playit{Dir: filepath.Join(d, "playit"), Log: logbuf.New(10, nil)}
	// đường dẫn tuỳ ý không nằm trong danh sách ứng viên phải bị từ chối (không đọc file lạ)
	evil := filepath.Join(d, "bi-mat.txt")
	os.WriteFile(evil, []byte(strings.Repeat("ab", 32)), 0o644)
	if err := p.ImportFrom(evil); err == nil {
		t.Error("đường dẫn ngoài danh sách phải bị từ chối")
	}
	if err := p.SetSecret("khong hop le"); err == nil {
		t.Error("khoá sai định dạng phải bị từ chối")
	}
	if _, err := os.Stat(p.secretPath()); err == nil {
		t.Error("không được ghi khoá khi không hợp lệ")
	}
}

func TestCandidatesAndFind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "Local"))
	t.Setenv("PROGRAMDATA", filepath.Join(home, "ProgramData"))
	t.Setenv("APPDATA", filepath.Join(home, "Roaming"))
	hexKey := strings.Repeat("ab", 32)
	var target string
	for _, c := range candidatePaths() {
		if strings.Contains(c, "Downloads") && strings.HasSuffix(c, "playit.toml") && !strings.Contains(c, "playit"+string(os.PathSeparator)+"playit.toml") {
			target = c
		}
	}
	if target == "" {
		t.Fatal("không có đường dẫn Downloads trong danh sách ứng viên")
	}
	os.MkdirAll(filepath.Dir(target), 0o755)
	os.WriteFile(target, []byte("secret_key = \""+hexKey+"\"\n"), 0o600)
	p := &Playit{Dir: filepath.Join(home, "cx"), Log: logbuf.New(10, nil)}
	var found *ExistingSecret
	for _, f := range p.FindExisting() {
		if f.Path == target {
			f := f
			found = &f
		}
	}
	if found == nil {
		t.Fatal("không tìm thấy file khoá")
	}
	if found.Valid { // khoá giả: playit.gg phải từ chối (hoặc không có mạng) → không được coi là hợp lệ
		t.Error("khoá giả không được hợp lệ")
	}
}
