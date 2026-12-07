# 更新源

检查更新按以下顺序尝试，遇到第一个有效结果就停止：

1. GitHub Releases 直连（配置了 `owner/repo` 时）
2. GitHub 加速前缀
3. 自定义更新清单

单个请求超时 10 秒，整体最长 20 秒。更新安装包下载后会校验 SHA-256：GitHub API 自动读取 Release 里的 `SHA256SUMS.txt`，Atom 兜底按发布约定拼出同一地址；校验不通过时不会保存或运行安装包。自定义清单也可以直接提供 `checksumUrl` 或 `sha256`。更新源、加速前缀与校验地址都只接受 HTTPS（本机测试地址除外）。

## GitHub 仓库

官方安装包默认使用 `oscar-wang-xin/xin-skill-vault`。需要覆盖时，编辑 `~/.xin-skill-vault/config.json` 的 `updateRepo`：

```text
owner/repo
```

例如：

```text
oscar-wang-xin/xin-skill-vault
```

## GitHub 加速前缀

编辑 `~/.xin-skill-vault/config.json` 的 `updateMirrors`，每行一个前缀。程序会把它拼在 GitHub API 地址前面：

```text
https://ghfast.top/
https://gh-proxy.com/
```

也支持模板：

```text
https://proxy.example/{url}
```

只影响更新元数据请求，不改变技能安装和市场源。

## 自定义更新清单

自定义源适合放在 Gitee、对象存储或自己的服务器。把地址写进 `~/.xin-skill-vault/config.json` 的 `updateManifests`（数组，每项一个地址）。返回 JSON：

```json
{
  "version": "0.2.0",
  "url": "https://example.com/releases/v0.2.0",
  "downloadUrl": "https://example.com/xinskillvault-0.2.0-setup.exe",
  "assetName": "xinskillvault-0.2.0-setup.exe",
  "assetSize": 12345678,
  "checksumUrl": "https://example.com/releases/v0.2.0/SHA256SUMS.txt",
  "sha256": "可选：直接写 64 位十六进制摘要",
  "notes": "本次更新内容",
  "publishedAt": "2026-11-28T00:00:00Z"
}
```

`downloadUrl` 可选；有值时会显示「下载更新」，下载完成后显示「运行安装包」。GitHub Release 会自动选择名称含 `setup` / `installer` 的 exe 或 msi 资产。

也兼容 GitHub Release 的字段：

```json
{
  "tag_name": "v0.2.0",
  "html_url": "https://github.com/owner/repo/releases/tag/v0.2.0",
  "body": "release notes",
  "published_at": "2026-11-28T00:00:00Z"
}
```

## 本机模拟更新

在开发机上可以用一个临时 HTTP 服务提供清单和假安装包，验证检查与下载链路：

```bash
# 1. 任意目录放一个假安装包
printf "fake installer" > /tmp/xinskillvault-0.2.0-setup.exe

# 2. 在同一个目录启动静态服务
python -m http.server 8000 --directory /tmp

# 3. 清单里写
{
  "version": "0.2.0",
  "downloadUrl": "http://127.0.0.1:8000/xinskillvault-0.2.0-setup.exe",
  "assetName": "xinskillvault-0.2.0-setup.exe"
}
```

把清单地址填进 `updateManifests`，检查更新后点击「下载更新」即可验证下载。假包不应当点击「运行安装包」。

## 最低要求

- 清单地址只用 `http://` 或 `https://`；下载安装包要求 HTTPS，仅 `localhost` / `127.0.0.1` / `::1` 的 HTTP 测试地址例外
- 响应不超过 1 MB
- 至少包含 `version` / `latest` / `tag_name` 之一
- 无法解析、超时或 HTTP 错误会自动尝试下一个源
