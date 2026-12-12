// Package netmode lo phần mạng: quảng bá LAN, tunnel playit.gg, mở port trực tiếp (UPnP).
package netmode

import (
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/ipv4"
)

type IPInfo struct {
	IP      string `json:"ip"`
	Iface   string `json:"iface"`
	Virtual bool   `json:"virtual"`
}

var virtualNames = []string{"virtual", "vmware", "vbox", "hyper-v", "vethernet", "loopback", "hamachi", "radmin",
	"zerotier", "tailscale", "wsl", "docker", "bluetooth", "tap", "tun", "npcap", "vpn", "br-", "veth"}

func isWifi(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "wi-fi") || strings.Contains(n, "wifi") || strings.Contains(n, "wlan") || strings.Contains(n, "wireless")
}

// LocalIPs: IPv4 của máy, mạng Wi-Fi/LAN thật xếp trước, card ảo (VirtualBox, WSL, VPN…) xếp sau.
func LocalIPs() []IPInfo {
	var out []IPInfo
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			virtual := !ip4.IsPrivate() || (ip4[0] == 192 && ip4[1] == 168 && ip4[2] == 56)
			low := strings.ToLower(ifc.Name)
			for _, v := range virtualNames {
				if strings.Contains(low, v) {
					virtual = true
				}
			}
			out = append(out, IPInfo{IP: ip4.String(), Iface: ifc.Name, Virtual: virtual})
		}
	}
	rank := func(i IPInfo) int {
		r := 0
		if i.Virtual {
			r += 100
		}
		if !isWifi(i.Iface) {
			r += 10
		}
		switch {
		case strings.HasPrefix(i.IP, "192.168."):
		case strings.HasPrefix(i.IP, "10."):
			r += 1
		default:
			r += 2
		}
		return r
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// BestLANIP: IP mà máy khác trong nhà nên dùng.
func BestLANIP() string {
	ips := LocalIPs()
	if c, err := net.Dial("udp4", "8.8.8.8:53"); err == nil {
		ip := c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
		for _, i := range ips {
			if i.IP == ip && !i.Virtual {
				return ip
			}
		}
	}
	if len(ips) > 0 {
		return ips[0].IP
	}
	return "127.0.0.1"
}

// LANAnnouncer phát gói "[MOTD]..[/MOTD][AD]25565[/AD]" tới 224.0.2.60:4445 để server
// tự hiện trong mục LAN của Minecraft Java (TLauncher).
type LANAnnouncer struct {
	mu   sync.Mutex
	on   bool
	motd string
	port int
}

func (a *LANAnnouncer) Set(on bool, motd string, port int) {
	a.mu.Lock()
	a.on, a.motd, a.port = on, motd, port
	a.mu.Unlock()
}

func (a *LANAnnouncer) Run() {
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 2, 60), Port: 4445}
	for {
		c, err := net.ListenPacket("udp4", "0.0.0.0:0")
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}
		p := ipv4.NewPacketConn(c)
		p.SetMulticastTTL(1)
		p.SetMulticastLoopback(true)
		for i := 0; i < 400; i++ { // mở lại socket định kỳ phòng khi đổi mạng
			time.Sleep(1500 * time.Millisecond)
			a.mu.Lock()
			on, motd, port := a.on, a.motd, a.port
			a.mu.Unlock()
			if !on {
				continue
			}
			msg := []byte(fmt.Sprintf("[MOTD]%s[/MOTD][AD]%d[/AD]", strings.ReplaceAll(motd, "[", "("), port))
			sent := false
			ifaces, _ := net.Interfaces()
			for _, ifc := range ifaces {
				if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagMulticast == 0 {
					continue
				}
				ifc := ifc
				if p.SetMulticastInterface(&ifc) == nil {
					if _, err := p.WriteTo(msg, nil, group); err == nil {
						sent = true
					}
				}
			}
			if !sent {
				c.WriteTo(msg, group)
			}
		}
		c.Close()
	}
}
