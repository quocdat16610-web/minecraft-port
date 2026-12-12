package datadir

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mk(t *testing.T, p string, files ...string) {
	os.MkdirAll(p, 0o755)
	for _, f := range files {
		fp := filepath.Join(p, f)
		os.MkdirAll(filepath.Dir(fp), 0o755)
		os.WriteFile(fp, []byte("x"), 0o644)
	}
}

func TestResolvePointer(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "new", "CrossplayHost.exe")
	mk(t, filepath.Dir(exe))
	if got := Resolve(exe); got != filepath.Join(root, "new", Name) {
		t.Errorf("mặc định: %s", got)
	}
	old := filepath.Join(root, "old", Name)
	mk(t, old, "settings.json")
	if err := WritePointer(exe, old); err != nil {
		t.Fatal(err)
	}
	if got := Resolve(exe); got != old {
		t.Errorf("pointer: %s", got)
	}
	os.RemoveAll(old) // thư mục cũ bị xoá → quay về mặc định, không lỗi
	if got := Resolve(exe); got != filepath.Join(root, "new", Name) {
		t.Errorf("pointer hỏng phải bị bỏ qua: %s", got)
	}
	WritePointer(exe, "tuong-doi/khong-hop-le")
	if got := Resolve(exe); got != filepath.Join(root, "new", Name) {
		t.Errorf("đường dẫn tương đối phải bị bỏ qua: %s", got)
	}
	t.Setenv("CROSSPLAY_DATA", "/tmp/x")
	if Resolve(exe) != "/tmp/x" {
		t.Error("biến môi trường phải được ưu tiên")
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	cur := filepath.Join(root, "new", "CrossplayHost-Windows", Name)
	mk(t, cur, "settings.json")
	oldA := filepath.Join(root, "Downloads", "CrossplayHost-Windows", Name)
	mk(t, oldA, "settings.json", "server/world/level.dat", "playit/secret.txt")
	oldB := filepath.Join(root, "Desktop", "cu", "CrossplayHost", Name)
	mk(t, oldB, "settings.json")
	os.Chtimes(filepath.Join(oldB, "settings.json"), time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour))
	mk(t, filepath.Join(root, "Downloads", "rong", Name)) // rỗng: bỏ qua
	mk(t, filepath.Join(root, "Downloads", "node_modules", "x", Name, "server"))
	res := FindIn([]string{filepath.Join(root, "Downloads"), filepath.Join(root, "Desktop"), filepath.Join(root, "new")}, cur, 3, time.Second)
	if len(res) != 2 {
		t.Fatalf("%+v", res)
	}
	if res[0].Path != oldA || !res[0].HasWorld || !res[0].HasPlayit {
		t.Errorf("mới nhất phải đứng đầu: %+v", res[0])
	}
	if res[1].Path != oldB {
		t.Errorf("%+v", res[1])
	}
	for _, r := range res {
		if r.Path == cur {
			t.Error("không được trả về chính thư mục đang dùng")
		}
	}
}
