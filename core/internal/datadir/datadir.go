// Package datadir quyết định thư mục dữ liệu (world, cài đặt, khoá playit…) và tìm dữ liệu của bản cũ.
//
// Mặc định dữ liệu nằm cạnh file exe (CrossplayHost-data), nên giải nén bản mới sang thư mục khác sẽ "mất" dữ liệu.
// File datadir.txt cạnh exe trỏ tới thư mục dữ liệu cũ để dùng tiếp mà không cần chép.
package datadir

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	Name        = "CrossplayHost-data"
	PointerFile = "datadir.txt"
)

// Resolve: biến CROSSPLAY_DATA > datadir.txt (nếu thư mục còn tồn tại) > <thư mục exe>/CrossplayHost-data.
func Resolve(exe string) string {
	if d := os.Getenv("CROSSPLAY_DATA"); d != "" {
		return d
	}
	exeDir := filepath.Dir(exe)
	if b, err := os.ReadFile(filepath.Join(exeDir, PointerFile)); err == nil {
		p := strings.TrimSpace(string(b))
		if st, err := os.Stat(p); err == nil && st.IsDir() && filepath.IsAbs(p) {
			return p
		}
	}
	return filepath.Join(exeDir, Name)
}

func WritePointer(exe, dir string) error {
	return os.WriteFile(filepath.Join(filepath.Dir(exe), PointerFile), []byte(dir+"\n"), 0o644)
}

func ClearPointer(exe string) { os.Remove(filepath.Join(filepath.Dir(exe), PointerFile)) }

type Old struct {
	Path      string    `json:"path"`
	Modified  time.Time `json:"-"`
	ModifiedS string    `json:"modified"`
	HasWorld  bool      `json:"hasWorld"`
	HasPlayit bool      `json:"hasPlayit"`
	HasMods   bool      `json:"hasMods"`
}

func same(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

var skip = map[string]bool{"windows": true, "$recycle.bin": true, "system volume information": true, "node_modules": true,
	"appdata": true, "program files": true, "program files (x86)": true, "programdata": true, ".git": true, "proc": true, "sys": true}

// DefaultRoots: nơi hay để bản giải nén: cạnh thư mục exe, Downloads/Desktop/Documents, gốc ổ đĩa (Windows).
func DefaultRoots(exe string) []string {
	var r []string
	exeDir := filepath.Dir(exe)
	r = append(r, filepath.Dir(exeDir), exeDir)
	if h, err := os.UserHomeDir(); err == nil {
		for _, d := range []string{"Downloads", "Desktop", "Documents"} {
			r = append(r, filepath.Join(h, d))
		}
	}
	if runtime.GOOS == "windows" {
		for _, l := range "CDEFG" {
			if _, err := os.Stat(string(l) + `:\`); err == nil {
				r = append(r, string(l)+`:\`)
			}
		}
	}
	return r
}

// FindIn quét các thư mục gốc (sâu tối đa maxDepth, tối đa vài giây) tìm thư mục CrossplayHost-data có dữ liệu.
func FindIn(roots []string, current string, maxDepth int, limit time.Duration) []Old {
	deadline := time.Now().Add(limit)
	seen := map[string]bool{}
	var out []Old
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if time.Now().After(deadline) {
			return
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			n := e.Name()
			p := filepath.Join(dir, n)
			if strings.EqualFold(n, Name) {
				if old, ok := inspect(p); ok && !same(p, current) && !seen[filepath.Clean(p)] {
					seen[filepath.Clean(p)] = true
					out = append(out, old)
				}
				continue
			}
			if depth < maxDepth && !skip[strings.ToLower(n)] && !strings.HasPrefix(n, ".") {
				walk(p, depth+1)
			}
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func inspect(p string) (Old, bool) {
	st, err := os.Stat(filepath.Join(p, "settings.json"))
	if err != nil {
		if !exists(filepath.Join(p, "server")) && !exists(filepath.Join(p, "playit")) {
			return Old{}, false
		}
		st, _ = os.Stat(p)
	}
	mod := time.Time{}
	if st != nil {
		mod = st.ModTime()
	}
	return Old{Path: p, Modified: mod, ModifiedS: mod.Format("02/01/2006 15:04"),
		HasWorld:  exists(filepath.Join(p, "server", "world")),
		HasPlayit: exists(filepath.Join(p, "playit", "secret.txt")),
		HasMods:   exists(filepath.Join(p, "clientmods"))}, true
}

// Find quét các nơi mặc định.
func Find(exe, current string) []Old { return FindIn(DefaultRoots(exe), current, 3, 4*time.Second) }
