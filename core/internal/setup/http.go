// Package setup tải và kiểm tra các thành phần: Java, Paper, Geyser, Floodgate, ViaVersion, playit.
//
// Nguồn chính thức (đã kiểm tra 12/2026):
//   - Paper:     https://fill.papermc.io/v3/projects/paper/...   (có sha256)
//   - Geyser:    https://download.geysermc.org/v2/projects/{geyser,floodgate}/versions/latest/builds/latest
//   - Via*:      https://api.modrinth.com/v2/project/{viaversion,viabackwards}/version (có sha512)
//   - Java:      https://api.adoptium.net/v3/assets/latest/{major}/hotspot (có sha256)
//   - playit:    https://github.com/playit-cloud/playit-agent/releases/latest/download/<asset>
package setup

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var UserAgent = "CrossplayHost/1.0 (+https://github.com/crossplay-host)"

var client = &http.Client{Timeout: 30 * time.Minute}

func get(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s trả về HTTP %d", shortURL(url), resp.StatusCode)
	}
	return resp, nil
}

func shortURL(u string) string {
	if i := strings.Index(u, "?"); i > 0 {
		u = u[:i]
	}
	return u
}

func GetJSON(url string, v any) error {
	resp, err := get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(v)
}

// Checksum: "sha256:<hex>", "sha512:<hex>", "sha1:<hex>" hoặc rỗng (không kiểm tra).
type Progress func(done, total int64)

// Download tải về dest qua file tạm, kiểm tra checksum rồi mới thay file cũ.
func Download(url, dest, checksum string, progress Progress) error {
	var h hash.Hash
	want := ""
	if checksum != "" {
		algo, hexv, _ := strings.Cut(checksum, ":")
		want = strings.ToLower(hexv)
		switch algo {
		case "sha256":
			h = sha256.New()
		case "sha512":
			h = sha512.New()
		case "sha1":
			h = sha1.New()
		default:
			return fmt.Errorf("checksum không hỗ trợ: %s", algo)
		}
	}
	resp, err := get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	total, done := resp.ContentLength, int64(0)
	buf := make([]byte, 256<<10)
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return werr
			}
			if h != nil {
				h.Write(buf[:n])
			}
			done += int64(n)
			if progress != nil && time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("mất kết nối khi tải: %w", rerr)
		}
	}
	f.Close()
	if progress != nil {
		progress(done, total)
	}
	if total > 0 && done != total {
		os.Remove(tmp)
		return fmt.Errorf("tải thiếu dữ liệu (%d/%d bytes)", done, total)
	}
	if h != nil {
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			os.Remove(tmp)
			return fmt.Errorf("file tải về bị hỏng (sai checksum)")
		}
	}
	os.Remove(dest)
	return os.Rename(tmp, dest)
}

func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
