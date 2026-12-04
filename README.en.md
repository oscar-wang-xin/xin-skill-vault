<p align="center">
  <img src="docs/assets/logo.png" width="96" alt="Xin Skill Vault logo">
</p>

<h1 align="center">Xin Skill Vault</h1>

<p align="center"><strong>A local-first manager for Agent Skills</strong></p>

<p align="center">Keep skills from different agents' directories in one vault, update once, and distribute on demand.</p>

<p align="center">
  <a href="README.en.md">English</a> ·
  <a href="README.md">简体中文</a>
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

| Skill vault | Agents | Market |
|:---:|:---:|:---:|
| ![Skill vault](docs/screenshots/library.png) | ![Agents](docs/screenshots/agent.png) | ![Market](docs/screenshots/market.png) |

Screenshots come from the running desktop app; the data shown is illustrative.

## Features

| Area | What it does |
|:---|:---|
| **Skill vault** | Scans local skill directories and reads `SKILL.md`, versions, tags, and content fingerprints; supports enable/disable, search, filtering, sorting, tags, groups, and batch actions. |
| **Agent distribution** | Manages built-in and custom agent directories, distinguishes linked, copied, unmanaged, disconnected, and invalid links; supports importing, repairing, enabling/disabling, and removing agent copies. |
| **Market** | Ships with `skills.sh` and supports custom static `index.json` sources; shows descriptions, installs, stars, and versions, with search, filtering, card/list views, and real installs. |
| **Prompts & projects** | Prompts support hierarchical categories, tags, version history, and Markdown preview; projects connect agents and skills with diffing, batch sync, backup, and trash. |

### Skill vault

- Newest skills appear first by default.
- Disabled skills move to `.disabled/`; the trash supports restore and permanent removal.
- Inspect SKILL.md, version history, notes, and source URLs.
- Groups support tags, icons, and colors. Open a group card to inspect its skills, open a skill drawer, remove members, or add multiple skills from a picker.

### Agent distribution

- Distribute with links or copies. Removing an agent copy never modifies the vault source.
- Repair invalid links while preserving the actual state of each agent directory.

#### Auto-detected agents (81)

These are the built-in directories checked on first launch and by **Scan this machine**, defined in `internal/agents/entries.go`. On Windows, `~` expands to `%USERPROFILE%`. If Cherry Studio has a custom userData path, the actual directory is resolved from `~/.cherrystudio/boot-config.json`. Enable, disable, or edit a path in **Settings → Agents**, or add a custom agent.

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
| Universal (`agents`) | `~/.agents/skills` |


### Market and URL installs

- Install, update, and uninstall operations use the real backend; there is no simulated success state.
- Install from GitHub repositories, skill directories, `SKILL.md` files, or ZIP URLs.
- The skill vault toolbar supports repeated URL installs. Closing the dialog does not cancel an install, and a failed install leaves a red dot on the button.
- Background refresh keeps market lists and details current; the default interval is 30 minutes and can be changed in Settings.

### Update notices

The skill vault checks enabled market sources on first open and on manual refresh. Skills with a newer version show a clickable **Update** badge that installs the new version directly.

## Install

v0.2.7 ships Windows, macOS, and Linux builds.

Download the package for the target platform from [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases):

| Platform | Package | Notes |
|:---|:---|:---|
| Windows x64 | `xinskillvault-0.2.7-system-setup.exe` | System-wide installation; administrator rights required |
| Windows x64 | `xinskillvault-0.2.7-user-setup.exe` | Per-user installation; no administrator rights required |
| macOS 12+ | `xinskillvault-0.2.7-macos-arm64.zip` | Apple Silicon |
| macOS 12+ | `xinskillvault-0.2.7-macos-amd64.zip` | Intel |
| Linux x64 | `xinskillvault-0.2.7-linux-amd64.deb` | Debian / Ubuntu |
| Linux x64 | `xinskillvault-0.2.7-linux-amd64.tar.gz` | Portable archive |

On macOS, unzip the archive and move `Xin Skill Vault.app` to Applications. The build is unsigned and not notarized. If macOS blocks the first launch, run:

```bash
xattr -dr com.apple.quarantine "/Applications/Xin Skill Vault.app"
```

On Linux, install GTK4 and WebKitGTK 6.0. The `.deb` declares the dependencies; the `.tar.gz` requires the runtime libraries to be installed separately.

> The packages are not code-signed. Windows SmartScreen may warn about an unknown publisher. Verify the download source and SHA-256 before running the installer.

Requirements: Windows 10/11 x64, macOS 12+, or Linux x64 with GTK4 and WebKitGTK 6.0. On first launch the app creates its data directory, but it does not create or modify existing skills under `~/.xin/skills`.

## Quick start

1. Open **Settings → Agents** and confirm the agent directories to manage.
2. Open **Skill Vault** and scan or add local skills.
3. Open **Agents** and import or distribute skills to the target agent directories.
4. Open **Market** to search for and install new skills; return to the vault to inspect them.
5. Use **Settings → Data & Backup** for migration or backups.

The interface supports Simplified Chinese and English. Switch languages in **Settings → General → Language**; the change applies immediately.

## Data directories

| Path | Contents |
|:---|:---|
| `~/.xin/skills` | Skill content; disabled skills live under `.disabled/` |
| `~/.xin/prompts` | Prompt root directory; configurable in Settings |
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

- [Architecture](docs/architecture.md)
- [Development](docs/development.md)
- [Release process](docs/release.md)
- [Static market format](docs/market-index.md)
- [Update source format](docs/update-sources.md)
- [Changelog](CHANGELOG.md)
- [v0.2.7 release notes](docs/releases/v0.2.7.md)
- [Older release notes](docs/releases/v0.2.5.md)
- [Security policy](SECURITY.md)

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before submitting changes.

## License

[MIT](LICENSE)

<p align="center"><sub>Built for local-first skill workflows.</sub></p>
