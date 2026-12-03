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

### 提交信息

使用英文 Conventional Commits：

```text
feat: add skill URL installation
fix: preserve market cache on network failure
docs: update release checklist
refactor: split library toolbar
```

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
