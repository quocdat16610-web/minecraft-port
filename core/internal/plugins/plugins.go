// Package plugins tìm và cài plugin Paper từ Modrinth (https://api.modrinth.com/v2).
// Plugin chạy trên server nên người chơi Java lẫn Bedrock (qua Geyser) đều dùng được.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"crossplay/internal/setup"
)

const api = "https://api.modrinth.com/v2"

// Core: plugin do Crossplay Host quản lý, không cho gỡ.
var Core = map[string]bool{"Geyser-Spigot.jar": true, "floodgate-spigot.jar": true, "ViaVersion.jar": true, "ViaBackwards.jar": true}

// Suggested: plugin phổ biến, hợp với server bạn bè chơi chung (đã kiểm tra có trên Modrinth, loader Paper).
var Suggested = []Suggestion{
	{"essentialsx", "EssentialsX", "Lệnh cơ bản: /home, /spawn, /tpa, /back, kit, bảng giá…"},
	{"luckperms", "LuckPerms", "Phân quyền: ai được dùng lệnh nào"},
	{"coreprotect", "CoreProtect", "Ghi lại ai phá/đặt khối, khôi phục khi bị phá nhà"},
	{"worldedit", "WorldEdit", "Xây nhanh: copy/paste, lấp đầy vùng lớn"},
	{"worldguard", "WorldGuard", "Bảo vệ khu vực (spawn, nhà) khỏi bị phá"},
	{"chunky", "Chunky", "Tạo sẵn map trước để đỡ lag khi khám phá"},
	{"multiverse-core", "Multiverse-Core", "Nhiều thế giới trong một server"},
	{"tab-was-taken", "TAB", "Danh sách người chơi (Tab) và thanh tên đẹp hơn"},
}

// knownDeps: phụ thuộc bắt buộc mà trang Modrinth của plugin không khai báo.
var knownDeps = map[string][]string{
	"worldguard": {"worldedit"},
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
	Installed   bool   `json:"installed"`
}

type Installed struct {
	File      string `json:"file"`
	Slug      string `json:"slug,omitempty"`
	Title     string `json:"title"`
	Version   string `json:"version,omitempty"`
	Core      bool   `json:"core"`
	Disabled  bool   `json:"disabled"`
	ManualJar bool   `json:"manual"` // jar người dùng tự chép vào
}

type Manager struct {
	Dir string // thư mục plugins của server
	Log func(format string, a ...any)
	mu  sync.Mutex
}

type record struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Version string `json:"version"`
	File    string `json:"file"`
}

func (m *Manager) dbPath() string { return filepath.Join(m.Dir, ".crossplay-plugins.json") }

func (m *Manager) load() map[string]record {
	db := map[string]record{}
	if b, err := os.ReadFile(m.dbPath()); err == nil {
		json.Unmarshal(b, &db)
	}
	return db
}

func (m *Manager) save(db map[string]record) {
	b, _ := json.MarshalIndent(db, "", "  ")
	os.WriteFile(m.dbPath(), b, 0o644)
}

// List: các plugin đang có trong thư mục plugins.
func (m *Manager) List() []Installed {
	m.mu.Lock()
	defer m.mu.Unlock()
	db := m.load()
	byFile := map[string]record{}
	for _, r := range db {
		byFile[r.File] = r
	}
	ents, _ := os.ReadDir(m.Dir)
	out := []Installed{}
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !(strings.HasSuffix(n, ".jar") || strings.HasSuffix(n, ".jar.disabled")) {
			continue
		}
		file := strings.TrimSuffix(n, ".disabled")
		it := Installed{File: file, Title: strings.TrimSuffix(file, ".jar"), Core: Core[file], Disabled: strings.HasSuffix(n, ".disabled")}
		if r, ok := byFile[file]; ok {
			it.Slug, it.Title, it.Version = r.Slug, r.Title, r.Version
		} else if !it.Core {
			it.ManualJar = true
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

// Search tìm plugin Paper hợp với phiên bản server (gameVersion có thể rỗng).
func (m *Manager) Search(q, gameVersion string) ([]Hit, error) {
	facets := [][]string{{"categories:paper"}, {"project_type:plugin"}}
	if gameVersion != "" {
		facets = append(facets, []string{"versions:" + gameVersion})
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
		} `json:"hits"`
	}
	if err := setup.GetJSON(api+"/search?"+v.Encode(), &res); err != nil {
		return nil, fmt.Errorf("không tìm được trên Modrinth: %w", err)
	}
	have := map[string]bool{}
	for _, r := range m.load() {
		have[r.Slug] = true
	}
	out := make([]Hit, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, Hit{ID: h.ProjectID, Slug: h.Slug, Title: h.Title, Description: h.Description,
			Downloads: h.Downloads, Icon: h.IconURL, Installed: have[h.Slug]})
	}
	return out, nil
}

type mrVersion struct {
	ID            string   `json:"id"`
	ProjectID     string   `json:"project_id"`
	VersionNumber string   `json:"version_number"`
	VersionType   string   `json:"version_type"`
	GameVersions  []string `json:"game_versions"`
	Loaders       []string `json:"loaders"`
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

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// pickVersion: ưu tiên bản release hỗ trợ đúng phiên bản server, rồi tới bản mới nhất cho Paper.
func pickVersion(vs []mrVersion, gameVersion string) (*mrVersion, bool) {
	for _, exact := range []bool{true, false} {
		for _, rel := range []bool{true, false} {
			for i := range vs {
				v := &vs[i]
				if rel && v.VersionType != "release" {
					continue
				}
				if exact && gameVersion != "" && !contains(v.GameVersions, gameVersion) {
					continue
				}
				if len(v.Files) > 0 {
					return v, exact && gameVersion != ""
				}
			}
		}
	}
	return nil, false
}

// Install cài plugin (slug hoặc project id) cùng các plugin bắt buộc đi kèm. Trả về danh sách đã cài.
func (m *Manager) Install(idOrSlug, gameVersion string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var done []string
	err := m.install(idOrSlug, gameVersion, 0, &done)
	return done, err
}

func (m *Manager) install(idOrSlug, gameVersion string, depth int, done *[]string) error {
	if !slugRe.MatchString(idOrSlug) {
		return errors.New("tên plugin không hợp lệ")
	}
	if depth > 3 {
		return nil
	}
	var proj struct {
		ID    string `json:"id"`
		Slug  string `json:"slug"`
		Title string `json:"title"`
	}
	if err := setup.GetJSON(api+"/project/"+idOrSlug, &proj); err != nil {
		return fmt.Errorf("không tìm thấy plugin %s: %w", idOrSlug, err)
	}
	db := m.load()
	if _, ok := db[proj.Slug]; ok && depth > 0 {
		return nil // phụ thuộc đã có
	}
	q := url.Values{"loaders": {`["paper","spigot","bukkit"]`}, "include_changelog": {"false"}}
	var vs []mrVersion
	if err := setup.GetJSON(api+"/project/"+proj.ID+"/version?"+q.Encode(), &vs); err != nil {
		return err
	}
	v, exact := pickVersion(vs, gameVersion)
	if v == nil {
		return fmt.Errorf("%s không có bản cho server Paper", proj.Title)
	}
	f := v.Files[0]
	for _, x := range v.Files {
		if x.Primary {
			f = x
		}
	}
	file := proj.Slug + ".jar"
	if Core[file] {
		return fmt.Errorf("%s do Crossplay Host tự quản lý", proj.Title)
	}
	sum := ""
	if h := f.Hashes["sha512"]; h != "" {
		sum = "sha512:" + h
	}
	if err := setup.Download(f.URL, filepath.Join(m.Dir, file), sum, nil); err != nil {
		return fmt.Errorf("tải %s lỗi: %w", proj.Title, err)
	}
	os.Remove(filepath.Join(m.Dir, file+".disabled"))
	db[proj.Slug] = record{Slug: proj.Slug, Title: proj.Title, Version: v.VersionNumber, File: file}
	m.save(db)
	note := ""
	if !exact && gameVersion != "" {
		note = " (chưa ghi rõ hỗ trợ " + gameVersion + " – có thể vẫn chạy)"
	}
	*done = append(*done, proj.Title+" "+v.VersionNumber+note)
	if m.Log != nil {
		m.Log("Đã cài plugin %s %s%s", proj.Title, v.VersionNumber, note)
	}
	deps := append([]string(nil), knownDeps[proj.Slug]...)
	for _, d := range v.Dependencies {
		if d.DependencyType == "required" && d.ProjectID != "" {
			deps = append(deps, d.ProjectID)
		}
	}
	for _, d := range deps {
		if err := m.install(d, gameVersion, depth+1, done); err != nil && m.Log != nil {
			m.Log("Không cài được plugin phụ thuộc: %v", err)
		}
	}
	return nil
}

// Remove gỡ plugin (xoá file jar). Có hiệu lực sau khi khởi động lại server.
func (m *Manager) Remove(file string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if file != filepath.Base(file) || !strings.HasSuffix(file, ".jar") {
		return errors.New("tên file không hợp lệ")
	}
	if Core[file] {
		return errors.New("không gỡ được plugin lõi của Crossplay Host")
	}
	removed := false
	for _, p := range []string{file, file + ".disabled"} {
		if os.Remove(filepath.Join(m.Dir, p)) == nil {
			removed = true
		}
	}
	db := m.load()
	for k, r := range db {
		if r.File == file {
			delete(db, k)
		}
	}
	m.save(db)
	if !removed {
		return errors.New("không thấy plugin này")
	}
	if m.Log != nil {
		m.Log("Đã gỡ plugin %s", file)
	}
	return nil
}

// SetEnabled bật/tắt plugin bằng cách đổi tên file (.jar <-> .jar.disabled).
func (m *Manager) SetEnabled(file string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if file != filepath.Base(file) || !strings.HasSuffix(file, ".jar") || Core[file] {
		return errors.New("không đổi được plugin này")
	}
	a, b := filepath.Join(m.Dir, file+".disabled"), filepath.Join(m.Dir, file)
	if !on {
		a, b = b, a
	}
	return os.Rename(a, b)
}
