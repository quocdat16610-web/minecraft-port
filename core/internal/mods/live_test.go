package mods

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip()
	}
	d := t.TempDir()
	m := &Manager{ServerDir: filepath.Join(d, "server", "mods"), ClientDir: filepath.Join(d, "client"), Log: t.Logf}
	hits, err := m.Search("sodium", "26.3", "client")
	if err != nil || len(hits) == 0 {
		t.Fatal(hits, err)
	}
	t.Logf("client search: %s c=%s s=%s", hits[0].Title, hits[0].Client, hits[0].Server)
	sh, _ := m.Search("lithium", "26.3", "server")
	t.Logf("server search lithium: %d hits, first %s", len(sh), sh[0].Title)
	done, err := m.Install("client", "sodium", "26.3")
	t.Logf("client sodium: %v err=%v", done, err)
	done, err = m.Install("server", "lithium", "26.3")
	t.Logf("server lithium: %v err=%v", done, err)
	// mod bắt buộc ở máy chơi: thử một mod client+server required (vd. Create-like) – dùng "cloth-config" (thư viện)
	done, err = m.Install("server", "cloth-config", "26.3")
	t.Logf("server cloth-config: %v err=%v", done, err)
	if _, err = m.Install("server", "geyser", "26.3"); err == nil {
		t.Error("geyser phải bị từ chối")
	}
	for _, tg := range []string{"server", "client"} {
		for _, it := range m.List(tg) {
			t.Logf("%s list: %s %s c=%s s=%s", tg, it.File, it.Version, it.Client, it.Server)
		}
	}
	zip := filepath.Join(d, "pack.zip")
	if err := m.ExportPack(zip, "26.3"); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(zip)
	t.Logf("pack.zip %d bytes", st.Size())
	mc := filepath.Join(d, ".minecraft")
	os.MkdirAll(mc, 0o755)
	n, err := m.InstallToLauncher(mc)
	t.Logf("to launcher: %d err=%v", n, err)
	if err := m.Remove("client", "sodium.jar"); err != nil {
		t.Fatal(err)
	}
	if m.Remove("server", "fabric-api.jar") == nil {
		t.Error("core mod removable")
	}
}
