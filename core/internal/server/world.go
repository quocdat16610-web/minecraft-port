package server

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WorldDirs trả các thư mục của một world (bản 26.x gộp làm một, bản cũ tách nether/end).
func WorldDirs(dir, level string) []string {
	var out []string
	for _, n := range []string{level, level + "_nether", level + "_the_end"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.IsDir() {
			out = append(out, n)
		}
	}
	return out
}

// ListWorlds: các thư mục có level.dat (bỏ qua nether/end cũ).
func ListWorlds(dir string) []string {
	ents, _ := os.ReadDir(dir)
	out := []string{}
	for _, e := range ents {
		n := e.Name()
		if !e.IsDir() || strings.HasSuffix(n, "_nether") || strings.HasSuffix(n, "_the_end") || strings.HasPrefix(n, "backup-") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, n, "level.dat")); err == nil {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// BackupWorld nén world vào backupDir/<level>-<thời gian>.zip.
func BackupWorld(dir, level, backupDir string) (string, error) {
	dirs := WorldDirs(dir, level)
	if len(dirs) == 0 {
		return "", fmt.Errorf("không có world \"%s\"", level)
	}
	os.MkdirAll(backupDir, 0o755)
	dest := filepath.Join(backupDir, fmt.Sprintf("%s-%s.zip", level, time.Now().Format("2006-01-02_15-04-05")))
	f, err := os.Create(dest + ".part")
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	for _, d := range dirs {
		root := filepath.Join(dir, d)
		err = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || info.Name() == "session.lock" {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			h, _ := zip.FileInfoHeader(info)
			h.Name = filepath.ToSlash(rel)
			h.Method = zip.Deflate
			w, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			src, err := os.Open(p)
			if err != nil {
				return nil // file đang bị khoá thì bỏ qua
			}
			_, err = io.Copy(w, src)
			src.Close()
			return err
		})
		if err != nil {
			break
		}
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	f.Close()
	if err != nil {
		os.Remove(dest + ".part")
		return "", err
	}
	return dest, os.Rename(dest+".part", dest)
}

// RestoreWorld giải nén file zip thành world (server phải đang tắt). World cũ cùng tên được cất sang backup-*.
// Trả về tên world đã khôi phục.
func RestoreWorld(dir, zipPath string) (string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("không mở được file zip: %w", err)
	}
	defer r.Close()
	// Tìm level.dat để biết tên world và tiền tố trong zip.
	prefix, level := "", ""
	for _, f := range r.File {
		n := strings.TrimPrefix(filepath.ToSlash(f.Name), "/")
		if strings.HasSuffix(n, "/level.dat") || n == "level.dat" {
			parts := strings.Split(n, "/")
			if len(parts) >= 2 {
				level = parts[len(parts)-2]
				prefix = strings.Join(parts[:len(parts)-2], "/")
			} else {
				level = "world"
			}
			break
		}
	}
	if level == "" {
		return "", fmt.Errorf("file zip không chứa world Minecraft (thiếu level.dat)")
	}
	stamp := time.Now().Format("20060102-150405")
	for _, d := range WorldDirs(dir, level) {
		os.Rename(filepath.Join(dir, d), filepath.Join(dir, "backup-"+stamp+"-"+d))
	}
	for _, f := range r.File {
		n := strings.TrimPrefix(filepath.ToSlash(f.Name), "/")
		if prefix != "" {
			if !strings.HasPrefix(n, prefix+"/") {
				continue
			}
			n = strings.TrimPrefix(n, prefix+"/")
		}
		if n == "" || !strings.HasPrefix(n, level) {
			continue
		}
		if n == "level.dat" { // zip chứa thẳng nội dung world
			n = level + "/level.dat"
		}
		p := filepath.Join(dir, filepath.FromSlash(n))
		if !strings.HasPrefix(p, filepath.Clean(dir)+string(os.PathSeparator)) {
			return "", fmt.Errorf("file zip có đường dẫn không hợp lệ")
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.Create(p)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return "", err
		}
	}
	return level, nil
}

// ProtectDowngrade: world/config do bản Minecraft mới hơn tạo ra không mở được bằng bản cũ hơn.
// Khi hạ phiên bản (hoặc Paper báo config mới hơn), cất chúng vào backup-* trước khi chạy.
func ProtectDowngrade(dir, level, ver string, logf func(string, ...any)) {
	marker := filepath.Join(dir, ".crossplay-version")
	old := ""
	if b, err := os.ReadFile(marker); err == nil {
		old = strings.TrimSpace(string(b))
	}
	stamp := time.Now().Format("20060102-150405")
	downgrade := old != "" && cmpVer(ver, old) < 0
	reset := filepath.Join(dir, ".reset-config")
	if downgrade || exists(reset) {
		if exists(filepath.Join(dir, "config")) {
			os.Rename(filepath.Join(dir, "config"), filepath.Join(dir, "backup-"+stamp+"-config"))
			logf("Đã cất thư mục config do bản mới hơn tạo vào backup-%s-config.", stamp)
		}
		os.Remove(reset)
	}
	if downgrade {
		for _, d := range WorldDirs(dir, level) {
			os.Rename(filepath.Join(dir, d), filepath.Join(dir, "backup-"+old+"-"+stamp+"-"+d))
		}
		logf("World \"%s\" được tạo bằng bản %s (mới hơn %s) nên đã được cất vào backup-%s-%s-*; server sẽ tạo world mới.", level, old, ver, old, stamp)
	}
	os.WriteFile(marker, []byte(ver), 0o644)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func cmpVer(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			fmt.Sscan(pa[i], &x)
		}
		if i < len(pb) {
			fmt.Sscan(pb[i], &y)
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
