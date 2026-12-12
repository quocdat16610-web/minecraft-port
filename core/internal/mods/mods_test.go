package mods

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newMgr(t *testing.T) *Manager {
	d := t.TempDir()
	return &Manager{ServerDir: filepath.Join(d, "server", "mods"), ClientDir: filepath.Join(d, "client")}
}

func touch(t *testing.T, p string, body string) {
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestListRemoveEnable(t *testing.T) {
	m := newMgr(t)
	touch(t, filepath.Join(m.ServerDir, "fabric-api.jar"), "x")
	touch(t, filepath.Join(m.ServerDir, "lithium.jar"), "x")
	touch(t, filepath.Join(m.ServerDir, "tu-chep.jar"), "x")
	items := m.List("server")
	if len(items) != 3 || !items[0].Core || items[0].Title != "Fabric API" {
		t.Fatalf("%+v", items)
	}
	var manual bool
	for _, it := range items {
		if it.File == "tu-chep.jar" {
			manual = it.Manual
		}
	}
	if !manual {
		t.Error("jar tự chép phải được đánh dấu manual")
	}
	if m.Remove("server", "fabric-api.jar") == nil {
		t.Error("không được gỡ mod lõi")
	}
	if m.SetEnabled("server", "fabric-api.jar", false) == nil {
		t.Error("không được tắt mod lõi")
	}
	if err := m.SetEnabled("server", "lithium.jar", false); err != nil {
		t.Fatal(err)
	}
	for _, it := range m.List("server") {
		if it.File == "lithium.jar" && !it.Disabled {
			t.Error("lithium phải ở trạng thái tắt")
		}
	}
	if err := m.Remove("server", "lithium.jar"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../x.jar", "a/b.jar", "x.txt", ""} {
		if m.Remove("server", bad) == nil {
			t.Errorf("%q phải bị từ chối", bad)
		}
	}
	if m.Remove("khac", "x.jar") == nil {
		t.Error("nơi cài lạ phải bị từ chối")
	}
}

func TestPackAndLauncher(t *testing.T) {
	m := newMgr(t)
	if err := m.ExportPack(filepath.Join(t.TempDir(), "p.zip"), "26.3"); err == nil {
		t.Error("gói trống phải báo lỗi")
	}
	touch(t, filepath.Join(m.ClientDir, "sodium.jar"), "SODIUM")
	touch(t, filepath.Join(m.ClientDir, "off.jar.disabled"), "OFF")
	zp := filepath.Join(t.TempDir(), "p.zip")
	if err := m.ExportPack(zp, "26.3"); err != nil {
		t.Fatal(err)
	}
	r, _ := zip.OpenReader(zp)
	names := []string{}
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	r.Close()
	if strings.Join(names, ",") != "mods/sodium.jar,HUONG-DAN.txt" {
		t.Errorf("zip: %v", names)
	}
	mc := filepath.Join(t.TempDir(), ".minecraft")
	if _, err := m.InstallToLauncher(mc); err == nil {
		t.Error("chưa có .minecraft phải báo lỗi")
	}
	os.MkdirAll(filepath.Join(mc, "mods"), 0o755)
	touch(t, filepath.Join(mc, "mods", "mod-cua-ban.jar"), "KEEP")
	n, err := m.InstallToLauncher(mc)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if b, _ := os.ReadFile(filepath.Join(mc, "mods", "mod-cua-ban.jar")); string(b) != "KEEP" {
		t.Error("mod có sẵn của người dùng bị động vào")
	}
	if b, _ := os.ReadFile(filepath.Join(mc, "mods", "sodium.jar")); string(b) != "SODIUM" {
		t.Error("chưa chép sodium")
	}
}

func TestFabricProfile(t *testing.T) {
	mc := filepath.Join(t.TempDir(), ".minecraft")
	body := []byte(`{"id":"fabric-loader-0.20.1-26.3","inheritsFrom":"26.3"}`)
	if err := InstallFabricProfile(mc, "fabric-loader-0.20.1-26.3", body); err == nil {
		t.Error("chưa có .minecraft phải báo lỗi")
	}
	os.MkdirAll(mc, 0o755)
	if err := InstallFabricProfile(mc, "fabric-loader-0.20.1-26.3", body); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"fabric-loader-0.20.1-26.3.json", "fabric-loader-0.20.1-26.3.jar"} {
		if _, err := os.Stat(filepath.Join(mc, "versions", "fabric-loader-0.20.1-26.3", f)); err != nil {
			t.Errorf("thiếu %s", f)
		}
	}
	if InstallFabricProfile(mc, "../../evil", body) == nil {
		t.Error("id có ../ phải bị từ chối")
	}
	if InstallFabricProfile(mc, "fabric-loader-0.20.1-26.3", []byte(`{"id":"khac"}`)) == nil {
		t.Error("profile sai id phải bị từ chối")
	}
}
