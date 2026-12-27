package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/cleanup"
	"xinskillvault/internal/errmsg"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/sessions"
	"xinskillvault/internal/trash"
)

// 会话模块只读会话、只清中间文件。两个 tab 共用同一套路径规则，
// 但删除只走系统回收站，且路径必须在规则声明的根之下。

// ListSessions 扫描本机所有已支持的会话来源。
func (s *Service) ListSessions() (ipc.SessionsReportDTO, error) {
	rep, err := sessions.Scan(sessions.Sources())
	if err != nil {
		return ipc.SessionsReportDTO{}, ipc.Wrap(ipc.CodeIO, "读取会话目录失败", err)
	}
	out := ipc.SessionsReportDTO{
		Sessions:    make([]ipc.SessionDTO, 0, len(rep.Sessions)),
		Missing:     rep.Missing,
		Unsupported: make([]ipc.SessionUnsupportedDTO, 0, len(rep.Unsupported)),
		Partial:     make([]ipc.SessionPartialDTO, 0, len(rep.Partial)),
		TotalSize:   rep.TotalSize,
	}
	for _, s := range rep.Unsupported {
		out.Unsupported = append(out.Unsupported, ipc.SessionUnsupportedDTO{
			ID:     s.ID,
			Label:  errmsg.Translate(s.Label),
			Reason: errmsg.Translate(s.Reason),
		})
	}
	for _, s := range rep.Partial {
		out.Partial = append(out.Partial, ipc.SessionPartialDTO{
			ID:    s.ID,
			Label: errmsg.Translate(s.Label),
			Note:  errmsg.Translate(s.Note),
		})
	}
	for _, it := range rep.Sessions {
		out.Sessions = append(out.Sessions, ipc.SessionDTO{
			ID:       it.ID,
			SourceID: it.SourceID,
			Source:   errmsg.Translate(it.Source),
			Project:  it.Project,
			Title:    it.Title,
			Path:     it.Path,
			Size:     it.Size,
			Updated:  rfc3339(it.Updated),
		})
	}
	return out, nil
}

// SearchSessions 在全部会话文件里做字面量搜索。
func (s *Service) SearchSessions(req ipc.SessionSearchRequest) (ipc.SessionSearchResultDTO, error) {
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return ipc.SessionSearchResultDTO{Hits: []ipc.SessionHitDTO{}}, nil
	}
	rep, err := sessions.Scan(sessions.Sources())
	if err != nil {
		return ipc.SessionSearchResultDTO{}, ipc.Wrap(ipc.CodeIO, "读取会话目录失败", err)
	}
	res := sessions.Search(rep.Sessions, query, req.Limit, 10*time.Second)
	out := ipc.SessionSearchResultDTO{
		Hits:      make([]ipc.SessionHitDTO, 0, len(res.Hits)),
		Files:     res.Files,
		Scanned:   res.Scanned,
		Truncated: res.Truncated,
		TookMS:    res.TookMS,
	}
	for _, h := range res.Hits {
		out.Hits = append(out.Hits, ipc.SessionHitDTO{
			SourceID: h.SourceID,
			Source:   h.Source,
			Project:  h.Project,
			Path:     h.Path,
			Line:     h.Line,
			Excerpt:  h.Excerpt,
			Updated:  rfc3339(h.Updated),
		})
	}
	return out, nil
}

// DeleteSessions 把选中的会话文件移入系统回收站。
func (s *Service) DeleteSessions(req ipc.SessionDeleteRequest) (ipc.CleanupResultDTO, error) {
	if len(req.Paths) == 0 {
		return ipc.CleanupResultDTO{Moved: []string{}, Failed: []ipc.CleanupFailureDTO{}, Skipped: []string{}}, nil
	}
	roots, err := sessionRoots()
	if err != nil {
		return ipc.CleanupResultDTO{}, ipc.Wrap(ipc.CodeIO, "无法确定会话目录", err)
	}
	for _, p := range req.Paths {
		if !underAnyRoot(p, roots, false) {
			return ipc.CleanupResultDTO{}, ipc.Wrap(ipc.CodeInvalidArg, "路径不在会话目录内："+p, nil)
		}
	}
	return s.moveToTrash(req.Paths)
}

// ScanCleanup 扫描全部清理规则。
func (s *Service) ScanCleanup() (ipc.CleanupReportDTO, error) {
	rep, err := cleanup.Scan(cleanup.Rules())
	if err != nil {
		return ipc.CleanupReportDTO{}, ipc.Wrap(ipc.CodeIO, "扫描清理项失败", err)
	}
	infos := cleanup.ScanInfo()
	out := ipc.CleanupReportDTO{
		Items:   make([]ipc.CleanupItemDTO, 0, len(rep.Items)),
		Infos:   make([]ipc.CleanupInfoDTO, 0, len(infos)),
		Reclaim: rep.Reclaim,
		Total:   rep.Total,
		Missing: rep.Missing,
	}
	for _, it := range infos {
		out.Infos = append(out.Infos, ipc.CleanupInfoDTO{
			Label:  errmsg.Translate(it.Label),
			Path:   it.Path,
			Size:   it.Size,
			Kind:   it.Kind,
			Reason: errmsg.Translate(it.Reason),
		})
	}
	for _, it := range rep.Items {
		out.Items = append(out.Items, ipc.CleanupItemDTO{
			RuleID:   it.RuleID,
			Label:    errmsg.Translate(it.Label),
			Category: string(it.Category),
			Path:     it.Path,
			Version:  it.Version,
			Size:     it.Size,
			Files:    it.Files,
			Modified: rfc3339(it.Modified),
			Keep:     it.Keep,
			Risk:     string(it.Risk),
			Evidence: errmsg.Translate(it.Evidence),
			Blocked:  it.Blocked,
		})
	}
	return out, nil
}

// RunCleanup 把选中的清理项移入系统回收站。清理包已经校验过路径
// 归属与保留策略，这里只负责转发。
func (s *Service) RunCleanup(req ipc.CleanupDeleteRequest) (ipc.CleanupResultDTO, error) {
	if len(req.Paths) == 0 {
		return ipc.CleanupResultDTO{Moved: []string{}, Failed: []ipc.CleanupFailureDTO{}}, nil
	}
	res, err := cleanup.Delete(cleanup.Rules(), req.Paths)
	if err != nil {
		// 请求不合法（不在清理范围 / 受保护 / 正在运行）按参数错误报；扫描等 I/O 失败按 IO 报。
		if errors.Is(err, cleanup.ErrInvalid) {
			return ipc.CleanupResultDTO{}, ipc.Wrap(ipc.CodeInvalidArg, err.Error(), err)
		}
		return ipc.CleanupResultDTO{}, ipc.Wrap(ipc.CodeIO, err.Error(), err)
	}
	return trashResult(res), nil
}

// RevealSessionPath 在文件管理器中显示一个会话文件或清理目录。
// 只接受落在会话来源或清理规则根之下的路径。
func (s *Service) RevealSessionPath(req ipc.RevealPathRequest) error {
	clean := filepath.Clean(req.Path)
	if !filepath.IsAbs(clean) {
		return ipc.Wrap(ipc.CodeInvalidArg, "需要绝对路径", nil)
	}
	sessionDirs, err := sessionRoots()
	if err != nil {
		return ipc.Wrap(ipc.CodeIO, "无法确定目录", err)
	}
	roots := append(sessionDirs, cleanupRoots()...)
	if !underAnyRoot(clean, roots, true) {
		return ipc.Wrap(ipc.CodeInvalidArg, "路径不在会话或清理目录内", nil)
	}
	info, statErr := os.Stat(clean)
	if statErr != nil {
		return ipc.Wrap(ipc.CodeNotFound, "路径不存在", statErr)
	}
	target := clean
	if !info.IsDir() {
		target = filepath.Dir(clean)
	}
	return openInFileManager(target)
}

// moveToTrash 把已校验的路径送进回收站并转成 DTO。
func (s *Service) moveToTrash(paths []string) (ipc.CleanupResultDTO, error) {
	res, err := trash.Move(paths)
	if err != nil {
		return ipc.CleanupResultDTO{}, ipc.Wrap(ipc.CodeIO, err.Error(), err)
	}
	return trashResult(res), nil
}

func trashResult(res trash.Result) ipc.CleanupResultDTO {
	out := ipc.CleanupResultDTO{
		Moved:   res.Moved,
		Failed:  make([]ipc.CleanupFailureDTO, 0, len(res.Failed)),
		Skipped: res.Skipped,
	}
	if out.Moved == nil {
		out.Moved = []string{}
	}
	if out.Skipped == nil {
		out.Skipped = []string{}
	}
	for _, f := range res.Failed {
		out.Failed = append(out.Failed, ipc.CleanupFailureDTO{Path: f.Path, Err: f.Err.Error()})
	}
	return out
}

// sessionRoots returns the absolute session directories.
func sessionRoots() ([]string, error) {
	srcs := sessions.Sources()
	out := make([]string, 0, len(srcs))
	for _, src := range srcs {
		root, err := fsx.ExpandHome(src.Root)
		if err != nil {
			return nil, err
		}
		out = append(out, root)
	}
	return out, nil
}

// cleanupRoots returns the absolute rule roots.
func cleanupRoots() []string {
	rules := cleanup.Rules()
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		root, err := fsx.ExpandHome(r.Root)
		if err != nil {
			continue
		}
		out = append(out, root)
	}
	return out
}

// underAnyRoot reports whether path sits below one of roots. When allowSelf
// is false the root itself is rejected, so a delete cannot wipe a whole
// session source directory.
func underAnyRoot(path string, roots []string, allowSelf bool) bool {
	clean := filepath.Clean(path)
	for _, r := range roots {
		rel, err := filepath.Rel(filepath.Clean(r), clean)
		if err != nil {
			continue
		}
		if rel == "." {
			if allowSelf {
				return true
			}
			continue
		}
		if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		return true
	}
	return false
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
