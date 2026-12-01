# 市场索引格式

Xin Skill Vault 支持任意静态 `index.json` 作为市场源。源地址必须是 `http(s)://`，响应上限 8 MB。

```json
{
  "name": "Example Market",
  "skills": [
    {
      "id": "example/demo",
      "slug": "demo",
      "name": "Demo Skill",
      "description": "一句话介绍",
      "version": "1.0.0",
      "author": "example",
      "icon": "🧩",
      "downloadUrl": "https://example.com/skills/demo.zip",
      "homepage": "https://example.com/skills/demo",
      "installs": 128,
      "tags": ["demo", "example"]
    }
  ]
}
```

规则：

- 顶层可以是 `{"name":"...","skills":[...]}`、`{"data":[...]}`，或直接是一个数组。
- `slug` 与 `name` 必填；`slug` 作为技能目录名。
- `downloadUrl` 必须是 `http(s)` ZIP；安装时复用安全解压与入库流程。
- 同一索引内重复 `slug` 会保留第一条。
- 市场只负责安装到技能库，不会自动分发到 Agent。

## skills.sh

市场源地址填 `https://www.skills.sh/` 即可。应用使用公开的：

```text
GET https://www.skills.sh/api/search?q=...&limit=...
```

搜索不需要 API Key；首页热门榜读取页面里的 `initialSkills`。安装按 `source`（owner/repo）+ `skillId` 找到对应技能目录，不会把整仓误装成一个技能。

站点托管技能（`https://skills.sh/site/<domain>/<skill>`）通过站点自己的：

```text
/.well-known/agent-skills/index.json
/.well-known/skills/index.json
```

读取 v1 文件清单或 v2 归档，并校验路径、大小和可选的 `sha256:` 摘要。
