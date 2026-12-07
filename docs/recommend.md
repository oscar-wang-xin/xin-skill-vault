# 推荐清单

「资源 → 推荐」页签读取一份远程 JSON，列出精选技能与推荐理由。

## 配置

官方安装包已内置清单地址，无需配置。从源码构建或需要覆盖时，编辑 `~/.xin-skill-vault/config.json` 的 `recommendUrl`：

| 填法 | 行为 |
| --- | --- |
| 留空 | 使用安装包内置的清单；从源码自行构建时为空 |
| `off` | 关闭推荐页签，不发起任何请求 |
| HTTP(S) 地址 | 使用该地址 |

官方安装包内置了一份默认清单，安装后即可直接使用。从源码自行构建的版本不携带默认地址，需要在 `config.json` 中填写自己的清单地址。

## 下载规则

每次进入推荐页或点击页头「获取更新」都会询问一次源站，但带条件请求头：

```text
第一次：GET /feed.json
        → 200 OK + ETag: "abc123" + 正文（一次性）

之后：  GET /feed.json
        If-None-Match: "abc123"
        → 304 Not Modified + 空正文   ← 几百字节
```

- 内容未变时源站只回 304，客户端直接复用缓存，**不产生正文传输**。
- 内容变了才重新下载并覆盖缓存，所以发布端更新后立刻可见。
- 缓存写在 `~/.xin-skill-vault/recommend.json`，同时保存 `ETag` 与 `Last-Modified`。
- 下载失败但有缓存时，继续显示上次内容并标记「离线 · 显示上次缓存」。
- 清空地址后用内置清单；填 `off` 关闭页签，不发起任何请求。

> 源站必须正确返回 `ETag` 或 `Last-Modified`，条件请求才会生效。
> Cloudflare Pages、GitHub Pages、Nginx 默认都支持；自建服务若关掉了这些头，
> 客户端会退化为每次都完整下载。

这一条同样适用于提示词的「技巧」清单（`docs/recommend.md` 与技巧清单共用同一套抓取逻辑）。

## 格式

```json
{
  "schema_version": "1.0",
  "updated_at": "2026-12-05",
  "skills": [
    {
      "name": "answer-me-with-html",
      "category": "设计与UI",
      "version": "v0.6.4",
      "update_date": "2026-11-24",
      "repo": "QingYunA/answer-me-with-html",
      "author": "QingYunA",
      "description": "Answer me with HTML.",
      "stars": 6832,
      "downloads": 0,
      "note": "把 AI 回答渲染成一页可交互 HTML。",
      "created_date": "2026-12-05",
      "install_url": "https://github.com/QingYunA/answer-me-with-html",
      "source": "github-api"
    }
  ]
}
```

### 顶层字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `schema_version` | 否 | 清单格式版本，当前支持 `1`；写成数字或字符串都可。高于支持版本时页面明确报错。 |
| `updated_at` | 否 | 清单本身的更新时间，显示在页头。缺省取下载时刻。 |
| `title` | 否 | 页头标题，缺省显示「精选技能」。 |
| `description` | 否 | 清单说明，保留字段。 |
| `skills` | 是 | 推荐条目数组。 |

### 条目字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 是 | 技能标识，也是入库后的目录名与标题兜底。 |
| `title` | 否 | 显示名称，缺省用 `name`。 |
| `category` | 否 | 分类，显示在作者后面。 |
| `version` | 否 | 版本号，带不带 `v` 前缀都可以，界面统一显示为 `vX.Y.Z`。 |
| `note` | 否 | 推荐理由，显示在卡片的强调块里。 |
| `description` | 否 | 简介，缺省时用作卡片摘要。 |
| `summary` | 否 | 简介，优先于 `description`。 |
| `tags` | 否 | 标签数组，最多显示 5 个。 |
| `repo` | 否 | `owner/repo` 形式，用作条目去重与安装地址兜底。 |
| `author` | 否 | 作者。 |
| `stars` | 否 | GitHub Stars，显示为 `6.8k` 这类紧凑格式。 |
| `downloads` | 否 | 下载量，可为数字、字符串或空。 |
| `install_url` | 否 | 点「安装」时使用的地址，优先于 `url`。 |
| `url` | 否 | 安装地址，`install_url` 缺失时使用。 |
| `homepage` | 否 | 「来源」按钮打开的页面。 |
| `update_date` | 否 | 最近更新时间。 |

### 安装地址优先级

```text
install_url → url → homepage → https://github.com/{repo}
```

四者都没有时，该条目的「安装」按钮禁用。

## 兼容性

早期 camelCase 写法（`schemaVersion`、`updatedAt`、`reason`、`updatedAt`）仍然可用，两套字段可以混用，方便清单在迁移期间平滑过渡。

`reason` 与 `note` 都会被读入，界面优先显示 `note`。

## 去重与标识

- 有 `repo` 时用归一化后的 repo 作条目 ID，比名称稳定。
- 没有 `repo` 时用名称生成 slug。
- 同一 ID 只保留第一条，避免清单里重复条目渲染两次。
- 既无 `name` 也无 `title` 的条目直接丢弃。
