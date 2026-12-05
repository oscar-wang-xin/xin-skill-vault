# 推荐清单

「资源 → 推荐」页签读取一份远程 JSON，缓存在 `~/.xin-skill-vault/recommend.json`。

## 配置

设置 → 市场源 → 推荐清单地址，填写 JSON 的 HTTP(S) 地址；留空则关闭推荐页签内容。

缓存规则：

- 首次打开时下载并写入缓存。
- 24 小时内直接读缓存，不重复请求。
- 超过 24 小时或点击页头的「刷新清单」时重新下载。
- 下载失败但有缓存时，继续显示上次内容，并标记「离线 · 显示上次缓存」。

## 格式

```json
{
  "schemaVersion": 1,
  "version": "2026-12-04",
  "updatedAt": "2026-12-04T08:00:00Z",
  "title": "本期精选",
  "description": "编辑挑选的常用技能",
  "skills": [
    {
      "id": "skill-vetter",
      "name": "skill-vetter",
      "title": "技能安全审查",
      "summary": "安装第三方技能前检查权限、可疑命令与红旗项。",
      "reason": "新技能先过一遍再入库，避免把危险脚本带进 Agent 目录。",
      "tags": ["安全", "审查"],
      "url": "https://github.com/example/skill-vetter/archive/refs/heads/main.zip",
      "homepage": "https://skills.sh/example/skill-vetter",
      "version": "1.0.0",
      "author": "example",
      "updatedAt": "2026-12-01"
    }
  ]
}
```

## 字段

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `schemaVersion` | 否 | 清单格式版本，当前为 `1`；大于 1 会被拒绝 |
| `version` | 是 | 清单自身版本，页面显示为「清单 vX」 |
| `updatedAt` | 是 | 清单更新日期 |
| `title` | 否 | 清单标题 |
| `description` | 否 | 清单说明 |
| `skills[].name` | 是 | 技能标识，与技能库 slug 对应时自动标记「已安装」 |
| `skills[].title` | 否 | 展示标题，缺省用 `name` |
| `skills[].summary` | 否 | 一句话简介 |
| `skills[].reason` | 否 | 推荐理由 |
| `skills[].tags` | 否 | 标签，卡片上最多显示 5 个 |
| `skills[].url` | 否 | 安装地址；支持 ZIP、GitHub 仓库、技能目录 |
| `skills[].homepage` | 否 | 来源页；「来源」按钮优先打开它 |
| `skills[].version` | 否 | 版本号 |
| `skills[].author` | 否 | 作者 |
| `skills[].updatedAt` | 否 | 该技能的更新日期 |

没有 `url` 的条目仍会展示卡片，但安装按钮禁用。
