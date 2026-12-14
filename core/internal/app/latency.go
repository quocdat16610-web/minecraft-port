package app

import (
	"fmt"
	"net"
	"sort"
	"time"

	"crossplay/internal/server"
)

// Latency: kết quả đo độ trễ để biết lag do mạng (playit) hay do chính server.
type Latency struct {
	Running    bool     `json:"running"`
	LocalMs    float64  `json:"localMs"`  // ping tới server ngay trên máy này
	TunnelMs   float64  `json:"tunnelMs"` // ping vòng qua tunnel công cộng (khách → playit → máy bạn → khách)
	TunnelAddr string   `json:"tunnelAddr"`
	TunnelErr  string   `json:"tunnelErr,omitempty"`
	TPS        float64  `json:"tps"`
	Level      string   `json:"level"` // good | ok | bad | unknown
	Verdict    string   `json:"verdict"`
	Tips       []string `json:"tips"`
}

func median(ms []float64) float64 {
	if len(ms) == 0 {
		return 0
	}
	sort.Float64s(ms)
	return ms[len(ms)/2]
}

func sample(addr string, n int) (float64, error) {
	var ms []float64
	var last error
	for i := 0; i < n; i++ {
		d, err := server.PingJavaRTT(addr, 6*time.Second)
		if err != nil {
			last = err
			continue
		}
		ms = append(ms, float64(d.Microseconds())/1000)
		time.Sleep(150 * time.Millisecond)
	}
	if len(ms) == 0 {
		return 0, last
	}
	return median(ms), nil
}

// Judge biến số liệu thành kết luận dễ hiểu. Tách riêng để kiểm thử.
func Judge(l *Latency, mode string) {
	if !l.Running {
		l.Level, l.Verdict = "unknown", "Hãy mở server trước rồi đo lại."
		return
	}
	if l.LocalMs > 40 || (l.TPS > 0 && l.TPS < 17) {
		l.Level = "bad"
		l.Verdict = fmt.Sprintf("Lag đến từ chính server, không phải do mạng (ping nội bộ %.0f ms, TPS %.1f/20).", l.LocalMs, l.TPS)
		l.Tips = []string{"Giảm Tầm nhìn xuống 6 ở tab Cài đặt.", "Đóng bớt chương trình nặng; nếu bạn vừa host vừa chơi game trên cùng máy thì cho server nhiều RAM hơn.", "Đặt mod/plugin tối ưu (Lithium) nếu chưa có."}
		return
	}
	if mode != "playit" || l.TunnelAddr == "" {
		l.Level, l.Verdict = "good", fmt.Sprintf("Server phản hồi nhanh (%.1f ms trên máy này). Chưa dùng tunnel playit nên không có số đo qua mạng.", l.LocalMs)
		return
	}
	if l.TunnelErr != "" {
		l.Level, l.Verdict = "unknown", "Không đo được qua tunnel playit: "+l.TunnelErr
		l.Tips = []string{"Kiểm tra tunnel Java trong mục playit đã có địa chỉ và đang bật chưa.", "Có thể máy bạn chặn việc tự kết nối tới địa chỉ công cộng của chính mình; hãy nhờ một người ở ngoài thử vào và xem ping họ thấy."}
		return
	}
	half := l.TunnelMs / 2
	switch {
	case l.TunnelMs < 70:
		l.Level = "good"
		l.Verdict = fmt.Sprintf("Đường qua playit tốt: vòng đo %.0f ms (máy bạn tới playit khoảng %.0f ms một chiều). Ping bạn bè thấy ≈ %.0f ms + đường từ nhà họ tới playit.", l.TunnelMs, half, half)
	case l.TunnelMs < 140:
		l.Level = "ok"
		l.Verdict = fmt.Sprintf("Đường qua playit ở mức chấp nhận được: vòng đo %.0f ms (máy bạn tới playit khoảng %.0f ms một chiều).", l.TunnelMs, half)
	default:
		l.Level = "bad"
		l.Verdict = fmt.Sprintf("Đường qua playit khá chậm: vòng đo %.0f ms (máy bạn tới playit khoảng %.0f ms một chiều). Đây là độ trễ của đường mạng, không phải của server.", l.TunnelMs, half)
	}
	if l.Level != "good" {
		l.Tips = []string{
			"Gói playit miễn phí không cho chọn vùng đặt tunnel hay đổi đường kết nối của agent (đây là tính năng trả phí của playit), nên app không đổi được phần này.",
			"Máy host nên dùng dây mạng thay vì Wi-Fi, và tắt VPN hoặc các chương trình đang tải nặng.",
			"Bạn bè ở cùng khu vực với bạn: dùng chế độ \"Khác mạng – mở port\" (kết nối thẳng, thường ping thấp hơn nhiều) nếu router cho mở port.",
			"Ở cùng nhà: dùng chế độ \"Cùng mạng (LAN)\", ping gần như 0.",
		}
	}
}

// MeasureLatency đo ping nội bộ và ping vòng qua tunnel.
func (a *App) MeasureLatency() Latency {
	var l Latency
	l.Running = a.srv.State() == server.Running
	if !l.Running {
		Judge(&l, "")
		return l
	}
	l.LocalMs, _ = sample("127.0.0.1:25565", 5)
	_, l.TPS = a.srv.Health()
	mode := a.Settings().NetMode
	if mode == "playit" {
		if addr := a.playit.Status().JavaAddr; addr != "" {
			l.TunnelAddr = addr
			if _, _, err := net.SplitHostPort(addr); err == nil {
				ms, err := sample(addr, 5)
				if err != nil {
					l.TunnelErr = err.Error()
				}
				l.TunnelMs = ms
			}
		} else {
			l.TunnelErr = "chưa có địa chỉ tunnel Java"
			l.TunnelAddr = "-"
		}
	}
	Judge(&l, mode)
	return l
}
