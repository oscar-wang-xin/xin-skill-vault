package vault

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"xinskillvault/internal/ipc"
)

// marketRepoTTL 是提交信息的缓存有效期。
// 同一目录的提交不变时没有重查的必要；GitHub 侧也有额度，缓存是第一道保护。
const marketRepoTTL = 6 * time.Hour

// marketRepoTransientTTL 是「暂时失败」（限流 / 网络错误 / 5xx）的缓存有效期。
// 这类结果不能按 6 小时缓存：一次 403 不该让条目 6 小时都显示「无法判断」。
const marketRepoTransientTTL = 10 * time.Minute

// marketRepoWorkers 限制并发，避免瞬间打满 GitHub 的速率限制。
const marketRepoWorkers = 4

// githubAPIBase 是 GitHub REST 接口地址；抽成变量便于测试替换。
var githubAPIBase = "https://api.github.com"

// githubWebBase 是 github.com 网页地址。提交的 Atom 流从这里取：它走网页通道，
// 不消耗 REST API 的额度，是查询上游提交的默认路径。
var githubWebBase = "https://github.com"

// githubAPIGate 是 REST API 的本地额度闸门。
//
// 未认证请求每小时只有 60 次：一次「强制刷新」把额度打光后，后续检查会全部失败。
// 所以只要某个响应说本小时额度已用完（X-RateLimit-Remaining: 0），到 reset 之前
// 直接按「暂时问不到」返回，不再把请求发出去 —— 不烧额度，也不会让界面一片失败。
type githubAPIGate struct {
	mu           sync.Mutex
	blockedUntil time.Time
}

var apiGate githubAPIGate

// blocked 报告现在是否处在额度用尽的暂停期。
func (g *githubAPIGate) blocked(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return now.Before(g.blockedUntil)
}

// observe 读响应头：额度归零就暂停到 reset（多留 5 秒，避免边界上抢跑）。
func (g *githubAPIGate) observe(resp *http.Response, now time.Time) {
	if resp == nil || strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining")) != "0" {
		return
	}
	reset, err := strconv.ParseInt(strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")), 10, 64)
	if err != nil || reset <= 0 {
		return
	}
	until := time.Unix(reset, 0).Add(5 * time.Second)
	g.mu.Lock()
	if until.After(g.blockedUntil) {
		g.blockedUntil = until
	}
	g.mu.Unlock()
}

// reset 清空闸门（测试用）。
func (g *githubAPIGate) reset() {
	g.mu.Lock()
	g.blockedUntil = time.Time{}
	g.mu.Unlock()
}

// atomBreaker 是 Atom 通道的熔断器。
//
// Atom 读不出来时会退回 REST API：如果 atom 每次都失败（例如网络环境屏蔽了 github.com
// 网页通道），每个技能就会「先超时一次、再打一次 API」，既慢又双倍烧额度。
// 连续失败达到阈值就暂停走 atom 一段时间（期间直接走 API），过冷却期再试探一次。
type atomBreaker struct {
	mu       sync.Mutex
	failures int
	openTill time.Time
}

var atomGate atomBreaker

// atomFailThreshold 连续失败多少次后暂停走 atom。
const atomFailThreshold = 3

// atomCooldown 熔断后多久再试探 atom。
const atomCooldown = 10 * time.Minute

// allow 报告现在是否还能走 atom。
func (b *atomBreaker) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !now.Before(b.openTill)
}

// ok 记录一次成功：清零连续失败。
func (b *atomBreaker) ok() {
	b.mu.Lock()
	b.failures = 0
	b.openTill = time.Time{}
	b.mu.Unlock()
}

// fail 记录一次「读不出来」：连续失败到阈值就熔断一段时间。
func (b *atomBreaker) fail(now time.Time) {
	b.mu.Lock()
	b.failures++
	if b.failures >= atomFailThreshold {
		b.openTill = now.Add(atomCooldown)
		b.failures = 0
	}
	b.mu.Unlock()
}

// reset 清空熔断状态（测试用）。
func (b *atomBreaker) reset() {
	b.mu.Lock()
	b.failures = 0
	b.openTill = time.Time{}
	b.mu.Unlock()
}

// upstreamCommit 是一次提交查询的结果。
type upstreamCommit struct {
	SHA     string `json:"sha"`
	Date    string `json:"date"`
	Message string `json:"message"`
	Missing bool   `json:"missing,omitempty"`
	// Transient 表示这次 Missing 是暂时性失败（限流 / 网络 / 5xx）而非「上游确实没有」。
	Transient bool  `json:"transient,omitempty"`
	Fetched   int64 `json:"fetched"`
}

// ttlSeconds 是这条缓存的有效期（秒）。
func (c upstreamCommit) ttlSeconds() int64 {
	if c.Transient {
		return int64(marketRepoTransientTTL.Seconds())
	}
	return int64(marketRepoTTL.Seconds())
}

// upstreamCache 是「仓库+目录+分支 → 提交」的本地缓存。
type upstreamCache struct {
	At map[string]upstreamCommit `json:"at"`
}

func marketRepoCachePath(appDir string) string {
	return filepath.Join(appDir, "cache", "market-upstream.json")
}

func loadUpstreamCache(appDir string) map[string]upstreamCommit {
	out := map[string]upstreamCommit{}
	if strings.TrimSpace(appDir) == "" {
		return out
	}
	data, err := os.ReadFile(marketRepoCachePath(appDir))
	if err != nil {
		return out
	}
	var cache upstreamCache
	if err := json.Unmarshal(data, &cache); err != nil || cache.At == nil {
		return out
	}
	return cache.At
}

func saveUpstreamCache(appDir string, entries map[string]upstreamCommit) {
	// 没有应用目录时不落盘：否则相对路径会在当前工作目录里建出 cache/。
	if strings.TrimSpace(appDir) == "" {
		return
	}
	path := marketRepoCachePath(appDir)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.Marshal(upstreamCache{At: entries})
	if err != nil {
		return
	}
	// 临时文件名必须唯一：固定用 path+".tmp" 时两次并发写入会互相截断，
	// 落盘的 JSON 只剩半截，下次启动读不出来就整份缓存丢失。
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Chmod(name, 0o600); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return
	}
}

// upstreamKey 唯一标识「哪个仓库的哪个目录在哪个分支上」。
func upstreamKey(repo, path, ref string) string {
	if strings.TrimSpace(ref) == "" {
		ref = "HEAD"
	}
	return repo + "\x00" + path + "\x00" + ref
}

// CheckMarketUpdates 判断已安装技能在上游仓库是否有新提交。
//
// 判定方式和版本号无关：skills.sh 的索引与详情页都不提供版本字段，
// 但 GitHub 能给出「最后一次改动这个目录的提交」。安装时把该提交记进
// skills.source_commit，之后只查同一个目录的提交，SHA 不同即为有更新。
// 这样仓库里改别的技能不会误报。
func (s *Service) CheckMarketUpdates(req ipc.MarketUpdateRequest) (ipc.MarketUpdateResult, error) {
	result := ipc.MarketUpdateResult{Items: []ipc.MarketUpdateDTO{}}
	if len(req.Repos) == 0 {
		return result, nil
	}

	// 共享 map 只能在持锁时读写：两次并发检查更新（刷新 / 切换源期间网络请求
	// 长达数十秒）会同时跑这个函数，各自拿锁外引用写入会让进程直接 fatal。
	// 所以这里先拷一份只读快照给后面的读取用，写入统一在结束处合并。
	s.marketMu.Lock()
	if s.marketUpstream == nil {
		s.marketUpstream = loadUpstreamCache(s.paths.AppDir)
	}
	cache := make(map[string]upstreamCommit, len(s.marketUpstream))
	for key, entry := range s.marketUpstream {
		cache[key] = entry
	}
	s.marketMu.Unlock()

	now := time.Now().Unix()
	queue := []string{}
	seen := map[string]bool{}
	for _, entry := range req.Repos {
		repo := normalizeRepo(entry.Repo)
		if repo == "" {
			continue
		}
		key := upstreamKey(repo, strings.Trim(entry.Path, "/"), entry.Ref)
		if seen[key] {
			continue
		}
		seen[key] = true
		cached, ok := cache[key]
		if !req.Force && ok && now-cached.Fetched <= cached.ttlSeconds() {
			continue
		}
		queue = append(queue, key)
	}

	if len(queue) > 0 {
		// fetchUpstream 只在局部 map 里收集，网络请求结束后一次性合并进共享 map。
		fetched := s.fetchUpstream(queue, now)
		s.marketMu.Lock()
		if s.marketUpstream == nil {
			s.marketUpstream = map[string]upstreamCommit{}
		}
		for key, entry := range fetched {
			// 本次只是「暂时问不到」时，别把上一次拿到的好结果覆盖掉：
			// 那会让界面从「有更新」退回「无法判断」，还会把已验证的 SHA 弄丢。
			if entry.Transient {
				if prev, ok := s.marketUpstream[key]; ok && !prev.Transient && prev.SHA != "" {
					continue
				}
			}
			s.marketUpstream[key] = entry
			cache[key] = entry
		}
		// 落盘用合并后的完整快照，而且还在锁里：先解锁再写的话，
		// 后完成的旧快照可能盖掉新结果，缓存文件平白丢几条（下次又得去问 GitHub）。
		snapshot := make(map[string]upstreamCommit, len(s.marketUpstream))
		for key, entry := range s.marketUpstream {
			snapshot[key] = entry
		}
		saveUpstreamCache(s.paths.AppDir, snapshot)
		s.marketMu.Unlock()
	}

	for _, entry := range req.Repos {
		repo := normalizeRepo(entry.Repo)
		item := ipc.MarketUpdateDTO{Slug: entry.Slug, Repo: entry.Repo}
		if repo == "" {
			item.Unavailable = true
			result.Items = append(result.Items, item)
			continue
		}
		key := upstreamKey(repo, strings.Trim(entry.Path, "/"), entry.Ref)
		cached, ok := cache[key]
		if !ok || cached.Missing || cached.SHA == "" {
			item.Unavailable = true
			result.Items = append(result.Items, item)
			continue
		}
		item.Commit = cached.SHA
		item.Date = cached.Date
		item.Message = cached.Message
		item.HasUpdate = cached.SHA != strings.TrimSpace(entry.Commit)
		if item.HasUpdate && strings.TrimSpace(entry.Commit) != "" {
			// 直接给出新旧提交的 compare 页，用户点开就能看到改了什么。
			item.URL = "https://github.com/" + repo + "/compare/" + entry.Commit + "..." + cached.SHA
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

// fetchUpstream 并发拉取一批上游提交，结果收集在调用方传入的局部 map 里返回。
//
// 不碰 Service 上的共享 map：那次合并由调用方持 marketMu 一次性完成，
// 两次并发的检查更新才不会同时写同一个 map（那是 fatal error，recover 接不住）。
func (s *Service) fetchUpstream(keys []string, now int64) map[string]upstreamCommit {
	fetched := make(map[string]upstreamCommit, len(keys))
	client := &http.Client{Timeout: 15 * time.Second}
	var wg sync.WaitGroup
	var mu sync.Mutex
	jobs := make(chan string)
	workers := marketRepoWorkers
	if len(keys) < workers {
		workers = len(keys)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for key := range jobs {
				parts := strings.SplitN(key, "\x00", 3)
				if len(parts) != 3 {
					continue
				}
				entry := fetchUpstreamCommit(client, parts[0], parts[1], parts[2])
				entry.Fetched = now
				mu.Lock()
				fetched[key] = entry
				mu.Unlock()
			}
		}()
	}
	for _, key := range keys {
		jobs <- key
	}
	close(jobs)
	wg.Wait()
	return fetched
}

// fetchUpstreamCommit 读某个目录在某个分支上的最后一次提交。
//
// path 参数是关键：只查这一个目录的历史，仓库里别处的改动不会影响结果。
func fetchUpstreamCommit(client *http.Client, repo, path, ref string) upstreamCommit {
	return fetchUpstreamCommitContext(context.Background(), client, repo, path, ref)
}

func fetchUpstreamCommitContext(ctx context.Context, client *http.Client, repo, path, ref string) upstreamCommit {
	now := time.Now()
	// 先走 Atom 流：不消耗 REST 额度，正常情况下永远走这条路。
	// 熔断期内直接跳过（避免「每次先超时一次、再打一次 API」）。
	if atomGate.allow(now) {
		if entry, ok := fetchUpstreamAtom(ctx, client, repo, path, ref); ok {
			atomGate.ok()
			return entry
		}
		atomGate.fail(now)
	}
	// Atom 读不懂（页面改版、网关插页…）或网络失败时才退回 REST API。
	// 先看本地闸门：本小时额度已经用尽就别再发了，直接算暂时问不到。
	if apiGate.blocked(time.Now()) {
		return upstreamCommit{Missing: true, Transient: true}
	}
	q := url.Values{"per_page": {"1"}}
	if path != "" {
		q.Set("path", path)
	}
	if ref != "" && ref != "HEAD" {
		q.Set("sha", ref)
	}
	endpoint := githubAPIBase + "/repos/" + repo + "/commits?" + q.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return upstreamCommit{Missing: true}
	}
	httpReq.Header.Set("Accept", "application/vnd.github+json")
	httpReq.Header.Set("User-Agent", "xin-skill-vault")
	resp, err := client.Do(httpReq)
	if err != nil {
		return upstreamCommit{Missing: true, Transient: true}
	}
	defer resp.Body.Close()
	apiGate.observe(resp, time.Now()) // 额度归零就记下来，本轮后面的请求不再发
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return upstreamCommit{Missing: true, Transient: true}
	}
	if resp.StatusCode != http.StatusOK {
		// 404 仓库/目录不存在，422 分支不存在：这些是确定的缺失，可按 6 小时缓存。
		// 其余（限流 403 / 5xx 等）只是暂时问不到，标成瞬态，短 TTL 后再试。
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnprocessableEntity {
			return upstreamCommit{Missing: true}
		}
		return upstreamCommit{Missing: true, Transient: true}
	}
	var list []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message   string `json:"message"`
			Committer struct {
				Date string `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		// 响应体读不懂多半是网络/网关抽风：按瞬态处理，别缓存成「确定缺失」。
		return upstreamCommit{Missing: true, Transient: true}
	}
	if len(list) == 0 {
		return upstreamCommit{Missing: true}
	}
	first := list[0]
	return upstreamCommit{
		SHA:     first.SHA,
		Date:    first.Commit.Committer.Date,
		Message: firstCommitLine(first.Commit.Message),
	}
}

// fetchUpstreamAtom 从提交的 Atom 流里读「某个目录最后一次提交」。
//
// 走 github.com 网页通道，**不消耗 REST API 额度**，所以它是默认路径：
//
//	https://github.com/<owner>/<repo>/commits/<ref>/<path>.atom
//
// 第一条 <entry> 的 id 就是该目录最后一次提交的完整 SHA
// （tag:github.com,2008:Grit::Commit/<sha>），与安装时记录的 source_commit 同一口径。
//
// 第二个返回值 ok=false 表示「这条通道读不出来」（页面改版、网关插页、网络错误…），
// 调用方应退回 REST API；目录不存在（404）则是确定结论，直接返回 Missing。
func fetchUpstreamAtom(ctx context.Context, client *http.Client, repo, path, ref string) (upstreamCommit, bool) {
	repo = normalizeRepo(repo)
	if repo == "" {
		return upstreamCommit{}, false
	}
	branch := strings.TrimSpace(ref)
	if branch == "" {
		branch = "HEAD"
	}
	dir := strings.Trim(path, "/")
	endpoint := githubWebBase + "/" + repo + "/commits/" + branch
	if dir == "" {
		// 根目录的 Atom 流是 /commits.atom，没有单独一层的斜杠。
		endpoint += ".atom"
	} else {
		endpoint += "/" + dir + ".atom"
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return upstreamCommit{}, false
	}
	httpReq.Header.Set("User-Agent", "xin-skill-vault")
	resp, err := client.Do(httpReq)
	if err != nil {
		return upstreamCommit{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// 仓库或目录不存在：和 REST 的 404 同义。
		return upstreamCommit{Missing: true}, true
	}
	if resp.StatusCode != http.StatusOK {
		return upstreamCommit{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return upstreamCommit{}, false
	}
	sha, date, message := parseCommitAtom(body)
	if sha == "" {
		return upstreamCommit{}, false
	}
	return upstreamCommit{SHA: sha, Date: date, Message: firstCommitLine(message)}, true
}

// commitAtomID 匹配 Atom entry 的 id：tag:github.com,2008:Grit::Commit/<sha>。
// 长度放到 7–64 位、字符集按字母数字取：现在 GitHub 是 40 位 hex，
// 将来换哈希算法（sha256 是 64 位）也不用改。
var commitAtomID = regexp.MustCompile(`Grit::Commit/([0-9A-Za-z]{7,64})`)

// parseCommitAtom 取 Atom 流里第一条 entry 的提交 SHA、提交时间与说明。
func parseCommitAtom(body []byte) (sha, date, message string) {
	text := string(body)
	start := strings.Index(text, "<entry>")
	if start < 0 {
		return "", "", ""
	}
	entry := text[start:]
	if end := strings.Index(entry, "</entry>"); end > 0 {
		entry = entry[:end]
	}
	if m := commitAtomID.FindStringSubmatch(entry); len(m) == 2 {
		sha = strings.ToLower(m[1])
	}
	// entry 里第一个 <updated> 是这条提交的时间；feed 级的 <updated> 已经在 entry 之外。
	if i := strings.Index(entry, "<updated>"); i >= 0 {
		if j := strings.Index(entry[i:], "</updated>"); j > 0 {
			date = strings.TrimSpace(entry[i+len("<updated>") : i+j])
		}
	}
	// 标题是裸文本（实测 github.com 的 Atom 流不会用 <a> 包裹）；
	// 不剥任何标签——用 LastIndex(">") 的话，提交说明里出现 `>` 就会被截成后半截。
	if i := strings.Index(entry, "<title>"); i >= 0 {
		if j := strings.Index(entry[i:], "</title>"); j > 0 {
			raw := entry[i+len("<title>") : i+j]
			message = html.UnescapeString(strings.TrimSpace(raw))
		}
	}
	return sha, date, message
}

// firstCommitLine 取提交说明的第一行，用作列表里的简短描述。
func firstCommitLine(message string) string {
	if idx := strings.IndexByte(message, '\n'); idx >= 0 {
		message = message[:idx]
	}
	message = strings.TrimSpace(message)
	if runes := []rune(message); len(runes) > 120 {
		message = string(runes[:120]) + "…"
	}
	return message
}

// normalizeRepo 把 owner/repo 或 GitHub 地址统一成 owner/repo。
func normalizeRepo(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	value = strings.TrimPrefix(value, "https://")
	value = strings.TrimPrefix(value, "http://")
	value = strings.TrimPrefix(value, "github.com/")
	value = strings.TrimSuffix(value, ".git")
	value = strings.Trim(value, "/")
	parts := strings.Split(value, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + parts[1]
}

// probeUpstreamCommit 在安装完成后记下技能目录的当前提交。
//
// 查询失败不算安装失败：拿不到 SHA 时留空，下次检查会退化为「无法判断」，
// 不会误报有更新。
func probeUpstreamCommit(repo, path, ref string) string {
	commit, _ := probeUpstreamCommitContext(context.Background(), repo, path, ref)
	return commit
}

// probeUpstreamCommitContext 探测技能目录的当前提交。
//
// 第二个返回值 settled：false 表示这次是暂时问不到（限流 / 网络 / 5xx）——
// 调用方不要把「没问到」当成确定结果（例如 backfill 别把空 commit 写进库）。
func probeUpstreamCommitContext(ctx context.Context, repo, path, ref string) (string, bool) {
	if strings.TrimSpace(repo) == "" {
		return "", true
	}
	client := &http.Client{Timeout: 15 * time.Second}
	entry := fetchUpstreamCommitContext(ctx, client, normalizeRepo(repo), strings.Trim(path, "/"), ref)
	if entry.Missing {
		return "", !entry.Transient
	}
	return entry.SHA, true
}

// errRepoGone 表示仓库或目录在上游已经不存在。
var errRepoGone = errors.New("上游仓库中已经没有这个技能")

// upstreamRef 是从技能地址推断出的上游定位。
type upstreamRef struct {
	Repo string
	Path string
	// Site 为真表示这不是仓库里的技能，而是独立站点或没有可查的目录，
	// 无法用提交比对判断更新。
	Site bool
}

// parseUpstreamURL 从技能的来源地址推断仓库与目录。
//
// 支持三种已知形态：
//   - https://skills.sh/<owner>/<repo>/<skill>      仓库里的技能
//   - https://skills.sh/site/<host>/<skill>         站点技能，没有仓库
//   - https://github.com/<owner>/<repo>             整仓库，目录留空
//
// 认不出的地址返回 Site，避免拿错误的路径去查提交。
func parseUpstreamURL(raw string) upstreamRef {
	value := strings.TrimSpace(raw)
	if value == "" {
		return upstreamRef{Site: true}
	}
	u, err := url.Parse(value)
	if err != nil {
		return upstreamRef{Site: true}
	}
	host := strings.ToLower(u.Hostname())
	parts := []string{}
	for _, seg := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	switch host {
	case "skills.sh", "www.skills.sh":
		if len(parts) < 3 || parts[0] == "site" {
			return upstreamRef{Site: true}
		}
		return upstreamRef{
			Repo: parts[0] + "/" + parts[1],
			Path: strings.Join(parts[2:], "/"),
		}
	case "github.com":
		if len(parts) < 2 {
			return upstreamRef{Site: true}
		}
		repo := parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
		if len(parts) >= 4 && parts[2] == "tree" {
			return upstreamRef{Repo: repo, Path: strings.Join(parts[4:], "/")}
		}
		return upstreamRef{Repo: repo}
	default:
		return upstreamRef{Site: true}
	}
}

// BackfillUpstream 为已安装的市场技能补齐上游定位与提交。
//
// 这次检查之前装的技能没有 source_commit，只能靠 source_url 反推。
// 反推不出目录的（站点技能、整仓库安装、手工放进去的）跳过并说明原因，
// 不猜路径——猜错了会把别的目录的提交当成这个技能的版本。
func (s *Service) BackfillUpstream() (ipc.BackfillUpstreamResult, error) {
	return s.backfillUpstream(false)
}

// backfillMissingUpstream 只处理缺提交号的记录，供启动时的后台任务使用。
//
// 已经补过的技能再探测一遍纯属浪费：GitHub 未认证接口每小时只有 60 次配额，
// 每次启动都全量重探会把配额耗光，让「检查更新」直接报限流。
func (s *Service) backfillMissingUpstream() (ipc.BackfillUpstreamResult, error) {
	return s.backfillUpstream(true)
}

// backfillUpstream 执行回填；onlyMissing 为真时只取缺 source_commit 的记录。
func (s *Service) backfillUpstream(onlyMissing bool) (ipc.BackfillUpstreamResult, error) {
	result := ipc.BackfillUpstreamResult{Skipped: []string{}}
	if s.conn == nil {
		return result, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}

	query := `
SELECT id, slug, COALESCE(source,''), COALESCE(source_url,'')
FROM skills
WHERE COALESCE(source_url,'') <> ''`
	if onlyMissing {
		query += `
  AND COALESCE(source_commit,'') = ''`
	}
	query += `
ORDER BY slug`
	rows, err := s.conn.Query(query)
	if err != nil {
		return result, ipc.Wrap(ipc.CodeDB, "读取技能来源失败", err)
	}
	type candidate struct {
		id, slug, source, url string
	}
	var list []candidate
	for rows.Next() {
		var item candidate
		if err := rows.Scan(&item.id, &item.slug, &item.source, &item.url); err != nil {
			rows.Close()
			return result, ipc.Wrap(ipc.CodeDB, "解析技能来源失败", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return result, ipc.Wrap(ipc.CodeDB, "遍历技能来源失败", err)
	}
	rows.Close()

	ctx := s.workContext()
	for _, item := range list {
		if s.quitting.Load() || ctx.Err() != nil {
			break
		}
		result.Total++
		ref := parseUpstreamURL(item.url)
		if ref.Site || ref.Repo == "" {
			result.Skipped = append(result.Skipped, item.slug)
			continue
		}
		commit, settled := probeUpstreamCommitContext(ctx, ref.Repo, ref.Path, "")
		if !settled {
			// 暂时问不到（限流/网络/5xx）：别写空 source_commit（那会被当成「已补齐」，
			// 以后再也补不上还会被反复重探），也别计 Updated；留到下次再试。
			result.Skipped = append(result.Skipped, item.slug)
			continue
		}
		if _, err := s.conn.Exec(
			"UPDATE skills SET source_repo = ?, source_path = ?, source_commit = ? WHERE id = ?",
			ref.Repo, ref.Path, commit, item.id,
		); err != nil {
			s.audit("market", item.slug, "", "回填上游信息失败: "+err.Error())
			result.Skipped = append(result.Skipped, item.slug)
			continue
		}
		result.Updated++
	}
	s.audit("market", "", "", fmt.Sprintf("回填上游信息 total=%d updated=%d skipped=%d",
		result.Total, result.Updated, len(result.Skipped)))
	return result, nil
}

// repoPathExists 判断仓库里是否还有这个目录，用于识别「上游已删除」。
func repoPathExists(repo, path, ref string) (bool, error) {
	// 空 repo/path 不拼 /repos//contents/... 这种非法 URL，直接判为不存在/参数错误。
	if strings.TrimSpace(repo) == "" || strings.TrimSpace(path) == "" {
		return false, fmt.Errorf("repo and path must not be empty")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	// 先走 Atom 流（不占 REST 额度）：200 = 目录还在，404 = 已删除。
	if entry, ok := fetchUpstreamAtom(context.Background(), client, repo, path, ref); ok {
		if entry.Missing {
			return false, errRepoGone
		}
		return true, nil
	}
	if apiGate.blocked(time.Now()) {
		return false, nil // 额度用尽：暂时问不到，不当成「已删除」
	}
	q := url.Values{}
	if strings.TrimSpace(ref) != "" {
		q.Set("ref", ref)
	}
	endpoint := githubAPIBase + "/repos/" + normalizeRepo(repo) + "/contents/" + strings.Trim(path, "/")
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	httpReq, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false, err
	}
	httpReq.Header.Set("Accept", "application/vnd.github+json")
	httpReq.Header.Set("User-Agent", "xin-skill-vault")
	resp, err := client.Do(httpReq)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	apiGate.observe(resp, time.Now())
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, errRepoGone
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return false, nil
	}
}
