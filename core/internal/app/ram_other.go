//go:build !windows

package app

import (
	"fmt"
	"os"
	"strings"
)

func totalRAMMB() int {
	b, _ := os.ReadFile("/proc/meminfo")
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "MemTotal:") {
			var kb int
			fmt.Sscan(strings.TrimSpace(strings.TrimPrefix(l, "MemTotal:")), &kb)
			return kb / 1024
		}
	}
	return 0
}
