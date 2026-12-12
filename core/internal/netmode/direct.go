package netmode

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"

	"crossplay/internal/logbuf"
)

type DirectStatus struct {
	State       string `json:"state"` // off | checking | ready | error
	PublicIP    string `json:"publicIp"`
	RouterIP    string `json:"routerIp"` // IP bên ngoài router báo qua UPnP
	CGNAT       bool   `json:"cgnat"`
	UPnP        string `json:"upnp"` // "ok" | "fail" | "unavailable" | ""
	UPnPMessage string `json:"upnpMessage"`
	JavaCheck   string `json:"javaCheck"`    // "" | "open" | "closed" | "error"
	BedrockChk  string `json:"bedrockCheck"` // "" | "open" | "closed" | "error"
	CheckedAt   string `json:"checkedAt"`
	Message     string `json:"message"`
}

type portMap struct {
	proto string
	port  uint16
}

// Ports cần mở cho người chơi ngoài mạng.
var directPorts = []portMap{{"TCP", 25565}, {"UDP", 19132}, {"TCP", 19132}, {"UDP", 19133}}

type upnpClient interface {
	AddPortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string, NewInternalPort uint16, NewInternalClient string, NewEnabled bool, NewPortMappingDescription string, NewLeaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, NewRemoteHost string, NewExternalPort uint16, NewProtocol string) error
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
}

type Direct struct {
	Log *logbuf.Buffer

	mu     sync.Mutex
	st     DirectStatus
	client upnpClient
	mapped []portMap
	stop   chan struct{}
}

func (d *Direct) Status() DirectStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.st.State == "" {
		d.st.State = "off"
	}
	return d.st
}

func (d *Direct) set(f func(*DirectStatus)) { d.mu.Lock(); f(&d.st); d.mu.Unlock() }

func PublicIP() (string, error) {
	c := &http.Client{Timeout: 10 * time.Second}
	resp, err := c.Get("https://api.ipify.org?format=text")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 100))
	ip := strings.TrimSpace(string(b))
	if net.ParseIP(ip) == nil {
		return "", fmt.Errorf("ipify trả về dữ liệu lạ")
	}
	return ip, nil
}

// isCarrierNAT: 100.64.0.0/10 (CGNAT) hoặc IP riêng – router không có IP công cộng thật.
func isCarrierNAT(ip string) bool {
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	_, cg, _ := net.ParseCIDR("100.64.0.0/10")
	return cg.Contains(p) || p.IsPrivate()
}

func (d *Direct) Start() {
	d.mu.Lock()
	if d.stop != nil {
		d.mu.Unlock()
		return
	}
	d.stop = make(chan struct{})
	stop := d.stop
	d.st = DirectStatus{State: "checking", Message: "Đang lấy IP công cộng và thử mở port tự động (UPnP)…"}
	d.mu.Unlock()
	go d.run(stop)
}

func (d *Direct) run(stop chan struct{}) {
	ip, err := PublicIP()
	if err != nil {
		d.set(func(s *DirectStatus) {
			s.State, s.Message = "error", "Không lấy được IP công cộng (máy có Internet không?): "+err.Error()
		})
		return
	}
	d.set(func(s *DirectStatus) { s.PublicIP = ip })
	d.Log.Addf("[mở port] IP công cộng: %s", ip)
	d.tryUPnP(ip)
	d.set(func(s *DirectStatus) {
		if s.State != "error" {
			s.State = "ready"
		}
		if strings.HasPrefix(s.Message, "Đang lấy") {
			s.Message = ""
		}
	})
	// UPnP lease hết hạn sau 2 giờ – gia hạn định kỳ.
	for {
		select {
		case <-stop:
			return
		case <-time.After(50 * time.Minute):
			d.mu.Lock()
			ok := d.client != nil
			d.mu.Unlock()
			if ok {
				d.tryUPnP(ip)
			}
		}
	}
}

func (d *Direct) tryUPnP(publicIP string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var client upnpClient
	if cs, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil && len(cs) > 0 {
		client = cs[0]
	} else if cs, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil && len(cs) > 0 {
		client = cs[0]
	} else if cs, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil && len(cs) > 0 {
		client = cs[0]
	}
	if client == nil {
		d.set(func(s *DirectStatus) {
			s.UPnP = "unavailable"
			s.UPnPMessage = "Router không bật UPnP (hoặc không hỗ trợ) – hãy mở port thủ công theo hướng dẫn."
		})
		d.Log.Addf("[mở port] Không tìm thấy router hỗ trợ UPnP.")
		return
	}
	ext, _ := client.GetExternalIPAddressCtx(ctx)
	cgnat := ext != "" && (isCarrierNAT(ext) || ext != publicIP)
	local := localIPToward()
	var failed []string
	var mapped []portMap
	for _, pm := range directPorts {
		err := client.AddPortMappingCtx(ctx, "", pm.port, pm.proto, pm.port, local, true, "Crossplay Host", 7200)
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s %d", pm.proto, pm.port))
		} else {
			mapped = append(mapped, pm)
		}
	}
	d.mu.Lock()
	d.client, d.mapped = client, mapped
	d.st.RouterIP, d.st.CGNAT = ext, cgnat
	if len(failed) == 0 {
		d.st.UPnP, d.st.UPnPMessage = "ok", "Đã tự mở port trên router bằng UPnP."
	} else {
		d.st.UPnP, d.st.UPnPMessage = "fail", "Router từ chối mở: "+strings.Join(failed, ", ")+". Hãy mở thủ công."
	}
	if cgnat {
		d.st.Message = "Router đang dùng IP " + ext + " khác IP công cộng " + publicIP + ": mạng bị CGNAT (hay gặp với 4G và một số nhà mạng). Mở port sẽ KHÔNG có tác dụng – hãy dùng chế độ playit.gg."
	}
	d.mu.Unlock()
	d.Log.Addf("[mở port] UPnP: mở được %d/%d port. IP router: %s", len(mapped), len(directPorts), ext)
}

func localIPToward() string {
	return BestLANIP()
}

// CheckPorts nhờ api.mcsrvstat.us kiểm tra từ Internet xem server có vào được không.
func (d *Direct) CheckPorts() {
	d.mu.Lock()
	ip := d.st.PublicIP
	d.mu.Unlock()
	if ip == "" {
		var err error
		if ip, err = PublicIP(); err != nil {
			d.set(func(s *DirectStatus) { s.Message = "Không lấy được IP công cộng: " + err.Error() })
			return
		}
		d.set(func(s *DirectStatus) { s.PublicIP = ip })
	}
	d.set(func(s *DirectStatus) { s.JavaCheck, s.BedrockChk = "checking", "checking" })
	j := mcsrvstat("https://api.mcsrvstat.us/3/" + ip + ":25565")
	b := mcsrvstat("https://api.mcsrvstat.us/bedrock/3/" + ip + ":19132")
	d.set(func(s *DirectStatus) { s.JavaCheck, s.BedrockChk, s.CheckedAt = j, b, time.Now().Format("15:04:05") })
	d.Log.Addf("[mở port] Kiểm tra từ Internet: Java %s, Bedrock %s", j, b)
}

func mcsrvstat(url string) string {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "CrossplayHost/1.0")
	c := &http.Client{Timeout: 25 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return "error"
	}
	defer resp.Body.Close()
	var v struct {
		Online bool `json:"online"`
	}
	if json.NewDecoder(resp.Body).Decode(&v) != nil {
		return "error"
	}
	if v.Online {
		return "open"
	}
	return "closed"
}

// Stop gỡ các port đã mở bằng UPnP.
func (d *Direct) Stop() {
	d.mu.Lock()
	stop, client, mapped := d.stop, d.client, d.mapped
	d.stop, d.client, d.mapped = nil, nil, nil
	d.st = DirectStatus{State: "off"}
	d.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, pm := range mapped {
			client.DeletePortMappingCtx(ctx, "", pm.port, pm.proto)
		}
		d.Log.Addf("[mở port] Đã gỡ %d port UPnP.", len(mapped))
	}
}
