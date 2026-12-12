package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// GeyserConfig: các giá trị Crossplay Host quản lý trong plugins/Geyser-Spigot/config.yml (config-version 12).
type GeyserConfig struct {
	ServerName string
	Motd       string
	// Địa chỉ gửi cho client NetherNet (vd. địa chỉ tunnel playit hoặc IP công cộng:cổng). Rỗng = tự dò.
	Advertise []string
	Fabric    bool // Geyser-Fabric: config nằm ở config/Geyser-Fabric/config.yml
}

const (
	BedrockPort = 19132 // RakNet (UDP) + signaling NetherNet (TCP)
	WebRTCPort  = 19133 // NetherNet media (UDP)
	JavaPort    = 25565
)

func GeyserConfigPath(dir string) string { return GeyserConfigPathFor(dir, false) }

func GeyserConfigPathFor(dir string, fabric bool) string {
	if fabric {
		return filepath.Join(dir, "config", "Geyser-Fabric", "config.yml")
	}
	return filepath.Join(dir, "plugins", "Geyser-Spigot", "config.yml")
}

func yq(s string) string { b, _ := json.Marshal(s); return string(b) }

// PatchGeyserConfig chỉnh config Geyser nếu file đã tồn tại. Trả true nếu đã chỉnh.
//   - java.auth-type: floodgate   (người chơi Bedrock không cần tài khoản Java, tên có tiền tố ".")
//   - bedrock.transport: both     (nhận cả RakNet – APK cũ/"Thêm máy chủ" – lẫn NetherNet)
//   - bedrock.webrtc-port: 19133  (transport both cần cổng UDP riêng cho NetherNet)
func PatchGeyserConfig(dir string, c GeyserConfig) bool {
	p := GeyserConfigPathFor(dir, c.Fabric)
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	s := string(b)
	set := func(key, val string) {
		re := regexp.MustCompile(`(?m)^(\s*)` + regexp.QuoteMeta(key) + `:[^\n]*$`)
		s = re.ReplaceAllString(s, "${1}"+key+": "+strings.ReplaceAll(val, "$", "$$"))
	}
	set("auth-type", "floodgate")
	set("transport", "both")
	set("webrtc-port", "19133")
	if c.ServerName != "" {
		set("server-name", yq(c.ServerName))
	}
	if c.Motd != "" {
		set("primary-motd", yq(c.Motd))
	}
	adv := make([]string, len(c.Advertise))
	for i, a := range c.Advertise {
		adv[i] = yq(a)
	}
	set("advertise-addresses", "["+strings.Join(adv, ", ")+"]")
	return os.WriteFile(p, []byte(s), 0o644) == nil
}
