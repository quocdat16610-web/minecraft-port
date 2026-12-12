package server

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPatchGeyserConfig(t *testing.T) {
	dir := t.TempDir()
	p := GeyserConfigPath(dir)
	os.MkdirAll(filepath.Dir(p), 0o755)
	src, _ := os.ReadFile("testdata/geyser-config-v12.yml")
	os.WriteFile(p, src, 0o644)
	if !PatchGeyserConfig(dir, GeyserConfig{ServerName: `Nhà "Tôi"`, Motd: "Hi $1", Advertise: []string{"a.playit.gg:1234"}}) {
		t.Fatal("not patched")
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	for _, want := range []string{"\n  auth-type: floodgate\n", "\n  transport: both\n", "\n  webrtc-port: 19133\n",
		`server-name: "Nhà \"Tôi\""`, `primary-motd: "Hi $1"`, `advertise-addresses: ["a.playit.gg:1234"]`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Count(s, "auth-type:") != 1 || strings.Count(s, "transport:") != 1 {
		t.Error("duplicate keys")
	}
	if PatchGeyserConfig(t.TempDir(), GeyserConfig{}) {
		t.Error("patched missing file")
	}
}

func TestProperties(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.properties")
	os.WriteFile(p, []byte("#c\nmotd=old\nfoo=bar\n"), 0o644)
	WriteProperties(p, map[string]string{"motd": "Nhà tôi", "online-mode": "false"})
	if got := ReadProperty(p, "motd"); got != "Nhà tôi" {
		t.Errorf("motd=%q", got)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "foo=bar") || !strings.Contains(string(b), "online-mode=false") {
		t.Errorf("props: %s", b)
	}
}

func TestInspect(t *testing.T) {
	s := New(nil)
	s.state = Starting
	s.inspect("[05:41:43 INFO]: This server is running Geyser version 2.12.2-b1333 (git-master-52e8a8a) (Java: 26.3, Bedrock: 26.40 - 26.70)")
	g := s.Geyser()
	if g.BedrockFrom != "26.40" || g.BedrockTo != "26.70" || g.JavaRange != "26.3" {
		t.Errorf("%+v", g)
	}
	s.inspect("[10:00:00 INFO]: .Gamer Tag joined the game")
	s.inspect("[10:00:00 INFO]: HocSinh01 joined the game")
	if len(s.Players()) != 1 {
		t.Errorf("players %+v", s.Players())
	}
	if s.inspect("[10:00:05 INFO]: System chat: There are 2 of a max of 10 players online: HocSinh01, .Gamer") {
		t.Error("list line should be hidden")
	}
	ps := s.Players()
	if len(ps) != 2 || !ps[0].Bedrock {
		t.Errorf("players %+v", ps)
	}
}

func TestBackupRestore(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "world", "region"), 0o755)
	os.WriteFile(filepath.Join(dir, "world", "level.dat"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "world", "region", "r.0.0.mca"), []byte("y"), 0o644)
	zip, err := BackupWorld(dir, "world", filepath.Join(dir, "bk"))
	if err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	lvl, err := RestoreWorld(dir2, zip)
	if err != nil || lvl != "world" {
		t.Fatal(lvl, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir2, "world", "region", "r.0.0.mca")); string(b) != "y" {
		t.Error("content")
	}
}

func TestParseTPS(t *testing.T) {
	cases := map[string]float64{
		"*20.0, *20.0, 19.8, 19.9": 20.0, // 5s, 1m, 5m, 15m → lấy 1m
		"19.5, 18.0, 20.0, 20.0":   18.0,
		"20.0, 20.0, 20.0":         20.0, // dạng cũ 1m, 5m, 15m
	}
	for in, want := range cases {
		got, ok := ParseTPS(in)
		if !ok || got != want {
			t.Errorf("%q → %v %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := ParseTPS("abc"); ok {
		t.Error("garbage parsed")
	}
	s := New(nil)
	s.state = Running
	s.startedAt = time.Now().Add(-time.Hour)
	if s.inspect("[10:00:00 INFO]: TPS from last 5s, 1m, 5m, 15m: *20.0, *19.5, *20.0, *20.0") {
		t.Error("tps line should be hidden")
	}
	up, tps := s.Health()
	if tps != 19.5 || up < 59*time.Minute {
		t.Errorf("health %v %v", up, tps)
	}
}

func TestPingJava(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				buf := make([]byte, 64)
				c.Read(buf)
				c.Write([]byte(`\x00{"version":{"name":"Paper 26.3"}}`))
				c.Close()
			}(c)
		}
	}()
	if err := PingJava(ln.Addr().String(), time.Second); err != nil {
		t.Fatal(err)
	}
	// server "treo": nhận kết nối nhưng không trả lời
	hang, _ := net.Listen("tcp", "127.0.0.1:0")
	defer hang.Close()
	go func() {
		for {
			c, err := hang.Accept()
			if err != nil {
				return
			}
			_ = c
		}
	}()
	if err := PingJava(hang.Addr().String(), 300*time.Millisecond); err == nil {
		t.Error("hung server should fail ping")
	}
	if err := PingJava("127.0.0.1:1", 300*time.Millisecond); err == nil {
		t.Error("closed port should fail")
	}
}
