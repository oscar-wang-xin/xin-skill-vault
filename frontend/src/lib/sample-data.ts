import { PROMPT_ROOT } from "@/lib/paths";

/* UI 开发用的示例数据；接入后端后由 service 返回真实数据。 */
import type { Agent, Finding, MarketItem, Project, Skill, SkillGroup, TagMeta } from "./types";

/** 发现记录的展示态：新增 / 未入库 / 未分发 / 已忽略。 */
export interface FindingRow extends Omit<Finding, "status"> {
  status: "new" | "changed" | "missing" | "unmanaged" | "orphan" | "source-moved" | "ignored" | "same";
}

export interface PromptVersion {
  tag: string;
  at: string;
  title: string;
  category: string;
  tags: string[];
  body: string;
  note?: string;
  /** 置顶版本：提示词卡片的默认展示内容，也排在版本列表最前。 */
  pinned?: boolean;
}

export interface PromptRecord {
  id: string;
  title: string;
  category: string;
  /** 卡片在列表里置顶；可以多条同时置顶，按 pinnedAt 倒序排在列表最前。 */
  pinned?: boolean;
  pinnedAt?: string;
  created: string;
  /** 种子数据有，编辑器新建的记录不写正文（正文只存在 versions[0].body） */
  body?: string;
  tags: string[];
  updated: string;
  versions: PromptVersion[];
  /** Prompt Lab 体检分数（随 ListPrompts 的 DTO 一起下发；种子数据没有）。 */
  score?: number;
  level?: string;
}

export interface PromptCategory {
  name: string;
  parent: string;
  path: string;
  order: number;
}

export interface ThemeMeta {
  id: string;
  name: string;
  colors: string[];
}

export const D = (() => {
  const agents = [
    { id: 'claude-code', name: 'Claude Code', short: 'CC', icon: 'claudecode', color: '#D97757', path: '~/.claude/skills', detected: true, writable: true, count: 24, mode: 'symlink' },
    { id: 'codex', name: 'Codex CLI', short: 'CX', icon: 'codex', color: '#111827', path: '~/.codex/skills', detected: true, writable: true, count: 12, mode: 'symlink' },
    { id: 'opencode', name: 'OpenCode', short: 'OC', icon: 'opencode', color: '#0EA5E9', path: '~/.config/opencode/skills', detected: true, writable: true, count: 8, mode: 'symlink' },
    { id: 'workbuddy', name: 'WorkBuddy', short: 'WB', icon: '🛠️', color: '#7C3AED', path: '~/.workbuddy/skills', detected: true, writable: true, count: 6, mode: 'copy' },
    { id: 'dsh', name: 'DeepSeek Harness', short: 'DS', icon: 'deepseek', color: '#2563EB', path: '~/.dsh/skills', detected: true, writable: true, count: 4, mode: 'symlink' },
    { id: 'alma', name: 'Alma', short: 'AL', icon: '🌿', color: '#0E9F74', path: '~/.config/alma/skills', detected: true, writable: true, count: 15, mode: 'symlink' },
    { id: 'agents', name: 'Universal', short: 'UN', icon: '🌐', color: '#475569', path: '~/.agents/skills', detected: true, writable: true, count: 27, mode: 'symlink' },
    { id: 'codebuddy', name: 'CodeBuddy', short: 'CB', icon: '🤝', color: '#F0610A', path: '~/.codebuddy/skills', detected: true, writable: true, count: 3, mode: 'copy' },
    { id: 'cherry', name: 'Cherry Studio', short: 'CH', icon: '🍒', color: '#DB2777', path: '%APPDATA%/CherryStudio/Data/Skills', detected: true, writable: true, count: 2, mode: 'copy', version: '1.9.12' },
  ];

  const tags = {
    design: { name: 'design', color: '#7C3AED' },
    frontend: { name: 'frontend', color: '#2563EB' },
    writing: { name: 'writing', color: '#F0610A' },
    office: { name: 'office', color: '#0E9F74' },
    data: { name: 'data', color: '#0891B2' },
    meta: { name: 'meta', color: '#64748B' },
    image: { name: 'image', color: '#DB2777' },
    devops: { name: 'devops', color: '#B45309' },
  };

  const skills = [
    {
      id: 'sk_uiux', slug: 'ui-ux-pro-max', name: 'UI/UX Pro Max', icon: '🎨',
      desc: '界面设计、交互审查与设计系统生成的完整工作流',
      tags: ['design', 'frontend'], version: '2.4.1', source: 'market', sourceLabel: 'skills.sh',
      author: 'vercel-labs', license: 'MIT', updated: '2 小时前', updatedAt: 2,
      size: '184 KB', files: 12, hash: '9f2c41ab', enabled: true, agents: ['claude-code', 'codex', 'agents', 'alma'],
      origin: 'https://www.skills.sh/vercel-labs/ui-ux-pro-max',
      group: '前端设计', note: true,
    },
    {
      id: 'sk_infographic', slug: 'baoyu-infographic', name: '信息图生成', icon: '📊',
      desc: '把长文与数据转成结构清晰的信息图、长图与海报',
      tags: ['design', 'image'], version: '1.8.0', source: 'github', sourceLabel: 'GitHub',
      author: 'baoyu', license: 'MIT', updated: '昨天', updatedAt: 26,
      size: '92 KB', files: 8, hash: '1ac770de', enabled: true, agents: ['claude-code', 'agents'],
      group: '前端设计', note: false,
    },
    {
      id: 'sk_frontend', slug: 'frontend-design', name: '前端设计规范', icon: '🧩',
      desc: '生产级前端视觉实现：排版、间距、动效与响应式约束',
      tags: ['frontend', 'design'], version: '3.1.2', source: 'market', sourceLabel: 'skills.sh',
      author: 'anthropic', license: 'MIT', updated: '3 天前', updatedAt: 72,
      size: '61 KB', files: 6, hash: '77bd2c90', enabled: true, agents: ['claude-code', 'codex', 'opencode', 'alma'],
      group: '前端设计', note: true,
    },
    {
      id: 'sk_docx', slug: 'docx', name: 'Word 文档', icon: '📄',
      desc: '读取、生成与修订 .docx，保留样式与批注',
      tags: ['office'], version: '1.4.0', source: 'scan', sourceLabel: '扫描导入',
      author: 'anthropic', license: 'Proprietary', updated: '5 天前', updatedAt: 120,
      size: '44 KB', files: 5, hash: '3c8e11f2', enabled: true, agents: ['claude-code', 'agents', 'dsh'],
      group: '文档办公', note: false,
    },
    {
      id: 'sk_xlsx', slug: 'xlsx', name: 'Excel 表格', icon: '📈',
      desc: '公式、透视表与图表操作，支持大文件分块读取',
      tags: ['office', 'data'], version: '1.3.2', source: 'scan', sourceLabel: '扫描导入',
      author: 'anthropic', license: 'Proprietary', updated: '5 天前', updatedAt: 120,
      size: '38 KB', files: 4, hash: 'b02d9a71', enabled: true, agents: ['claude-code', 'agents'],
      group: '文档办公', note: false,
    },
    {
      id: 'sk_pdf', slug: 'pdf', name: 'PDF 工具集', icon: '📕',
      desc: 'PDF 解析、拆分合并、表单填写与扫描件 OCR',
      tags: ['office', 'data'], version: '2.0.0', source: 'market', sourceLabel: 'skills.sh',
      author: 'anthropic', license: 'MIT', updated: '1 周前', updatedAt: 168,
      size: '126 KB', files: 9, hash: 'e4f10b83', enabled: true, agents: ['claude-code', 'codex', 'agents', 'alma', 'dsh'],
      group: '文档办公', note: true,
    },
    {
      id: 'sk_creator', slug: 'skill-creator', name: 'Skill 创建器', icon: '🛠️',
      desc: '按规范生成新 skill 骨架，校验 frontmatter 与目录结构',
      tags: ['meta'], version: '1.1.0', source: 'scan', sourceLabel: '扫描导入',
      author: 'anthropic', license: 'MIT', updated: '1 周前', updatedAt: 168,
      size: '29 KB', files: 3, hash: 'aa31c7d0', enabled: true, agents: ['claude-code', 'agents', 'alma'],
      group: '元技能', note: false,
    },
    {
      id: 'sk_find', slug: 'find-skills', name: '技能发现', icon: '🔍',
      desc: '在多个市场与本地目录中检索可用 skill 并安装',
      tags: ['meta'], version: '0.9.4', source: 'github', sourceLabel: 'GitHub',
      author: 'vercel-labs', license: 'MIT', updated: '2 周前', updatedAt: 336,
      size: '22 KB', files: 4, hash: '5d9f0c12', enabled: true, agents: ['claude-code', 'agents', 'opencode'],
      group: '元技能', note: false,
    },
    {
      id: 'sk_course', slug: 'codebase-to-course', name: '代码库转教程', icon: '🎓',
      desc: '扫描代码库结构，生成渐进式教学文档与练习',
      tags: ['writing', 'meta'], version: '1.2.0', source: 'url', sourceLabel: 'URL 导入',
      author: 'community', license: 'MIT', updated: '3 周前', updatedAt: 500,
      size: '57 KB', files: 7, hash: '8c2b6ee1', enabled: false, agents: [],
      group: '写作与内容', note: false,
    },
    {
      id: 'sk_antislop', slug: 'anti-ui-slop', name: '去 AI 味审查', icon: '🧼',
      desc: '识别模板化、廉价渐变与无意义装饰，给出可执行修改',
      tags: ['design', 'frontend'], version: '0.6.1', source: 'market', sourceLabel: 'SkillsMP',
      author: 'slopwatch', license: 'MIT', updated: '4 天前', updatedAt: 96,
      size: '31 KB', files: 4, hash: 'c71e4490', enabled: true, agents: ['claude-code', 'alma'],
      group: '前端设计', note: true,
    },
    {
      id: 'sk_fanqie', slug: 'fanqie-story-writer', name: '番茄小说写作', icon: '✍️',
      desc: '网文大纲、章节节奏与爽点设计，适配番茄平台风格',
      tags: ['writing'], version: '2.2.0', source: 'zip', sourceLabel: 'ZIP 导入',
      author: 'xin', license: 'MIT', updated: '6 天前', updatedAt: 144,
      size: '73 KB', files: 10, hash: '2f0b8a35', enabled: true, agents: ['workbuddy', 'codebuddy'],
      group: '写作与内容', note: true,
    },
    {
      id: 'sk_gzh', slug: 'gzh-copywriter', name: '公众号文案', icon: '📰',
      desc: '选题、标题党检测与长文结构，输出可直接发布稿',
      tags: ['writing'], version: '1.5.3', source: 'market', sourceLabel: 'SkillsMP',
      author: 'growthlab', license: 'MIT', updated: '1 周前', updatedAt: 168,
      size: '48 KB', files: 6, hash: '90ab7712', enabled: true, agents: ['workbuddy', 'alma'],
      group: '写作与内容', note: false,
    },
    {
      id: 'sk_docker', slug: 'docker', name: 'Docker 助手', icon: '🐳',
      desc: '镜像优化、Compose 编排与容器排障',
      tags: ['devops'], version: '1.0.7', source: 'market', sourceLabel: 'skills.sh',
      author: 'docker-community', license: 'Apache-2.0', updated: '2 周前', updatedAt: 336,
      size: '35 KB', files: 5, hash: '4a6c0d99', enabled: true, agents: ['codex', 'opencode', 'dsh'],
      group: '工程效率', note: false,
    },
    {
      id: 'sk_weread', slug: 'weread-skills', name: '微信读书笔记', icon: '📚',
      desc: '同步书架、划线、想法，生成结构化读书笔记',
      tags: ['writing', 'data'], version: '1.9.2', source: 'github', sourceLabel: 'GitHub',
      author: 'Tencent', license: 'MIT', updated: '1 个月前', updatedAt: 720,
      size: '88 KB', files: 11, hash: '6b2e5f04', enabled: true, agents: ['agents', 'alma'],
      group: '写作与内容', note: false,
    },
    {
      id: 'sk_office', slug: 'office-transform', name: 'Office 格式转换', icon: '🔄',
      desc: 'docx / xlsx / pptx / pdf 互转，保留版式与字体',
      tags: ['office'], version: '2.1.0', source: 'scan', sourceLabel: '扫描导入',
      author: 'local', license: 'MIT', updated: '3 周前', updatedAt: 500,
      size: '102 KB', files: 8, hash: 'd13a880c', enabled: true, agents: ['agents', 'codebuddy'],
      group: '文档办公', note: false,
    },
    {
      id: 'sk_selfbuild', slug: 'brand-visual-review', name: '品牌视觉审查', icon: '🪄',
      desc: '从提示词生成的品牌视觉审查流程：配色、字体与图形一致性',
      tags: ['design', 'writing'], version: '0.1.0', source: 'ai', sourceLabel: '自建',
      author: 'xin', license: 'MIT', updated: '刚刚', updatedAt: 0,
      size: '18 KB', files: 3, hash: 'a17f0c92', enabled: true, agents: ['alma'],
      group: '实验性', note: false, selfBuilt: true, promptId: 'p1',
    },
    {
      id: 'sk_diagram', slug: 'diagram-design', name: '图表设计', icon: '📐',
      desc: '架构图、流程图与时序图的版式与配色规范',
      tags: ['design'], version: '1.0.3', source: 'market', sourceLabel: 'skills.sh',
      author: 'diagramco', license: 'MIT', updated: '4 天前', updatedAt: 96,
      size: '41 KB', files: 6, hash: '7f01b2ae', enabled: true, agents: ['claude-code', 'agents'],
      group: '前端设计', note: false,
    },
  ];

  const findings = [
    { id: 'f1', agent: 'workbuddy', name: 'xyq-short-drama-skill', path: 'skills/xyq-short-drama-skill', status: 'new', hash: 'a91c02', size: '68 KB', time: '12 分钟前' },
    { id: 'f2', agent: 'workbuddy', name: 'xyq-marketing-skill', path: 'skills/xyq-marketing-skill', status: 'new', hash: '3e77b1', size: '42 KB', time: '12 分钟前' },
    { id: 'f3', agent: 'codebuddy', name: 'xyq-skill', path: 'skills/xyq-skill', status: 'new', hash: 'cc20d4', size: '29 KB', time: '12 分钟前' },
    { id: 'f4', agent: 'claude-code', name: 'ui-ux-pro-max', path: 'skills/ui-ux-pro-max', status: 'changed', hash: '9f2c41', size: '184 KB', time: '1 小时前', diff: '+18 / -6 行' },
    { id: 'f5', agent: 'dsh', name: 'brainstorming', path: 'skills/brainstorming', status: 'changed', hash: '0b8e5a', size: '24 KB', time: '1 小时前', diff: '+4 / -1 行' },
    { id: 'f6', agent: 'agents', name: 'archify', path: 'skills/archify', status: 'unmanaged', hash: '5c19f7', size: '57 KB', time: '2 小时前' },
    { id: 'f7', agent: 'alma', name: 'image-gen', path: 'skills/image-gen', status: 'missing', hash: '—', size: '—', time: '2 小时前' },
    { id: 'f8', agent: 'opencode', name: 'code-review', path: 'skills/code-review', status: 'changed', hash: 'e30a16', size: '33 KB', time: '3 小时前', diff: '+7 / -2 行' },
    { id: 'f9', agent: 'codex', name: 'pdf', path: 'skills/pdf', status: 'source-moved', hash: 'e4f10b', size: '126 KB', time: '5 分钟前', from: '~/.xin/skills/pdf-1.9', to: '~/.xin/skills/pdf' },
  ];

  const market = [
    { id: 'm1', name: 'self-improving-agent', desc: '记录错误与纠正，形成可复用的自我改进记忆', author: 'clawhub', source: 'SkillsMP', installs: '18.5k', tags: ['meta'], icon: '🧠', installed: false, version: '1.2.0', latest: '1.3.0' },
    { id: 'm2', name: 'skill-vetter', desc: '安装前的安全审查：权限、可疑命令与红旗检测', author: 'clawhub', source: 'SkillsMP', installs: '9.2k', tags: ['meta'], icon: '🛡️', installed: false, version: '1.0.0', latest: '1.0.0' },
    { id: 'm3', name: 'webapp-testing', desc: '端到端 Web 测试：Playwright 驱动与断言生成', author: 'anthropic', source: 'skills.sh', installs: '12.4k', tags: ['frontend'], icon: '🧪', installed: false, version: '2.0.1', latest: '2.1.0' },
    { id: 'm4', name: 'brand-guidelines', desc: '把品牌规范转成可执行的视觉与文案约束', author: 'anthropic', source: 'skills.sh', installs: '8.1k', tags: ['design'], icon: '🎯', installed: false, version: '1.1.0', latest: '1.2.0' },
    { id: 'm5', name: 'mcp-builder', desc: '从零构建 MCP Server：协议、工具定义与调试', author: 'anthropic', source: 'skills.sh', installs: '7.6k', tags: ['meta'], icon: '🔌', installed: false, version: '0.9.2', latest: '0.9.2' },
    { id: 'm6', name: 'canvas-design', desc: '海报、封面与社交图的构图与排版模板', author: 'anthropic', source: 'skills.sh', installs: '6.3k', tags: ['design', 'image'], icon: '🖼️', installed: false, version: '1.4.0', latest: '1.4.0' },
    { id: 'm7', name: 'slack-gif-creator', desc: '生成适配 Slack 尺寸与循环节奏的 GIF', author: 'anthropic', source: 'skills.sh', installs: '5.2k', tags: ['image'], icon: '🎞️', installed: false, version: '1.0.3', latest: '1.1.0' },
    { id: 'm8', name: 'prompt-optimizer', desc: '提示词压缩、结构化与多轮迭代优化', author: 'skillhub', source: 'SkillHub', installs: '4.8k', tags: ['meta'], icon: '✨', installed: false, version: '2.2.0', latest: '2.2.0' },
    { id: 'm9', name: 'data-storyteller', desc: '把数据集转成叙事化图表与结论摘要', author: 'community', source: 'SkillHub', installs: '3.1k', tags: ['data'], icon: '📊', installed: false, version: '0.6.1', latest: '0.6.1' },
    { id: 'm10', name: 'skill-lint', desc: '检查 SKILL.md 的 frontmatter、触发条件与目录结构', author: 'clawhub', source: 'ClawHub', installs: '3.4k', tags: ['meta'], icon: '🧹', installed: false, version: '0.9.0', latest: '0.9.0' },
    { id: 'm11', name: 'prompt-builder', desc: '把零散需求打磨成结构化提示词模板', author: 'clawhub', source: 'ClawHub', installs: '2.7k', tags: ['meta'], icon: '✍️', installed: false, version: '1.2.0', latest: '1.2.0' },
  ];

  const trimSentence = (body, drop) => {
    const parts = body.split('。').filter(Boolean);
    return parts.slice(0, Math.max(1, parts.length - drop)).join('。') + '。';
  };
  const promptRoot = PROMPT_ROOT;
  const promptCategoryList = [
    { name: '设计', parent: '', path: promptRoot + '/设计', order: 0 },
    { name: '开发', parent: '', path: promptRoot + '/开发', order: 1 },
    { name: '写作', parent: '', path: promptRoot + '/写作', order: 2 },
    { name: '办公', parent: '', path: promptRoot + '/办公', order: 3 },
    { name: '未分类', parent: '', path: promptRoot, order: 4 },
  ];

  const withVersions = (p) => ({
    ...p,
    versions: [
      { tag: 'v3', at: '2026-11-18 20:12', title: p.title, category: p.category, tags: p.tags, body: p.body, note: '当前版本' },
      { tag: 'v2', at: '2026-11-16 10:03', title: p.title, category: p.category, tags: p.tags, body: trimSentence(p.body, 1), note: '精简表述' },
      { tag: 'v1', at: '2026-11-12 09:20', title: p.title, category: p.category, tags: p.tags, body: trimSentence(p.body, 2), note: '初稿' },
    ],
  });

  const prompts = [
    { id: 'p1', title: '品牌视觉审查', category: '设计', created: '2026-11-10 14:32', body: '你是资深品牌设计师。请审查我提供的品牌视觉方案，从配色一致性、字体层级、图形语言三个维度给出问题清单，每条包含：问题、影响、修改建议。不要泛泛而谈，必须指向具体元素。', tags: ['design', 'review'], updated: '2 天前' },
    { id: 'p2', title: '长文转信息图', category: '设计', created: '2026-11-11 09:15', body: '把下面的长文拆成 6 个信息图分镜。每个分镜给出：标题、核心数据、视觉隐喻、配色建议。保持信息密度，不要重复原文句子。', tags: ['design', 'writing'], updated: '3 天前' },
    { id: 'p3', title: '代码评审清单', category: '开发', created: '2026-11-12 11:40', body: '作为严格的代码评审者，审查这段代码：先列阻塞性问题（安全、正确性），再列改进项（可读性、性能）。每条给出文件、行号与修改示例。', tags: ['dev', 'review'], updated: '昨天' },
    { id: 'p4', title: '接口文档生成', category: '开发', created: '2026-11-13 16:05', body: '根据以下代码生成 API 文档：路径、方法、参数表（名称/类型/必填/说明）、返回示例、错误码。输出 Markdown，不要编造不存在的字段。', tags: ['dev', 'writing'], updated: '1 周前' },
    { id: 'p5', title: '网文章节大纲', category: '写作', created: '2026-11-14 10:22', body: '为这部小说设计 12 章大纲，每章给出：核心冲突、爽点位置、结尾钩子。保持主角动机一致，不要出现降智情节。', tags: ['writing'], updated: '4 天前' },
    { id: 'p6', title: '会议纪要提炼', category: '办公', created: '2026-11-15 18:30', body: '把会议记录整理成：结论、待办（负责人 + 截止时间）、未决问题。没有明确负责人的待办单独列出，不要猜测。', tags: ['office'], updated: '5 天前' },
  ].map(withVersions);

  const projects = [
    { id: 'pr1', name: 'Acme 官网', path: 'D:\\Workspace\\acme', agents: ['claude-code', 'opencode'], created: '2026-11-10 14:32:05' },
    { id: 'pr2', name: '播客工作台', path: 'D:\\Workspace\\podcast', agents: ['codex'], created: '2026-11-15 09:18:42' },
  ];

  const projectModes = { pr1: { sk_uiux: 'link', sk_frontend: 'copy', sk_antislop: 'link' }, pr2: { sk_docx: 'link', sk_pdf: 'copy' } };

  const projectSkills = {
    pr1: { 'claude-code': ['sk_uiux', 'sk_frontend', 'sk_antislop'], 'opencode': ['sk_uiux'] },
    pr2: { 'codex': ['sk_docx', 'sk_pdf'] },
  };

  const groups = [
    { id: 'g1', name: '前端设计', desc: '界面、视觉与设计系统相关技能', skills: ['sk_uiux', 'sk_infographic', 'sk_frontend', 'sk_diagram', 'sk_antislop'], agents: ['claude-code', 'codex', 'alma'], color: '#7C3AED', icon: 'palette', preset: true, created: '2026-11-10 14:32' },
    { id: 'g2', name: '文档办公', desc: 'Office 文档、PDF 与格式转换', skills: ['sk_docx', 'sk_xlsx', 'sk_pdf', 'sk_office'], agents: ['claude-code', 'agents'], color: '#0E9F74', icon: 'file', preset: true, created: '2026-11-11 09:15' },
    { id: 'g3', name: '写作与内容', desc: '网文、公众号与读书笔记', skills: ['sk_fanqie', 'sk_gzh', 'sk_weread', 'sk_course'], agents: ['workbuddy', 'alma'], color: '#F0610A', icon: 'note', preset: false, created: '2026-11-12 11:40' },
    { id: 'g4', name: '工程效率', desc: '容器、测试与代码审查', skills: ['sk_docker', 'sk_creator', 'sk_find'], agents: ['codex', 'opencode', 'dsh'], color: '#2563EB', icon: 'terminal', preset: false, created: '2026-11-13 16:05' },
    { id: 'g5', name: '元技能', desc: '创建、发现与改进 skill 本身', skills: ['sk_creator', 'sk_find', 'sk_antislop'], agents: ['claude-code', 'agents'], color: '#64748B', icon: 'sparkles', preset: true, created: '2026-11-14 10:22' },
    { id: 'g6', name: '实验性', desc: '尚未验证的社区技能，仅本地保留', skills: ['sk_selfbuild', 'sk_course'], agents: [], color: '#B45309', icon: 'flask', preset: false, created: '2026-11-15 18:30' },
  ];

  const themes = [
    { id: 'mech-gray', name: '机甲冷灰', colors: ['#3f4653', '#f6f7f8', '#e4e6ea'] },
    { id: 'business-blue', name: '商务蓝', colors: ['#2563eb', '#f6f8fc', '#dfe7f5'] },
    { id: 'mint', name: '薄荷绿', colors: ['#0e9f74', '#f5faf8', '#d9efe7'] },
    { id: 'alibaba-orange', name: '阿里橙', colors: ['#f0610a', '#fbf8f5', '#f6e2d3'] },
    { id: 'grape', name: '葡萄紫', colors: ['#7c3aed', '#f9f8fe', '#e7dffb'] },
    { id: 'mech-amber', name: '机甲橙黄', colors: ['#d97706', '#faf8f3', '#f2e6cd'] },
    { id: 'china-red', name: '中国红', colors: ['#c8102e', '#fbf7f7', '#f0d3d7'] },
    { id: 'ink-black', name: '水墨黑', colors: ['#2b2f36', '#f7f7f6', '#dcdee1'] },
    { id: 'porcelain-blue', name: '青花瓷', colors: ['#1f5fa8', '#f6f9fc', '#d2e0f0'] },
    { id: 'night', name: '深色', colors: ['#2f7bf0', '#14161a', '#2c323b'] },
  ];

  /* 数据字面量本身不改，导出处在这里统一断言成 types.ts 的形状 */
  return {
    agents: agents as Agent[],
    tags: tags as Record<string, TagMeta>,
    skills: skills as Skill[],
    findings: findings as FindingRow[],
    market: market as MarketItem[],
    groups: groups as SkillGroup[],
    themes: themes as ThemeMeta[],
    prompts: prompts as PromptRecord[],
    promptRoot,
    promptCategoryList: promptCategoryList as PromptCategory[],
    projects: projects as Project[],
    projectSkills: projectSkills as Record<string, Record<string, string[]>>,
    projectModes: projectModes as Record<string, Record<string, string>>,
  };
})();


export default D;
