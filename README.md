[![Downright — Snappy offline Markdown viewer and editor](assets/social/card.png)](https://crueber.github.io/downright/)

<div align="center">
  <h1>Downright</h1>
  <p><strong>Snappy, strictly offline Markdown viewer, editor, and split-view desktop app &amp; CLI.</strong></p>
  <p>Built with pure Go 1.27, Wails v3, Svelte 5, and CodeMirror 6 — engineered to open 500 KB files in milliseconds with zero telemetry or cloud accounts.</p>
  <p>
    <a href="https://github.com/crueber/downright/actions/workflows/ci.yml"><img src="https://github.com/crueber/downright/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
    <a href="https://github.com/crueber/downright/releases"><img src="https://img.shields.io/github/v/release/crueber/downright?include_prereleases" alt="Latest release"></a>
    <a href="https://crueber.github.io/downright/"><img src="https://img.shields.io/badge/Website-crueber.github.io%2Fdownright-8C3B2B.svg" alt="Website"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-8C3B2B.svg" alt="MIT License"></a>
    <img src="https://img.shields.io/badge/Platforms-macOS%20%7C%20Windows%20%7C%20Linux-1C1B18.svg" alt="Platforms: macOS, Windows, Linux">
  </p>
  <p>
    <a href="https://crueber.github.io/downright/">Website</a> ·
    <a href="https://github.com/crueber/downright/releases/latest">Download</a> ·
    <a href="#why-downright">Why Downright</a> ·
    <a href="#screenshots">Screenshots</a> ·
    <a href="#install">Install</a> ·
    <a href="#cli">CLI</a> ·
    <a href="#for-developers">For Developers</a> ·
    <a href="LICENSE">MIT License</a>
  </p>
</div>

---

## Why Downright?

Most Markdown apps launch a heavyweight browser runtime that stalls opening a 400 KB specification, jitter mid-scroll when lazy chunks resize, or phone home with telemetry you never opted into. Downright treats speed and local ownership as non-negotiable invariants:

| What matters | Measured baseline / posture |
| --- | --- |
| **500 KB Markdown render** | **~35 ms** default `goldmark` + `chroma/v2` render pass (`< 50 ms` hard gate; raw HTML is escaped by default, optional sanitized mode adds `bluemonday`) |
| **Preview scroll geometry** | **0 px** `scrollHeight` drift across full documents; scrollbar drags track 1:1 |
| **Untrusted outbound traffic** | **0 bytes** — zero telemetry, zero CDNs, remote images blocked by default; the only default check is the signed GitHub update check (enabled by default, one toggle in Settings) |
| **Live Split editing** | Coalesced 16 ms / 48 ms edits + slim incremental IPC (`<= 64` changed blocks) |
| **Desktop & CLI parity** | Every document, export, `.md` takeover, and update flows through `internal/ops` |

### Core Capabilities

- **Read, Split, Write & Focus modes:** Switch with `Cmd/Ctrl+1/2/3`, enter distraction-free **Focus Mode** for reading or writing (`Cmd/Ctrl+Shift+F` or the top-bar focus toggle), resize the hierarchical `H1`–`H6` TOC outline (`Cmd/Ctrl+\`), and configure independent **Static / Fluid** widths for Viewer and Editor (`Alt+W`).
- **Adaptive multi-tab bar, Folder workspace & Plain-Text mode:** Single-tab windows keep chrome on one compact row; opening 2+ tabs reveals a full-width slim tab bar with `Cmd/Ctrl+Shift+[/]` / `Ctrl+Tab` cycling and a filterable **All Open Tabs** switcher. Or open an entire folder (`File → Open Folder…` `Cmd/Ctrl+Alt+O`, top-bar `Folder…`, `downright ./docs`, or drag-and-drop) to browse files from a theme-matched far-left project sidebar (`Cmd/Ctrl+B`) to the left of your Outline using a clean single active buffer without top-bar tab clutter. Quickly reopen your last 10 **Recent Files** (`Cmd/Ctrl+Shift+O`, auto-reopening the most recent Markdown document on launch), drop `.md` or `.txt` files directly onto the window, and edit plain text (`.txt`, `.text`, `.log`, UTF-8 files) without Markdown rendering.
- **Image lightbox & Keyboard Shortcuts menu:** Click any standalone Markdown image for aspect-ratio-preserving zoom fitted to the window (`Esc`, `←`/`→`), and press `Cmd/Ctrl+/` (or **Help → Keyboard Shortcuts**) for the OS-aware shortcut reference modal.
- **Four WCAG 2.2 AA themes + custom JSON:** Ships with `Alabaster`, `Charcoal`, `Sepia`, and `High Contrast` (with matched native window background and initial HTML theme tokens for zero startup flash), plus live-reloaded custom themes under `<UserConfigDir>/downright/themes/`.
- **Offline Markdown extensions, smart export & native print:** YAML frontmatter cards, GitHub callouts, bundled offline KaTeX math, strict-sandbox Mermaid SVG diagrams, escaped vs. strictly sanitized raw HTML, smart standalone `.html` export naming (`<name>.html`), and black-on-white native OS printing (`Cmd/Ctrl+P`).
- **One-click OS `.md` takeover:** Inspect and register default handler associations for `.md`, `.markdown`, `.mdown`, and `.mkd` on macOS, Linux, and Windows inside Settings.
- **Signed automatic updates, on by default:** About 1.5 s after launch (never blocking startup), Downright asynchronously checks allow-listed GitHub Releases for a newer signed build and verifies the artifact's SHA-256 digest plus its Ed25519 `.sig` signature before offering an install. Turn automatic checks off anytime with the **Automatic Update Checks** toggle in Settings (`Cmd/Ctrl+,`), or trigger a manual check with `downright update --check` / **Settings → Check for Updates**.
- **Safe-by-default atomic saves, Auto-Save & unsaved-changes guard:** Writes to a sibling temp file, flushes with `fsync`, persists crash-recovery `.swap.json` on a debounced background schedule (`2 s` / `5 s`), supports opt-in **Auto-Save Edits** (`30 s` idle debounce + immediate save on switching away from an open file or closing), alerts on external disk edits via `fsnotify`, and prompts before closing, quitting, or switching away from modified files with unsaved changes.

---

## Screenshots

<p align="center">
  <img src="site/img/shot-split-light.png" width="900" alt="Downright Split mode in Editorial Alabaster showing CodeMirror 6 source synced with rendered prose">
</p>

<p align="center">
  <img src="site/img/shot-split-dark.png" width="900" alt="Downright Split mode in Charcoal dark theme">
</p>

<p align="center">
  <img src="site/img/shot-focus-light.png" width="900" alt="Downright Focus Mode in Editorial Alabaster hiding surrounding chrome for distraction-free reading and writing">
</p>

---

## Install

Pre-built binaries and installers are published on [GitHub Releases](https://github.com/crueber/downright/releases/latest) alongside `SHA256SUMS` and per-artifact Ed25519 `.sig` sidecars (each signing the artifact's SHA-256 digest):

- **Linux / Omarchy desktop (no AUR required):** One-line user installer (downloads the latest desktop bundle via redirect, verifies `SHA256SUMS`, installs into `~/.local/bin` + hicolor icons, and writes `~/.local/share/applications/downright.desktop` with an absolute `Exec=` path so Omarchy's Walker launcher `Super + Space` finds it immediately):

  ```bash
  curl -fsSL https://raw.githubusercontent.com/crueber/downright/main/scripts/install-desktop.sh | sh
  ```

  Uninstall anytime (keeps user config and Markdown files): `curl -fsSL https://raw.githubusercontent.com/crueber/downright/main/scripts/install-desktop.sh | sh -s -- --uninstall`.

- **Linux native packages (`amd64` / `arm64`, runtime: `gtk3` + `webkit2gtk-4.1`):**
  - **Arch / Omarchy:** `sudo pacman -U Downright-<ver>-linux-<arch>.pkg.tar.zst`
  - **Debian / Ubuntu:** `sudo apt install ./Downright-<ver>-linux-<arch>.deb`
  - **Fedora / RHEL:** `sudo dnf install ./Downright-<ver>-linux-<arch>.rpm`
  - **Portable desktop:** `.AppImage` or `Downright-<ver>-linux-<arch>-desktop-installer.tar.gz` (bundles binary, `.desktop`, icons, and `install-desktop.sh`)
  - **Headless CLI / self-updater archive:** `Downright-<ver>-linux-<arch>.tar.gz` (single binary only — separate from `-desktop-installer.tar.gz` so desktop vs. CLI downloads do not collide)
- **macOS (`arm64` / `amd64`):** `.dmg` disk image or `.zip` archive (self-signed ad-hoc bundle; see [docs/OPERATIONS.md](docs/OPERATIONS.md) for Gatekeeper first-launch clearance).
- **Windows (`amd64` / `arm64`):** NSIS `setup.exe` installer or portable `.zip`.

Open any file or set Downright as your default `.md` handler from **Settings** (`Cmd/Ctrl+,`) or directly from the terminal:

```bash
downright README.md
downright assoc register
```

---

## CLI

The `downright` binary drives both the desktop app and headless terminal workflows through `internal/ops`:

```bash
downright README.md docs/ARCHITECTURE.md          # Open file(s) in the desktop window
downright ./docs                                  # Open folder workspace sidebar
cat notes.md | downright -                        # Read Markdown from stdin into a tab
downright render SPEC.md --out spec.html          # Export standalone offline HTML
downright check SPEC.md --json                    # Parse metrics, TOC, and blocked image count
downright themes --json                           # List built-in and user themes
downright assoc status                            # Inspect OS .md file-handler status
downright update --check                          # Check GitHub Releases (SHA-256 digest + Ed25519 .sig)
downright version                                 # Print build version
```

---

## For developers

### Prerequisites

- **Go 1.27+** (`CGO_ENABLED=0` pure-Go builds across macOS, Linux, and Windows)
- **Node.js 22+** and **npm**
- **make** (plus `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` when building/testing on Linux)

### Common `make` targets

```bash
make dev           # Build frontend bundle and launch Downright locally
make fmt-check     # Verify Go formatting without modifying files
make lint          # Run Go vet and frontend TypeScript check
make test          # Run Go unit and integration suites with -race
make perf-check    # Enforce the <50 ms 500 KB Markdown render budget
make bench         # Run 500 KB Markdown render benchmark and write reports/bench.txt
make check         # Full local & CI gate (fmt-check, lint, test, perf-check, build, repo-check, product-check)
make repo-check    # Verify repository hygiene, workflows, release tooling, and license allowlist
make product-check # Verify PRODUCT-CHECKLIST.md and static site gates
make site-check    # Validate the static GitHub Pages site (site/)
make site-preview  # Preview the staged site at http://127.0.0.1:8099
make release       # Cross-compile, package (.dmg/.exe/.deb/.rpm/AppImage), and sign dist/
```

### Performance & engineering standards

Read [AGENTS.md](AGENTS.md) before modifying the renderer, scroll-sync engine, or frontend build. Speed regressions on 500 KB parsing, invariant preview `scrollHeight` geometry, or IPC payload sizing are treated as merge blockers; verify changes with `make bench` and headless Obscura checks.

### Repository layout

```text
cmd/        Unified desktop + CLI binary (downright) and Ed25519 signer (downright-sign)
internal/   Pure-Go core (ops, markdown, doc, config, theme, assoc, updater, ui)
frontend/   Embedded Svelte 5 + TypeScript + CodeMirror 6 workspace and bundled KaTeX/Mermaid
site/       Static GitHub Pages website (zero CDN, zero telemetry, WCAG 2.2 AA)
assets/     Locked Split Folio vector icon (assets/brand/icon.svg) and social card (assets/social/card.svg|png)
packaging/  macOS .dmg, Windows NSIS, and Linux .deb/.rpm/AppImage build templates
scripts/    Repository, product/site, social-card, and cross-release verification scripts
docs/       Architecture, operations guide, ADRs (DECISIONS/), and buildout plans (PLANS/)
```

### Project links

- **Agent & contributor engineering guide:** [AGENTS.md](AGENTS.md)
- **Website launch checklist:** [PRODUCT-CHECKLIST.md](PRODUCT-CHECKLIST.md)
- **Architecture:** [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- **Operations & packaging:** [docs/OPERATIONS.md](docs/OPERATIONS.md)
- **Contributing:** [CONTRIBUTING.md](CONTRIBUTING.md)
- **Security Policy:** [SECURITY.md](SECURITY.md)
- **Changelog:** [CHANGELOG.md](CHANGELOG.md)
- **License:** [LICENSE](LICENSE)
