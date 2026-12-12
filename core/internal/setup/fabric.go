package setup

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const fabricMeta = "https://meta.fabricmc.net/v2/versions"

type fabricGame struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

// FabricVersions: các bản Minecraft có Fabric ổn định, kèm cờ Geyser hỗ trợ (mới nhất trước).
func FabricVersions() ([]VersionInfo, error) {
	var games []fabricGame
	if err := GetJSON(fabricMeta+"/game", &games); err != nil {
		return nil, fmt.Errorf("không lấy được danh sách phiên bản Fabric: %w", err)
	}
	geyserList, gerr := GeyserJavaVersions()
	inGeyser := map[string]bool{}
	for _, v := range geyserList {
		inGeyser[v] = true
	}
	var out []VersionInfo
	for _, g := range games {
		if !releaseRe.MatchString(g.Version) || CmpVersion(g.Version, "1.20.5") < 0 {
			continue
		}
		jm := 21
		if CmpVersion(g.Version, "26.1") >= 0 {
			jm = 25
		}
		out = append(out, VersionInfo{Version: g.Version, Stable: g.Stable, Geyser: gerr != nil || inGeyser[g.Version], JavaMajor: jm})
	}
	sort.Slice(out, func(i, j int) bool { return CmpVersion(out[i].Version, out[j].Version) > 0 })
	return out, nil
}

// FabricLoader: bản loader và installer ổn định mới nhất cho một phiên bản Minecraft.
func FabricLoader(game string) (loader, installer string, err error) {
	var ls []struct {
		Loader struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		} `json:"loader"`
	}
	if err = GetJSON(fabricMeta+"/loader/"+url.PathEscape(game), &ls); err != nil {
		return "", "", err
	}
	for _, l := range ls {
		if l.Loader.Stable {
			loader = l.Loader.Version
			break
		}
	}
	if loader == "" {
		return "", "", fmt.Errorf("Fabric chưa có bản loader ổn định cho Minecraft %s", game)
	}
	var is []struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
	}
	if err = GetJSON(fabricMeta+"/installer", &is); err != nil {
		return "", "", err
	}
	for _, i := range is {
		if i.Stable {
			return loader, i.Version, nil
		}
	}
	return "", "", errors.New("không tìm được bản installer Fabric")
}

// EnsureFabricServer tải file khởi động server Fabric (jar nhỏ, tự tải server Minecraft ở lần chạy đầu).
func (in *Installer) EnsureFabricServer(game, dir string) (string, error) {
	loader, installer, err := FabricLoader(game)
	if err != nil {
		return "", err
	}
	jar := filepath.Join(dir, fmt.Sprintf("fabric-server-%s-%s.jar", game, loader))
	if Exists(jar) {
		return jar, nil
	}
	u := fmt.Sprintf("%s/loader/%s/%s/%s/server/jar", fabricMeta, url.PathEscape(game), url.PathEscape(loader), url.PathEscape(installer))
	if err := in.dl(fmt.Sprintf("Fabric %s (loader %s)", game, loader), u, jar, ""); err != nil {
		return "", err
	}
	return jar, nil
}

// FabricClientProfile trả về id và nội dung JSON profile để cài Fabric vào launcher của người chơi (TLauncher dùng thư mục .minecraft).
func FabricClientProfile(game string) (id string, body []byte, err error) {
	loader, _, err := FabricLoader(game)
	if err != nil {
		return "", nil, err
	}
	resp, err := get(fmt.Sprintf("%s/loader/%s/%s/profile/json", fabricMeta, url.PathEscape(game), url.PathEscape(loader)))
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	buf := make([]byte, 0, 8192)
	tmp := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if rerr != nil || len(buf) > 1<<20 {
			break
		}
	}
	return "fabric-loader-" + loader + "-" + game, buf, nil
}

// EnsureModrinthFor: như EnsureModrinth nhưng chọn bản đúng loader + phiên bản game (mod Fabric phải khớp đúng bản Minecraft).
func (in *Installer) EnsureModrinthFor(slug string, loaders []string, game, dest string) error {
	q := url.Values{"include_changelog": {"false"}}
	lj := `["` + strings.Join(loaders, `","`) + `"]`
	q.Set("loaders", lj)
	if game != "" {
		q.Set("game_versions", `["`+game+`"]`)
	}
	var vs []modrinthVersion
	err := GetJSON(api+"/project/"+slug+"/version?"+q.Encode(), &vs)
	if err != nil || len(vs) == 0 {
		if Exists(dest) && game == "" {
			return nil
		}
		return fmt.Errorf("%s chưa có bản cho Minecraft %s trên Modrinth (%v)", slug, game, err)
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
	want := game + "|" + pick.VersionNumber
	if cur, _ := os.ReadFile(stamp); Exists(dest) && string(cur) == want {
		now := time.Now()
		os.Chtimes(dest, now, now)
		return nil
	}
	sum := ""
	if h := f.Hashes["sha512"]; h != "" {
		sum = "sha512:" + h
	}
	if err := in.dl(slug+" "+pick.VersionNumber, f.URL, dest, sum); err != nil {
		return err
	}
	return os.WriteFile(stamp, []byte(want), 0o644)
}

const api = "https://api.modrinth.com/v2"
