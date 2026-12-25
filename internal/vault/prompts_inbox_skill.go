package vault

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"

	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
)

// 内置配套技能：提示词批量入库（F-01）。
//
// 这里只内置一份「教外部 AI 工具怎么往收件箱写文件」的 SKILL.md。
// 它不会自动装进技能库——装技能是用户的决定，不是启动副作用。
// 用户在提示词页的收件箱弹窗里点「安装配套技能」才会落盘。

//go:embed bootstrap/skills/xin-prompt-inbox/SKILL.md
var builtinPromptInboxSkill []byte

// builtinSkillSlug 是内置技能在技能库里的目录名，同时也是 frontmatter 的 name。
const builtinSkillSlug = "xin-prompt-inbox"

// BuiltinSkillStatusDTO 给界面判断「配套技能装了没有」。
type builtinSkillStatus struct {
	Slug      string `json:"slug"`
	Installed bool   `json:"installed"`
	Dir       string `json:"dir"`
}

// GetPromptInboxSkillStatus 报告配套技能是否已在技能库中。
// 只认技能库目录下同名条目——用 .disabled 也算装了（用户主动禁用了，不该再提示安装）。
func (s *Service) GetPromptInboxSkillStatus() (ipc.BuiltinSkillStatusDTO, error) {
	out := ipc.BuiltinSkillStatusDTO{Slug: builtinSkillSlug, Dir: s.paths.Skills}
	for _, root := range []string{s.paths.Skills, s.paths.DisabledSkills} {
		info, err := os.Stat(filepath.Join(root, builtinSkillSlug))
		if err == nil && info.IsDir() {
			out.Installed = true
			return out, nil
		}
	}
	return out, nil
}

// InstallPromptInboxSkill 把内置技能写进技能库，并立刻重建索引。
// 目录已存在时直接返回「已安装」，不覆盖用户可能改过的版本——
// 用户改过 SKILL.md 再被程序悄悄盖回去，是很讨厌的行为。
func (s *Service) InstallPromptInboxSkill() (ipc.BuiltinSkillStatusDTO, error) {
	status, err := s.GetPromptInboxSkillStatus()
	if err != nil {
		return status, err
	}
	if status.Installed {
		return status, nil
	}
	if len(builtinPromptInboxSkill) == 0 {
		return status, ipc.NewError(ipc.CodeNotFound, "内置技能资源缺失")
	}
	target := filepath.Join(s.paths.Skills, builtinSkillSlug)
	if err := os.MkdirAll(target, 0o700); err != nil {
		return status, ipc.Wrap(ipc.CodeIO, "创建技能目录失败", err)
	}
	if err := fsx.WriteFileAtomic(filepath.Join(target, "SKILL.md"), builtinPromptInboxSkill, 0o600); err != nil {
		return status, ipc.Wrap(ipc.CodeIO, "写入 SKILL.md 失败", err)
	}
	// 立刻扫描，让技能库页面不用等下次刷新就能看到。
	if _, err := s.ScanSkills(); err != nil {
		return status, ipc.Wrap(ipc.CodeIO, "技能已写入，但重建索引失败", err)
	}
	status.Installed = true
	return status, nil
}

// OpenPromptInboxDir 在文件管理器里打开收件箱；目录不存在时先建出来。
// 用户点「打开收件箱」通常是想往里丢文件，所以不存在就建，
// 不像 OpenPath 那样对不存在的目录报错。
func (s *Service) OpenPromptInboxDir() error {
	dir := s.PromptInboxDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ipc.Wrap(ipc.CodeIO, "创建收件箱目录失败", err)
	}
	return openInFileManager(dir)
}

// promptInboxDirDisplay 是给界面显示的路径（家目录前缀换成 ~）。
func (s *Service) promptInboxDirDisplay() string {
	dir := s.PromptInboxDir()
	home := s.paths.Home
	if home == "" {
		return dir
	}
	if strings.HasPrefix(dir, home) {
		return "~" + strings.TrimPrefix(dir, home)
	}
	return dir
}
