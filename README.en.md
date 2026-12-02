# Xin Skill Vault

A local-first manager for Agent Skills. Keep skills from different agents' directories in one vault, update once, and distribute on demand.

Xin Skill Vault is agent-agnostic. The skills directories used by Claude Code, Codex, Cursor, Windsurf, OpenCode, Grok, Tongyi Lingma, and other tools can all connect to the same local vault.

[English](README.en.md) | [简体中文](README.md)

[![Release](https://img.shields.io/github/v/release/oscar-wang-xin/xin-skill-vault?label=release&sort=semver)](https://github.com/oscar-wang-xin/xin-skill-vault/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-0078D4)](https://github.com/oscar-wang-xin/xin-skill-vault/releases)
[![License](https://img.shields.io/github/license/oscar-wang-xin/xin-skill-vault)](LICENSE)

[Download](#install) · [Features](#features) · [Build from source](#build-from-source) · [Docs](#docs)

![Overview](docs/screenshots/overview.png)

## Why use it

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

### Skill vault

- Scan local skill directories and read `SKILL.md`, versions, tags, and content fingerprints.
- Enable, disable, search, filter, sort, tag, group, and batch-manage skills.
- Sort by last update time by default.
- Disabled skills move to `.disabled/`; the trash supports restore and permanent removal.
- Inspect SKILL.md, version history, notes, and source URLs.
- Groups support tags, icons, and colors. Open a group card to inspect its skills, open a skill drawer, remove members, or add multiple skills from a picker.

### Agent distribution

- Built-in directories for common agents, plus custom directories with local path detection.
- Distinguish linked, copied, unmanaged, disconnected, invalid-link, and foreign-link states.
- Import unmanaged skills, connect them to the vault, repair invalid links, enable/disable copies, and remove agent-side copies.
- Distribute with links or copies. Removing an agent copy never modifies the vault source.

### Market

- Built-in `skills.sh` source, plus custom static `index.json` sources.
- Market entries include descriptions, install counts, GitHub stars, source, and version.
- Search, filter by source/install state, and switch between card and list views.
- Install, update, and uninstall operations use the real backend; there is no simulated success state.
- Install from GitHub repositories, skill directories, `SKILL.md` files, or ZIP URLs.
- Background refresh keeps market lists and details current; the default interval is 30 minutes and can be changed in Settings.
- Market lists, details, and bundled seed data are cached locally for fast startup.
- New versions found in enabled market sources are surfaced in the skill vault. Click the **Update** badge to install one directly.

### Prompts and projects

- Hierarchical prompt categories, with category creation available in the editor.
- Tags, version history, Markdown editing, and live preview for prompts.
- Associate projects with multiple agents and skills; compare and batch-sync project state.
- Full backup, restore, diagnostics export, and trash management.
- The database stores only indexes and relationships; skill content always comes from the filesystem.

## Install

Download a Windows installer from [Releases](https://github.com/oscar-wang-xin/xin-skill-vault/releases):

- `xinskillvault-0.2.2-setup.exe`: machine-wide installation.
- `xinskillvault-0.2.2-user-setup.exe`: per-user installation; no administrator rights required.

> The installers are not code-signed. Windows SmartScreen may warn about an unknown publisher. Verify the download source and SHA-256 before running the installer.

Requirements: Windows 10/11 x64. On first launch the app creates its data directory, but it does not create or modify existing skills under `~/.xin/skills`.

## Quick start

1. Open **Settings → Agents** and confirm the agent directories to manage.
2. Open **Skill Vault** and scan or add local skills.
3. Open **Agents** and import or distribute skills to the target agent directories.
4. Open **Market** to search for and install new skills; return to the vault to inspect them.
5. Use **Settings → Data & Backup** for migration or backups.

The current UI is in Simplified Chinese.

## Data directories

| Path | Contents |
| --- | --- |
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

## Documentation

Most project documentation is currently written in Simplified Chinese.

- [Architecture](docs/architecture.md)
- [Development](docs/development.md)
- [Release process](docs/release.md)
- [Static market format](docs/market-index.md)
- [Update source format](docs/update-sources.md)
- [Changelog](CHANGELOG.md)
- [v0.2.2 release notes](docs/releases/v0.2.2.md)
- [Security policy](SECURITY.md)

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before submitting changes.

## License

[MIT](LICENSE)
