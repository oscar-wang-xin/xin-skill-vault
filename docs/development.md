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

### 私有清单地址

「资源 → 推荐」与「提示词 → 技巧」的默认清单地址不进公开仓：

- 源码默认值为空（`internal/config/config.go` 的 `DefaultRecommendURL` / `DefaultPromptTipsURL`）；
- 官方打包用 `bash dev/tools/package-official.sh [INSTALL_SCOPE=user]`：它先从 `dev/config/feeds.env` 生成 `internal/config/private_feeds.go`（已 gitignore，`git archive` 不会带走），校验后再调用 `wails3 task package`；
- 漏掉这一步的安装包没有默认清单，所以脚本里带 `--check` 断言；手动打包时也要先跑生成命令；
- 从源码自行构建的版本默认空，用户在设置里填写自己的地址。

### 英文文案

- 新增界面文案必须同时补 `frontend/src/lib/i18n-en.json`；`node dev/i18n-audit.js` 的未收录数应为 0。
- `lib/sample-data.ts` 是示例内容（内置提示词、演示技能），不参与英文覆盖率审计。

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
