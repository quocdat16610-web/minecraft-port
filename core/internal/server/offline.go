package server

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OfflineUUID: UUID mà server (online-mode=false) gán cho người chơi TLauncher, tính từ tên ĐÚNG chữ hoa/thường.
func OfflineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// WhitelistEdit thêm/xoá một tên Java trong whitelist.json với UUID offline đúng.
// Cần cho server Fabric: lệnh "whitelist add" của Minecraft gốc hạ tên về chữ thường nên UUID sai,
// khiến người chơi vào bằng đúng tên (có chữ hoa) vẫn bị từ chối.
func WhitelistEdit(dir, name string, add bool) error {
	p := filepath.Join(dir, "whitelist.json")
	var list []NamedEntry
	if b, err := os.ReadFile(p); err == nil {
		json.Unmarshal(b, &list)
	}
	want := OfflineUUID(name)
	out := list[:0:0]
	for _, e := range list {
		same := strings.EqualFold(e.Name, name) || strings.EqualFold(e.UUID, want) || strings.EqualFold(e.UUID, OfflineUUID(strings.ToLower(name)))
		if !same {
			out = append(out, e)
		}
	}
	if add {
		out = append(out, NamedEntry{Name: name, UUID: want})
	}
	if out == nil {
		out = []NamedEntry{}
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return os.WriteFile(p, b, 0o644)
}
