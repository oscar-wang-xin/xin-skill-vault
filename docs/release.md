# 发布

发布流程只处理本地构建与可验证产物；推送远程仓库、创建 GitHub Release 或上传附件需要维护者明确执行。

## 1. 确定版本

使用语义化版本：

- `PATCH`：修复、兼容性调整。
- `MINOR`：向后兼容的新功能。
- `MAJOR`：不兼容的数据或接口变更。

同步版本：

```bash
python dev/tools/sync-version.py 0.2.6
cd frontend
npm version 0.2.6 --no-git-tag-version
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

- 更新 `CHANGELOG.md`。
- 更新 `docs/releases/<version>.md` 发布说明。
- 更新 README 中的版本和安装包名称。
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

PATH="/c/Program Files (x86)/NSIS:$PATH" wails3 task package INSTALL_SCOPE=user
cp bin/xinskillvault-amd64-installer.exe bin/xinskillvault-<version>-user-setup.exe

PATH="/c/Program Files (x86)/NSIS:$PATH" wails3 task package
cp bin/xinskillvault-amd64-installer.exe bin/xinskillvault-<version>-system-setup.exe
```

### macOS

```bash
wails3 task build GOOS=darwin ARCH=arm64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-darwin-arm64
wails3 task build GOOS=darwin ARCH=amd64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-darwin-amd64
```

把二进制放进 `Xin Skill Vault.app/Contents/MacOS/`，并补齐 `Info.plist`、`icons.icns`、`Assets.car` 与 `PkgInfo`，再分别压缩为 `-macos-arm64.zip` 和 `-macos-amd64.zip`。当前构建不签名、不公证。

### Linux

```bash
wails3 task build GOOS=linux ARCH=amd64 EXTRA_TAGS=purego \
  OUTPUT=bin/xinskillvault-linux-amd64

cp bin/xinskillvault-linux-amd64 bin/xinskillvault
wails3 tool package -format deb -config build/linux/nfpm/nfpm.yaml \
  -name xinskillvault -out bin
mv bin/xinskillvault.deb bin/xinskillvault-<version>-linux-amd64.deb
```

`.deb` 依赖 GTK4 与 WebKitGTK 6.0；同时提供包含二进制、桌面入口和图标的 `.tar.gz`。

检查：

- 安装包可以启动。
- 版本号在「关于」页正确显示。
- 首次启动不会写入 `~/.xin/skills`。
- 备份、恢复、市场后台刷新和 URL 安装可用。
- 卸载不会删除用户技能库。

## 5. 生成校验和

```bash
cd bin
sha256sum \
  xinskillvault-<version>-system-setup.exe \
  xinskillvault-<version>-user-setup.exe \
  xinskillvault-<version>-macos-arm64.zip \
  xinskillvault-<version>-macos-amd64.zip \
  xinskillvault-<version>-linux-amd64.deb \
  xinskillvault-<version>-linux-amd64.tar.gz \
  > SHA256SUMS.txt
```

把 `SHA256SUMS.txt` 附在发布说明中。所有平台产物均未签名；发布说明必须明确提示：

> 安装包未做代码签名，Windows SmartScreen 可能提示未知发布者；macOS Gatekeeper 可能拦截首次启动。请核对来源和 SHA-256。

## 6. 提交与标签

确认工作区干净后：

```bash
git add .
git commit -m "release: v0.2.6"
git tag -a v0.2.6 -m "Xin Skill Vault v0.2.6"
```

远程推送和 Release 创建由维护者确认后执行，不在构建脚本中自动完成。

## 7. GitHub Release

建议附件：

- `xinskillvault-<version>-system-setup.exe`
- `xinskillvault-<version>-user-setup.exe`
- `xinskillvault-<version>-macos-arm64.zip`
- `xinskillvault-<version>-macos-amd64.zip`
- `xinskillvault-<version>-linux-amd64.deb`
- `xinskillvault-<version>-linux-amd64.tar.gz`
- `SHA256SUMS.txt`

发布说明至少包含：

- 主要功能
- 修复项
- 已知限制
- 系统要求
- 校验和
- 未签名提示

## 回滚

发布后发现问题时：

1. 保留已有安装包和校验和，不覆盖附件。
2. 递增 PATCH 版本修复。
3. 如需撤回 Release，先保留备份，再调整可见性。
