// Package vault 是技能库的主服务：路径、配置、数据库与列表查询。
//
// 注意：~/.xin/skills 是用户已有的技能资产，本服务在 v1 只读：
//   - 启动时只 stat，不创建、不写入
//   - 扫描只读 SKILL.md
//   - 删除/覆盖必须由用户显式操作，且只作用于库内技能
package vault

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/db"
	"xinskillvault/internal/filelock"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/version"
)

// Service 是注册到 Wails 的技能库服务。
type Service struct {
	paths    appdir.Paths
	cfg      config.Config
	conn     *sql.DB
	schema   int
	lock     *filelock.Lock
	quitting atomic.Bool
	// workerCtx 用于取消启动后的后台工作（回填、扫描预热等）。
	workerCtx    context.Context
	workerCancel context.CancelFunc
	// modalOpen 由前端上报，窗口关闭钩子据此先关弹窗而不是退出程序。
	modalOpen atomic.Bool

	lifecycleWG        sync.WaitGroup
	cfgMu              sync.Mutex
	startupActionTaken atomic.Bool

	marketMu       sync.Mutex
	marketAbout    map[string]marketAboutCacheEntry
	marketUpstream map[string]upstreamCommit

	// promptCache 按 mtime+大小缓存已解析的提示词文件，
	// 文件没变时直接用上次结果，避免每次列表都重新读取全文。
	promptMu    sync.Mutex
	promptCache map[string]promptCacheEntry
	// promptLibGen 是提示词库的版本号：任何写操作与一次成功的磁盘同步都会 +1，
	// 供 Prompt Lab 的语料缓存判断「还能不能复用上次那份列表」。
	promptLibGen atomic.Uint64

	marketBgAllowed bool
	marketBgMu      sync.Mutex
	marketBgCancel  context.CancelFunc
	marketBgWG      sync.WaitGroup
}

// NewService 创建技能库服务；初始化在 ServiceStartup 中完成。
func NewService() *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{workerCtx: ctx, workerCancel: cancel}
}

func (s *Service) workContext() context.Context {
	if s.workerCtx != nil {
		return s.workerCtx
	}
	return context.Background()
}

// beginOp 标记一个可能触碰文件或数据库的服务操作；ServiceShutdown 会等待其完成。
func (s *Service) beginOp() { s.lifecycleWG.Add(1) }

func (s *Service) endOp() { s.lifecycleWG.Done() }

// ServiceStartup 由 Wails 调用：建应用目录、读配置、开库、跑迁移。
func (s *Service) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	paths, err := appdir.Resolve()
	if err != nil {
		return err
	}
	if err := s.startupAt(paths); err != nil {
		return err
	}
	s.marketBgAllowed = true
	s.startMarketBackground(true)
	// 启用了提示词浮窗就把它拉起来。必须在这里调（s.paths 已就位）：main() 里 app.Run()
	// 之前调时 s.paths 还是零值，helperConfigFile() 会变成相对路径的 hud.json，读不到而静默跳过。
	s.StartHelperOnBoot()
	return nil
}

// startupAt 使用给定路径初始化，供测试与嵌入场景使用。
func (s *Service) startupAt(paths appdir.Paths) error {
	start := time.Now()
	if err := paths.EnsureAppDirs(); err != nil {
		return err
	}
	// 最底层删除函数的兜底清单：这三个目录及其内部内容都不允许被删。
	setRemovableGuard(paths.Home, paths.Skills, paths.AppDir)
	lock, err := filelock.LockPath(filepath.Join(paths.AppDir, "vault.lock"))
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "技能库正被另一个进程使用", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = lock.Close()
		}
	}()
	if err := applyPendingRestore(paths); err != nil {
		slog.Error("apply pending restore failed; keeping current data", "error", err)
	}
	cfg, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		// 配置损坏不应阻止启动：回退默认值并记一条日志。
		slog.Warn("load config failed; using defaults", "error", err)
		cfg = config.Default(paths.Prompts)
	}
	conn, err := db.Open(paths.DBFile)
	if err != nil {
		return err
	}
	if err := db.Migrate(conn); err != nil {
		conn.Close()
		return err
	}
	schema, err := db.SchemaVersion(conn)
	if err != nil {
		conn.Close()
		return err
	}

	s.paths = paths
	s.cfg = cfg
	s.conn = conn
	s.schema = schema
	s.lock = lock
	s.seedBootstrapCache()
	ok = true
	slog.Info("vault ready", "skills", paths.Skills, "appDir", paths.AppDir, "schema", schema,
		"took", time.Since(start).Round(time.Millisecond))
	s.startUpstreamBackfill()
	s.startAutoBackup()
	return nil
}

// upstreamBackfillWait 让回填等首屏稳定后再开始，且不与扫描抢网络。
var upstreamBackfillWait = 5 * time.Second

// startUpstreamBackfill 后台补齐已装技能的上游定位。
//
// 只处理缺 source_commit 的记录：升级到这个版本之前装的技能没有提交号，
// 不补的话它们在市场页永远显示「无法判断」。整个过程不阻塞启动。
func (s *Service) startUpstreamBackfill() {
	s.lifecycleWG.Add(1)
	go func() {
		defer s.lifecycleWG.Done()
		// 分片等待，关停时能立刻退出而不是先睡满整个延时。
		ctx := s.workContext()
		deadline := time.Now().Add(upstreamBackfillWait)
		for time.Now().Before(deadline) {
			if s.quitting.Load() || ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
		if s.quitting.Load() {
			return
		}
		if _, err := s.backfillMissingUpstream(); err != nil {
			slog.Warn("backfill upstream failed", "err", err)
		}
	}()
}

// ServiceShutdown 关闭数据库。
//
// 先标记 quitting，让启动后的后台回填在 200ms 分片内退出；
// 否则每次关停都要等满 upstreamBackfillWait（默认 5 秒），
// 测试套件会被几十个 Service 实例拖到超时。
func (s *Service) ServiceShutdown() error {
	s.quitting.Store(true)
	if s.workerCancel != nil {
		s.workerCancel()
	}
	s.stopMarketBackground()
	s.lifecycleWG.Wait()
	var firstErr error
	if s.conn != nil {
		firstErr = s.conn.Close()
		// 不把 conn 置 nil：列表类接口不经过 beginOp，可能正在并发读，
		// 置 nil 会让它们直接 nil pointer panic。Close 之后拿到的是
		// "database is closed" 错误，界面按普通失败处理即可。
	}
	if s.lock != nil {
		if err := s.lock.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		s.lock = nil
	}
	return firstErr
}

// Ping 让前端确认后端、路径与 schema 已就绪。
func (s *Service) Ping() ipc.PingResponse {
	res := ipc.PingResponse{
		OK:             s.conn != nil,
		Name:           version.AppName,
		Version:        version.AppVersion,
		SkillsRoot:     s.paths.Skills,
		AppDir:         s.paths.AppDir,
		SkillsExists:   s.paths.SkillsExists(),
		SkillsReadOnly: true,
		SchemaVersion:  s.schema,
	}
	if s.conn == nil {
		res.Error = "service not started"
	}
	return res
}

// GetLinkMode 返回当前 Windows 链接实现：junction / symlink。
func (s *Service) GetLinkMode() string {
	return linkModeOf(s.configSnapshot().LinkMode)
}

// SetLinkMode 保存链接方式。junction 不能跨盘符；symlink 需要系统授权。
func (s *Service) SetLinkMode(mode string) error {
	s.beginOp()
	defer s.endOp()
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if mode != "junction" && mode != "symlink" {
		return ipc.NewError(ipc.CodeInvalidArg, "未知的链接方式："+mode)
	}
	cfg := s.cfg
	cfg.LinkMode = mode
	if err := config.Save(s.paths.ConfigFile, cfg); err != nil {
		return ipc.Wrap(ipc.CodeIO, "保存链接方式失败", err)
	}
	s.cfg = cfg
	return nil
}

// ListSkills 从索引读取技能列表。v1 先支持搜索、状态、排序与分页。
func (s *Service) ListSkills(req ipc.ListSkillsRequest) ([]ipc.SkillDTO, error) {
	if s.conn == nil {
		return nil, ipc.NewError(ipc.CodeNotReady, "技能库还没初始化")
	}

	var (
		where []string
		args  []any
	)
	if q := strings.TrimSpace(req.Query); q != "" {
		where = append(where, "(s.name LIKE ? OR s.slug LIKE ? OR s.description LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	switch req.Status {
	case "", "all":
	case "enabled":
		where = append(where, "s.enabled = 1")
	case "disabled":
		where = append(where, "s.enabled = 0")
	case "distributed":
		where = append(where, "EXISTS (SELECT 1 FROM skill_agents sa WHERE sa.skill_id = s.id)")
	case "none":
		where = append(where, "NOT EXISTS (SELECT 1 FROM skill_agents sa WHERE sa.skill_id = s.id)")
	case "favorite":
		where = append(where, "EXISTS (SELECT 1 FROM skill_favorites sf WHERE sf.skill_id = s.id)")
	default:
		return nil, ipc.NewError(ipc.CodeInvalidArg, "未知的状态筛选："+req.Status)
	}

	order := "s.name COLLATE NOCASE"
	switch req.Sort {
	case "", "name":
	case "updated":
		order = "s.updated_at"
	case "size":
		order = "s.size_bytes"
	case "agents":
		order = "agent_count"
	default:
		return nil, ipc.NewError(ipc.CodeInvalidArg, "未知的排序字段："+req.Sort)
	}
	if req.Dir < 0 {
		order += " DESC"
	} else {
		order += " ASC"
	}

	limit := req.Limit
	noLimit := limit < 0
	if !noLimit {
		if limit == 0 {
			limit = 100
		}
		if limit > 500 {
			limit = 500
		}
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	// 标签与分发关系用相关子查询取，不 LEFT JOIN：
	// 两个一对多表 join 会先做笛卡尔积，再去重排序，白花三次临时 B-tree。
	query := `
SELECT s.id, s.slug, s.name, COALESCE(s.description,''), COALESCE(s.version,''),
       s.source, COALESCE(s.source_url,''), s.enabled, s.path, s.size_bytes, s.file_count,
       COALESCE(s.content_hash,''), COALESCE(s.created_at,''), COALESCE(s.updated_at,''),
       COALESCE(s.source_repo,''), COALESCE(s.source_path,''), COALESCE(s.source_commit,''),
       EXISTS(SELECT 1 FROM skill_notes sn WHERE sn.skill_id = s.id AND TRIM(sn.body) <> '') AS has_note,
       EXISTS(SELECT 1 FROM skill_favorites sf WHERE sf.skill_id = s.id) AS favorite,
       COALESCE(s.requires, '') AS requires_json,
       COALESCE((SELECT GROUP_CONCAT(tag) FROM skill_tags st WHERE st.skill_id = s.id), '') AS tags,
       COALESCE((SELECT GROUP_CONCAT(agent_id) FROM skill_agents sa WHERE sa.skill_id = s.id), '') AS agents,
       (SELECT COUNT(*) FROM skill_agents sa WHERE sa.skill_id = s.id) AS agent_count
FROM skills s`
	if len(where) > 0 {
		query += "\nWHERE " + strings.Join(where, " AND ")
	}
	query += "\nORDER BY " + order + "\nLIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "读取技能列表失败", err)
	}
	defer rows.Close()

	out := make([]ipc.SkillDTO, 0)
	for rows.Next() {
		var item ipc.SkillDTO
		var enabled int
		var hasNote int
		var favorite int
		var tags string
		var requiresJSON string
		var agents string
		var agentCount int
		if err := rows.Scan(
			&item.ID, &item.Slug, &item.Name, &item.Description, &item.Version,
			&item.Source, &item.SourceURL, &enabled, &item.Path, &item.SizeBytes, &item.FileCount,
			&item.ContentHash, &item.CreatedAt, &item.UpdatedAt,
			&item.SourceRepo, &item.SourcePath, &item.SourceCommit,
			&hasNote, &favorite, &requiresJSON, &tags, &agents, &agentCount,
		); err != nil {
			return nil, ipc.Wrap(ipc.CodeDB, "解析技能行失败", err)
		}
		if requiresJSON != "" && requiresJSON != "null" {
			_ = json.Unmarshal([]byte(requiresJSON), &item.Requires)
		}
		item.Enabled = enabled == 1
		item.Note = hasNote == 1
		item.Favorite = favorite == 1
		if agents != "" {
			item.Agents = strings.Split(agents, ",")
		} else {
			item.Agents = []string{}
		}
		if tags != "" {
			item.Tags = strings.Split(tags, ",")
		} else {
			item.Tags = []string{}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, ipc.Wrap(ipc.CodeDB, "遍历技能列表失败", err)
	}
	s.markMissingRequires(out)
	return out, nil
}

// markMissingRequires 标出依赖里当前不在技能库中的 slug。
//
// 单独查一次全量 slug：当前页可能不含被依赖的技能，按页判断会误报。
func (s *Service) markMissingRequires(items []ipc.SkillDTO) {
	needed := map[string]bool{}
	for _, item := range items {
		for _, slug := range item.Requires {
			needed[slug] = true
		}
	}
	if len(needed) == 0 {
		return
	}
	known := map[string]bool{}
	rows, err := s.conn.Query("SELECT slug FROM skills")
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err == nil {
			known[slug] = true
		}
	}
	if err := rows.Err(); err != nil {
		// 只拿到半张 slug 表时会把它误报成「缺失依赖」，宁可什么都标。
		slog.Warn("skill slug index incomplete", "error", err)
		return
	}
	for i := range items {
		for _, slug := range items[i].Requires {
			if !known[slug] {
				items[i].MissingRequires = append(items[i].MissingRequires, slug)
			}
		}
	}
}
