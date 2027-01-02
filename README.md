<p align="center">
  <img src="docs/assets/logo.png" width="96" alt="Xin Skill Vault logo">
</p>

<h1 align="center">Xin Skill Vault</h1>

<p align="center"><strong>A local-first manager for Agent Skills</strong></p>

<p align="center">Keep skills from different agents' directories in one vault, update once, and distribute on demand.</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/oscar-wang-xin/xin-skill-vault/releases"><img src="https://img.shields.io/github/v/release/oscar-wang-xin/xin-skill-vault?label=release&sort=semver" alt="Release"></a>
  <a href="https://github.com/oscar-wang-xin/xin-skill-vault/releases"><img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-0078D4" alt="Platform"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/oscar-wang-xin/xin-skill-vault" alt="License"></a>
</p>

<p align="center">
  <a href="#install">Download</a> ·
  <a href="#features">Features</a> ·
  <a href="#build-from-source">Build from source</a> ·
  <a href="#docs">Docs</a>
</p>

<p align="center">
  <img src="docs/screenshots/overview.png" width="100%" alt="Xin Skill Vault overview">
</p>

## Why use it

> **One copy of every skill. Every agent gets what it needs.**

- **One vault**: each skill lives at `~/.xin/skills/<slug>/SKILL.md` and is no longer copied between agents.
- **On-demand distribution**: link first, copy when linking is unavailable, and back up the previous target before overwriting it.
- **Local-first**: no account, no upload of skill content, and no telemetry.
- **Auditable**: sources, versions, distribution relationships, and update history stay on the local machine.
- **Market installs stay in the vault**: a market install enters the vault first; distribution remains an explicit user action.

## Screenshots

| Skill vault | Agents | Resources |
|:---:|:---:|:---:|
| ![Skill vault](docs/screenshots/library.png) | ![Agents](docs/screenshots/agent.png) | ![Resources](docs/screenshots/market.png) |

Screenshots come from the running desktop app; the data shown is illustrative.

## Features

| Area | What it does |
|:---|:---|
| **Skill vault** | Scans local skill directories and reads `SKILL.md`, versions, tags, and content fingerprints; supports enable/disable, search, filtering, sorting, tags, groups, and batch actions, plus a read-only health check. |
| **Agent distribution** | Manages built-in and custom agent directories, distinguishes linked, copied, unmanaged, disconnected, and invalid links; supports importing, repairing, enabling/disabling, and removing agent copies; recurring distributions can be saved as scenes. |
| **Resources** | Two tabs: **Market** and **Recommended**. Market ships with `skills.sh` and supports custom static `index.json` sources, with descriptions, installs, stars, versions, search, filtering, card/list views, and real installs. Recommended reads a remote curated feed. |
| **Prompts** | Two tabs: **Mine** and **Tips**. Mine supports hierarchical categories, tags, version history, Markdown preview, full-text search, import/export, and {{variables}} fill-in on copy with reusable value presets; Tips reads a remote feed of curated prompts you can copy or add to Mine in one click. |
| **Prompt Lab** | Rule-based prompt review with a six-dimension score, deterministic rewrites you can adopt one by one, a template reorder, related examples, and an optional local-model rewrite; prompt cards show a score badge. |
| **Floating window** | Prompt floating window (`xin-helper`, Windows only): a floating icon docked to the screen edge; `Ctrl+Alt+P` opens a panel of frequent prompts and clicking one inserts it at the cursor in any app; `Ctrl+Alt+S` or the selection toolbar beside the text collects it into the prompt library; its UI language follows the main app's language setting (Chinese / English). |
| **Projects** | Projects connect agents and skills with diffing, batch sync, backup, and trash. |
| **Settings** | Storage usage, trash and log retention, daily auto backup, module visibility, portable mode, and the built-in guide. |

### Skill vault

- Newest skills appear first by default.
- Disabled skills move to `.disabled/`; the trash supports restore and permanent removal.
- Inspect SKILL.md, version history, notes, and source URLs.
- Groups support tags, icons, and colors. Open a group card to inspect its skills, open a skill drawer, remove members, or add multiple skills from a picker.
- Star any skill to add it to **Favorites**; click the star again to remove it from the list.

### Agent distribution

- Distribute with links or copies. Removing an agent copy never modifies the vault source.
- Repair invalid links while preserving the actual state of each agent directory.

#### Auto-detected agents (109)

These are the built-in directories checked on first launch and by **Scan this machine**, defined in `internal/agents/entries.go`. On Windows, `~` expands to `%USERPROFILE%`. Two agents resolve their skill directory from their own config; the table lists the fallback:

- Cherry Studio: with a custom userData path, resolved from `~/.cherrystudio/boot-config.json`.
- OpenWrite: reads the unified directory from `%APPDATA%/com.openwrite/OpenWrite/`; skills live under `skills/` inside it.

Enable, disable, or edit a path in **Settings → Agents**, or add a custom agent.

| Agent | Default skill directory |
| --- | --- |
| Claude Code (`claude-code`) | `~/.claude/skills` |
| Codex CLI (`codex`) | `~/.codex/skills` |
| OpenCode (`opencode`) | `~/.config/opencode/skills` |
| Cursor (`cursor`) | `~/.cursor/skills` |
| Windsurf (`windsurf`) | `~/.codeium/windsurf/skills` |
| Gemini CLI (`gemini-cli`) | `~/.gemini/skills` |
| GitHub Copilot (`copilot`) | `~/.copilot/skills` |
| Cline (`cline`) | `~/.cline/skills` |
| Roo Code (`roo-code`) | `~/.roo/skills` |
| Continue (`continue`) | `~/.continue/skills` |
| Aider (`aider`) | `~/.aider/skills` |
| Zed (`zed`) | `~/.config/zed/skills` |
| Amp (`amp`) | `~/.amp/skills` |
| Goose (`goose`) | `~/.config/goose/skills` |
| OpenHands (`openhands`) | `~/.openhands/skills` |
| Qwen Code (`qwen`) | `~/.qwen/skills` |
| Kimi CLI (Moonshot AI) (`kimi`) | `~/.kimi/skills` |
| iFlow CLI (`iflow`) | `~/.iflow/skills` |
| Crush (`crush`) | `~/.config/crush/skills` |
| Factory Droid (`droid`) | `~/.factory/skills` |
| Kiro (`kiro`) | `~/.kiro/skills` |
| Trae (`trae`) | `~/.trae/skills` |
| Augment Code (`augment`) | `~/.augment/skills` |
| Sourcegraph Cody (`cody`) | `~/.cody/skills` |
| Tabnine (`tabnine`) | `~/.tabnine/skills` |
| JetBrains AI (`jetbrains-ai`) | `~/.jb-ai/skills` |
| Neovim (`neovim`) | `~/.config/nvim/skills` |
| Mistral Code (`mistral`) | `~/.mistral/skills` |
| DeepSeek CLI (`deepseek`) | `~/.deepseek/skills` |
| Ollama (`ollama`) | `~/.ollama/skills` |
| LM Studio (`lmstudio`) | `~/.lmstudio/skills` |
| Jan (`jan`) | `~/.jan/skills` |
| Hugging Face CLI (`huggingface`) | `~/.huggingface/skills` |
| Replit Agent (`replit`) | `~/.replit/skills` |
| Void (`void`) | `~/.void/skills` |
| PearAI (`pearai`) | `~/.pearai/skills` |
| CodeGeeX (`codegeex`) | `~/.codegeex/skills` |
| Tabby (`tabby`) | `~/.tabby/skills` |
| Refact.ai (`refact`) | `~/.refact/skills` |
| Codeium (legacy) (`codeium`) | `~/.codeium/skills` |
| Magpie (`magpie`) | `~/.config/magpie/library` |
| pi (`pi`) | `~/.pi/agent/skills` |
| Hermes Agent (`hermes`) | `~/.hermes/skills` |
| T3 Code (`t3code`) | `~/.t3code/skills` |
| Orca (`orca`) | `~/.orca/skills` |
| Lingma (`lingma`) | `~/.lingma/skills` |
| Comate (`comate`) | `~/.comate/skills` |
| iFlyCode (`iflycode`) | `~/.iflycode/skills` |
| CodeArts (`codearts`) | `~/.codearts/skills` |
| Qoder (`qoder`) | `~/.qoder/skills` |
| MarsCode (`marscode`) | `~/.marscode/skills` |
| Z.ai GLM (`zai`) | `~/.zai/skills` |
| MiniMax Agent (`minimax`) | `~/.minimax/skills` |
| StepFun (`stepfun`) | `~/.stepfun/skills` |
| SenseNova (`sensenova`) | `~/.sensenova/skills` |
| Yi (`yi`) | `~/.yi/skills` |
| Grok Build (`grok`) | `~/.grok/skills` |
| Warp (`warp`) | `~/.warp/skills` |
| Kilo Code (`kilo`) | `~/.kilocode/skills` |
| Mistral Vibe (`vibe`) | `~/.vibe/skills` |
| Devin (`devin`) | `~/.config/devin/skills` |
| Google Jules (`jules`) | `~/.jules/skills` |
| Amazon Q Developer (`amazonq`) | `~/.aws/amazonq/skills` |
| Plandex (`plandex`) | `~/.plandex/skills` |
| Codebuff (`codebuff`) | `~/.codebuff/skills` |
| Open Interpreter (`interpreter`) | `~/.open-interpreter/skills` |
| SWE-agent (`sweagent`) | `~/.swe-agent/skills` |
| JetBrains Junie (`junie`) | `~/.junie/skills` |
| Helix (`helix`) | `~/.config/helix/skills` |
| Emacs (gptel) (`emacs`) | `~/.emacs.d/skills` |
| Firebase Studio (`firebase`) | `~/.idx/skills` |
| Wave Terminal (`wave`) | `~/.waveterm/skills` |
| Zencoder (`zencoder`) | `~/.zencoder/skills` |
| Qodo (`qodo`) | `~/.qodo/skills` |
| Baichuan (`baichuan`) | `~/.baichuan/skills` |
| MiniCPM (`minicpm`) | `~/.minicpm/skills` |
| Tencent Cloud AI Code Assistant (`tencent-ai`) | `~/.tencentai/skills` |
| Alma (`alma`) | `~/.config/alma/skills` |
| WorkBuddy (`workbuddy`) | `~/.workbuddy/skills` |
| DeepSeek Harness (`dsh`) | `~/.dsh/skills` |
| CodeBuddy (`codebuddy`) | `~/.codebuddy/skills` |
| Cherry Studio (`cherry`) | `%APPDATA%/CherryStudio/Data/Skills` |
| OpenWrite (`openwrite`) | `~/Documents/skills` (resolved from OpenWrite config) |
| WriterX Hermes (`writerx-hermes`) | `%APPDATA%/WriterX Hermes/dsh-home/skills` |
| Universal (`agents`) | `~/.agents/skills` |
| AiderDesk (`aider-desk`) | `~/.aider-desk/skills` |
| Antigravity (`antigravity`) | `~/.gemini/config/skills` |
| AstrBot (`astrbot`) | `~/.astrbot/data/skills` |
| IBM Bob (`bob`) | `~/.bob/skills` |
| OpenClaw (`openclaw`) | `~/.openclaw/skills` |
| CodeArts Agent (`codearts-agent`) | `~/.codeartsdoer/skills` |
| Codemaker (`codemaker`) | `~/.codemaker/skills` |
| Cortex Code (`cortex`) | `~/.snowflake/cortex/skills` |
| inference.sh (`inference-sh`) | `~/.inferencesh/skills` |
| Kode (`kode`) | `~/.kode/skills` |
| Moxby (`moxby`) | `~/.moxby/skills` |
| Ona (`ona`) | `~/.ona/skills` |
| Terramind (`terramind`) | `~/.terramind/skills` |
| Tinycloud (`tinycloud`) | `~/.tinycloud/skills` |
| Trae CN (`trae-cn`) | `~/.trae-cn/skills` |
| Neovate (`neovate`) | `~/.neovate/skills` |
| AdaL (`adal`) | `~/.adal/skills` |
| Universal (config) (`universal`) | `~/.config/agents/skills` |
| Mira (`mira`) | `~/.mirasim/skills` |
| Kettu (`kettu`) | `~/.kettu/skills` |
| Oh My Pi (`omp`) | `~/.omp/agent/skills` |
| Prime Agent (`prime-agent`) | `~/.prime/agent/skills` |
| Muse Code (`muse`) | `~/.config/muse/skills` |
| ZCode (`zcode`) | `~/.zcode/skills` |


### Resources: market and recommendations

- Install, update, and uninstall operations use the real backend; there is no simulated success state.
- Install from GitHub repositories, skill directories, `SKILL.md` files, or ZIP URLs.
- The skill vault toolbar supports repeated URL installs. Closing the dialog does not cancel an install, and a failed install leaves a red dot on the button.
- Background refresh keeps market lists and details current; the default interval is 30 minutes and can be changed in Settings.
- The **Recommended** tab loads a remote recommendation feed and shows cards with title, summary, reason, tags, version, and update date. The feed is cached at `~/.xin-skill-vault/recommend.json`; see [recommendation feed](docs/recommend.md) for the format.
- Sections are switched with pill tabs at the top, with market and recommendations each in their own panel. The market toolbar uses two rows, and its right-hand actions collapse into icons on narrow windows.
- Recommended and Tips both offer search and sorting (by date added or by name). The toolbar stays on one line; on narrow windows it drops the status text first, then collapses sort and refresh into icons.
- Skills can be starred as favorites and collected under the **Favorites** filter. The detail dialog accepts a note, and hovering a card or list row shows that note. Favorites and notes are stored locally per item.
- Installed market skills are compared against the last commit that touched that skill's folder upstream. A difference marks the skill as updatable, and updating replaces the vault copy while the previous version moves to the trash.
- When a skill with the same name but a different origin already exists, the app asks whether to overwrite or keep both. Keeping both stores the new one as `<skill>_<source>` so neither is affected.

### Prompts: Mine and Tips

- The top tabs switch between **Mine** and **Tips**; the two stay independent.
- **Mine**: organised by category, with hierarchical categories, tags, version history, and Markdown preview. The category column is resizable and resets to its default width on double click. The toolbar exports the current category (or everything) to files and imports them back.
- Search covers titles, tags, and the body of every version. When a body contains {{variables}}, copying asks for values first; variables left empty keep their placeholders.
- **Tips**: a remote feed of curated prompts grouped by category; category tabs follow the feed order, and a single category hides the tab bar. Its toolbar offers the same search and sorting as Recommended.
- Each tip can copy its prompt to the clipboard or be added to Mine as a regular prompt; the target category is created when missing.
- The detail dialog shows the full prompt, description, and preview image; the image enlarges inside the dialog only.
- Official builds ship with the feed URLs built in. For source builds, set `recommendUrl` / `promptTipsUrl` in `~/.xin-skill-vault/config.json`. Every open asks the source whether the file changed — an unchanged file costs one tiny conditional request, and only real changes are downloaded.

### Prompt Lab

- **Prompt Lab** (sidebar **Lab** group, shortcut `G R`) reviews a prompt and rewrites it: five rule groups, six-dimension scoring (0–100), per-item or one-click adoption, a template reorder that only rearranges existing sentences, and related examples from the prompt-tips feed and your own prompt library (collapsed by default).
- **Save as prompt** / **Save as new version** opens a dialog for title, category and tags (or a version note). A prompt loaded from the library also gets a **Save** button that overwrites the displayed version in place (no dialog, no new version). Drafts survive leaving the page; only **Clear** discards them. Prompt cards show a score badge, and **Review in Prompt Lab** opens a prompt with its current text.
- The help button beside the notification bell at the top right opens the user guide.

### Prompt floating window (xin-helper)

- **xin-helper** is a standalone Windows app shipped with the Windows installer. It docks a floating icon to the screen edge; `Ctrl+Alt+P` (configurable) toggles the prompt panel, and clicking a prompt pastes it as a single block at the cursor of the previously active window; the clipboard is only borrowed after a complete backup and restored verbatim, otherwise the insert is cancelled.
- Select text in any app and press `Ctrl+Alt+S`, or click the selection toolbar that appears beside the selection, to open the collect card and save it as a new prompt. The category defaults to the last used one.
- Closing the main app does not close the floating window. The floating window has no tray icon of its own: everything is controlled from the main app's tray icon in the notification area, whose right-click menu has Prompt window (checked while shown), Selection helper (checked while on), Open main window, Settings and Quit. The **Quit** button at the bottom of the panel works too. Tune it in **Settings → Floating window** (Windows only).
- Command line: `xin-helper.exe --force` starts the floating window even when `hud.json` says `enabled: false` (or the file does not exist yet) — for running the helper by hand while debugging. `--quit` tells a running instance to exit, `--version` prints its version. A `hud.json` that cannot be parsed is treated as enabled (the helper keeps running and logs it to `XINHELPER_LOG`) rather than silently exiting.

### Local MCP server (optional, read-only)

`xinskillvault-mcp.exe` (bundled with the Windows installer) is a local, read-only MCP server for Claude Code, Cursor and other MCP clients. It runs as a stdio subprocess — no port, no network, no token, no cloud account — and exposes 7 read-only tools to browse and search your skill and prompt libraries (`list_skills`, `search_skills`, `get_skill`, `list_prompts`, `search_prompts`, `get_prompt`, `list_agents`).

Open **Settings → MCP** to copy the client configuration and run a live handshake check. It works alongside the running main app without lock conflicts. Sessions, trash, backups, logs and configuration paths are never exposed. No configuration is required: the app works identically without it.

Two optional write tools (`save_prompt`, `update_prompt_meta`) are available only after enabling **Allow MCP to modify prompts** in the same settings section (off by default, prompts only, never deletions). The prompt page also supports multi-select for batch category and tag updates.

### Update notices

On first open of the skill vault, and on every manual refresh, each installed skill is compared with its own upstream repository (the last commit that touched the skill's directory, not the whole repository's push time); the toolbar refresh forces a re-check. Skills with a newer upstream commit show a clickable **Update available** badge, and the sidebar shows how many updates are waiting. Skills without an upstream repository (imported locally or installed by hand) are not checked.

Updates run one at a time: clicking another skill while one is updating queues it, the button shows **Queued**, and it starts automatically when the current update finishes.

The app also checks for its own updates on startup. When one is available, a notice appears in the lower-right corner and a new-version badge appears beside the version on Overview. Windows can download, quit, and install after confirmation; macOS and Linux open the matching Release download page.

## Install

Every release ships Windows, macOS, and Linux builds. In the file names below, `x.x.x` stands for the version.

Download the installer from [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases):

| Platform | Package | Notes |
|:---|:---|:---|
| Windows x64 | `xinskillvault-x.x.x-setup.exe` | Per-user installation; no administrator rights, choose your own folder |
| macOS arm64 | `xinskillvault-x.x.x-macos-arm64.zip` | Unsigned; first launch may need `xattr -dr com.apple.quarantine` |
| macOS x64 | `xinskillvault-x.x.x-macos-amd64.zip` | Unsigned |
| Linux x64 | `xinskillvault-x.x.x-linux-amd64.deb` / `.tar.gz` | Requires GTK4 and WebKitGTK 6.0 |

Requirements: Windows 10/11 x64; macOS 12+; Linux with GTK4 and WebKitGTK 6.0. On first launch the app creates its data directory, but it does not create or modify existing skills under `~/.xin/skills`.

### Portable mode

No separate portable archive is shipped. To convert an existing install into portable mode, drop an empty `portable.txt` next to the executable. On launch everything is written to a `data/` folder beside it instead of your home directory:

```text
XinSkillVault/
├─ xinskillvault.exe
├─ portable.txt        # empty file; its presence enables portable mode
└─ data/
   ├─ skills/          # skill vault
   ├─ prompts/         # prompts
   ├─ config.json
   ├─ vault.db
   ├─ logs/  cache/  trash/  snapshots/
```

Put skills in `data/skills`. Copy the whole folder to another machine and keep working; deleting it uninstalls completely. Settings → Data marks when portable mode is active.

## Quick start

1. Open **Settings → Agents** and confirm the agent directories to manage.
2. Open **Skill Vault** and scan or add local skills.
3. Open **Agents** and import or distribute skills to the target agent directories.
4. Open **Resources → Market** to search for and install new skills; return to the vault to inspect them.
5. Use **Settings → Data & Backup** for migration or backups.

The full manual is **[docs/help.md](docs/help.md)** (Chinese only) — installation and startup, interface and shortcuts, vault, market, agents and distribution, prompts, projects, sessions and cleanup, trash, settings, data, backup and migration, FAQ, also available as **[HTML](docs/help.html)**. The in-app copy opens from the **?** button beside the notification bell (or **Settings → About → User guide**).

The interface supports Simplified Chinese and English. Switch languages in **Settings → General → Language**; the change applies immediately, including the floating panel and the main app's tray menu.

**Settings → Data & Backup → Module visibility** has two independent switches: disable Skill recommendations and disable prompt tips. Both are off by default; turning one on hides the corresponding **Resources → Recommended** or **Prompts → Tips** tab.

## Data directories

| Path | Contents |
|:---|:---|
| `~/.xin/skills` | Skill content; disabled skills live under `.disabled/` |
| `~/.xin/prompts` | Prompt directory; configurable in Settings |
| `~/.xin-skill-vault/` | Configuration, SQLite index, cache, logs, trash, and snapshots |

`~/.xin/skills` belongs to the user. Startup and scanning are read-only; writes happen only when the user explicitly imports, updates, distributes, or disables a skill.

## Security and privacy

- Skill content is never executed automatically.
- HTML in market details and prompt previews is sanitized.
- External links open in the system browser instead of running inside the app.
- No usage data is collected, and skill content or local paths are never uploaded.

## Build from source

Requirements:

- Go 1.26+
- Node.js 20+ (24 recommended)
- Wails 3 CLI
- NSIS (Windows packaging only)

```bash
git clone https://github.com/oscar-wang-xin/xin-skill-vault.git
cd xin-skill-vault
cd frontend && npm ci && cd ..

wails3 task dev
wails3 task build
wails3 task package
```

If `makensis` is not on `PATH` during Windows packaging:

```bash
PATH="/c/Program Files (x86)/NSIS:$PATH" wails3 task package
```

See the [development guide](docs/development.md) for macOS and Linux cross-build commands.

Regenerate bindings after changing Go methods exported to the frontend:

```bash
wails3 generate bindings -ts -i -clean=true
```

`frontend/bindings/` is generated; do not edit it by hand.

## Quality gates

```bash
# Go
go vet ./internal/... .
go test ./internal/...
go test -race ./internal/vault
gofmt -l ./internal .

# Frontend
cd frontend
npm run typecheck
npm run lint
npm test
npm run build
```

## Project layout

```text
main.go                  Wails application entry point
internal/
  appdir/                Fixed directory resolution
  config/                config.json
  db/                    SQLite setup and migrations
  fsx/                   Filesystem and ZIP primitives
  ipc/                   Frontend/backend DTOs, error codes, events
  market/                Market source parsing and detail fetching
  vault/                 Skill vault, distribution, projects, backup services
frontend/
  src/views/             Pages
  src/components/        Components
  src/stores/            Pinia state
  src/services/          Backend adapter layer
  bindings/              Generated Wails bindings
build/                   Build configuration and platform assets
docs/                    Architecture, development, and release docs
```

## Docs

Most project documentation is currently written in Simplified Chinese.

- [User guide](docs/help.md) ([HTML](docs/help.html)) — for end users
- [Architecture](docs/architecture.md)
- [Development](docs/development.md)
- [Release process](docs/release.md)
- [Static market format](docs/market-index.md)
- [Recommendation feed format](docs/recommend.md)
- [Prompt tips feed format](docs/prompt-tips.md)
- [Update source format](docs/update-sources.md)
- [Changelog](CHANGELOG.md)
- [v0.6.18 release notes](docs/releases/v0.6.18.md)
- [v0.6.17 release notes](docs/releases/v0.6.17.md)
- [v0.6.16 release notes](docs/releases/v0.6.16.md)
- [v0.6.15 release notes](docs/releases/v0.6.15.md)
- [v0.6.14 release notes](docs/releases/v0.6.14.md)
- [v0.6.13 release notes](docs/releases/v0.6.13.md)
- [v0.6.12 release notes](docs/releases/v0.6.12.md)
- [v0.6.11 release notes](docs/releases/v0.6.11.md)
- [v0.6.10 release notes](docs/releases/v0.6.10.md)
- [v0.6.9 release notes](docs/releases/v0.6.9.md)
- [v0.6.8 release notes](docs/releases/v0.6.8.md)
- [v0.6.7 release notes](docs/releases/v0.6.7.md)
- [v0.6.6 release notes](docs/releases/v0.6.6.md)
- [v0.6.5 release notes](docs/releases/v0.6.5.md)
- [v0.6.4 release notes](docs/releases/v0.6.4.md)
- [v0.6.3 release notes](docs/releases/v0.6.3.md)
- [v0.6.2 release notes](docs/releases/v0.6.2.md)
- [v0.6.1 release notes](docs/releases/v0.6.1.md)
- [v0.6.0 release notes](docs/releases/v0.6.0.md)
- [v0.5.5 release notes](docs/releases/v0.5.5.md)
- [Older release notes](docs/releases/v0.2.5.md)
- [Security policy](SECURITY.md)

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before submitting changes.

## License

[MIT](LICENSE)

<p align="center"><sub>Built for local-first skill workflows.</sub></p>
