# 发布

发布流程只处理本地构建与可验证产物；推送远程仓库、创建 GitHub Release 或上传附件需要维护者明确执行。

## 1. 确定版本

使用语义化版本：

- `PATCH`：修复、兼容性调整。
- `MINOR`：向后兼容的新功能。
- `MAJOR`：不兼容的数据或接口变更。

同步版本：

```bash
python dev/tools/sync-version.py 0.6.9
cd frontend
npm version 0.6.9 --no-git-tag-version
cd ..

# 更新 Windows/macOS/iOS 构建资源里的版本号
wails3 task common:update:build-assets
```

确认以下位置一致：

- `internal/version/version.go`
- `build/config.yml`
- `frontend/src/lib/app-meta.ts`
- `frontend/package.json`

## 2. 更新文档

- 更新 `CHANGELOG.md`：把 `[Unreleased]` 段改为 `[<version>] - YYYY-MM-DD`。
- 更新 `frontend/src/lib/app-meta.ts` 的 `releaseNotes` / `releaseNotesEn`（总览页的「本版更新」）。
- 在 `README.md` / `README.zh-CN.md` 的发布说明列表最上面加 v`<version>` 的链接。
- 更新 `docs/releases/<version>.md` 发布说明。这份说明**每次都要**包含以下四项，不能因为本版只改代码就省掉；`dev/tools/release.py` 预检会逐项校验：
  - 「## 安装」表：每个安装包对应的系统与架构。
  - 「## 平台验证」表：Windows 写清在实机上验证了什么；macOS 与 Linux 明写**未在真机验证**。
  - 「## 已知限制」一节：列出本版已知限制。
  - 一句提示：除 Windows 外的版本未在真机进行全面验证，发现问题欢迎提交 Issue（「提交 Issue」可写成链接）。
- 更新 README 中的版本和安装包名称。
- **更新 `docs/help.md`**：改顶部的「适用版本」与「更新于」，并把本版新增/变更的操作写进对应章节。
  改完必须重跑 `node dev/tools/build-help-html.mjs` 重新生成 `docs/help.html`（`--check` 可校验是否同步），否则网页版会停在旧内容。
  这条不是可选项——`frontend/tests/help-doc.spec.ts` 会校验它与 `APP_META.version` 一致，忘了会挂测试。
- 同步宣传页本地源 `D:/Workspace/workbuddy/公众号/outputs/xin-skill-vault/` 下的 `index.html` 与 `help.html`：版本号、日期、中文 DOM、`zh`/`en` 词典的更新说明与帮助页均对齐当前版本，并核对页面中的 Agent 数量等产品数字与当前版本一致；线上上传由维护者自行处理，助手不介入线上。
- 确认公开文档不包含内部计划、临时路径或未公开的发布信息。

## 3. 质量检查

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

## 4. 构建安装包

### Windows

```bash
wails3 task build

bash dev/tools/package-official.sh
cp bin/xinskillvault-amd64-installer.exe bin/xinskillvault-<version>-setup.exe
```

只出一个用户级安装包：装到 `%LOCALAPPDATA%\Programs`，不弹 UAC，安装向导里可以改目录。安装器界面跟随系统语言：简体中文 Windows 显示中文，其余显示英文，不弹语言选择框。`project.nsi` 有一条断言，非 user 的构建会直接失败，避免误发机器级包。

### macOS

```bash
wails3 task build GOOS=darwin ARCH=arm64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-darwin-arm64
wails3 task build GOOS=darwin ARCH=amd64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-darwin-amd64
```

运行 `python dev/tools/package-cross-platform.py` 会生成 `.app` 包与双架构 zip；当前构建不签名、不公证。

### Linux

```bash
wails3 task build GOOS=linux ARCH=amd64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-linux-amd64

python dev/tools/package-cross-platform.py
```

`.deb` 依赖 GTK4 与 WebKitGTK 6.0；同时提供包含二进制、桌面入口和图标的 `.tar.gz`。

检查：

- 安装包可以启动。
- 版本号在「关于」页正确显示。
- 首次启动不会写入 `~/.xin/skills`。
- 备份、恢复、市场后台刷新和 URL 安装可用。
- 卸载不会删除用户技能库。

## 5. 生成校验和

`python dev/tools/package-cross-platform.py` 结束时会自动写 `bin/SHA256SUMS.txt`，
只包含本版的六个产物，换行固定为 LF。

**不要手工 `sha256sum > SHA256SUMS.txt`**：Windows 下重定向会写入 CRLF，
`sha256sum -c` 会把 `\r` 当成文件名的一部分而全部失败；`bin/` 里残留的上一版产物
也很容易被一并写进去。

发布前逐项校验：

```bash
cd bin
sha256sum -c SHA256SUMS.txt
```

把 `SHA256SUMS.txt` 作为 Release 附件上传（客户端更新会下载它校验安装包；只写在发布说明正文里不够）。所有平台产物均未签名；发布说明必须明确提示：

> 安装包未做代码签名，Windows SmartScreen 可能提示未知发布者；macOS Gatekeeper 可能拦截首次启动。请核对来源和 SHA-256。

## 6. 提交与标签

确认工作区干净后：

```bash
git add .
git commit -m "release: v0.5.0"
git tag -a v0.5.0 -m "Xin Skill Vault v0.5.0"
```

远程推送和 Release 创建由维护者确认后执行，不在构建脚本中自动完成。

## 7. GitHub Release

建议附件：

- `xinskillvault-<version>-setup.exe`
- `xinskillvault-<version>-windows-amd64-portable.zip`
- `xinskillvault-<version>-macos-arm64.zip`
- `xinskillvault-<version>-macos-amd64.zip`
- `xinskillvault-<version>-linux-amd64.deb`
- `xinskillvault-<version>-linux-amd64.tar.gz`
- `SHA256SUMS.txt`

发布说明按四类列表写：新增、改进、修复、去掉。只列条目，不解释原因，不写实现细节。

此外必须包含：

- 已知限制
- 系统要求
- 校验和
- 未签名提示

## 回滚

发布后发现问题时：

1. 保留已有安装包和校验和，不覆盖附件。
2. 递增 PATCH 版本修复。
3. 如需撤回 Release，先保留备份，再调整可见性。

## 使用帮助的维护约定

`docs/help.md` 是使用说明的**唯一源**，三处读同一份：

- 仓库里直接看：`docs/help.md`（README 与文档索引都链到它）
- 软件内：设置 → 关于 → 使用帮助（前端用 `?raw` 引入，Vite 打包时内联）
- 以后若有介绍页 / GitHub Pages：直接渲染这个文件

因此**不要**在前端另写一份说明文案，也不要在 README 里复制整章内容——两处必然漂移。
改操作流程时只改 `docs/help.md`。

**HTML 版**：`docs/help.html` 由 `dev/tools/build-help-html.mjs` 从 `docs/help.md` 生成，单文件、零外部依赖，
可直接上传到任意静态站点（当前在线地址 `https://app.zhi-wo.com/app/xin-skill-vault-new/help.html`）。

```bash
node dev/tools/build-help-html.mjs          # 生成
node dev/tools/build-help-html.mjs --check  # 校验是否与 md 同步
```

**不要手改 `docs/help.html`**——下次生成会覆盖。
