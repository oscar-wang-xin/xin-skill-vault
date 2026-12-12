# 架构

Xin Skill Vault 是一个 Wails 3 桌面应用。Go 侧负责文件系统、SQLite、网络和系统集成；Vue 侧负责界面与本地交互状态；两端通过生成的 IPC 绑定通信。

## 总览

```text
┌─────────────────────────────────────────────┐
│ Wails 3 窗口                                 │
│  Vue 3 + Pinia + Vue Router                 │
│  views / components / stores / services      │
└──────────────────────┬──────────────────────┘
                       │ generated IPC bindings
┌──────────────────────▼──────────────────────┐
│ Go Service                                   │
│  internal/vault    技能库、分发、项目、备份     │
│  internal/market   市场源解析与详情抓取         │
│  internal/agents   Agent 目录适配              │
│  internal/config   配置读写                    │
│  internal/db       SQLite 打开与迁移            │
│  internal/fsx      文件系统与 ZIP 原语          │
└──────────────┬───────────────┬───────────────┘
               │               │
        ~/.xin/skills     ~/.xin-skill-vault/
        ~/.xin/prompts    config / SQLite / cache
```

## 数据边界

### 文件系统是事实来源

技能正文和提示词正文都以文件形式存在。SQLite 保存索引、标签、版本、项目和分发关系，可以删除后由扫描重建。

- `~/.xin/skills/<slug>/SKILL.md`：技能正文。
- `~/.xin/skills/.disabled/<slug>`：停用技能。
- `~/.xin/prompts/`：提示词文件，支持分类层级。
- `~/.xin-skill-vault/`：应用私有数据，不属于用户技能资产。

### 技能依赖

技能之间需要配合时，在 `SKILL.md` 的 frontmatter 里显式声明：

```yaml
---
name: xin-example
description: 示例技能
requires: [xin-helper, xin-formatter]
---
```

扫描时只读这个字段，不在正文里按名字匹配 —— 正文提到别的技能名通常只是举例（例如构建器在文档里列出 17 个技能作示例），按名字匹配会大面积误报。

依赖只用于提示：详情页把不在技能库里的依赖标成待安装，分发不会被阻断。

### 应用私有数据

| 路径 | 内容 |
| --- | --- |
| `config.json` | 用户设置和市场源 |
| `vault.db` | SQLite 索引 |
| `cache/` | 市场、更新和临时下载缓存 |
| `logs/` | 应用日志 |
| `trash/` | 回收站与恢复备份 |
| `snapshots/` | 技能版本快照 |
| `vault.lock` | 单实例写锁 |

### 便携模式

程序目录存在 `portable.txt` 时，`appdir.Portable` 把全部数据放到 `<程序目录>/data`，
目录扁平、不带 `~/.xin` 前缀：`config.json`、`vault.db`、`logs/`、`trash/`、`snapshots/`、`cache/`，
技能库是 `data/skills`，提示词是 `data/prompts`。整个文件夹拷走即可换机使用。

用标记文件而不是自动判断：开发时可执行文件在临时目录，自动判断会误判成便携模式。

便携布局下技能库与提示词都落在应用数据目录内，路径守卫对**默认目录**单独放行，
其余落在 `data/` 里的路径仍按重叠规则拒绝。

## 启动与关闭

1. Wails 调用 `ServiceStartup`。
2. `appdir.Resolve` 解析固定目录；程序目录有 `portable.txt` 时改走 `appdir.Portable`。
3. 获取 `vault.lock`，阻止两个进程同时写应用数据。
4. 读取 `config.json`；配置损坏时回退默认值并记录日志。
5. 打开 SQLite 并执行迁移。
6. 复制内置市场快照（只在目标缓存不存在时）。
7. 启动市场后台刷新任务。
8. 窗口就绪后，前端通过 `Ping`、`ListSkills` 等接口加载数据。

关闭时先取消并等待市场后台任务，再关闭数据库和写锁。

## 核心模块

### `internal/vault`

业务服务聚合层，按职责拆分：

- `scan.go`：扫描技能库并同步索引。
- `distribute.go`：分发、冲突处理、覆盖备份。
- `agent_manage.go`：Agent 目录内的技能启用、删除和链接修复。
- `project*.go`：项目关联、差异和批量同步。
- `prompts.go` / `content.go`：提示词、备注和版本；提示词正文以文件为唯一数据源，数据库只存索引。
- `prompt_tips.go`：提示词技巧清单的抓取、缓存与「加入我的」。
- `recommend.go`：资源推荐清单的抓取、缓存与已安装标记。
- `cache_file.go`：缓存文件的原子写入，临时文件 + rename。
- `backup.go` / `restore.go`：备份、恢复与诊断。
- `market*.go`：市场列表、详情缓存与后台刷新。
- `install_github.go`：GitHub 仓库/目录 URL 的技能定位与安装。
- `update*.go`：版本检查（GitHub API / Atom / 自定义清单）、安装包选择与下载。`update_scope.go` 判断当前程序是系统级还是用户级安装，据此取对应的安装包。

### `internal/market`

只负责市场协议和网络解析，不依赖 Vue：

- 静态 `index.json` 解析。
- `skills.sh` 首页、trending 和搜索解析。
- 详情页 meta 信息提取。
- 推荐清单与技巧清单的解析，字段兼容 snake_case 与早期 camelCase。
- `conditional.go`：远程清单的条件请求，靠 `ETag` / `Last-Modified` 判断是否需要重新下载。
- ZIP 下载与安全检查由 `vault` 和 `fsx` 完成。

### `frontend`

- `stores/` 是页面共享状态的唯一来源。
- `services/vault.ts` 是 Wails 绑定的薄适配层，统一处理错误与空结果。
- `views/` 只组织页面，不直接拼接底层 IPC 请求。
- 路由使用 hash 模式，适合桌面壳与静态预览。

## 市场数据流

1. 前端读取本地快照，立即渲染。
2. 请求后端市场列表。
3. 后端按来源读取磁盘缓存；超过 TTL 或显式刷新时重新抓取。
4. 列表返回后，前端批量请求详情并更新卡片。
5. 后台任务按设置间隔刷新列表，并分批更新详情缓存。
6. 网络失败时保留上次可用缓存，并标记离线状态。

缓存层级：

```text
内置快照（go:embed）
  → ~/.xin-skill-vault/cache/
  → 前端 localStorage 快照
```

任何一层都不覆盖更新、更完整的下一层数据。

## 并发与一致性

- 技能库写操作由服务层串行处理；启动时持有文件锁。
- 市场列表与详情使用独立缓存；详情写盘前加锁。
- 市场缓存通过临时文件 + rename 原子替换。
- 后台任务可取消；应用退出时等待任务结束。
- 分发覆盖前先把旧目标移入回收站。
- 配置写入采用临时文件 + rename。

## 安全边界

- 技能内容不会被自动执行。
- 市场安装只写入技能库，不自动分发到 Agent。
- ZIP 解压限制路径穿越、符号链接和大小。
- URL 安装只接受 HTTPS（本机 `localhost` / `127.0.0.1` 可用 HTTP），重定向同样校验，并限制下载大小。
- Markdown 预览和备注 HTML 经过 DOMPurify 清洗。
- 外部链接通过系统浏览器打开，不在应用内导航。
- 更新包下载后读取 Release 的 `SHA256SUMS.txt` 校验 SHA-256；校验地址与下载地址都只接受 HTTPS（本机测试地址除外）。
- 弹窗打开时背景页面进入 `inert` 状态并锁定滚动，焦点陷阱按栈只让最上层接管键盘。
- 备份恢复在启动时执行；恢复失败会回滚数据库与配置。

## 扩展点

- 新增 Agent：在 `internal/agents` 和前端 Agent 清单中登记目录与探测规则。
- 新增市场协议：在 `internal/market` 增加解析器，并在 `market_sources` 增加类型。
- 新增 IPC：在 `internal/ipc` 定义请求/响应，在 `internal/vault` 实现，重新生成绑定。
- 新增页面：在 `frontend/src/views` 创建视图，路由懒加载，数据走 Pinia store。
