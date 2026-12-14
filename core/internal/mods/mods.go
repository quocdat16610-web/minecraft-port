// Package mods quản lý mod Fabric từ Modrinth cho hai nơi:
//   - "server": thư mục mods của server Fabric (mọi người chơi dùng được; điện thoại chỉ thấy phần Hydraulic dịch được)
//   - "client": gói mod cho người chơi PC (TLauncher) – mod chỉ cài ở máy chơi, hoặc mod server bắt buộc người chơi phải có
package mods

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"crossplay/internal/setup"
)

const api = "https://api.modrinth.com/v2"

// CoreFiles: mod do Crossplay Host tự quản lý trong thư mục mods của server (không cho gỡ).
var CoreFiles = map[string]bool{"fabric-api.jar": true, "Geyser-Fabric.jar": true, "floodgate-fabric.jar": true,
	"ViaFabric.jar": true, "Hydraulic.jar": true}

// managedSlugs: người dùng không được cài/gỡ vì Crossplay Host tự lo.
var managedSlugs = map[string]bool{"geyser": true, "floodgate": true, "viafabric": true, "hydraulic": true}

// Suggested: gợi ý đã kiểm tra có bản Fabric trên Modrinth (12/2026).
var Suggested = map[string][]Suggestion{
	"server": {
		{"rightclickharvest", "Right Click Harvest", "Chuột phải để thu hoạch cây trồng và tự trồng lại. Chạy phía server: PC và điện thoại đều dùng được, không cần cài thêm"},
		{"terralith", "Terralith", "Gần 100 biome mới cho thế giới MỚI (khu đã khám phá không đổi). Khối vẫn là khối gốc nên điện thoại vào được; màu cỏ/nước có thể khác trên điện thoại"},
		{"lithium", "Lithium", "Tối ưu server, giảm lag. Không cần cài ở máy chơi"},
		{"ferrite-core", "FerriteCore", "Giảm RAM dùng"},
	},
	"client": {
		{"sodium", "Sodium", "Tăng FPS mạnh – chỉ cài ở máy chơi"},
		{"lithium", "Lithium", "Tăng hiệu năng khi chơi đơn"},
		{"ferrite-core", "FerriteCore", "Giảm RAM dùng"},
	},
}

type Suggestion struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Desc  string `json:"desc"`
}

type Hit struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Downloads   int    `json:"downloads"`
	Icon        string `json:"icon"`
	Client      string `json:"client"` // required | optional | unsupported
	Server      string `json:"server"`
	Installed   bool   `json:"installed"`
}

type Item struct {
	File     string `json:"file"`
	Slug     string `json:"slug,omitempty"`
	Title    string `json:"title"`
	Version  string `json:"version,omitempty"`
	Client   string `json:"client,omitempty"`
	Server   string `json:"server,omitempty"`
	Core     bool   `json:"core"`
	Disabled bool   `json:"disabled"`
	Manual   bool   `json:"manual"`
}

type record struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Version string `json:"version"`
	File    string `json:"file"`
	Client  string `json:"client"`
	Server  string `json:"server"`
}

type Manager struct {
	ServerDir string // .../server/mods
	ClientDir string // .../clientmods
	Log       func(format string, a ...any)
	mu        sync.Mutex
}

func (m *Manager) dir(target string) (string, error) {
	switch target {
	case "server":
		return m.ServerDir, nil
	case "client":
		return m.ClientDir, nil
	}
	return "", errors.New("nơi cài không hợp lệ")
}

func dbPath(dir string) string { return filepath.Join(dir, ".crossplay-mods.json") }

func load(dir string) map[string]record {
	db := map[string]record{}
	if b, err := os.ReadFile(dbPath(dir)); err == nil {
		json.Unmarshal(b, &db)
	}
	return db
}

func save(dir string, db map[string]record) {
	os.MkdirAll(dir, 0o755)
	b, _ := json.MarshalIndent(db, "", "  ")
	os.WriteFile(dbPath(dir), b, 0o644)
}

func (m *Manager) logf(f string, a ...any) {
	if m.Log != nil {
		m.Log(f, a...)
	}
}

// List các mod đang có trong một nơi cài.
func (m *Manager) List(target string) []Item {
	dir, err := m.dir(target)
	if err != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	byFile := map[string]record{}
	for _, r := range load(dir) {
		byFile[r.File] = r
	}
	ents, _ := os.ReadDir(dir)
	out := []Item{}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !(strings.HasSuffix(n, ".jar") || strings.HasSuffix(n, ".jar.disabled")) {
			continue
		}
		file := strings.TrimSuffix(n, ".disabled")
		it := Item{File: file, Title: strings.TrimSuffix(file, ".jar"), Disabled: strings.HasSuffix(n, ".disabled"),
			Core: target == "server" && CoreFiles[file]}
		if r, ok := byFile[file]; ok {
			it.Slug, it.Title, it.Version, it.Client, it.Server = r.Slug, r.Title, r.Version, r.Client, r.Server
		} else if !it.Core {
			it.Manual = true
		}
		if it.Core {
			it.Title = map[string]string{"fabric-api.jar": "Fabric API", "Geyser-Fabric.jar": "Geyser", "floodgate-fabric.jar": "Floodgate",
				"ViaFabric.jar": "ViaFabric", "Hydraulic.jar": "Hydraulic"}[file]
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Core != out[j].Core {
			return out[i].Core
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

// Search tìm mod Fabric theo bản Minecraft và theo phía cài (server: server_side != unsupported; client: client_side != unsupported).
func (m *Manager) Search(q, game, target string) ([]Hit, error) {
	dir, err := m.dir(target)
	if err != nil {
		return nil, err
	}
	facets := [][]string{{"categories:fabric"}, {"project_type:mod"}}
	if game != "" {
		facets = append(facets, []string{"versions:" + game})
	}
	if target == "server" {
		facets = append(facets, []string{"server_side:required", "server_side:optional"})
	} else {
		facets = append(facets, []string{"client_side:required", "client_side:optional"})
	}
	fb, _ := json.Marshal(facets)
	v := url.Values{"query": {q}, "limit": {"20"}, "facets": {string(fb)}, "index": {"relevance"}}
	if strings.TrimSpace(q) == "" {
		v.Set("index", "downloads")
	}
	var res struct {
		Hits []struct {
			ProjectID   string `json:"project_id"`
			Slug        string `json:"slug"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Downloads   int    `json:"downloads"`
			IconURL     string `json:"icon_url"`
			ClientSide  string `json:"client_side"`
			ServerSide  string `json:"server_side"`
		} `json:"hits"`
	}
	if err := setup.GetJSON(api+"/search?"+v.Encode(), &res); err != nil {
		return nil, fmt.Errorf("không tìm được trên Modrinth: %w", err)
	}
	have := map[string]bool{}
	m.mu.Lock()
	for _, r := range load(dir) {
		have[r.Slug] = true
	}
	m.mu.Unlock()
	out := make([]Hit, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, Hit{ID: h.ProjectID, Slug: h.Slug, Title: h.Title, Description: h.Description, Downloads: h.Downloads,
			Icon: h.IconURL, Client: h.ClientSide, Server: h.ServerSide, Installed: have[h.Slug]})
	}
	return out, nil
}

type mrVersion struct {
	VersionNumber string `json:"version_number"`
	VersionType   string `json:"version_type"`
	Files         []struct {
		URL      string            `json:"url"`
		Filename string            `json:"filename"`
		Primary  bool              `json:"primary"`
		Hashes   map[string]string `json:"hashes"`
	} `json:"files"`
	Dependencies []struct {
		ProjectID      string `json:"project_id"`
		DependencyType string `json:"dependency_type"`
	} `json:"dependencies"`
}

var slugRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{2,64}$`)

// Install cài mod (slug hoặc id) vào server hoặc gói máy chơi, kèm mod bắt buộc đi kèm (vd. Fabric API).
// Cài vào server mà mod bắt buộc phải có ở máy chơi thì tự thêm vào gói máy chơi luôn.
func (m *Manager) Install(target, idOrSlug, game string) ([]string, error) {
	if game == "" {
		return nil, errors.New("chưa biết phiên bản Minecraft của server – hãy mở server một lần hoặc chọn phiên bản ở tab Cài đặt")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var done []string
	err := m.install(target, idOrSlug, game, 0, &done)
	return done, err
}

func (m *Manager) install(target, idOrSlug, game string, depth int, done *[]string) error {
	dir, err := m.dir(target)
	if err != nil {
		return err
	}
	if !slugRe.MatchString(idOrSlug) {
		return errors.New("tên mod không hợp lệ")
	}
	if depth > 3 {
		return nil
	}
	var proj struct {
		ID         string `json:"id"`
		Slug       string `json:"slug"`
		Title      string `json:"title"`
		ClientSide string `json:"client_side"`
		ServerSide string `json:"server_side"`
	}
	if err := setup.GetJSON(api+"/project/"+idOrSlug, &proj); err != nil {
		return fmt.Errorf("không tìm thấy mod %s: %w", idOrSlug, err)
	}
	if managedSlugs[proj.Slug] && depth == 0 {
		return fmt.Errorf("%s do Crossplay Host tự quản lý", proj.Title)
	}
	file := proj.Slug + ".jar"
	if proj.Slug == "fabric-api" {
		file = "fabric-api.jar"
	}
	if depth > 0 && (setup.Exists(filepath.Join(dir, file)) || managedSlugs[proj.Slug]) {
		return nil // phụ thuộc đã có
	}
	q := url.Values{"loaders": {`["fabric"]`}, "game_versions": {`["` + game + `"]`}, "include_changelog": {"false"}}
	var vs []mrVersion
	if err := setup.GetJSON(api+"/project/"+proj.ID+"/version?"+q.Encode(), &vs); err != nil {
		return err
	}
	if len(vs) == 0 {
		return fmt.Errorf("%s chưa có bản Fabric cho Minecraft %s", proj.Title, game)
	}
	v := &vs[0]
	for i := range vs {
		if vs[i].VersionType == "release" && len(vs[i].Files) > 0 {
			v = &vs[i]
			break
		}
	}
	if len(v.Files) == 0 {
		return fmt.Errorf("%s không có file", proj.Title)
	}
	f := v.Files[0]
	for _, x := range v.Files {
		if x.Primary {
			f = x
		}
	}
	sum := ""
	if h := f.Hashes["sha512"]; h != "" {
		sum = "sha512:" + h
	}
	os.MkdirAll(dir, 0o755)
	if err := setup.Download(f.URL, filepath.Join(dir, file), sum, nil); err != nil {
		return fmt.Errorf("tải %s lỗi: %w", proj.Title, err)
	}
	os.Remove(filepath.Join(dir, file+".disabled"))
	db := load(dir)
	db[proj.Slug] = record{Slug: proj.Slug, Title: proj.Title, Version: v.VersionNumber, File: file, Client: proj.ClientSide, Server: proj.ServerSide}
	save(dir, db)
	where := map[string]string{"server": "server", "client": "máy chơi"}[target]
	*done = append(*done, fmt.Sprintf("%s %s (%s)", proj.Title, v.VersionNumber, where))
	m.logf("Đã cài mod %s %s vào %s", proj.Title, v.VersionNumber, where)
	for _, d := range v.Dependencies {
		if d.DependencyType == "required" && d.ProjectID != "" {
			if err := m.install(target, d.ProjectID, game, depth+1, done); err != nil {
				m.logf("Không cài được mod phụ thuộc: %v", err)
			}
		}
	}
	// Mod cài cho server mà người chơi PC bắt buộc phải có → thêm vào gói máy chơi (đã có rồi thì bỏ qua)
	if target == "server" && depth == 0 && proj.ClientSide == "required" {
		if err := m.install("client", proj.ID, game, 1, done); err != nil {
			m.logf("Không thêm được vào gói máy chơi: %v", err)
		}
	}
	return nil
}

// Remove xoá mod (cần khởi động lại server để áp dụng).
func (m *Manager) Remove(target, file string) error {
	dir, err := m.dir(target)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if file != filepath.Base(file) || !strings.HasSuffix(file, ".jar") {
		return errors.New("tên file không hợp lệ")
	}
	if target == "server" && CoreFiles[file] {
		return errors.New("không gỡ được mod lõi của Crossplay Host")
	}
	removed := false
	for _, p := range []string{file, file + ".disabled"} {
		if os.Remove(filepath.Join(dir, p)) == nil {
			removed = true
		}
	}
	db := load(dir)
	for k, r := range db {
		if r.File == file {
			delete(db, k)
		}
	}
	save(dir, db)
	if !removed {
		return errors.New("không thấy mod này")
	}
	m.logf("Đã gỡ mod %s", file)
	return nil
}

func (m *Manager) SetEnabled(target, file string, on bool) error {
	dir, err := m.dir(target)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if file != filepath.Base(file) || !strings.HasSuffix(file, ".jar") || (target == "server" && CoreFiles[file]) {
		return errors.New("không đổi được mod này")
	}
	a, b := filepath.Join(dir, file+".disabled"), filepath.Join(dir, file)
	if !on {
		a, b = b, a
	}
	return os.Rename(a, b)
}

// ---------------------------------------------------------- gói máy chơi

// ClientJars: các file .jar đang bật trong gói máy chơi.
func (m *Manager) ClientJars() []string {
	ents, _ := os.ReadDir(m.ClientDir)
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jar") {
			out = append(out, filepath.Join(m.ClientDir, e.Name()))
		}
	}
	sort.Strings(out)
	return out
}

// ExportPack nén gói máy chơi thành zip (thư mục mods/ + HUONG-DAN.txt) để gửi cho bạn bè.
func (m *Manager) ExportPack(dest, game string) error {
	jars := m.ClientJars()
	if len(jars) == 0 {
		return errors.New("gói mod máy chơi đang trống")
	}
	f, err := os.Create(dest + ".part")
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, j := range jars {
		w, err := zw.Create("mods/" + filepath.Base(j))
		if err == nil {
			var src *os.File
			if src, err = os.Open(j); err == nil {
				_, err = io.Copy(w, src)
				src.Close()
			}
		}
		if err != nil {
			f.Close()
			os.Remove(dest + ".part")
			return err
		}
	}
	w, _ := zw.Create("HUONG-DAN.txt")
	fmt.Fprintf(w, "Gói mod cho Minecraft %s (Fabric)\r\n\r\n"+
		"1. Cài Fabric cho Minecraft %s (Crossplay Host: tab Mod → \"Cài Fabric cho TLauncher\", hoặc dùng trình cài Fabric từ fabricmc.net).\r\n"+
		"2. Chép TOÀN BỘ file trong thư mục \"mods\" của gói này vào thư mục mods của Minecraft:\r\n"+
		"   Windows: %%APPDATA%%\\.minecraft\\mods  (tạo thư mục mods nếu chưa có)\r\n"+
		"3. Mở TLauncher, chọn phiên bản có chữ \"fabric-loader\" ... %s rồi vào server.\r\n", game, game, game)
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	f.Close()
	os.Remove(dest)
	return os.Rename(dest+".part", dest)
}

// MinecraftDir: thư mục .minecraft của người chơi (TLauncher mặc định dùng thư mục này trên Windows).
func MinecraftDir() string {
	switch runtime.GOOS {
	case "windows":
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, ".minecraft")
		}
	case "linux":
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, ".minecraft")
		}
	}
	return ""
}

// InstallToLauncher chép gói máy chơi vào .minecraft/mods. Chỉ thay file trùng tên, không đụng mod khác của người dùng.
func (m *Manager) InstallToLauncher(mcDir string) (int, error) {
	if mcDir == "" {
		return 0, errors.New("không tìm thấy thư mục .minecraft trên máy này")
	}
	if _, err := os.Stat(mcDir); err != nil {
		return 0, fmt.Errorf("chưa có thư mục %s – hãy mở TLauncher và chạy Minecraft một lần", mcDir)
	}
	jars := m.ClientJars()
	if len(jars) == 0 {
		return 0, errors.New("gói mod máy chơi đang trống")
	}
	dst := filepath.Join(mcDir, "mods")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, j := range jars {
		b, err := os.ReadFile(j)
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(j)), b, 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// InstallFabricProfile ghi profile Fabric vào .minecraft/versions để TLauncher thấy được phiên bản "fabric-loader-…".
func InstallFabricProfile(mcDir, id string, body []byte) error {
	if mcDir == "" {
		return errors.New("không tìm thấy thư mục .minecraft")
	}
	if _, err := os.Stat(mcDir); err != nil {
		return fmt.Errorf("chưa có thư mục %s – hãy mở TLauncher và chạy Minecraft một lần", mcDir)
	}
	if !regexp.MustCompile(`^fabric-loader-[0-9A-Za-z.\-+]+$`).MatchString(id) {
		return errors.New("id profile không hợp lệ")
	}
	var chk map[string]any
	if json.Unmarshal(body, &chk) != nil || chk["id"] != id {
		return errors.New("profile Fabric tải về không hợp lệ")
	}
	dir := filepath.Join(mcDir, "versions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), body, 0o644); err != nil {
		return err
	}
	// Trình cài Fabric chính thức cũng tạo jar rỗng vì một số launcher đòi có file này.
	jar := filepath.Join(dir, id+".jar")
	if _, err := os.Stat(jar); err != nil {
		os.WriteFile(jar, nil, 0o644)
	}
	return nil
}
