// Package ipc 定义前后端契约：DTO、错误码、事件名。
// 前端只依赖这些结构，不直接接触 model。
package ipc

import (
	"errors"
	"fmt"

	"xinskillvault/internal/errmsg"
)

// 稳定错误码（前端按 code 分支，不解析 message）。
const (
	CodeInvalidArg  = "E_INVALID_ARG"
	CodeNotFound    = "E_NOT_FOUND"
	CodeConflict    = "E_CONFLICT"
	CodePermission  = "E_PERMISSION"
	CodeIO          = "E_IO"
	CodeParse       = "E_PARSE"
	CodeZipUnsafe   = "E_ZIP_UNSAFE"
	CodeDownload    = "E_DOWNLOAD"
	CodeDB          = "E_DB"
	CodeNotReady    = "E_NOT_READY"
	CodeUnsupported = "E_UNSUPPORTED"
)

// AppError 是跨 IPC 的错误载荷。
type AppError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *AppError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Detail)
}

// NewError 构造一个 AppError。
func NewError(code, message string) *AppError {
	return &AppError{Code: code, Message: errmsg.Translate(message)}
}

// Wrap 把底层错误包成稳定错误码。
func Wrap(code, message string, err error) *AppError {
	if err == nil {
		return NewError(code, message)
	}
	return &AppError{Code: code, Message: errmsg.Translate(message), Detail: errmsg.Translate(err.Error())}
}

// AsAppError 尽量从 error 中取出 AppError。
func AsAppError(err error) *AppError {
	var target *AppError
	if errors.As(err, &target) {
		return target
	}
	return Wrap(CodeIO, "操作失败", err)
}

// PingResponse 用于前端确认后端与路径已就绪。
type PingResponse struct {
	OK             bool   `json:"ok"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	SkillsRoot     string `json:"skillsRoot"`
	AppDir         string `json:"appDir"`
	SkillsExists   bool   `json:"skillsExists"`
	SkillsReadOnly bool   `json:"skillsReadOnly"`
	SchemaVersion  int    `json:"schemaVersion"`
	Error          string `json:"error,omitempty"`
}

// ListSkillsRequest 是技能库列表的查询条件。
type ListSkillsRequest struct {
	Query  string `json:"query"`
	Status string `json:"status"` // all / enabled / disabled / distributed / none
	Sort   string `json:"sort"`   // name / updated / size / agents
	Dir    int    `json:"dir"`    // 1 / -1
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"` // 默认 100，上限 500；-1 表示不分页
}

// SkillDTO 是给前端的技能视图。
type SkillDTO struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	Enabled     bool   `json:"enabled"`
	Note        bool   `json:"note"` // 是否存在非空备注
	Favorite    bool   `json:"favorite"`
	Path        string `json:"path"`
	SizeBytes   int64  `json:"sizeBytes"`
	FileCount   int    `json:"fileCount"`
	ContentHash string `json:"contentHash,omitempty"`
	// 上游定位信息：仓库、目录与安装时的提交，用于判断是否有更新。
	SourceRepo   string   `json:"sourceRepo,omitempty"`
	SourcePath   string   `json:"sourcePath,omitempty"`
	SourceCommit string   `json:"sourceCommit,omitempty"`
	Agents       []string `json:"agents"`
	Tags         []string `json:"tags"`
	CreatedAt    string   `json:"createdAt,omitempty"`
	UpdatedAt    string   `json:"updatedAt,omitempty"`
	// Requires 是 frontmatter 里声明的依赖技能 slug。
	Requires []string `json:"requires,omitempty"`
	// MissingRequires 是 Requires 里当前不在技能库中的那些，供界面提示。
	MissingRequires []string `json:"missingRequires,omitempty"`
}

// SetSkillFavoriteRequest 收藏或取消收藏一个技能。
type SetSkillFavoriteRequest struct {
	SkillID  string `json:"skillId"`
	Favorite bool   `json:"favorite"`
}

// ScanError 是单个技能目录的扫描错误；扫描继续处理其余目录。
type ScanError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// ScanResult 汇总一次技能库扫描。
type ScanResult struct {
	Total   int         `json:"total"`
	Added   int         `json:"added"`
	Updated int         `json:"updated"`
	Removed int         `json:"removed"`
	Errors  []ScanError `json:"errors"`
}

// PathStatus 是 Agent 目录探测结果。
type PathStatus struct {
	Path      string `json:"path"`
	Resolved  string `json:"resolved"`
	Exists    bool   `json:"exists"`
	IsDir     bool   `json:"isDir"`
	Writable  bool   `json:"writable"`
	Installed bool   `json:"installed"`
	Residual  bool   `json:"residual,omitempty"`
}

// DistributeTarget 是一个分发目标：Agent 的技能目录。
type DistributeTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind,omitempty"` // agent / project / dir；dir 不写入 Agent 关系表
}

// DistributeRequest 把一个或多个已入库技能挂到目标目录。
type DistributeRequest struct {
	SkillIDs  []string           `json:"skillIds"`
	Targets   []DistributeTarget `json:"targets"`
	Mode      string             `json:"mode"`      // link / copy
	LinkMode  string             `json:"linkMode"`  // junction / symlink
	Overwrite bool               `json:"overwrite"` // 已分发目标：确认覆盖/更新
}

// DistributeResult 汇总一次分发。
type DistributeResult struct {
	Distributed int         `json:"distributed"`
	Skipped     int         `json:"skipped"`
	Fallback    int         `json:"fallback"` // 链接失败后改为复制的数量
	Errors      []ScanError `json:"errors"`
}

// RemoveDistributionRequest 从某个 Agent 目录移除一组技能。
type RemoveDistributionRequest struct {
	SkillIDs []string `json:"skillIds"`
	AgentID  string   `json:"agentId"`
}

// RemoveDistributionResult 汇总一次移除分发。
type RemoveDistributionResult struct {
	Removed int         `json:"removed"`
	Errors  []ScanError `json:"errors"`
}

// AppConfigDTO 是设置页读写的应用配置。
type AppConfigDTO struct {
	PromptRoot           string   `json:"promptRoot"`
	Language             string   `json:"language"`
	StartupBehavior      string   `json:"startupBehavior"`
	CloseBehavior        string   `json:"closeBehavior"`
	AutoCheckUpdate      bool     `json:"autoCheckUpdate"`
	Theme                string   `json:"theme"`
	FontSize             int      `json:"fontSize"`
	Density              string   `json:"density"`
	Motion               bool     `json:"motion"`
	LinkMode             string   `json:"linkMode"`
	DistributeMode       string   `json:"distributeMode"`
	ConflictBehavior     string   `json:"conflictBehavior"`
	DriftBehavior        string   `json:"driftBehavior"`
	IgnoreRules          string   `json:"ignoreRules"`
	BatchAbort           bool     `json:"batchAbort"`
	MarketAutoRefresh    bool     `json:"marketAutoRefresh"`
	MarketRefreshMinutes int      `json:"marketRefreshMinutes"`
	BackupDir            string   `json:"backupDir,omitempty"`
	BackupKeep           int      `json:"backupKeep,omitempty"`
	AutoBackupDaily      bool     `json:"autoBackupDaily"`
	LogRetentionDays     int      `json:"logRetentionDays"`
	TrashRetentionDays   int      `json:"trashRetentionDays"`
	AgentImportMode      string   `json:"agentImportMode,omitempty"`
	DialogMode           string   `json:"dialogMode"` // modal / backdrop
	RecommendURL         string   `json:"recommendUrl,omitempty"`
	PromptTipsURL        string   `json:"promptTipsUrl,omitempty"`
	DisableRecommend     bool     `json:"disableRecommend"`
	DisablePromptTips    bool     `json:"disablePromptTips"`
	MCPAllowWrite        bool     `json:"mcpAllowWrite"`
	UpdateRepo           string   `json:"updateRepo,omitempty"`
	UpdateMirrors        []string `json:"updateMirrors,omitempty"`
	UpdateManifests      []string `json:"updateManifests,omitempty"`
}

// HelperConfigDTO 是「设置 → 浮动栏」读写的 xin-helper 配置（~/.xin-skill-vault/hud.json）。
type HelperConfigDTO struct {
	Enabled             bool    `json:"enabled"`
	Edge                string  `json:"edge"`
	Y                   float64 `json:"y"`
	DefaultExpanded     bool    `json:"defaultExpanded"`
	HoverExpand         bool    `json:"hoverExpand"`
	ToggleHotkey        string  `json:"toggleHotkey"`
	CollectHotkey       string  `json:"collectHotkey"`
	CollectCategoryMode string  `json:"collectCategoryMode"`
	FixedCategory       string  `json:"fixedCategory"`
	WordHandle          bool    `json:"wordHandle"`
	RestoreClipboard    bool    `json:"restoreClipboard"`
	AutoStart           bool    `json:"autoStart"`
	LastCollectCategory string  `json:"lastCollectCategory,omitempty"`
}

// HelperStatusDTO 是 xin-helper 运行期写下的状态（~/.xin-skill-vault/hud-status.json）。
//
// 它与 hud.json 分开：状态由浮窗自己刷新，主程序只读，不用抢着改配置。
type HelperStatusDTO struct {
	// HotkeyError 是热键注册失败的原因；空表示热键可用。
	HotkeyError string `json:"hotkeyError"`
	// Hidden 浮窗是否被藏起来了（进程在跑但图标不显示）。
	Hidden bool `json:"hidden"`
}

// LogClientErrorRequest 记录前端未捕获错误；由主进程写入 error.log。
type LogClientErrorRequest struct {
	Message string `json:"message"`
	Stack   string `json:"stack,omitempty"`
	Source  string `json:"source,omitempty"`
}

// LogClientEventRequest 记录前端关键阶段的诊断日志；由主进程写入 app 日志。
// Level 仅接受 "info" / "warn"，其余按 info 处理；不用于上报错误堆栈。
type LogClientEventRequest struct {
	Level   string `json:"level,omitempty"`
	Scope   string `json:"scope"`
	Message string `json:"message"`
}

// ClearLogsRequest 清除应用日志；IncludeErrors 为 true 时同时删除 error.log。
type ClearLogsRequest struct {
	IncludeErrors bool `json:"includeErrors"`
}

// ClearLogsResult 汇总日志清理结果。
type ClearLogsResult struct {
	Removed int      `json:"removed"`
	Failed  []string `json:"failed,omitempty"`
}

// MarketSourceDTO 是设置页可编辑的市场源。
type MarketSourceDTO struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Kind     string `json:"kind"`
	Enabled  bool   `json:"enabled"`
	Priority int    `json:"priority"`
	LastSync string `json:"lastSync,omitempty"`
}

// MarketListRequest 拉取一个静态市场索引。
type MarketListRequest struct {
	SourceURL string `json:"sourceUrl"`
	Query     string `json:"query"`
	Limit     int    `json:"limit"`
	Refresh   bool   `json:"refresh"`
}

// MarketItemDTO 是市场列表的一行。
type MarketItemDTO struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	Source      string `json:"source"`
	Repo        string `json:"repo,omitempty"`
	Site        bool   `json:"site,omitempty"`
	Icon        string `json:"icon"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	Installs    int    `json:"installs"`
	// Stars 来自详情缓存；列表接口本身不返回该字段。
	Stars    int      `json:"stars,omitempty"`
	Official bool     `json:"official,omitempty"`
	Tags     []string `json:"tags"`
}

// MarketDetailRequest 批量读取 skills.sh 技能详情。
type MarketDetailRequest struct {
	URLs []string `json:"urls"`
}

// MarketDetailDTO 是 skills.sh 详情页提取出的简介、安装量和 GitHub Stars。
type MarketDetailDTO struct {
	URL         string `json:"url"`
	Description string `json:"description"`
	Installs    int    `json:"installs"`
	Stars       int    `json:"stars"`
}

// MarketDetailResult 汇总一次详情读取。
type MarketDetailResult struct {
	Items []MarketDetailDTO `json:"items"`
}

// MarketUpdateRequest 询问哪些技能在上游有更新。
//
// 判定不用版本号：skills.sh 的列表与详情页都不带版本字段，
// 但 GitHub 能给出「最后一次改动这个目录的提交」。
type MarketUpdateRequest struct {
	Repos []MarketUpdateRepo `json:"repos"`
	// Force 为 true 时忽略本地缓存的有效期，强制重新查 GitHub（用户手动点「检查更新」时用）。
	Force bool `json:"force,omitempty"`
}

// MarketUpdateRepo 是一条待检查的技能。
type MarketUpdateRepo struct {
	Slug string `json:"slug"`
	Repo string `json:"repo"`
	// Path 是技能在仓库里的目录，GitHub 按它只查这一个目录的历史。
	Path string `json:"path,omitempty"`
	// Ref 是分支或 tag，留空表示默认分支。
	Ref string `json:"ref,omitempty"`
	// Commit 是安装时记录的提交 SHA，与上游不同即为有更新。
	Commit string `json:"commit,omitempty"`
}

// MarketUpdateDTO 是单个技能的检查结果。
type MarketUpdateDTO struct {
	Slug string `json:"slug"`
	Repo string `json:"repo"`
	// Commit 是上游该目录当前的提交 SHA。
	Commit string `json:"commit,omitempty"`
	Date   string `json:"date,omitempty"`
	// Message 是这次提交说明的第一行。
	Message     string `json:"message,omitempty"`
	URL         string `json:"url,omitempty"`
	HasUpdate   bool   `json:"hasUpdate"`
	Unavailable bool   `json:"unavailable,omitempty"` // 仓库或目录查不到
}

// MarketUpdateResult 汇总一次更新检查。
type MarketUpdateResult struct {
	Items []MarketUpdateDTO `json:"items"`
}

// BackfillUpstreamResult 汇总一次上游信息回填。
type BackfillUpstreamResult struct {
	// Total 是检查过的技能数，Updated 是补齐了的，Skipped 是推不出上游的。
	Total   int      `json:"total"`
	Updated int      `json:"updated"`
	Skipped []string `json:"skipped"`
}

// MarketListResult 汇总一次市场拉取。
type MarketListResult struct {
	Items     []MarketItemDTO `json:"items"`
	Source    string          `json:"source"`
	Cached    bool            `json:"cached"`
	Stale     bool            `json:"stale"`
	FetchedAt string          `json:"fetchedAt"`
	Error     string          `json:"error,omitempty"`
}

// InstallArchiveRequest 从本地 ZIP 安装技能；市场下载先落到临时文件再调用。
type InstallArchiveRequest struct {
	ArchivePath string `json:"archivePath"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	SourceURL   string `json:"sourceUrl"`
	Source      string `json:"source"` // market / import / manual
	Update      bool   `json:"update"`
	// Resolve 处理同名冲突的方式：overwrite 覆盖库里的同名技能（旧版进回收站），
	// suffix 并存到带来源后缀的目录。留空表示遇到冲突就报错，由前端询问用户。
	Resolve string `json:"resolve,omitempty"`
}

// InstallURLRequest 从 HTTP(S) 下载 ZIP 并安装；市场源最终都走这里。
type InstallURLRequest struct {
	URL       string `json:"url"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	SourceURL string `json:"sourceUrl"`
	Update    bool   `json:"update"`
	// Resolve 同名冲突的处理方式，含义同 InstallArchiveRequest.Resolve。
	Resolve string `json:"resolve,omitempty"`
}

// InstallResult 汇总一次安装。
type InstallResult struct {
	SkillID string `json:"skillId"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Backup  string `json:"backup,omitempty"`
}

// UninstallResult 汇总一次卸载。
type UninstallResult struct {
	Removed int         `json:"removed"`
	Errors  []ScanError `json:"errors"`
	// RemovedLinks 记录因删除技能而一并清理的 Agent 快捷方式，用于界面回显。
	RemovedLinks []string `json:"removedLinks,omitempty"`
}

// ProjectSkillDTO 是项目里的一条技能关系。
type ProjectSkillDTO struct {
	SkillID string   `json:"skillId"`
	Mode    string   `json:"mode"` // link / copy
	Agents  []string `json:"agents"`
}

// ProjectDTO 是项目页需要的完整项目。
type ProjectDTO struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Path      string            `json:"path"`
	Agents    []string          `json:"agents"`
	Skills    []ProjectSkillDTO `json:"skills"`
	CreatedAt string            `json:"createdAt"`
}

// CreateProjectRequest 创建项目。
type CreateProjectRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// UpdateProjectRequest 修改项目名称或路径。
type UpdateProjectRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// ProjectDistributeRequest 把项目技能写入项目内所有 Agent 目录。
type ProjectDistributeRequest struct {
	ProjectID string            `json:"projectId"`
	SkillIDs  []string          `json:"skillIds"`
	Mode      string            `json:"mode"`
	Modes     map[string]string `json:"modes,omitempty"` // 每个技能单独的 link / copy
}

// ProjectRemoveRequest 移除项目内某个技能的分发。
type ProjectRemoveRequest struct {
	ProjectID string   `json:"projectId"`
	SkillIDs  []string `json:"skillIds"`
	AgentID   string   `json:"agentId,omitempty"` // 只移除这个 Agent 的分发；空表示全部
}

// PromptVersionDTO 是提示词的一次历史版本。
type PromptVersionDTO struct {
	Tag      string   `json:"tag"`
	At       string   `json:"at"`
	File     string   `json:"file,omitempty"`
	Hash     string   `json:"hash,omitempty"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Body     string   `json:"body"`
	Tags     []string `json:"tags"`
	Note     string   `json:"note,omitempty"`
	// Pinned 标记这个版本是提示词的置顶版本：卡片默认展示它，列表里排最前。
	Pinned bool `json:"pinned,omitempty"`
}

// PinPromptVersionRequest 设置或取消某个版本的置顶。
type PinPromptVersionRequest struct {
	PromptID string `json:"promptId"`
	Tag      string `json:"tag"`
	Pinned   bool   `json:"pinned"`
}

// PinPromptRequest 设置或取消提示词卡片的置顶。
type PinPromptRequest struct {
	ID     string `json:"id"`
	Pinned bool   `json:"pinned"`
}

// PromptDTO 是提示词页需要的完整记录。
type PromptDTO struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Body     string   `json:"body"`
	Tags     []string `json:"tags"`
	Version  int      `json:"version"`
	// FilePath 是当前版本在磁盘上的位置；文件是唯一数据源。
	FilePath  string             `json:"filePath,omitempty"`
	CreatedAt string             `json:"createdAt"`
	UpdatedAt string             `json:"updatedAt"`
	Versions  []PromptVersionDTO `json:"versions"`
	// Pinned 标记这条提示词在卡片列表里置顶；可以多条同时置顶，按 PinnedAt 倒序排列。
	Pinned   bool   `json:"pinned,omitempty"`
	PinnedAt string `json:"pinnedAt,omitempty"`
	// Score / Level 是 Prompt Lab 的体检结论（列表页分数徽章用），随列表一起下发，
	// 省掉前端再调一次 ListPromptScores 引起的第二次全量列表。
	Score int    `json:"score"`
	Level string `json:"level"`
}

// DeletePromptVersionRequest 删除提示词的一个历史版本。
type DeletePromptVersionRequest struct {
	PromptID string `json:"promptId"`
	Tag      string `json:"tag"`
}

// CreatePromptRequest 新建提示词。
type CreatePromptRequest struct {
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Body     string   `json:"body"`
	Tags     []string `json:"tags"`
}

// PromptTipDTO 是技巧清单里的一条提示词。
type PromptTipDTO struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Summary   string `json:"summary,omitempty"`
	Content   string `json:"content"`
	Source    string `json:"source,omitempty"`
	Preview   string `json:"preview,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	// AddedID 非空表示「我的」里已有同源条目，值为该提示词 ID。
	AddedID string `json:"addedId,omitempty"`
}

// PromptTipFeedDTO 是技巧清单及其缓存状态。
type PromptTipFeedDTO struct {
	SchemaVersion int            `json:"schemaVersion"`
	UpdatedAt     string         `json:"updatedAt"`
	Tips          []PromptTipDTO `json:"tips"`
	FetchedAt     string         `json:"fetchedAt,omitempty"`
	FromCache     bool           `json:"fromCache"`
	Stale         bool           `json:"stale"`
	Error         string         `json:"error,omitempty"`
}

// AddPromptTipRequest 把一条技巧加进「我的提示词」。
type AddPromptTipRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	// Category 为目标分类；库里没有会自动创建。
	Category string `json:"category"`
	// SourceTipID 是清单里的条目 ID，用于标记「已加入」。
	SourceTipID string `json:"sourceTipId"`
}

// UpdatePromptRequest 保存提示词。
//
// 默认覆盖 Tag 指向的版本（留空时取最新版本）；NewVersion 为 true 时才新增版本。
type UpdatePromptRequest struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Category string   `json:"category"`
	Body     string   `json:"body"`
	Tags     []string `json:"tags"`
	Note     string   `json:"note"`
	// Tag 是要覆盖的版本号，如 "v2"；留空时取最新版本。
	Tag string `json:"tag,omitempty"`
	// NewVersion 为 true 时生成新版本，否则覆盖 Tag 指向的版本。
	NewVersion bool `json:"newVersion,omitempty"`
}

// TrashStats 描述回收站当前占用。
type TrashStats struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

// UpdateInfo 是一次版本检查的结果。
type UpdateInfo struct {
	Current     string `json:"current"`
	Source      string `json:"source,omitempty"`
	Latest      string `json:"latest,omitempty"`
	HasUpdate   bool   `json:"hasUpdate"`
	URL         string `json:"url,omitempty"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	AssetName   string `json:"assetName,omitempty"`
	AssetSize   int64  `json:"assetSize,omitempty"`
	ChecksumURL string `json:"checksumUrl,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	CanInstall  bool   `json:"canInstall"`
	Notes       string `json:"notes,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	CheckedAt   string `json:"checkedAt"`
}

// DownloadUpdateRequest 指定更新包地址与建议文件名。
type DownloadUpdateRequest struct {
	URL         string `json:"url"`
	Name        string `json:"name,omitempty"`
	ChecksumURL string `json:"checksumUrl,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// UpdateProgress 是更新下载进度，通过 update:progress 事件推送。
type UpdateProgress struct {
	Phase      string  `json:"phase"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
	Speed      int64   `json:"speed"`
}

// DownloadedUpdate 是下载完成的本地安装包。
type DownloadedUpdate struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// RecommendSkillDTO 是推荐列表里的一条精选技能。
type RecommendSkillDTO struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Category    string   `json:"category,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	Note        string   `json:"note,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	Tags        []string `json:"tags"`
	URL         string   `json:"url,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Version     string   `json:"version,omitempty"`
	Author      string   `json:"author,omitempty"`
	Repo        string   `json:"repo,omitempty"`
	Stars       int      `json:"stars,omitempty"`
	Downloads   int      `json:"downloads,omitempty"`
	InstallURL  string   `json:"installUrl,omitempty"`
	CreatedAt   string   `json:"createdAt,omitempty"` // 清单里的上架日期，排序用；缺失时为空
	UpdatedAt   string   `json:"updatedAt,omitempty"`
	InstalledID string   `json:"installedId,omitempty"`
}

// RecommendFeedDTO 是推荐清单及其缓存状态。
type RecommendFeedDTO struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Version       string              `json:"version"`
	UpdatedAt     string              `json:"updatedAt"`
	Title         string              `json:"title,omitempty"`
	Description   string              `json:"description,omitempty"`
	Skills        []RecommendSkillDTO `json:"skills"`
	FetchedAt     string              `json:"fetchedAt,omitempty"`
	FromCache     bool                `json:"fromCache"`
	Stale         bool                `json:"stale"`
	Error         string              `json:"error,omitempty"`
}

// 事件名：写操作成功后发，前端按 scope 失效缓存。
const ()
