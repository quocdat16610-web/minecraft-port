//go:build android

package platform

import (
	"context"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Trên Android không có /etc/resolv.conf nên trình phân giải DNS thuần Go (CGO tắt) không hoạt động.
// App Android truyền DNS của mạng hiện tại qua CROSSPLAY_DNS (vd "192.168.1.1,8.8.8.8");
// không có thì dùng DNS công cộng.
func init() {
	servers := []string{}
	for _, s := range strings.Split(os.Getenv("CROSSPLAY_DNS"), ",") {
		s = strings.TrimSpace(s)
		if ip := net.ParseIP(s); ip != nil {
			servers = append(servers, net.JoinHostPort(ip.String(), "53"))
		}
	}
	servers = append(servers, "8.8.8.8:53", "1.1.1.1:53")
	var next uint32
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 4 * time.Second}
			var lastErr error
			start := int(atomic.AddUint32(&next, 1))
			for i := range servers {
				c, err := d.DialContext(ctx, network, servers[(start+i)%len(servers)])
				if err == nil {
					return c, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}
