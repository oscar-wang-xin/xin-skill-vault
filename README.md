# Xin Skill Vault

本地优先的 Agent Skills 管理器。把散落在不同 Agent 目录里的技能收进一个仓库，一处更新，按需分发。

Xin Skill Vault 不绑定具体 Agent。Claude Code、Codex、Cursor、Windsurf、OpenCode、Grok、通义灵码等工具的 skills 目录，都可以接入同一份本地技能库。

[简体中文](README.md) | [English](README.en.md)

[![Release](https://img.shields.io/github/v/release/oscar-wang-xin/xin-skill-vault?label=release&sort=semver)](https://github.com/oscar-wang-xin/xin-skill-vault/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-0078D4)](https://github.com/oscar-wang-xin/xin-skill-vault/releases)
[![License](https://img.shields.io/github/license/oscar-wang-xin/xin-skill-vault)](LICENSE)

[下载安装](#安装) · [功能](#功能) · [从源码构建](#从源码构建) · [文档](#文档)

![总览](docs/screenshots/overview.png)

## 为什么用它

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

### 技能库

- 扫描本地技能目录，读取 `SKILL.md`、版本、标签和文件指纹。
- 支持启用、停用、搜索、筛选、排序、标签、技能组合与批量操作。
- 默认按更新时间倒序排列。
- 已停用技能集中在 `.disabled/`，回收站可恢复或永久清除。
- 支持查看 SKILL.md、历史版本、备注和来源地址。

### Agent 分发

- 内置常见 Agent 目录，可添加自定义目录并检测本机路径。
- 区分已链接、复制、未入库、未连接、无效链接和非技能库链接。
- 支持导入未纳管技能、关联技能库、修复失效链接、启用/停用和删除 Agent 副本。
- 分发使用链接或复制，删除时只处理 Agent 侧内容，不改技能库源文件。

### 市场

- 内置 `skills.sh` 市场源，也支持自定义静态 `index.json`。
- 市场条目展示简介、安装量、GitHub Stars、来源和版本。
- 支持搜索、来源/安装状态筛选、卡片和列表两种视图。
- 安装、更新、卸载全部走真实后端，不提供演示成功状态。
- 支持 GitHub 仓库、技能目录、`SKILL.md` 或 ZIP 网址安装。
- 后台定时刷新市场列表和详情，默认 30 分钟，可在设置中调整。
- 市场列表、详情和预置数据都缓存在本地，打开页面优先展示缓存。

### 提示词与项目

- 提示词分类支持层级命名，可在编辑器中直接新建分类。
- 提示词支持标签、版本历史、Markdown 编辑与实时预览。
- 项目可关联多个 Agent 和技能，支持差异对比与批量同步。
- 支持完整备份、恢复、诊断导出与回收站管理。
- 数据库只保存索引和关系；技能正文始终以文件系统为准。

## 安装

从 [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases) 下载 Windows 安装包：

- `xinskillvault-0.2.2-setup.exe`：机器级安装。
- `xinskillvault-0.2.2-user-setup.exe`：当前用户级安装，无需管理员权限。

> 当前安装包未做代码签名，Windows SmartScreen 可能提示未知发布者。请核对下载来源与 SHA-256。

系统要求：Windows 10/11 x64。首次启动会创建应用数据目录，但不会创建或改写 `~/.xin/skills` 里已有的技能。

## 快速开始

1. 打开「设置 → Agent」，确认需要管理的 Agent 目录。
2. 进入「技能库」，扫描或添加本地技能。
3. 进入「Agent」，把技能导入或分发到目标 Agent 目录。
4. 在「市场」搜索并安装新技能；安装后回到技能库查看。
5. 需要迁移或备份时，使用「设置 → 数据与备份」。

## 数据目录

| 路径 | 内容 |
| --- | --- |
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
- [v0.2.2 发布说明](docs/releases/v0.2.2.md)
- [安全策略](SECURITY.md)

## 参与贡献

提交前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可

[MIT](LICENSE)
