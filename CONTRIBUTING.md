# Contributing

感谢参与 Xin Skill Vault。提交前请先读完这一页。

## 环境

- Go 1.26+
- Node.js 20+（推荐 24）
- Wails 3 CLI
- NSIS（仅 Windows 打包需要，`makensis` 需在 PATH 中）
- Windows 建议使用 Git Bash

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
cd frontend
npm ci
```

## 本地开发

```bash
wails3 task dev
```

只开发前端：

```bash
cd frontend
npm run dev -- --host 127.0.0.1
```

浏览器预览不连接 Go 服务；涉及安装、扫描、分发、备份等功能时，必须以桌面端运行结果为准。

## 生成绑定

修改 Go 导出方法、`internal/ipc` 请求/响应或事件后：

```bash
wails3 generate bindings -ts -i -clean=true
```

`frontend/bindings/` 是生成产物，不要手改。

## 提交前检查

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

改动文件系统、安装、分发、恢复、市场网络等路径时，必须补充或更新测试。

## 代码约定

- Go：`gofmt` 必需；错误带上下文，返回稳定的 `ipc` 错误码。
- Go：路径使用 `filepath`，写文件优先临时文件 + rename。
- TypeScript：严格模式，避免 `any`；页面通过 `stores/` 和 `services/` 访问数据。
- Vue：组件保持单一职责；样式复用 `src/styles/` 的令牌与基础类。
- 注释解释约束和原因，不记录开发过程、来源八卦或临时方案。
- 测试涉及文件系统时使用 `t.TempDir()`，禁止写入真实 `~/.xin/skills`。

## 文档

- [README（中文）](README.zh-CN.md) · [English](README.md)
- [架构](docs/architecture.md)
- [开发](docs/development.md)
- [发布](docs/release.md)
- [变更记录](CHANGELOG.md)

新增功能时同步更新 README 的功能说明和相关文档；对外行为变化必须写入 `CHANGELOG.md`。

## 提交信息

使用英文 Conventional Commits：

```text
feat: add skill URL installation
fix: preserve cache on network failure
docs: update release checklist
refactor: split library toolbar
```

一个提交只做一件事。不要提交构建产物、日志、临时目录或本机配置。

## 发布

版本同步、构建、安装包和校验和流程见 [docs/release.md](docs/release.md)。

## 许可

提交代码即表示同意以项目现有的 MIT 许可证发布。
