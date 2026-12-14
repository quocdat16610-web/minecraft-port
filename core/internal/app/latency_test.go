package app

import (
	"strings"
	"testing"
)

func TestJudge(t *testing.T) {
	cases := []struct {
		name string
		l    Latency
		mode string
		lvl  string
		sub  string
	}{
		{"chưa mở", Latency{}, "playit", "unknown", "mở server"},
		{"server lag", Latency{Running: true, LocalMs: 90, TPS: 20}, "playit", "bad", "chính server"},
		{"tps thấp", Latency{Running: true, LocalMs: 2, TPS: 12}, "playit", "bad", "chính server"},
		{"không playit", Latency{Running: true, LocalMs: 1.5, TPS: 20}, "lan", "good", "Server phản hồi nhanh"},
		{"tunnel tốt", Latency{Running: true, LocalMs: 1, TPS: 20, TunnelAddr: "a:1", TunnelMs: 50}, "playit", "good", "tốt"},
		{"tunnel vừa", Latency{Running: true, LocalMs: 1, TPS: 20, TunnelAddr: "a:1", TunnelMs: 100}, "playit", "ok", "chấp nhận"},
		{"tunnel chậm", Latency{Running: true, LocalMs: 1, TPS: 20, TunnelAddr: "a:1", TunnelMs: 220}, "playit", "bad", "không phải của server"},
		{"không đo được", Latency{Running: true, LocalMs: 1, TPS: 20, TunnelAddr: "a:1", TunnelErr: "timeout"}, "playit", "unknown", "Không đo được"},
	}
	for _, c := range cases {
		l := c.l
		Judge(&l, c.mode)
		if l.Level != c.lvl || !strings.Contains(l.Verdict, c.sub) {
			t.Errorf("%s: level=%s verdict=%q", c.name, l.Level, l.Verdict)
		}
	}
	slow := Latency{Running: true, LocalMs: 1, TPS: 20, TunnelAddr: "a:1", TunnelMs: 300}
	Judge(&slow, "playit")
	joined := strings.Join(slow.Tips, " ")
	if !strings.Contains(joined, "trả phí") || !strings.Contains(joined, "mở port") {
		t.Errorf("gợi ý thiếu: %v", slow.Tips)
	}
	if m := median([]float64{9, 1, 5}); m != 5 {
		t.Errorf("median=%v", m)
	}
}
