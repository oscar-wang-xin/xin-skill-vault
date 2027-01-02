<p align="center">
  <img src="docs/assets/logo.png" width="96" alt="Xin Skill Vault logo">
</p>

<h1 align="center">Xin Skill Vault</h1>

<p align="center"><strong>本地优先的 Agent Skills 管理器</strong></p>

<p align="center">把散落在不同 Agent 目录里的技能收进一个仓库，一处更新，按需分发。</p>

<p align="center">
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/oscar-wang-xin/xin-skill-vault/releases"><img src="https://img.shields.io/github/v/release/oscar-wang-xin/xin-skill-vault?label=release&sort=semver" alt="Release"></a>
  <a href="https://github.com/oscar-wang-xin/xin-skill-vault/releases"><img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-0078D4" alt="Platform"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/oscar-wang-xin/xin-skill-vault" alt="License"></a>
</p>

<p align="center">
  <a href="#安装">下载安装</a> ·
  <a href="#功能">功能</a> ·
  <a href="#从源码构建">从源码构建</a> ·
  <a href="#文档">文档</a>
</p>

<p align="center">
  <img src="docs/screenshots/overview.png" width="100%" alt="Xin Skill Vault 总览界面">
</p>

## 为什么用它

> **技能只存一份，Agent 各取所需。**

- **一个仓库**：技能本体统一存放在 `~/.xin/skills/<slug>/SKILL.md`，不再到处复制。
- **按需分发**：优先创建链接，不支持链接时复制；覆盖前先备份到回收站。
- **本地优先**：不需要账号，不上传技能内容，不接入遥测。
- **可审计**：技能来源、版本、分发关系、更新记录都保存在本地。
- **市场安装只入库**：从市场安装的技能先进入技能库，是否分发由用户决定。

## 界面

| 技能库 | Agent | 资源 |
|:---:|:---:|:---:|
| ![技能库](docs/screenshots/library.png) | ![Agent](docs/screenshots/agent.png) | ![资源](docs/screenshots/market.png) |

截图来自本机实际运行，界面数据仅作示例。

## 功能

| 模块 | 能做什么 |
|:---|:---|
| **技能库** | 扫描本地技能目录，读取 `SKILL.md`、版本、标签和文件指纹；支持启用、停用、搜索、筛选、排序、标签、组合与批量操作，并带只读健康检查。 |
| **Agent 分发** | 管理内置与自定义 Agent 目录，区分已链接、复制、未入库、未连接和无效链接；支持导入、修复、启停和删除 Agent 副本；常用分发可存成场景复用。 |
| **资源** | 分「市场」与「推荐」两个页签。市场内置 `skills.sh`，也支持自定义静态 `index.json`，展示简介、安装量、Stars 和版本，支持搜索、筛选、卡片/列表视图与真实安装；推荐读取远程精选清单。 |
| **提示词** | 分「我的」与「技巧」两个页签。我的支持层级分类、标签、版本历史、Markdown 预览、正文搜索、导入导出与复制填值（取值可存成预设）；技巧从远程清单读取精选提示词，可复制正文或一键加入「我的」。 |
| **提示词优化** | 五组规则体检、六维评分、逐条采纳改写、按模板重排、可借鉴范例；提示词卡片显示评分徽章。 |
| **提示词浮窗** | 独立的提示词浮窗（xin-helper，仅 Windows）：贴屏幕边缘的浮标图标，`Ctrl+Alt+P` 展开常用提示词面板，点条目直接插入当前输入框的光标；`Ctrl+Alt+S` 或选区旁的划词工具条把选中的文字收进提示词库；界面语言跟随主程序的语言设置（中 / 英）。 |
| **项目** | 项目可关联 Agent 与技能，支持差异对比、批量同步、备份和回收站。 |
| **设置** | 占用统计、回收站与日志保留、每日自动备份、模块显示开关、便携模式与使用帮助。 |

### 技能库

- 默认按更新时间倒序排列。
- 已停用技能集中在 `.disabled/`，回收站可恢复或永久清除。
- 支持查看 SKILL.md、历史版本、备注和来源地址。
- 组合支持标签、图标和颜色；点击组合卡片可查看技能、打开技能详情、移出成员或多选添加技能。
- 技能可加星标收藏；「收藏」页签只显示已收藏技能，再次点击星标即可取消。

### Agent 分发

- 分发使用链接或复制，删除时只处理 Agent 侧内容，不改技能库源文件。
- 支持修复失效链接，并保留 Agent 目录的实际状态。

#### 可自动扫描的 Agent（共 109 个）

下列目录是首次启动和「扫描本机」时检查的内置清单，定义在 `internal/agents/entries.go`。`~` 在 Windows 下展开为 `%USERPROFILE%`；下面两个 Agent 的技能目录由它们自己的配置决定，表中是回退值：

- Cherry Studio：改过 userData 时从 `~/.cherrystudio/boot-config.json` 解析；
- OpenWrite：从 `%APPDATA%/com.openwrite/OpenWrite/` 的偏好读取「统一目录」，技能在其下 `skills/`。

可以在「设置 → Agent」中启用、停用或修改路径，也可以添加自定义 Agent。

| Agent | 默认技能目录 |
| --- | --- |
| Claude Code (`claude-code`) | `~/.claude/skills` |
| Codex CLI (`codex`) | `~/.codex/skills` |
| OpenCode (`opencode`) | `~/.config/opencode/skills` |
| Cursor (`cursor`) | `~/.cursor/skills` |
| Windsurf (`windsurf`) | `~/.codeium/windsurf/skills` |
| Gemini CLI (`gemini-cli`) | `~/.gemini/skills` |
| GitHub Copilot (`copilot`) | `~/.copilot/skills` |
| Cline (`cline`) | `~/.cline/skills` |
| Roo Code (`roo-code`) | `~/.roo/skills` |
| Continue (`continue`) | `~/.continue/skills` |
| Aider (`aider`) | `~/.aider/skills` |
| Zed (`zed`) | `~/.config/zed/skills` |
| Amp (`amp`) | `~/.amp/skills` |
| Goose (`goose`) | `~/.config/goose/skills` |
| OpenHands (`openhands`) | `~/.openhands/skills` |
| Qwen Code (`qwen`) | `~/.qwen/skills` |
| Kimi CLI（月之暗面） (`kimi`) | `~/.kimi/skills` |
| iFlow CLI (`iflow`) | `~/.iflow/skills` |
| Crush (`crush`) | `~/.config/crush/skills` |
| Factory Droid (`droid`) | `~/.factory/skills` |
| Kiro (`kiro`) | `~/.kiro/skills` |
| Trae (`trae`) | `~/.trae/skills` |
| Augment Code (`augment`) | `~/.augment/skills` |
| Sourcegraph Cody (`cody`) | `~/.cody/skills` |
| Tabnine (`tabnine`) | `~/.tabnine/skills` |
| JetBrains AI (`jetbrains-ai`) | `~/.jb-ai/skills` |
| Neovim (`neovim`) | `~/.config/nvim/skills` |
| Mistral Code (`mistral`) | `~/.mistral/skills` |
| DeepSeek CLI (`deepseek`) | `~/.deepseek/skills` |
| Ollama (`ollama`) | `~/.ollama/skills` |
| LM Studio (`lmstudio`) | `~/.lmstudio/skills` |
| Jan (`jan`) | `~/.jan/skills` |
| Hugging Face CLI (`huggingface`) | `~/.huggingface/skills` |
| Replit Agent (`replit`) | `~/.replit/skills` |
| Void (`void`) | `~/.void/skills` |
| PearAI (`pearai`) | `~/.pearai/skills` |
| CodeGeeX (`codegeex`) | `~/.codegeex/skills` |
| Tabby (`tabby`) | `~/.tabby/skills` |
| Refact.ai (`refact`) | `~/.refact/skills` |
| Codeium (legacy) (`codeium`) | `~/.codeium/skills` |
| Magpie (`magpie`) | `~/.config/magpie/library` |
| pi (`pi`) | `~/.pi/agent/skills` |
| Hermes Agent (`hermes`) | `~/.hermes/skills` |
| T3 Code (`t3code`) | `~/.t3code/skills` |
| Orca (`orca`) | `~/.orca/skills` |
| 通义灵码 Lingma (`lingma`) | `~/.lingma/skills` |
| 文心快码 Comate (`comate`) | `~/.comate/skills` |
| 讯飞星火 iFlyCode (`iflycode`) | `~/.iflycode/skills` |
| 华为 CodeArts (`codearts`) | `~/.codearts/skills` |
| Qoder (`qoder`) | `~/.qoder/skills` |
| 豆包 MarsCode (`marscode`) | `~/.marscode/skills` |
| 智谱 Z.ai GLM (`zai`) | `~/.zai/skills` |
| MiniMax Agent (`minimax`) | `~/.minimax/skills` |
| 阶跃 StepFun (`stepfun`) | `~/.stepfun/skills` |
| 商汤 SenseNova (`sensenova`) | `~/.sensenova/skills` |
| 零一万物 Yi (`yi`) | `~/.yi/skills` |
| Grok Build (`grok`) | `~/.grok/skills` |
| Warp (`warp`) | `~/.warp/skills` |
| Kilo Code (`kilo`) | `~/.kilocode/skills` |
| Mistral Vibe (`vibe`) | `~/.vibe/skills` |
| Devin (`devin`) | `~/.config/devin/skills` |
| Google Jules (`jules`) | `~/.jules/skills` |
| Amazon Q Developer (`amazonq`) | `~/.aws/amazonq/skills` |
| Plandex (`plandex`) | `~/.plandex/skills` |
| Codebuff (`codebuff`) | `~/.codebuff/skills` |
| Open Interpreter (`interpreter`) | `~/.open-interpreter/skills` |
| SWE-agent (`sweagent`) | `~/.swe-agent/skills` |
| JetBrains Junie (`junie`) | `~/.junie/skills` |
| Helix (`helix`) | `~/.config/helix/skills` |
| Emacs (gptel) (`emacs`) | `~/.emacs.d/skills` |
| Firebase Studio (`firebase`) | `~/.idx/skills` |
| Wave Terminal (`wave`) | `~/.waveterm/skills` |
| Zencoder (`zencoder`) | `~/.zencoder/skills` |
| Qodo (`qodo`) | `~/.qodo/skills` |
| 百川智能 Baichuan (`baichuan`) | `~/.baichuan/skills` |
| 面壁 MiniCPM (`minicpm`) | `~/.minicpm/skills` |
| 腾讯云 AI 代码助手 (`tencent-ai`) | `~/.tencentai/skills` |
| Alma (`alma`) | `~/.config/alma/skills` |
| WorkBuddy (`workbuddy`) | `~/.workbuddy/skills` |
| DeepSeek Harness (`dsh`) | `~/.dsh/skills` |
| CodeBuddy (`codebuddy`) | `~/.codebuddy/skills` |
| Cherry Studio (`cherry`) | `%APPDATA%/CherryStudio/Data/Skills` |
| OpenWrite (`openwrite`) | `~/Documents/skills`（实际路径读自 OpenWrite 配置） |
| WriterX Hermes (`writerx-hermes`) | `%APPDATA%/WriterX Hermes/dsh-home/skills` |
| Universal (`agents`) | `~/.agents/skills` |
| AiderDesk (`aider-desk`) | `~/.aider-desk/skills` |
| Antigravity (`antigravity`) | `~/.gemini/config/skills` |
| AstrBot (`astrbot`) | `~/.astrbot/data/skills` |
| IBM Bob (`bob`) | `~/.bob/skills` |
| OpenClaw (`openclaw`) | `~/.openclaw/skills` |
| CodeArts Agent (`codearts-agent`) | `~/.codeartsdoer/skills` |
| Codemaker (`codemaker`) | `~/.codemaker/skills` |
| Cortex Code (`cortex`) | `~/.snowflake/cortex/skills` |
| inference.sh (`inference-sh`) | `~/.inferencesh/skills` |
| Kode (`kode`) | `~/.kode/skills` |
| Moxby (`moxby`) | `~/.moxby/skills` |
| Ona (`ona`) | `~/.ona/skills` |
| Terramind (`terramind`) | `~/.terramind/skills` |
| Tinycloud (`tinycloud`) | `~/.tinycloud/skills` |
| Trae CN (`trae-cn`) | `~/.trae-cn/skills` |
| Neovate (`neovate`) | `~/.neovate/skills` |
| AdaL (`adal`) | `~/.adal/skills` |
| Universal (config) (`universal`) | `~/.config/agents/skills` |
| Mira (`mira`) | `~/.mirasim/skills` |
| Kettu (`kettu`) | `~/.kettu/skills` |
| Oh My Pi (`omp`) | `~/.omp/agent/skills` |
| Prime Agent (`prime-agent`) | `~/.prime/agent/skills` |
| Muse Code (`muse`) | `~/.config/muse/skills` |
| ZCode（智谱 Z.ai） (`zcode`) | `~/.zcode/skills` |


### 资源：市场与推荐

- 安装、更新、卸载全部走真实后端，不提供演示成功状态。
- 支持 GitHub 仓库、技能目录、`SKILL.md` 或 ZIP 网址安装。
- 技能库工具栏支持连续网址安装：安装中关闭窗口不会中断，失败会在按钮上保留红点。
- 后台定时刷新市场列表和详情，默认 30 分钟，可在设置中调整。
- 「推荐」页签读取远程推荐清单，以卡片展示标题、简介、推荐理由、标签、版本与更新日期；清单缓存在 `~/.xin-skill-vault/recommend.json`，格式见 [推荐清单](docs/recommend.md)。
- 分类用顶部胶囊页签切换，市场与推荐各自独立成面板；市场工具栏分两行，窄窗时右侧动作自动收成图标。
- 推荐与技巧的工具栏都支持搜索和排序（按添加日期或名称）；工具栏固定一行，窄窗时依次收起状态信息，排序与刷新最后收成图标。
- 技能可加星标收藏，收藏条目集中显示在「收藏」筛选下；详情弹窗可写备注，保存后鼠标悬停卡片或列表行即显示备注内容。收藏与备注按条目保存在本地。
- 已安装的市场技能会比对上游仓库中该技能目录的最后一次提交，不同即标为「可更新」，点击直接替换技能库副本，旧版进入回收站。
- 安装时若技能库里已有同名但不同源的技能，会弹窗让用户选择「覆盖」或「并存」；并存会以「技能名_来源」命名，两者互不影响。

### 提示词：我的与技巧

- 顶部页签切换「我的」与「技巧」，两者各自独立，互不干扰。
- 我的：按分类整理，支持层级分类、标签、多版本回溯与 Markdown 预览；分类栏宽度可拖动，双击复位。工具栏可把当前分类（或全部）导出成文件，也能从导出的目录导入。
- 搜索覆盖标题、标签与所有版本的正文；正文含 {{变量}} 时，复制前先弹窗填值，留空的变量保留原样。
- 技巧：从远程清单读取精选提示词，卡片按分类分组，分类页签跟随清单顺序；同一分类只有一个时不显示页签。工具栏支持搜索与排序，规则与资源推荐页一致。
- 技巧卡片可「复制提示词」到剪贴板，或「加入我的」写成一条正式提示词，目标分类不存在会自动创建。
- 技巧明细弹窗展示完整正文、说明与预览图；预览图点击可放大，放大层只覆盖弹窗区域。
- 清单地址由官方构建内置；从源码构建时，在 `~/.xin-skill-vault/config.json` 的 `recommendUrl` / `promptTipsUrl` 填写。每次打开都会询问源站是否更新，内容未变时只产生一次极小的条件请求，文件变化才会重新下载。

### 提示词优化

- **提示词优化**（侧栏「实验」分组，快捷键 `G R`）给一段提示词做体检和改写：五组规则体检、六维评分（0–100）、逐条或全部采纳改写、按模板重排（只搬原句）、从提示词技巧与自己的提示词库里找可借鉴的范例（默认折叠）。
- 「存为提示词」/「另存为新版本」打开弹窗填标题、分类、标签（或版本说明）；从提示词库载入的提示词，底部还有「保存」按钮——直接覆盖当前显示的版本（不弹窗、不新增版本）。草稿在离开页面后仍保留，只有点「清空」才丢弃。提示词卡片显示评分徽章，详情页的「体检优化」会带上当前内容。
- 右上角通知旁的帮助按钮可随时打开使用帮助。

### 提示词浮窗（xin-helper）

- **xin-helper** 是随 Windows 安装包分发的独立小程序：把浮标图标贴在屏幕右边缘，`Ctrl+Alt+P`（可改）展开提示词面板，点一条就整段粘贴到刚才那个窗口的光标处；仅在完整备份系统剪贴板后短暂借用并原样还原，备份不了则取消插入。
- 在任意应用选中文字后按 `Ctrl+Alt+S`，或点选区旁的划词工具条，弹出收纳卡，存成一条新提示词；分类默认用上次使用过的。
- 关闭主程序不会关闭浮窗。浮窗没有独立托盘图标，统一从主程序托盘图标（任务栏右下角）控制：提示词浮窗（勾选=显示中）/ 划词助手（勾选=开）/ 打开主窗口 / 配置 / 退出；面板底部也有「退出」按钮（主程序托盘菜单的「退出」会一起退出）。在 **设置 → 浮动栏** 里调整（仅 Windows 显示本分区）。
- 命令行：`xin-helper.exe --force` 即使 `hud.json` 里 `enabled: false`（或文件还没生成）也照样把浮窗起起来，手工调试时用；`--quit` 让正在跑的浮窗退出，`--version` 打印版本号。`hud.json` 解析不了时按「启用」继续跑（并记进 `XINHELPER_LOG`），不会静默退出。

### 本地 MCP server（可选，只读）

Windows 安装包随附 `xinskillvault-mcp.exe`，可供 Claude Code、Cursor 等 MCP 客户端直接读取技能库与提示词库。它以 stdio 子进程方式运行，不申请端口、不联网、不需要 token 或云账号，只提供 7 个只读工具（`list_skills`、`search_skills`、`get_skill`、`list_prompts`、`search_prompts`、`get_prompt`、`list_agents`）。

在 **设置 → MCP** 可复制客户端配置并现场握手检测；主程序开着时也能正常运行，不抢锁。会话记录、回收站、备份、日志和配置里的路径一律不对外提供。不配置也不影响主程序任何功能。

在同一设置区打开「允许 MCP 修改提示词库」后，才会额外暴露 `save_prompt`、`update_prompt_meta` 两个可选写工具（默认关闭，只写提示词、不删文件）。提示词页也支持多选批量修改分类与标签。

### 更新提示

技能库首次打开、以及每次手动刷新时，会把已安装技能和它自己的上游仓库比对（看技能目录最后一次提交，而不是整个仓库的推送时间）；工具栏刷新会强制重新检查。有更新的技能显示可点击的「有更新」标签，侧栏「技能库」旁显示可更新数量。没有上游仓库的技能（本地导入、手动安装）不参与检查。

更新一次只跑一个：正在更新时再点其他技能会加入队列，按钮显示「排队中」，前一个装完自动接着下一个。

应用启动时也会检查自身新版本；发现后右下角出现提示，总览页版本旁显示新版本徽标。Windows 可直接下载并在确认后退出安装，macOS / Linux 会跳转到对应 Release 下载页。

## 安装

每个版本都提供 Windows、macOS 与 Linux 构建。下面的文件名以 `x.x.x` 代表版本号，从 [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases) 下载对应版本：

| 平台 | 安装包 | 说明 |
|:---|:---|:---|
| Windows x64 | `xinskillvault-x.x.x-setup.exe` | 当前用户安装，无需管理员权限，可自选目录 |
| macOS arm64 | `xinskillvault-x.x.x-macos-arm64.zip` | 未签名，首次启动可能需要 `xattr -dr com.apple.quarantine` |
| macOS x64 | `xinskillvault-x.x.x-macos-amd64.zip` | 未签名 |
| Linux x64 | `xinskillvault-x.x.x-linux-amd64.deb` / `.tar.gz` | 需要 GTK4 与 WebKitGTK 6.0 |

系统要求：Windows 10/11 x64；macOS 12+；Linux 需 GTK4 与 WebKitGTK 6.0。首次启动会创建应用数据目录，但不会创建或改写 `~/.xin/skills` 里已有的技能。

### 便携模式

不单独提供便携压缩包。需要便携模式时，给程序所在目录加一个标记文件即可。

在程序所在目录放一个空文件 `portable.txt`，启动后所有数据都写到同目录的 `data/` 下，不再写家目录：

```text
XinSkillVault/
├─ xinskillvault.exe
├─ portable.txt        # 空文件，存在即启用
└─ data/
   ├─ skills/          # 技能库
   ├─ prompts/         # 提示词
   ├─ config.json
   ├─ vault.db
   ├─ logs/  cache/  trash/  snapshots/
```

把技能目录放进 `data/skills` 即可；整个文件夹拷到别的电脑就能继续用，删掉文件夹等于彻底卸载。设置页的「存储占用」会标出当前处于便携模式。

## 快速开始

1. 打开「设置 → Agent」，确认需要管理的 Agent 目录。
2. 进入「技能库」，扫描或添加本地技能。
3. 进入「Agent」，把技能导入或分发到目标 Agent 目录。
4. 在「资源 → 市场」搜索并安装新技能；安装后回到技能库查看。
5. 需要迁移或备份时，使用「设置 → 数据与备份」。

完整的使用说明见 **[使用帮助](docs/help.md)**（13 章 + 反馈：安装与启动、界面与快捷键、技能库、市场、Agent 与分发、提示词、项目、会话与清理、回收站、设置、数据与备份、常见问题），也可以看 **[HTML 版](docs/help.html)**。软件内右上角通知旁的 **?** 按钮（或「设置 → 关于 → 使用帮助」）打开的是同一份内容。

界面语言可在「设置 → 通用 → 语言」中切换为简体中文或 English，切换后立即生效；浮窗面板与主程序托盘菜单的文案也随之切换。

「设置 → 数据与备份 → 模块显示」提供两个独立开关：关闭 Skill 推荐、关闭提示词技巧；默认关闭。打开后分别隐藏「资源 → 推荐」和「提示词 → 技巧」。

## 数据目录

| 路径 | 内容 |
|:---|:---|
| `~/.xin/skills` | 技能本体；停用技能位于 `.disabled/` |
| `~/.xin/prompts` | 提示词目录，可在设置中修改 |
| `~/.xin-skill-vault/` | 配置、SQLite 索引、缓存、日志、回收站和快照 |

`~/.xin/skills` 是用户的技能资产。启动和扫描只读；只有用户显式执行导入、更新、分发、停用时才会写入。

## 安全与隐私

- 技能内容不会被自动执行。
- 市场详情和提示词预览的 HTML 会经过清洗。
- 外部链接通过系统浏览器打开，不在应用内直接执行。
- 不收集使用数据，不上传技能内容或本地路径。

## 从源码构建

前置：

- Go 1.26+
- Node.js 20+（推荐 24）
- Wails 3 CLI
- NSIS（仅 Windows 打包）

```bash
git clone https://github.com/oscar-wang-xin/xin-skill-vault.git
cd xin-skill-vault
cd frontend && npm ci && cd ..

wails3 task dev
wails3 task build
wails3 task package
```

Windows 打包时如果找不到 `makensis`：

```bash
PATH="/c/Program Files (x86)/NSIS:$PATH" wails3 task package
```

macOS / Linux 的交叉编译命令见 [开发文档](docs/development.md#跨平台构建)。

修改 Go 导出给前端的方法后重新生成绑定：

```bash
wails3 generate bindings -ts -i -clean=true
```

`frontend/bindings/` 是生成目录，不要手改。

## 质量门禁

```bash
# Go
go vet ./internal/... .
go test ./internal/...
go test -race ./internal/vault
gofmt -l ./internal .

# 前端
cd frontend
npm run typecheck
npm run lint
npm test
npm run build
```

## 项目结构

```text
main.go                  Wails 应用入口
internal/
  appdir/                固定目录解析
  config/                config.json
  db/                    SQLite 打开与迁移
  fsx/                   文件系统与 ZIP 原语
  ipc/                   前后端 DTO、错误码与事件
  market/                市场源解析与详情抓取
  vault/                 技能库、分发、项目、备份等业务服务
frontend/
  src/views/             页面
  src/components/        组件
  src/stores/            Pinia 状态
  src/services/          后端适配层
  bindings/              Wails 生成绑定
build/                   构建配置与平台资源
docs/                    架构、开发与发布文档
```

## 文档

- [使用帮助](docs/help.md)（[HTML 版](docs/help.html)）← 面向使用者
- [架构](docs/architecture.md)
- [开发](docs/development.md)
- [发布流程](docs/release.md)
- [静态市场格式](docs/market-index.md)
- [推荐清单格式](docs/recommend.md)
- [技巧清单格式](docs/prompt-tips.md)
- [更新源格式](docs/update-sources.md)
- [变更记录](CHANGELOG.md)
- [v0.6.18 发布说明](docs/releases/v0.6.18.md)
- [v0.6.17 发布说明](docs/releases/v0.6.17.md)
- [v0.6.16 发布说明](docs/releases/v0.6.16.md)
- [v0.6.15 发布说明](docs/releases/v0.6.15.md)
- [v0.6.14 发布说明](docs/releases/v0.6.14.md)
- [v0.6.13 发布说明](docs/releases/v0.6.13.md)
- [v0.6.12 发布说明](docs/releases/v0.6.12.md)
- [v0.6.11 发布说明](docs/releases/v0.6.11.md)
- [v0.6.10 发布说明](docs/releases/v0.6.10.md)
- [v0.6.9 发布说明](docs/releases/v0.6.9.md)
- [v0.6.8 发布说明](docs/releases/v0.6.8.md)
- [v0.6.7 发布说明](docs/releases/v0.6.7.md)
- [v0.6.6 发布说明](docs/releases/v0.6.6.md)
- [v0.6.5 发布说明](docs/releases/v0.6.5.md)
- [v0.6.4 发布说明](docs/releases/v0.6.4.md)
- [v0.6.3 发布说明](docs/releases/v0.6.3.md)
- [v0.6.2 发布说明](docs/releases/v0.6.2.md)
- [v0.6.1 发布说明](docs/releases/v0.6.1.md)
- [v0.6.0 发布说明](docs/releases/v0.6.0.md)
- [v0.5.5 发布说明](docs/releases/v0.5.5.md)
- [历史版本发布说明](docs/releases/v0.2.5.md)
- [安全策略](SECURITY.md)

## 参与贡献

提交前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可

[MIT](LICENSE)

<p align="center"><sub>Built for local-first skill workflows.</sub></p>
