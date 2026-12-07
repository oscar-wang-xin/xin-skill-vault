# 开发

## 环境

- Go 1.26+
- Node.js 20+（推荐 24）
- Wails 3 CLI
- Git Bash（Windows 推荐）
- NSIS（仅 Windows 打包）

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
cd frontend
npm ci
```

## 本地开发

```bash
wails3 task dev
```

只跑前端：

```bash
cd frontend
npm run dev -- --host 127.0.0.1
```

浏览器预览不连接 Go 服务，使用视图内置的预览数据和空结果回退。桌面端功能以 Wails 运行时为准。

## 跨平台构建

macOS 与 Linux 使用 Wails 的 `purego` 后端，可在 Windows 主机上交叉编译：

```bash
wails3 task build GOOS=darwin ARCH=arm64 EXTRA_TAGS=purego OUTPUT=bin/xinskillvault-darwin-arm64
wails3 task build GOOS=darwin ARCH=amd64 EXTRA_TAGS=purego OUTPUT=bin/xinskillvault-darwin-amd64
wails3 task build GOOS=linux ARCH=amd64 EXTRA_TAGS=purego OUTPUT=bin/xinskillvault-linux-amd64
```

macOS 产物需要组装为 `.app`，包含 `Contents/MacOS`、`Contents/Resources`、`Info.plist` 和 `PkgInfo`；当前发布包未签名、未公证。Linux 使用 GTK4 与 WebKitGTK 6.0，`.deb` 由 `build/linux/nfpm/nfpm.yaml` 生成。跨平台产物发布前应在对应系统完成一次实际启动与核心流程验收。

## 目录约定

- `main.go`：窗口、服务注册和生命周期。
- `internal/ipc`：唯一的前后端数据契约。
- `internal/vault`：业务服务；不要把 HTTP、Vue 或界面逻辑放进来。
- `internal/market`：市场协议解析，不依赖数据库。
- `frontend/src/stores`：共享状态和操作。
- `frontend/src/services`：Wails 绑定适配，统一捕获错误。
- `frontend/src/views`：页面级组合，不放底层文件操作。
- `frontend/bindings`：生成代码，禁止手改。

## 新增一个 IPC 方法

1. 在 `internal/ipc` 定义请求和响应结构，必要时增加错误码。
2. 在 `internal/vault` 实现导出方法。
3. 重新生成绑定：

```bash
wails3 generate bindings -ts -i -clean=true
```

4. 在 `frontend/src/services/vault.ts` 增加薄封装。
5. 在 Pinia store 或页面中使用封装，不直接调用生成的 service。
6. 增加 Go 测试；涉及 UI 时补充前端测试。

## 质量门禁

```bash
go vet ./internal/... .
go test ./internal/...
go test -race ./internal/vault
gofmt -l ./internal .

cd frontend
npm run typecheck
npm run lint
npm test
npm run build
```

提交前至少通过 Go 测试、前端类型检查、ESLint 和 Vitest。改动文件系统、安装、分发、备份等路径时，必须补充或更新测试。

`internal/vault` 全量测试约 10 分钟（本机实测 590 秒上下），日常按改动范围跑相关用例；发版前跑一次全量，并补 `go test -race ./internal/vault`。前端全量测试约 15 秒，每次提交都可以跑。

CI（`.github/workflows/ci.yml`）已经包含一条覆盖率门槛：`go test ./internal/... -coverprofile` 后要求总覆盖率 ≥ 50%。本地要看数字时跑同一条命令，再 `go tool cover -func=coverage.out | tail -1`。

## 编码约定

### Go

- 使用 `gofmt`。
- 错误包含上下文，并返回稳定的 `ipc` 错误码。
- 路径操作使用 `filepath`；不要假设工作目录。
- 写文件优先使用临时文件 + rename。
- 涉及用户资产的删除、覆盖必须有明确边界和备份策略。
- 注释解释约束和原因，不记录开发过程。

### TypeScript / Vue

- 开启严格模式，避免 `any`。
- 页面数据通过 `stores/` 获取，不直接拼接 IPC 请求。
- 组件保持单一职责；大页面按工具栏、列表、详情和动作拆分。
- 交互状态放组件，跨页面状态放 Pinia。
- 样式使用 `src/styles/` 的设计令牌和基础类。
- 注释说明行为约束，不写实现来源。

### 结构边界

- 视图只保留布局与跨组件状态；展示单元（行、卡片、工具栏、头部、批量条）各自成组件，动作通过事件上抛。
- 筛选、排序、全选这类可独立验证的规则放进 `src/lib/`，用纯函数或组合式函数实现，并补 vitest 用例。
- 父组件的 scoped 样式只作用于子组件根节点。跨组件共用的类放 `base.css`；拆组件时样式跟着组件走，搬完按「类名 → 归属」逐项核对。
- 整块 CSS 迁移按选择器边界整段搬，不要用花括号计数猜媒体查询的结束位置。
- 浮层关闭统一用 `useDismissable`，它监听 `pointerdown`。测试「点外部关闭」要派发 `PointerEvent`，`.click()` 不会触发。
- 以下位置经过评估保持单文件：`LibraryView` 的工具栏（三档结构共 30 多个绑定，强拆会让两侧都难读）、`AgentsView` 的批处理动作。新增功能优先按上述边界拆，不为了行数拆。

### Store 分域

`stores/vault.ts` 只保留 state、getters 与尚未迁出的动作；按域拆出的动作以对象形式导出，`vault.ts` 用展开合并：

```text
vault-support.ts   存储键、示例数据、目录存档、DTO → 模型
vault-groups.ts    组合的增删改查
vault-projects.ts  项目、关系、分发
vault-content.ts   SKILL.md、备注、版本、对比
vault-trash.ts     回收站统计与清空
```

新动作优先放进对应域文件；方法用 `this: VaultXxxContext` 显式声明所需状态，避免把整个 Store 类型引进来造成循环依赖。剩余域（Agent、安装/市场、技能启停）仍在 `vault.ts`，迁移时沿用同一模式。

### 私有清单地址

「资源 → 推荐」与「提示词 → 技巧」的默认清单地址不进公开仓：

- 源码默认值为空（`internal/config/config.go` 的 `DefaultRecommendURL` / `DefaultPromptTipsURL`）；
- 官方打包用 `bash dev/tools/package-official.sh [INSTALL_SCOPE=user]`：它先从 `dev/config/feeds.env` 生成 `internal/config/private_feeds.go`（已 gitignore，`git archive` 不会带走），校验后再调用 `wails3 task package`；
- 漏掉这一步的安装包没有默认清单，所以脚本里带 `--check` 断言；手动打包时也要先跑生成命令；
- 从源码自行构建的版本默认空，用户在 `~/.xin-skill-vault/config.json` 中填写自己的地址。

### 扫描缓存

技能扫描与 Agent 扫描都先比对目录指纹（文件数、总大小、最大 mtime），一致就复用已存的内容哈希：

- 技能库：`skills.dir_fingerprint`（schema 17）；
- Agent 目录：`scan_cache` 表（schema 18），键是扫描时看到的目录路径。

两张缓存都只服务性能。指纹读失败、为空或哈希缺失时自动退回全量读取；缓存表丢失最坏只是下一次扫描变慢。

### 导航

侧栏与命令面板共用 `frontend/src/lib/nav.ts`；导航项只从路由的 `titleKey` / `groupKey` 生成，`hidden` 路由不进导航。新增页面时必须在 `router/index.ts` 的 `RouteMeta` 里同时给出这两个 key，`nav.spec.ts` 会检查非隐藏路由是否真的出现在导航里。

### 弹窗与焦点

- 全部 `aria-modal="true"` 弹窗都已接入 `useFocusTrap(active, container)`。「打开时才挂载」的弹窗在 `onMounted` 接管焦点；常驻挂载、靠 `open` 切换的弹窗走 `watch(active)`，打开时聚焦第一个控件，关闭时把焦点还给触发元素。
- 容器加 `tabindex="-1"`，保证没有可聚焦控件时也能接收焦点。
- 新增弹窗必须同时具备：`role="dialog"`、`aria-modal="true"`、可读的 `aria-label(ledby)`、焦点陷阱、Esc 关闭。
- `frontend/tests/focus-trap.spec.ts` 会扫描 `src/components`，任何含 `aria-modal="true"` 的组件缺少 `useFocusTrap` 或 `tabindex="-1"` 都会失败；同时覆盖挂载即打开与 `active` 切换两条路径。

### 英文文案

界面文案全部走 key-based 目录，没有运行时 DOM 词典，也没有文本观察器。`lib/i18n.ts` 只保留语言状态、`localStorage` 持久化与 `<html lang>` 同步。

**目录结构**

```text
frontend/src/i18n/messages.ts     汇总入口
messages.settings.ts              设置
messages.app.ts                   外壳、导航、路由
messages.common.ts                通用弹窗、时间、更新提示
messages.palette.ts               命令面板
messages.overview.ts / flow.ts    总览与流程演示
messages.projects.ts / prompts.ts 项目、提示词
messages.library.ts / agents.ts   技能库、Agent
messages.market.ts                市场
messages.drawer.ts / ui.ts        技能抽屉、业务弹窗与剩余页面
frontend/src/i18n/index.ts        t(key, params) 与 locale
```

**规则**

- key 用 `模块.语义`，例如 `settings.saved_theme`；不随中文原文变化；
- 每条必须同时有 `zh` / `en`，带变量的用 `{name}` 占位；
- 模板用 `$t("key")`（全局属性），脚本用 `import { t } from "@/i18n"`；
- 模块级常量不能存 `t()` 的结果；需要随语言变化时改成函数或 `computed`；
- 分类名、来源标记等「界面显示但会落库」的值保留规范值（如 `未分类`、`尚未同步`），只在显示时翻译；比较时用常量，不能用翻译后的字符串；
- 技能名、说明、标签、用户输入与 `lib/sample-data.ts` 属于内容数据，不翻译；`lib/agent-catalog.ts` 的 Agent 名称是目录数据，保持原样；
- `frontend/tests/i18n-keys.spec.ts` 检查双语齐全、变量替换，以及所有已迁移文件只引用存在的 key。

**新增文案**

1. 在对应模块文件追加 `key: { zh, en }`；
2. 模板写 `$t("key")`，脚本写 `t("key")`；
3. 若涉及新文件，把它加入 `i18n-keys.spec.ts` 的文件清单；
4. 跑 `npm --prefix frontend test` 与 `npm --prefix frontend run lint`，模板语法错误只有 lint 会抓到。

**验证**

设置里切换语言后，逐页检查正文、按钮、提示、弹窗与空状态；除内容数据外不应出现中文。`locale` 存在 `xsv2-locale`，启动时由 `initLocale()` 恢复。

### 提交信息

使用英文 Conventional Commits：

```text
feat: add skill URL installation
fix: preserve market cache on network failure
docs: update release checklist
refactor: split library toolbar
```

## 运行日志

日志写在 `~/.xin-skill-vault/logs/`：`app-YYYY-MM-DD.log` 记录全部，`error.log` 只收 ERROR。

扫描、Agent 扫描、市场刷新、备份各留一行耗时，超过 1 秒记为 WARN：

```text
msg="vault ready" ... took=6ms
msg="scan/read finished" took=263ms skills=193     # 读文件 + 算哈希
msg="scan/store finished" took=18ms updated=193    # 写索引
msg="scan/recon finished" took=30ms                # 清理失效分发
msg="scan finished" took=315ms total=193 errors=1
msg="agent scan/read finished" took=200ms dirs=160
msg="agent scan finished" took=257ms agents=11 scanned=157 errors=1
msg="market refresh finished" took=7.473s sources=1 details=470
msg="backup finished" took=120ms dest=xin-skill-vault-backup-20261207-013000.zip
```

用户反馈「打开很慢」时先看这几行，分清时间花在启动、扫描还是网络刷新上，
再决定优化哪一段。耗时统计由 `internal/vault/timing.go` 的 `trackOp` 统一实现。

## 数据与测试

- 测试使用 `t.TempDir()`，禁止写入真实的 `~/.xin/skills`。
- 测试市场网络时使用本地 HTTP 服务或可控的测试入口。
- URL 安装、ZIP 解压、恢复、分发覆盖等路径要覆盖失败场景。
- 前端测试优先测纯函数和状态转换；组件测试避免依赖真实后端。

## 版本

版本号集中在：

- `internal/version/version.go`
- `build/config.yml`
- `frontend/src/lib/app-meta.ts`
- `frontend/package.json`

使用脚本同步前三处：

```bash
python dev/tools/sync-version.py 0.2.6
```

发布流程见 [release.md](release.md)。
