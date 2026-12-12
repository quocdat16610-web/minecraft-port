package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDueDaily(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 12, h, m, 0, 0, time.Local) }
	cases := []struct {
		now      time.Time
		cfg, day string
		want     bool
	}{
		{at(4, 29), "04:30", "", false},
		{at(4, 30), "04:30", "", true},
		{at(4, 45), "04:30", "", true},            // thức dậy trễ vài phút vẫn chạy
		{at(5, 10), "04:30", "", false},           // quá 30 phút → bỏ qua hôm nay
		{at(4, 31), "04:30", "2026-12-12", false}, // hôm nay đã làm rồi
		{at(4, 31), "", "", false},
		{at(23, 50), "23:45", "", true},
		{at(4, 31), "4:30", "", false}, // sai định dạng
	}
	for i, c := range cases {
		if got := dueDaily(c.now, c.cfg, c.day); got != c.want {
			t.Errorf("case %d (%s cfg=%q): got %v want %v", i, c.now.Format("15:04"), c.cfg, got, c.want)
		}
	}
}

func TestPruneBackups(t *testing.T) {
	d := t.TempDir()
	mk := func(n string) { os.WriteFile(filepath.Join(d, n), []byte("x"), 0o644) }
	for _, n := range []string{
		"world-2026-12-01_04-00-00.zip", "world-2026-12-02_04-00-00.zip", "world-2026-12-03_04-00-00.zip",
		"world-2026-12-04_04-00-00.zip", "tai-len-2026-11-01_00-00-00.zip", "ban-cua-toi.zip", "other-2026-12-01_04-00-00.zip",
	} {
		mk(n)
	}
	if n := pruneBackups(d, "world", 2); n != 2 {
		t.Fatalf("removed %d", n)
	}
	left, _ := os.ReadDir(d)
	have := map[string]bool{}
	for _, e := range left {
		have[e.Name()] = true
	}
	for _, keep := range []string{"world-2026-12-03_04-00-00.zip", "world-2026-12-04_04-00-00.zip", "tai-len-2026-11-01_00-00-00.zip", "ban-cua-toi.zip", "other-2026-12-01_04-00-00.zip"} {
		if !have[keep] {
			t.Errorf("%s bị xoá nhầm", keep)
		}
	}
	if have["world-2026-12-01_04-00-00.zip"] || have["world-2026-12-02_04-00-00.zip"] {
		t.Error("bản cũ chưa bị xoá")
	}
}

func TestValidateAlways(t *testing.T) {
	s := Settings{DailyRestart: "04:30", BackupEveryHours: 6, BackupKeep: 0}
	if err := validateAlways(&s); err != nil || s.BackupKeep != 7 {
		t.Fatalf("%v %+v", err, s)
	}
	for _, bad := range []Settings{{DailyRestart: "25:00", BackupKeep: 7}, {DailyRestart: "4pm", BackupKeep: 7}, {BackupEveryHours: 500, BackupKeep: 7}} {
		if validateAlways(&bad) == nil {
			t.Errorf("%+v should be invalid", bad)
		}
	}
}
