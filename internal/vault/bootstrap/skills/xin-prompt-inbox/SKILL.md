---
name: xin-prompt-inbox
description: 把 AI 会话里产出的提示词批量整理成 Markdown 写进 Xin Skill Vault 的中转站（~/.xin/prompts-inbox），用户在应用里点一次「批量生成」即可入库。当用户说「把这些提示词收进技能库」「导出提示词到 xin」「批量入库提示词」，或一次对话产出多条可复用提示词时使用。
version: "1.0.0"
tags:
  - xin-skill-vault
  - prompt
  - workflow
---

# 提示词批量入库（中转站）

把这次对话里攒出来的提示词，写成一批 Markdown 文件，放进 Xin Skill Vault 的中转站目录。
用户打开应用、在提示词页点一下「批量生成」，这些提示词就正式进库了。

## 什么时候用

- 一次对话里产出了多条可复用的提示词（系统提示词、角色设定、任务模板）。
- 用户说「把这些提示词收进技能库」「整理成我的提示词库」。
- 用户已经有一堆散落的 .md 提示词，想一次导入。

**不要用**：只产出一条提示词时，直接用应用里的「新建提示词」更快。

## 中转站在哪

| 平台 | 路径 |
| --- | --- |
| Windows | `%USERPROFILE%\.xin\prompts-inbox` |
| macOS / Linux | `~/.xin/prompts-inbox` |

目录不存在就创建。里面可以按分类建子目录，也可以全放根目录。

## 文件格式

每个提示词一个 `.md`，文件名随意（建议用提示词标题），内容如下：

```markdown
---
title: 一句话标题
category: 写作
tags:
  - 文案
  - 小红书
---

提示词正文写在这里。

可以是多段，也可以包含代码块、变量占位符（如 {topic}）。
```

### 字段说明

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `title` | 建议填 | 提示词标题。不填则用文件名（去掉 `.md`） |
| `category` | 建议填 | 分类。不填则用文件所在的目录名；目录也没有就是「未分类」 |
| `tags` | 可选 | 标签。YAML 列表（每行一个 `- 标签`）或逗号分隔（`a, b, c`），中英文逗号都认 |
| `version` | 可选 | 版本号，默认 1。同一提示词的多个版本要用 `<id>-v1.md`、`<id>-v2.md` 命名 |
| `pinned` | 可选 | `true` 表示这是置顶展示的版本 |

frontmatter 可以整段省略——那时标题取文件名、分类取目录名、版本为 1。

## 三条要守住的规则

1. **先列已有标题再写。** 同标题不同内容会被当成一条**新**提示词导进去，用户会看到两条重名的。
   所以第一步先让用户确认：「这些标题你库里已经有了吗？」或者让他看一遍清单再确认。
2. **同一条提示词的多个版本要共用同一个 ID 前缀**，形如 `xiaohongshu-cover-v1.md`、`xiaohongshu-cover-v2.md`。
   导入时按 `<id>-vN` 合并成一条，不会变成两条。
3. **内容完全相同重复写没关系。** 导入按内容哈希判重，同一份文件导两次只会进一条（第二次记为「跳过」）。

## 操作步骤

1. 从对话里挑出真正的提示词：能直接复制去用的那种，不是解释、不是清单、不是大纲。
2. 按分类分组，每条给一个明确的 `title`。
3. 在中转站目录下按分类建子目录、写文件。写完向用户报一份清单：
   - 一共几条、分了哪几个分类
   - 中转站的绝对路径
4. 告诉用户去操作：

> 打开 Xin Skill Vault → 提示词 → 点右上角「批量生成」。
> 导入成功的文件会被移到中转站的 `.imported/` 子里，不会重复导入。

## 写文件的方式

### Windows（PowerShell）

```powershell
$inbox = Join-Path $env:USERPROFILE ".xin\prompts-inbox"
New-Item -ItemType Directory -Force -Path (Join-Path $inbox "写作") | Out-Null
$md = @'
---
title: 小红书封面文案
category: 写作
tags:
  - 文案
---

你是资深小红书运营，为「{topic}」写 5 个封面标题……
'@
Set-Content -Path (Join-Path $inbox "写作\xiaohongshu-cover.md") -Value $md -Encoding utf8
```

### macOS / Linux（bash）

```bash
inbox="$HOME/.xin/prompts-inbox"
mkdir -p "$inbox/写作"
cat > "$inbox/写作/xiaohongshu-cover.md" <<'EOF'
---
title: 小红书封面文案
category: 写作
tags:
  - 文案
---

你是资深小红书运营，为「{topic}」写 5 个封面标题……
EOF
```

## 常见问题

| 现象 | 原因 | 处理 |
| --- | --- | --- |
| 导入后标题是文件名 | 没写 `title` | 补上，或把文件名改成想显示的标题 |
| 分类是「未分类」 | 既没写 `category`，文件也在中转站根目录 | 补 `category` 或放进分类子目录 |
| 同一条提示词出现两遍 | 两个版本的文件名没共用同一个 ID 前缀 | 改成 `<id>-v1.md` / `<id>-v2.md` |
| 文件留在中转站没被搬走 | 这条没导入成功（frontmatter 写坏了） | 检查 frontmatter 是否为合法的 YAML，`---` 是否闭合 |

## 不要做的事

- 不要直接写进提示词正库（`~/.xin/prompts`）——那是应用的写入范围，绕过导入会让索引对不上。
- 不要删中转站里导不进去的文件——留着，让用户自己看是哪一份、改哪里。
- 不要在用户没确认标题清单前就大批量写入。
