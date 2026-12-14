package setup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Installer tải các thành phần vào thư mục dữ liệu, báo tiến trình qua Status.
type Installer struct {
	Base   string                        // thư mục dữ liệu
	Status func(label string, pct int)   // pct = -1 khi không biết tổng
	Log    func(format string, a ...any) // nhật ký
}

func (in *Installer) dl(label, url, dest, checksum string) error {
	in.Log("Tải %s…", label)
	err := Download(url, dest, checksum, func(done, total int64) {
		pct := -1
		if total > 0 {
			pct = int(done * 100 / total)
		}
		in.Status(label, pct)
	})
	if err != nil {
		return fmt.Errorf("tải %s lỗi: %w", label, err)
	}
	return nil
}

// --------------------------------------------------------------- phiên bản

// VersionInfo mô tả một phiên bản Minecraft Java có thể chọn.
type VersionInfo struct {
	Version   string `json:"version"`
	Stable    bool   `json:"stable"`    // Paper đã có bản STABLE
	Geyser    bool   `json:"geyser"`    // nằm trong danh sách Geyser hỗ trợ
	JavaMajor int    `json:"javaMajor"` // Java tối thiểu
	// Flags: tham số JVM do PaperMC khuyến nghị cho phiên bản này (đã lọc an toàn); rỗng nếu không có.
	Flags []string `json:"-"`
}

var jvmFlagRe = regexp.MustCompile(`^-XX:[+-]?[A-Za-z0-9_]+(=[A-Za-z0-9_.]+)?$`)

// SafeJVMFlags chỉ giữ các cờ -XX hợp lệ và bỏ AlwaysPreTouch (chiếm sẵn toàn bộ RAM, làm máy yếu nặng và khởi động chậm).
func SafeJVMFlags(in []string) []string {
	var out []string
	for _, f := range in {
		if jvmFlagRe.MatchString(f) && !strings.Contains(f, "AlwaysPreTouch") {
			out = append(out, f)
		}
	}
	return out
}

func (v VersionInfo) Usable() bool { return v.Stable && v.Geyser }

var releaseRe = regexp.MustCompile(`^\d+(\.\d+)+$`)

func CmpVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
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

type modrinthVersion struct {
	VersionNumber string   `json:"version_number"`
	VersionType   string   `json:"version_type"`
	GameVersions  []string `json:"game_versions"`
	Files         []struct {
		URL      string            `json:"url"`
		Filename string            `json:"filename"`
		Primary  bool              `json:"primary"`
		Hashes   map[string]string `json:"hashes"`
	} `json:"files"`
}

func modrinthVersions(slug string) ([]modrinthVersion, error) {
	q := url.Values{"loaders": {`["paper"]`}, "include_changelog": {"false"}}
	var out []modrinthVersion
	err := GetJSON("https://api.modrinth.com/v2/project/"+slug+"/version?"+q.Encode(), &out)
	return out, err
}

// GeyserJavaVersions: các bản Java mà bản Geyser mới nhất ghi là hỗ trợ (dữ liệu Modrinth).
func GeyserJavaVersions() ([]string, error) {
	vs, err := modrinthVersions("geyser")
	if err != nil || len(vs) == 0 {
		return nil, fmt.Errorf("không đọc được danh sách phiên bản Geyser hỗ trợ: %v", err)
	}
	return vs[0].GameVersions, nil
}

type paperVersionEntry struct {
	Version struct {
		ID      string `json:"id"`
		Support struct {
			Status string `json:"status"`
		} `json:"support"`
		Java struct {
			Version struct {
				Minimum int `json:"minimum"`
			} `json:"version"`
			Flags struct {
				Recommended []string `json:"recommended"`
			} `json:"flags"`
		} `json:"java"`
	} `json:"version"`
	Builds []int `json:"builds"`
}

type paperBuild struct {
	ID        int    `json:"id"`
	Channel   string `json:"channel"`
	Downloads map[string]struct {
		Name      string            `json:"name"`
		URL       string            `json:"url"`
		Checksums map[string]string `json:"checksums"`
	} `json:"downloads"`
}

func paperStableBuild(ver string) (*paperBuild, error) {
	var builds []paperBuild
	if err := GetJSON("https://fill.papermc.io/v3/projects/paper/versions/"+ver+"/builds", &builds); err != nil {
		return nil, err
	}
	sort.Slice(builds, func(i, j int) bool { return builds[i].ID > builds[j].ID })
	for i := range builds {
		if strings.EqualFold(builds[i].Channel, "STABLE") {
			return &builds[i], nil
		}
	}
	return nil, nil
}

// Versions liệt kê phiên bản (mới nhất trước) và cho biết bản nào dùng được với Geyser.
func Versions() ([]VersionInfo, error) {
	var resp struct {
		Versions []paperVersionEntry `json:"versions"`
	}
	if err := GetJSON("https://fill.papermc.io/v3/projects/paper/versions", &resp); err != nil {
		return nil, fmt.Errorf("không lấy được danh sách phiên bản Paper: %w", err)
	}
	geyserList, gerr := GeyserJavaVersions()
	inGeyser := map[string]bool{}
	for _, v := range geyserList {
		inGeyser[v] = true
	}
	var out []VersionInfo
	for _, e := range resp.Versions {
		id := e.Version.ID
		if !releaseRe.MatchString(id) || CmpVersion(id, "1.20.5") < 0 {
			continue
		}
		jm := e.Version.Java.Version.Minimum
		if jm == 0 {
			jm = 21
		}
		out = append(out, VersionInfo{Version: id, JavaMajor: jm, Geyser: gerr != nil || inGeyser[id], Flags: SafeJVMFlags(e.Version.Java.Flags.Recommended)})
	}
	sort.Slice(out, func(i, j int) bool { return CmpVersion(out[i].Version, out[j].Version) > 0 })
	// Kiểm tra kênh STABLE cho vài bản mới nhất (các bản cũ hơn chắc chắn đã ổn định).
	type res struct {
		i  int
		ok bool
	}
	n := len(out)
	if n > 8 {
		n = 8
	}
	ch := make(chan res, n)
	for i := 0; i < n; i++ {
		go func(i int) {
			b, err := paperStableBuild(out[i].Version)
			ch <- res{i, err == nil && b != nil}
		}(i)
	}
	for k := 0; k < n; k++ {
		r := <-ch
		out[r.i].Stable = r.ok
	}
	for i := n; i < len(out); i++ {
		out[i].Stable = true
	}
	return out, nil
}

// Recommended: bản mới nhất vừa có Paper STABLE vừa được Geyser hỗ trợ.
func Recommended(vs []VersionInfo) (VersionInfo, bool) {
	for _, v := range vs {
		if v.Usable() {
			return v, true
		}
	}
	return VersionInfo{}, false
}

// ------------------------------------------------------------------- Paper

func (in *Installer) EnsurePaper(ver, dir string) (string, error) {
	jar := filepath.Join(dir, "paper-"+ver+".jar")
	if Exists(jar) {
		return jar, nil
	}
	in.Status("Tìm bản Paper "+ver, -1)
	b, err := paperStableBuild(ver)
	if err != nil {
		return "", fmt.Errorf("không đọc được bản Paper %s: %w", ver, err)
	}
	if b == nil {
		return "", fmt.Errorf("Minecraft %s chưa có bản Paper ổn định (chỉ có bản thử nghiệm). Hãy chọn bản thấp hơn", ver)
	}
	d, ok := b.Downloads["server:default"]
	if !ok {
		return "", errors.New("API Paper không có file tải")
	}
	if err := in.dl("Paper "+ver, d.URL, jar, "sha256:"+d.Checksums["sha256"]); err != nil {
		return "", err
	}
	return jar, nil
}

// ---------------------------------------------------- Geyser + Floodgate

type geyserBuild struct {
	Version   string `json:"version"`
	Build     int    `json:"build"`
	Downloads map[string]struct {
		Name   string `json:"name"`
		SHA256 string `json:"sha256"`
	} `json:"downloads"`
}

// EnsureGeyserProject tải/cập nhật geyser|floodgate cho nền tảng (spigot/standalone).
// Ghi số build vào file .build bên cạnh để chỉ tải lại khi có bản mới.
func (in *Installer) EnsureGeyserProject(project, platform, dest string) error {
	return in.EnsureGeyserBuild(project, platform, dest, "latest", "latest")
}

// GeyserLegacy2630: bản Geyser cuối cùng còn hỗ trợ Bedrock 26.30 (đã kiểm tra: "Java: 26.3, Bedrock: 26.30 - 26.52").
// Build 1273 (26/10/2026) đã bỏ hỗ trợ 26.30.
const (
	GeyserLegacyVersion = "2.12.0"
	GeyserLegacyBuild   = "1272"
	GeyserLegacyJava    = "26.3"
)

// EnsureGeyserBuild tải một bản Geyser/Floodgate cụ thể (version/build có thể là "latest").
func (in *Installer) EnsureGeyserBuild(project, platform, dest, version, build string) error {
	base := "https://download.geysermc.org/v2/projects/" + project + "/versions/" + version + "/builds/" + build
	var b geyserBuild
	if err := GetJSON(base, &b); err != nil {
		if Exists(dest) {
			in.Log("Không kiểm tra được bản mới của %s (%v) – dùng bản đang có.", project, err)
			return nil
		}
		return fmt.Errorf("không kết nối được máy chủ GeyserMC: %w", err)
	}
	stamp := dest + ".build"
	cur, _ := os.ReadFile(stamp)
	want := fmt.Sprintf("%s-%d", b.Version, b.Build)
	if Exists(dest) && strings.TrimSpace(string(cur)) == want {
		return nil
	}
	d, ok := b.Downloads[platform]
	if !ok {
		return fmt.Errorf("%s không có bản cho %s", project, platform)
	}
	if err := in.dl(fmt.Sprintf("%s %s (build %d)", project, b.Version, b.Build), base+"/downloads/"+platform, dest, "sha256:"+d.SHA256); err != nil {
		if Exists(dest) {
			in.Log("%v – dùng bản đang có.", err)
			return nil
		}
		return err
	}
	return os.WriteFile(stamp, []byte(want), 0o644)
}

// ------------------------------------------------------------ Modrinth

// EnsureModrinth tải bản release mới nhất (loader paper) của một plugin trên Modrinth.
func (in *Installer) EnsureModrinth(slug, dest string, maxAge time.Duration) error {
	if st, err := os.Stat(dest); err == nil && time.Since(st.ModTime()) < maxAge {
		return nil
	}
	vs, err := modrinthVersions(slug)
	if err != nil || len(vs) == 0 {
		if Exists(dest) {
			return nil
		}
		return fmt.Errorf("không đọc được %s trên Modrinth: %v", slug, err)
	}
	pick := vs[0]
	for _, v := range vs {
		if v.VersionType == "release" {
			pick = v
			break
		}
	}
	if len(pick.Files) == 0 {
		return fmt.Errorf("%s không có file", slug)
	}
	f := pick.Files[0]
	for _, x := range pick.Files {
		if x.Primary {
			f = x
		}
	}
	stamp := dest + ".build"
	if cur, _ := os.ReadFile(stamp); Exists(dest) && string(cur) == pick.VersionNumber {
		now := time.Now()
		os.Chtimes(dest, now, now)
		return nil
	}
	sum := ""
	if h := f.Hashes["sha512"]; h != "" {
		sum = "sha512:" + h
	}
	if err := in.dl(slug+" "+pick.VersionNumber, f.URL, dest, sum); err != nil {
		if Exists(dest) {
			return nil
		}
		return err
	}
	return os.WriteFile(stamp, []byte(pick.VersionNumber), 0o644)
}

// ------------------------------------------------------------------ Java

func javaBin() string {
	if runtime.GOOS == "windows" {
		return "java.exe"
	}
	return "java"
}

func FindJava(dir string) string {
	var found string
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && info.Name() == javaBin() && filepath.Base(filepath.Dir(p)) == "bin" {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

var javaVerRe = regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`)

func JavaMajorOf(exe string) int {
	out, err := exec.Command(exe, "-version").CombinedOutput()
	if err != nil {
		return 0
	}
	m := javaVerRe.FindStringSubmatch(string(out))
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(m[1])
	if v == 1 && m[2] != "" {
		v, _ = strconv.Atoi(m[2])
	}
	return v
}

// EnsureJava trả về java có phiên bản >= major (JRE Temurin đi kèm, tải lần đầu).
func (in *Installer) EnsureJava(major int) (string, error) {
	if p := os.Getenv("CROSSPLAY_JAVA"); p != "" {
		return p, nil
	}
	if major < 21 {
		major = 21
	}
	if major < 25 {
		major = 25 // một JRE chạy được mọi bản 1.20.5+
	}
	if runtime.GOOS == "android" {
		return in.ensureAndroidJava()
	}
	dir := filepath.Join(in.Base, "runtime", fmt.Sprintf("java%d", major))
	if j := FindJava(dir); j != "" {
		return j, nil
	}
	osName := map[string]string{"windows": "windows", "linux": "linux", "darwin": "mac"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "aarch64"}[runtime.GOARCH]
	var assets []struct {
		Binary struct {
			Package struct {
				Name     string `json:"name"`
				Link     string `json:"link"`
				Checksum string `json:"checksum"`
			} `json:"package"`
		} `json:"binary"`
	}
	q := fmt.Sprintf("https://api.adoptium.net/v3/assets/latest/%d/hotspot?os=%s&architecture=%s&image_type=jre&vendor=eclipse", major, osName, arch)
	if err := GetJSON(q, &assets); err != nil || len(assets) == 0 {
		return "", fmt.Errorf("không tìm được Java %d để tải: %v", major, err)
	}
	pkg := assets[0].Binary.Package
	archive := filepath.Join(in.Base, "downloads", pkg.Name)
	if err := in.dl(fmt.Sprintf("Java %d (chỉ lần đầu)", major), pkg.Link, archive, "sha256:"+pkg.Checksum); err != nil {
		return "", err
	}
	in.Status("Giải nén Java", -1)
	os.RemoveAll(dir)
	var err error
	if strings.HasSuffix(pkg.Name, ".zip") {
		err = Unzip(archive, dir)
	} else {
		err = untargz(archive, dir)
	}
	os.Remove(archive)
	if err != nil {
		return "", fmt.Errorf("giải nén Java lỗi: %w", err)
	}
	if j := FindJava(dir); j != "" {
		return j, nil
	}
	return "", errors.New("không thấy java trong gói vừa tải")
}

// ---------------------------------------------------------------- playit

func playitAsset() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "playitd-windows-x86_64.exe"
	case "windows/386":
		return "playitd-windows-x86.exe"
	case "linux/amd64":
		return "playit-linux-amd64"
	case "linux/arm64":
		return "playit-linux-aarch64"
	}
	return ""
}

// ErrPlayitAndroid: bản playit chính thức (musl tĩnh) cần /etc/resolv.conf – Android không có.
var ErrPlayitAndroid = errors.New("playit.gg chưa chạy được trên điện thoại (bản chính thức không phân giải được tên miền trên Android) – sẽ có ở bản sau. Hãy dùng chế độ Cùng mạng hoặc Mở port")

// EnsurePlayit tải daemon playit (playitd) bản chính thức trên GitHub, cập nhật mỗi tuần.
func (in *Installer) EnsurePlayit() (string, error) {
	if runtime.GOOS == "android" {
		return "", ErrPlayitAndroid
	}
	asset := playitAsset()
	if asset == "" {
		return "", fmt.Errorf("playit chưa hỗ trợ %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dest := filepath.Join(in.Base, "playit", asset)
	if st, err := os.Stat(dest); err == nil && time.Since(st.ModTime()) < 7*24*time.Hour {
		return dest, nil
	}
	err := in.dl("playit agent", "https://github.com/playit-cloud/playit-agent/releases/latest/download/"+asset, dest, "")
	if err != nil {
		if Exists(dest) {
			return dest, nil
		}
		return "", err
	}
	os.Chmod(dest, 0o755)
	return dest, nil
}

// ----------------------------------------------------------------- nén

func safeJoin(dir, name string) (string, error) {
	p := filepath.Join(dir, name)
	if p != filepath.Clean(dir) && !strings.HasPrefix(p, filepath.Clean(dir)+string(os.PathSeparator)) {
		return "", fmt.Errorf("đường dẫn không hợp lệ trong file nén: %s", name)
	}
	return p, nil
}

func Unzip(src, dir string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		p, err := safeJoin(dir, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode()|0o600)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untargz(src, dir string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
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
			os.Symlink(h.Linkname, p)
		}
	}
}

// PrettyJSON tiện cho log gỡ lỗi.
func PrettyJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
