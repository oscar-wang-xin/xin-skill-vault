package vault

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"xinskillvault/internal/ipc"
	"xinskillvault/internal/version"
)

type updateSource struct {
	name string
	url  string
	kind string // github / atom / manifest
}

// CheckUpdate 按顺序尝试 GitHub API、GitHub Atom 源、加速前缀和自定义更新清单。
// Atom 源不共享 API 的匿名限流额度，API 被限流时仍能完成检查。
func (s *Service) CheckUpdate() (ipc.UpdateInfo, error) {
	s.beginOp()
	defer s.endOp()
	cfg := s.configSnapshot()
	repo := strings.TrimSpace(cfg.UpdateRepo)
	if repo == "" {
		repo = strings.TrimSpace(version.ReleaseRepo)
	}
	sources := make([]updateSource, 0, 2+len(cfg.UpdateMirrors)+len(cfg.UpdateManifests))
	if repo != "" {
		direct := githubAPIBase + "/repos/" + repo + "/releases/latest"
		sources = append(sources, updateSource{name: "GitHub", url: direct, kind: "github"})
		atom := "https://github.com/" + repo + "/releases.atom"
		sources = append(sources, updateSource{name: "GitHub Atom", url: atom, kind: "atom"})
		for i, prefix := range cfg.UpdateMirrors {
			prefix = strings.TrimSpace(prefix)
			if prefix == "" || !validUpdateMirror(prefix) {
				continue
			}
			sources = append(sources, updateSource{
				name: fmt.Sprintf("GitHub 加速 %d", i+1),
				url:  mirrorUpdateURL(prefix, direct),
				kind: "github",
			})
		}
	}
	for i, url := range cfg.UpdateManifests {
		url = strings.TrimSpace(url)
		if url == "" || !isUpdateURL(url) {
			continue
		}
		sources = append(sources, updateSource{
			name: fmt.Sprintf("自定义源 %d", i+1),
			url:  url,
			kind: "manifest",
		})
	}
	if len(sources) == 0 {
		return ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)},
			ipc.NewError(ipc.CodeUnsupported, "当前构建未配置更新源")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var lastErr error
	var empty ipc.UpdateInfo
	hadResponse := false
	for _, source := range sources {
		info, err := s.checkUpdateSource(ctx, source)
		if err != nil {
			lastErr = err
			continue
		}
		hadResponse = true
		if info.Latest == "" {
			empty = info
			continue
		}
		return info, nil
	}
	if hadResponse {
		return empty, nil
	}
	if lastErr != nil {
		return ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)},
			ipc.Wrap(ipc.CodeDownload, "所有更新源均不可用", lastErr)
	}
	return ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

func (s *Service) checkUpdateSource(ctx context.Context, source updateSource) (ipc.UpdateInfo, error) {
	var info ipc.UpdateInfo
	var err error
	switch source.kind {
	case "manifest":
		info, err = s.checkManifestAt(ctx, source.url)
	case "atom":
		info, err = s.checkUpdateAtomAt(ctx, source.url)
	default:
		info, err = s.checkUpdateAt(ctx, source.url)
	}
	if err == nil {
		info.Source = source.name
		info.CanInstall = runtime.GOOS == "windows" && info.DownloadURL != ""
		// 非 Windows 平台只提示版本并提供发布页，不尝试运行 exe。
		if !info.CanInstall {
			info.DownloadURL = ""
			info.AssetName = ""
			info.AssetSize = 0
			info.ChecksumURL = ""
			info.SHA256 = ""
		}
	}
	return info, err
}

func mirrorUpdateURL(prefix, raw string) string {
	if strings.Contains(prefix, "{url}") {
		return strings.ReplaceAll(prefix, "{url}", raw)
	}
	return strings.TrimRight(prefix, "/") + "/" + raw
}

func (s *Service) checkManifestAt(ctx context.Context, url string) (ipc.UpdateInfo, error) {
	info := ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if apiGate.blocked(time.Now()) {
		return info, ipc.NewError(ipc.CodeDownload, "GitHub API 额度已用尽，暂时无法检查更新")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeInvalidArg, "创建更新请求失败", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "XinSkillVault/"+version.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "连接更新源失败", err)
	}
	defer resp.Body.Close()
	apiGate.observe(resp, time.Now())
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return info, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("更新源返回 HTTP %d", resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "读取更新清单失败", err)
	}
	var manifest struct {
		Version     string `json:"version"`
		Latest      string `json:"latest"`
		TagName     string `json:"tag_name"`
		URL         string `json:"url"`
		HTMLURL     string `json:"html_url"`
		DownloadURL string `json:"downloadUrl"`
		AssetURL    string `json:"assetUrl"`
		AssetName   string `json:"assetName"`
		AssetSize   int64  `json:"assetSize"`
		ChecksumURL string `json:"checksumUrl"`
		SHA256      string `json:"sha256"`
		Notes       string `json:"notes"`
		Body        string `json:"body"`
		PublishedAt string `json:"publishedAt"`
		Published   string `json:"published_at"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return info, ipc.Wrap(ipc.CodeParse, "解析更新清单失败", err)
	}
	latest := firstNonEmpty(manifest.Version, manifest.Latest, manifest.TagName)
	if latest == "" {
		return info, ipc.NewError(ipc.CodeParse, "更新清单缺少 version")
	}
	info.Latest = strings.TrimSpace(latest)
	info.URL = firstNonEmpty(manifest.URL, manifest.HTMLURL)
	info.DownloadURL = firstNonEmpty(manifest.DownloadURL, manifest.AssetURL)
	info.AssetName = strings.TrimSpace(manifest.AssetName)
	info.AssetSize = manifest.AssetSize
	info.ChecksumURL = strings.TrimSpace(manifest.ChecksumURL)
	info.SHA256 = strings.TrimSpace(manifest.SHA256)
	info.Notes = firstNonEmpty(manifest.Notes, manifest.Body)
	info.PublishedAt = firstNonEmpty(manifest.PublishedAt, manifest.Published)
	info.HasUpdate = compareVersions(info.Latest, info.Current) > 0
	return info, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (s *Service) checkUpdateAt(ctx context.Context, url string) (ipc.UpdateInfo, error) {
	info := ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if apiGate.blocked(time.Now()) {
		return info, ipc.NewError(ipc.CodeDownload, "GitHub API 额度已用尽，暂时无法检查更新")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeInvalidArg, "创建更新请求失败", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "XinSkillVault/"+version.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "检查更新失败", err)
	}
	defer resp.Body.Close()
	apiGate.observe(resp, time.Now())
	if resp.StatusCode == http.StatusNotFound {
		return info, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return info, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("检查更新失败：HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "读取更新信息失败", err)
	}
	var release struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return info, ipc.Wrap(ipc.CodeParse, "解析更新信息失败", err)
	}
	info.Latest = strings.TrimSpace(release.TagName)
	info.URL = release.HTMLURL
	info.DownloadURL, info.AssetName, info.AssetSize = chooseReleaseAsset(release.Assets)
	for _, asset := range release.Assets {
		if strings.EqualFold(asset.Name, "SHA256SUMS.txt") || strings.EqualFold(asset.Name, "sha256sums") {
			info.ChecksumURL = asset.BrowserDownloadURL
			break
		}
	}
	info.Notes = release.Body
	info.PublishedAt = release.PublishedAt
	info.HasUpdate = compareVersions(info.Latest, info.Current) > 0
	return info, nil
}

// checkUpdateAtomAt 读取 GitHub Releases Atom 源。该接口不消耗 REST API 的匿名额度，
// 用于 API 被限流或临时不可用时兜底。Atom 不提供资产列表，按发布约定构造 Windows 安装包地址。
func (s *Service) checkUpdateAtomAt(ctx context.Context, feedURL string) (ipc.UpdateInfo, error) {
	info := ipc.UpdateInfo{Current: version.AppVersion, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeInvalidArg, "创建更新请求失败", err)
	}
	req.Header.Set("Accept", "application/atom+xml")
	req.Header.Set("User-Agent", "XinSkillVault/"+version.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "检查更新失败", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return info, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return info, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("检查更新失败：HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return info, ipc.Wrap(ipc.CodeDownload, "读取更新信息失败", err)
	}
	tag, pageURL, published, err := parseAtomRelease(body, feedURL)
	if err != nil {
		return info, ipc.Wrap(ipc.CodeParse, "解析更新信息失败", err)
	}
	if tag == "" {
		return info, nil
	}
	info.Latest = tag
	info.URL = pageURL
	info.PublishedAt = published
	info.HasUpdate = compareVersions(tag, version.AppVersion) > 0
	if info.HasUpdate {
		assetVersion := strings.TrimPrefix(tag, "v")
		info.AssetName = updateAssetName(assetVersion)
		repoBase := strings.TrimSuffix(feedURL, "/releases.atom")
		info.DownloadURL = repoBase + "/releases/download/" + url.PathEscape(tag) + "/" + info.AssetName
		info.ChecksumURL = repoBase + "/releases/download/" + url.PathEscape(tag) + "/SHA256SUMS.txt"
	}
	return info, nil
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID      string     `xml:"id"`
	Title   string     `xml:"title"`
	Updated string     `xml:"updated"`
	Links   []atomLink `xml:"link"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

func parseAtomRelease(body []byte, feedURL string) (tag, pageURL, published string, err error) {
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return "", "", "", err
	}
	if len(feed.Entries) == 0 {
		return "", "", "", nil
	}
	entry := feed.Entries[0]
	published = strings.TrimSpace(entry.Updated)
	for _, link := range entry.Links {
		if link.Rel != "alternate" || !strings.Contains(link.Href, "/releases/tag/") {
			continue
		}
		pageURL = link.Href
		if parsed, parseErr := url.Parse(link.Href); parseErr == nil {
			tag = parsed.Path[strings.LastIndex(parsed.Path, "/")+1:]
		}
		break
	}
	if tag == "" && strings.Contains(entry.ID, "/releases/tag/") {
		tag = entry.ID[strings.LastIndex(entry.ID, "/")+1:]
	}
	if pageURL == "" && tag != "" {
		base := strings.TrimSuffix(feedURL, "/releases.atom")
		pageURL = base + "/releases/tag/" + url.PathEscape(tag)
	}
	return tag, pageURL, published, nil
}

// chooseReleaseAsset 选择 Windows 安装包；优先 setup/installer，再退到任意 exe/msi。
// 安装范围是最高优先级：机器级装进 Program Files，用户级装进 %LOCALAPPDATA%\Programs，
// 拿错的后果是更新后程序出现在另一个目录，旧的一份还留在原地。
func chooseReleaseAsset(assets []struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}) (string, string, int64) {
	scope := installScope()
	best, bestScore := -1, 0
	for i, asset := range assets {
		name := strings.ToLower(asset.Name)
		if !strings.HasSuffix(name, ".exe") && !strings.HasSuffix(name, ".msi") {
			continue
		}
		score := 0
		if strings.Contains(name, "setup") || strings.Contains(name, "installer") {
			score += 4
		}
		if strings.Contains(name, "windows") || strings.Contains(name, "win") {
			score += 2
		}
		if strings.Contains(name, "amd64") || strings.Contains(name, "x64") {
			score++
		}
		// 安装范围优先于其它加分：两个包文件名只差 machine/user，
		// 不区分就会永远拿到 api 返回顺序里的第一个，导致更新后装到另一个目录。
		if scope == scopeUser {
			if strings.Contains(name, "user") {
				score += 8
			} else if strings.Contains(name, "system") || strings.Contains(name, "machine") {
				score -= 6
			}
		} else {
			if strings.Contains(name, "system") || strings.Contains(name, "machine") {
				score += 8
			} else if strings.Contains(name, "user") {
				score -= 6
			}
		}
		// 第一个候选无条件接收，之后只替换分数更高的；
		// 否则「唯一的包恰好同范围」这种负分情况会被整体丢弃。
		if best < 0 || score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return "", "", 0
	}
	return assets[best].BrowserDownloadURL, assets[best].Name, assets[best].Size
}

// compareVersions 比较 vX.Y.Z；无法解析的部分按 0 处理。
func compareVersions(a, b string) int {
	parse := func(raw string) [3]int {
		var out [3]int
		raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
		parts := strings.SplitN(raw, "-", 2)
		nums := strings.Split(parts[0], ".")
		for i := 0; i < 3 && i < len(nums); i++ {
			n := 0
			for _, r := range nums[i] {
				if r < '0' || r > '9' {
					break
				}
				n = n*10 + int(r-'0')
			}
			out[i] = n
		}
		return out
	}
	x, y := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if x[i] > y[i] {
			return 1
		}
		if x[i] < y[i] {
			return -1
		}
	}
	return 0
}
