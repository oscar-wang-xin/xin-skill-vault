<p align="center">
  <img src="docs/assets/logo.png" width="96" alt="Xin Skill Vault logo">
</p>

<h1 align="center">Xin Skill Vault</h1>

<p align="center"><strong>本地优先的 Agent Skills 管理器</strong></p>

<p align="center">把散落在不同 Agent 目录里的技能收进一个仓库，一处更新，按需分发。</p>

<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="README.en.md">English</a>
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

| 技能库 | Agent | 市场 |
|:---:|:---:|:---:|
| ![技能库](docs/screenshots/library.png) | ![Agent](docs/screenshots/agent.png) | ![市场](docs/screenshots/market.png) |

截图来自本机实际运行，界面数据仅作示例。

## 功能

| 模块 | 能做什么 |
|:---|:---|
| **技能库** | 扫描本地技能目录，读取 `SKILL.md`、版本、标签和文件指纹；支持启用、停用、搜索、筛选、排序、标签、组合与批量操作。 |
| **Agent 分发** | 管理内置与自定义 Agent 目录，区分已链接、复制、未入库、未连接和无效链接；支持导入、修复、启停和删除 Agent 副本。 |
| **市场** | 内置 `skills.sh`，也支持自定义静态 `index.json`；展示简介、安装量、Stars 和版本，支持搜索、筛选、卡片/列表视图与真实安装。 |
| **提示词与项目** | 提示词支持层级分类、标签、版本历史和 Markdown 预览；项目可关联 Agent 与技能，支持差异对比、批量同步、备份和回收站。 |

### 技能库

- 默认按更新时间倒序排列。
- 已停用技能集中在 `.disabled/`，回收站可恢复或永久清除。
- 支持查看 SKILL.md、历史版本、备注和来源地址。
- 组合支持标签、图标和颜色；点击组合卡片可查看技能、打开技能详情、移出成员或多选添加技能。

### Agent 分发

- 分发使用链接或复制，删除时只处理 Agent 侧内容，不改技能库源文件。
- 支持修复失效链接，并保留 Agent 目录的实际状态。

### 市场与网址安装

- 安装、更新、卸载全部走真实后端，不提供演示成功状态。
- 支持 GitHub 仓库、技能目录、`SKILL.md` 或 ZIP 网址安装。
- 技能库工具栏支持连续网址安装：安装中关闭窗口不会中断，失败会在按钮上保留红点。
- 后台定时刷新市场列表和详情，默认 30 分钟，可在设置中调整。

### 更新提示

技能库首次打开和手动刷新时会检查已启用市场源中的新版本。有更新的技能显示可点击的「有更新」标签，点击即可安装新版本。

## 安装

本次 v0.2.7 提供 Windows x64 安装包；macOS / Linux 继续使用 v0.2.5 的构建。

从 [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases) 下载对应平台的安装包：

| 平台 | 安装包 | 说明 |
|:---|:---|:---|
| Windows x64 | `xinskillvault-0.2.7-system-setup.exe` | 机器级安装 |
| Windows x64 | `xinskillvault-0.2.7-user-setup.exe` | 当前用户安装，无需管理员权限 |
| macOS 12+ | `xinskillvault-0.2.5-macos-arm64.zip` | Apple Silicon（v0.2.5） |
| macOS 12+ | `xinskillvault-0.2.5-macos-amd64.zip` | Intel（v0.2.5） |
| Linux x64 | `xinskillvault-0.2.5-linux-amd64.deb` | Debian / Ubuntu（v0.2.5） |
| Linux x64 | `xinskillvault-0.2.5-linux-amd64.tar.gz` | 通用压缩包（v0.2.5） |

macOS 解压后把 `Xin Skill Vault.app` 拖入「应用程序」。当前 macOS 包未签名、未公证，首次打开如被拦截，可执行：

```bash
xattr -dr com.apple.quarantine "/Applications/Xin Skill Vault.app"
```

Linux 需要 GTK4 与 WebKitGTK 6.0；`.deb` 会自动声明依赖，`tar.gz` 需要手动安装运行时库。

> 当前安装包未做代码签名，Windows SmartScreen 可能提示未知发布者。请核对下载来源与 SHA-256。

系统要求：Windows 10/11 x64、macOS 12+、或带 GTK4/WebKitGTK 6.0 的 Linux x64。首次启动会创建应用数据目录，但不会创建或改写 `~/.xin/skills` 里已有的技能。

## 快速开始

1. 打开「设置 → Agent」，确认需要管理的 Agent 目录。
2. 进入「技能库」，扫描或添加本地技能。
3. 进入「Agent」，把技能导入或分发到目标 Agent 目录。
4. 在「市场」搜索并安装新技能；安装后回到技能库查看。
5. 需要迁移或备份时，使用「设置 → 数据与备份」。

界面语言可在「设置 → 通用 → 语言」中切换为简体中文或 English，切换后立即生效。

## 数据目录

| 路径 | 内容 |
|:---|:---|
| `~/.xin/skills` | 技能本体；停用技能位于 `.disabled/` |
| `~/.xin/prompts` | 提示词根目录，可在设置中修改 |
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

- [架构](docs/architecture.md)
- [开发](docs/development.md)
- [发布流程](docs/release.md)
- [静态市场格式](docs/market-index.md)
- [更新源格式](docs/update-sources.md)
- [变更记录](CHANGELOG.md)
- [v0.2.7 发布说明](docs/releases/v0.2.7.md)
- [历史版本发布说明](docs/releases/v0.2.5.md)
- [安全策略](SECURITY.md)

## 参与贡献

提交前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可

[MIT](LICENSE)

<p align="center"><sub>Built for local-first skill workflows.</sub></p>
