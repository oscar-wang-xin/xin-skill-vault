package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

const maxSiteDownloadBytes = 50 << 20

var siteSegmentPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)

type skillsShSiteRef struct {
	Domain string
	Skill  string
	URL    string
}

// InstallSiteSkill 按 skills.sh `/site/<domain>/<skill>` 的 well-known 协议下载并安装。
func (s *Service) InstallSiteSkill(req ipc.SiteSkillInstallRequest) (ipc.InstallResult, error) {
	s.beginOp()
	defer s.endOp()
	if s.conn == nil {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}
	ref, err := parseSkillsShSiteURL(req.URL)
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeInvalidArg, "站点技能地址不合法", err)
	}
	if err := ensurePublicSiteHost(ref.Domain); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodePermission, "站点域名解析不安全", err)
	}
	tmpRoot, err := os.MkdirTemp(filepath.Join(s.paths.AppDir, "cache"), "site-skill-*")
	if err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建临时目录失败", err)
	}
	defer os.RemoveAll(tmpRoot)
	skillDir := filepath.Join(tmpRoot, "skill")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "创建技能目录失败", err)
	}

	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if next.URL.Scheme != "https" {
				return fmt.Errorf("site skill redirect must stay on https")
			}
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if err := ensurePublicSiteHost(next.URL.Hostname()); err != nil {
				return err
			}
			return nil
		},
	}
	index, payload, entry, err := fetchSiteIndex(client, ref)
	if err != nil {
		return ipc.InstallResult{}, err
	}
	if _, hasSchema := payload["$schema"]; hasSchema {
		err = downloadSiteV2(client, index, entry, skillDir, tmpRoot)
	} else {
		err = downloadSiteV1(client, index, entry, ref.Skill, skillDir)
	}
	if err != nil {
		return ipc.InstallResult{}, err
	}
	if _, err := os.Stat(filepath.Join(skillDir, "SKILL.md")); err != nil {
		return ipc.InstallResult{}, ipc.NewError(ipc.CodeParse, "站点技能缺少 SKILL.md")
	}
	bundle := filepath.Join(tmpRoot, "skill.zip")
	if err := zipDir(skillDir, bundle); err != nil {
		return ipc.InstallResult{}, ipc.Wrap(ipc.CodeIO, "打包站点技能失败", err)
	}
	return s.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: bundle,
		Slug:        ref.Skill,
		Name:        ref.Skill,
		SourceURL:   ref.URL,
		Source:      "market",
		Update:      req.Update,
		Resolve:     req.Resolve,
	})
}

func parseSkillsShSiteURL(input string) (skillsShSiteRef, error) {
	parsed, err := url.Parse(strings.TrimSpace(input))
	if err != nil || parsed.Scheme != "https" {
		return skillsShSiteRef{}, fmt.Errorf("site skill must use https")
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "skills.sh" && host != "www.skills.sh" {
		return skillsShSiteRef{}, fmt.Errorf("expected skills.sh")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "site" {
		return skillsShSiteRef{}, fmt.Errorf("expected /site/<domain>/<skill>")
	}
	domain, skill := parts[1], parts[2]
	if !siteSegmentPattern.MatchString(domain) || !siteSegmentPattern.MatchString(skill) ||
		strings.Contains(domain, "..") || strings.Contains(skill, "..") {
		return skillsShSiteRef{}, fmt.Errorf("invalid domain or skill")
	}
	return skillsShSiteRef{Domain: domain, Skill: skill, URL: "https://skills.sh/site/" + domain + "/" + skill}, nil
}

func fetchSiteIndex(client *http.Client, ref skillsShSiteRef) (string, map[string]any, map[string]any, error) {
	for _, path := range []string{".well-known/agent-skills/index.json", ".well-known/skills/index.json"} {
		indexURL := "https://" + ref.Domain + "/" + path
		body, err := getSiteBytes(client, indexURL)
		if err != nil {
			continue
		}
		var payload map[string]any
		if json.Unmarshal(body, &payload) != nil {
			continue
		}
		list, ok := payload["skills"].([]any)
		if !ok {
			continue
		}
		for _, raw := range list {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if name, _ := entry["name"].(string); name == ref.Skill {
				return indexURL, payload, entry, nil
			}
		}
	}
	return "", nil, nil, ipc.NewError(ipc.CodeNotFound, "站点没有找到该技能")
}

func downloadSiteV1(client *http.Client, indexURL string, entry map[string]any, skillName, skillDir string) error {
	files, ok := entry["files"].([]any)
	if !ok || len(files) == 0 {
		return ipc.NewError(ipc.CodeParse, "站点技能索引缺少 files")
	}
	index, err := url.Parse(indexURL)
	if err != nil {
		return err
	}
	base := *index
	base.Path = strings.TrimSuffix(base.Path, "/index.json") + "/" + skillName + "/"
	seen := map[string]bool{}
	total := int64(0)
	for _, raw := range files {
		name, ok := raw.(string)
		if !ok {
			return ipc.NewError(ipc.CodeParse, "站点技能文件路径不合法")
		}
		rel, err := safeSiteRelative(name)
		if err != nil {
			return ipc.Wrap(ipc.CodeParse, "站点技能文件路径不合法", err)
		}
		if seen[rel] {
			return ipc.NewError(ipc.CodeParse, "站点技能包含重复文件")
		}
		seen[rel] = true
		fileURL := base.ResolveReference(&url.URL{Path: filepath.ToSlash(rel)})
		body, err := getSiteBytes(client, fileURL.String())
		if err != nil {
			return err
		}
		total += int64(len(body))
		if total > maxSiteDownloadBytes {
			return ipc.NewError(ipc.CodeDownload, "站点技能超过 50 MB")
		}
		target := filepath.Join(skillDir, rel)
		if !within(skillDir, target) {
			return ipc.NewError(ipc.CodeParse, "站点技能文件逃出目录")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return ipc.Wrap(ipc.CodeIO, "创建站点技能目录失败", err)
		}
		if err := os.WriteFile(target, body, 0o600); err != nil {
			return ipc.Wrap(ipc.CodeIO, "写入站点技能失败", err)
		}
	}
	return nil
}

func downloadSiteV2(client *http.Client, indexURL string, entry map[string]any, skillDir, tmpRoot string) error {
	kind, _ := entry["type"].(string)
	rawURL, _ := entry["url"].(string)
	if rawURL == "" || (kind != "skill-md" && kind != "archive") {
		return ipc.NewError(ipc.CodeParse, "站点技能条目不完整")
	}
	index, err := url.Parse(indexURL)
	if err != nil {
		return err
	}
	ref, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	body, err := getSiteBytes(client, index.ResolveReference(ref).String())
	if err != nil {
		return err
	}
	if digest, _ := entry["digest"].(string); strings.HasPrefix(digest, "sha256:") {
		sum := sha256.Sum256(body)
		if hex.EncodeToString(sum[:]) != strings.TrimPrefix(digest, "sha256:") {
			return ipc.NewError(ipc.CodeDownload, "站点技能 SHA-256 校验失败")
		}
	}
	if kind == "skill-md" {
		return os.WriteFile(filepath.Join(skillDir, "SKILL.md"), body, 0o600)
	}
	archivePath := filepath.Join(tmpRoot, "site.zip")
	if err := os.WriteFile(archivePath, body, 0o600); err != nil {
		return ipc.Wrap(ipc.CodeIO, "写入站点压缩包失败", err)
	}
	if _, err := fsx.ExtractZipSkipSymlinks(archivePath, skillDir, fsx.DefaultZipLimits); err != nil {
		return ipc.Wrap(ipc.CodeZipUnsafe, "解压站点技能失败", err)
	}
	return nil
}

func getSiteBytes(client *http.Client, rawURL string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return nil, ipc.NewError(ipc.CodeInvalidArg, "站点技能只允许 https 地址")
	}
	if err := ensurePublicSiteHost(parsed.Hostname()); err != nil {
		return nil, ipc.Wrap(ipc.CodePermission, "站点地址不安全", err)
	}
	resp, err := client.Get(rawURL)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDownload, "下载站点技能失败", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ipc.NewError(ipc.CodeDownload, fmt.Sprintf("站点返回 HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSiteDownloadBytes+1))
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDownload, "读取站点技能失败", err)
	}
	if len(body) > maxSiteDownloadBytes {
		return nil, ipc.NewError(ipc.CodeDownload, "站点技能超过 50 MB")
	}
	return body, nil
}

func safeSiteRelative(path string) (string, error) {
	if path == "" || len(path) > 512 {
		return "", fmt.Errorf("invalid path")
	}
	if strings.ContainsAny(path, "\\:") || strings.ContainsRune(path, 0) ||
		strings.HasPrefix(path, "/") || strings.HasPrefix(path, "\\") {
		return "", fmt.Errorf("invalid path")
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("invalid path")
		}
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid path")
	}
	return clean, nil
}

func ensurePublicSiteHost(host string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return fmt.Errorf("host has no address")
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("host resolves to a non-public address")
		}
	}
	return nil
}
