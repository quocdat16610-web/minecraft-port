package setup

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

// DefaultAndroidJREURL: JRE 25 cho Android arm64, build từ FCL-Team/Android-OpenJDK-Build (nhánh Build_JRE_25)
// bằng workflow .github/workflows/jre-android.yml của dự án và đăng lên GitHub Releases.
const DefaultAndroidJREURL = "https://github.com/quocdat16610-web/minecraft-port/releases/download/jre25-android/jre25-android-arm64.tar.xz"

// AndroidJavaEnv: biến môi trường để chạy bin/java của JRE Android (thư viện .so nằm trong lib/).
func AndroidJavaEnv(javaExe, base string) []string {
	home := filepath.Dir(filepath.Dir(javaExe))
	lib := filepath.Join(home, "lib")
	tmp := filepath.Join(base, "tmp")
	os.MkdirAll(tmp, 0o755)
	return []string{
		"JAVA_HOME=" + home,
		"LD_LIBRARY_PATH=" + strings.Join([]string{filepath.Join(lib, "server"), lib, filepath.Join(lib, "jli")}, ":"),
		"HOME=" + base,
		"TMPDIR=" + tmp,
	}
}

func (in *Installer) ensureAndroidJava() (string, error) {
	dir := filepath.Join(in.Base, "runtime", "java25-android")
	// Gói đầu tiên (12/2026) thiếu lib/libc++_shared.so – coi như hỏng và tải lại.
	if j := filepath.Join(dir, "bin", "java"); Exists(j) && Exists(filepath.Join(dir, ".ok")) && Exists(filepath.Join(dir, "lib", "libc++_shared.so")) {
		return j, nil
	}
	url := os.Getenv("CROSSPLAY_JRE_URL")
	if url == "" {
		url = DefaultAndroidJREURL
	}
	archive := filepath.Join(in.Base, "downloads", "jre25-android-arm64.tar.xz")
	if err := in.dl("Java 25 cho Android (chỉ lần đầu, ~50 MB)", url, archive, ""); err != nil {
		return "", fmt.Errorf("%w. (Bản Java cho Android được build bằng GitHub Actions của dự án – nếu chưa có Release \"jre25-android\" thì cần chạy workflow jre-android trước)", err)
	}
	in.Status("Giải nén Java", -1)
	os.RemoveAll(dir)
	if err := untarxz(archive, dir); err != nil {
		return "", fmt.Errorf("giải nén Java lỗi: %w", err)
	}
	os.Remove(archive)
	j := filepath.Join(dir, "bin", "java")
	if !Exists(j) {
		return "", errors.New("gói Java không có bin/java")
	}
	os.Chmod(j, 0o755)
	os.WriteFile(filepath.Join(dir, ".ok"), []byte("1"), 0o644)
	return j, nil
}

func untarxz(src, dir string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	xr, err := xz.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(xr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		p, err := safeJoin(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o755)
			out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)|0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			out.Close()
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if strings.HasPrefix(h.Linkname, "/") || strings.Contains(h.Linkname, "..") {
				continue // không theo symlink ra ngoài thư mục JRE
			}
			os.Symlink(h.Linkname, p)
		}
	}
}
