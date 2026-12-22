# Downright Architecture

Downright is a strictly offline, cross-platform desktop Markdown viewer and editor built on **Go 1.27**, **Wails v3.1.0**, **Svelte 5**, and **CodeMirror 6**.

## 1. System Topology

```text
+-------------------------------------------------------------------+
|  Entrypoints (cmd/downright, Wails Desktop Shell, OS File Open)   |
+---------------------------------+---------------------------------+
                                  |
                                  v
+-------------------------------------------------------------------+
|               Single Operation Layer (internal/ops)               |
|  - Open / Validate / Read / Atomic Save / Export / Theme / Update |
+----+----------------------------+----------------------------+----+
     |                            |                            |
     v                            v                            v
+----+-------------+    +---------+--------+    +--------------+----+
| Markdown Engine  |    | Config & Themes  |    | Ed25519 Updater   |
| goldmark +       |    | UserConfigDir/   |    | Default-on signed |
| chroma/v2 +      |    | downright        |    | GitHub check;     |
| bluemonday       |    | (schema v1)      |    | Settings toggle   |
+----+-------------+    +------------------+    +-------------------+
     |
     v (Wails IPC / Embedded Dist)
+-------------------------------------------------------------------+
|        WebView UI (Svelte 5 + CodeMirror 6 + KaTeX + Mermaid)     |
|  - Strict CSP (script-src 'self'; connect-src 'self')             |
|  - Chunked DOM viewer + synchronized editor + design tokens       |
+-------------------------------------------------------------------+
```

### Dependency Direction

1. **Frontend (`frontend/`)** renders the UI and CodeMirror 6 editor and calls Wails-bound operations. It never reads or writes the filesystem directly and never makes outbound network requests.
2. **CLI & Desktop Entrypoints (`cmd/`)** parse flags, handle OS file-open events (macOS AppleEvents, Windows/Linux command-line args, single-instance handoff), and delegate all actions to `internal/ops`.
3. **Operation Layer (`internal/ops`)** is the single source of truth for validation, path safety, atomic writes, rendering, exports, preferences, themes, and update checks.
4. **Domain Packages (`internal/...`)** implement pure rendering (`goldmark` + `chroma/v2` + `bluemonday`), file watching (`fsnotify`), OS file associations, and Ed25519 signature verification without importing UI or CLI packages.

## 2. Single Operation Layer (`internal/ops`)

Per Invariant #2 and #20, every state-changing or filesystem operation flows through `internal/ops`:

- **Canonical Store:** The user's `.md` file on local disk is the only canonical document store. Exports (`.html` defaulting to the opened document's basename and directory without dirtying clean buffers / native `Window.Print()` with black-on-white and plain-text print styling), rendered AST outlines (hierarchical H1–H6 indentation with a persisted, resizable left TOC rail), keyboard-focusable click-to-lightbox preview image zoom (Enter/Space on standalone sanitized images; fitting available window space while preserving exact natural aspect ratios, scoped to sanitized standalone images with Escape/Arrow keyboard controls), search indexes, and window session state are generated projections. Opening or switching tabs resets both editor and preview scrollbars cleanly to line 1 (`top = 0`).
- **Atomic Writes & Debounced Crash-Recovery Swap:** Document saves write to a temporary sibling file in the same directory, flush (`Sync`), and atomically rename over the target path. Live typing in Split/Write mode updates memory immediately and schedules crash-recovery `.swap.json` persistence asynchronously per document with a **2 s idle debounce / 5 s `maxWait`** (`internal/doc`), keeping interactive editing free of synchronous disk I/O bursts while cancelling pending swaps cleanly on `Save`, `SaveAs`, `Reload`, and `Close`. When **Auto-Save Edits** (`autoSave` in `config.toml`) is enabled in **Settings**, disk-backed dirty files also save automatically after a **30 s idle debounce** and immediately whenever switching away from an open file.
- **Unsaved-Changes Close & Quit Guard:** Closing a dirty tab (`×` or `Cmd/Ctrl+W`), closing the last window with dirty buffers (`WindowClosing`), switching away from a dirty project file while `autoSave` is disabled, or quitting the application (`ShouldQuit` / `Cmd/Ctrl+Q`) intercepts teardown and prompts the user to **Save** / **Save All**, **Discard Changes**, or **Cancel** (preserving untitled drafts cleanly if Save As is cancelled). Once the last window is allowed to close, the application shuts down cleanly across macOS (`ApplicationShouldTerminateAfterLastWindowClosed: true`), Windows, and Linux.
- **Folder Workspace Mode:** Opening a directory (`File → Open Folder...`, top-bar `Folder…`, CLI `downright <dir>`, or drag-and-drop directory) scans the folder via `internal/ops/folder.go` with strict canonical root containment (skipping `.git`/`node_modules`/dot-directories and symlink escapes, bounded to depth 12 / 2,500 entries) and renders a resizable theme-matched `FolderRail` as the far-left sidebar to the left of `TocRail`. Project files open into a single active workspace buffer without adding top-bar tabs, and switching files treats departing a dirty buffer as closing it (prompting when `autoSave` is off, or saving immediately when `autoSave` is on).
- **Recent Files History:** The last 10 opened/saved-as file paths are persisted in MRU order in `os.UserConfigDir()/downright/recent.json` via `internal/ops` (`internal/config`), surfaced in both the native `File → Open Recent` submenu and the top-bar `Recent` popover (`Cmd/Ctrl+Shift+O`) with zero startup filesystem stats. When launched with no designated file or `stdin`, startup automatically reopens the most recently opened Markdown document from `recent.json` (skipping plain-text or unavailable entries without mutating recent history or adding startup disk writes, falling back to `Welcome.md` when none is available).
- **Adaptive Tab Bar & Quick Switcher:** Single-tab windows keep all chrome on one compact top row; opening 2 or more tabs reveals a dedicated full-width slim tab bar (`TabBar`) with active-tab auto-scroll, horizontal edge overflow indicators, an **All Open Tabs** quick-switcher popover (`OpenTabsPopover`, with filter search for 5+ tabs and direct tab closing), and native + WebView accelerators for `Cmd/Ctrl+Shift+[` / `Cmd/Ctrl+Shift+]` and `Ctrl+Tab` / `Ctrl+Shift+Tab`. The synthetic ~420 KB **400 KB Stress Test** benchmark document launches from **Settings → Diagnostics & Benchmarks** (`Cmd/Ctrl+,`) so the top bar remains uncluttered.
- **Focus Mode & Keyboard Shortcuts Reference:** **Focus Mode** (`Cmd/Ctrl+Shift+F`, `View → Focus Mode`, or the top-bar focus toggle) hides chrome (top bar, tab bar, TOC rail + sash, status bar) for distraction-free reading and writing while preserving saved outline state and invariant scroll geometry, paired with a low-profile top-edge progress hairline and hover-reveal exit pill (`Esc` or `Cmd/Ctrl+Shift+F`). Pressing `Cmd/Ctrl+/` (or `Help → Keyboard Shortcuts`) opens an OS-aware **Keyboard Shortcuts** reference modal (`ShortcutsModal`) rendered with editorial design tokens. Modal surfaces trap Tab focus within the active dialog and restore focus to the invoking control on close; header popovers/menus support arrow-key roving focus, Home/End, Escape, and Tab dismissal.
- **Drag-and-Drop & Plain-Text Mode:** Windows enable Wails native `EnableFileDrop` (`WindowFilesDropped`). Dropped or opened files are classified via `doc.ClassifyFile`: Markdown extensions (`.md`, `.markdown`, `.mdown`, `.mkd`, `.mkdn`, `.mdwn`) open with preview/highlight; plain-text extensions (`.txt`, `.text`, `.log`) and valid UTF-8 extensionless text files open in a dedicated plain-text editor mode without Markdown rendering or syntax highlighting; binary and non-Markdown file types are rejected cleanly with a user-visible explanation banner.
- **Path & Access Checks:** Operations validate canonicalized paths, reject non-regular files or unexpected symlinks where appropriate, and restrict local asset resolution (the same-origin `/__downright_asset__` middleware) to raster image paths confined to the active document's directory.

## 3. Markdown Pipeline: `goldmark` AST + Chunked DOM

To meet the `< 50 ms` 500 KB render budget and `< 250 ms` cold start:

1. **Go Parsing & Highlighting:** `goldmark` parses CommonMark + GFM extensions (tables, task lists, strikethrough, autolinks, footnotes, GitHub-style alerts/callouts) into an AST. Code blocks are highlighted offline in Go using `chroma/v2` with CSS classes mapped to `--tok-*` theme tokens.
2. **Raw HTML & Sanitization:** Raw inline/block HTML in `.md` files is **escaped by default** because `goldmark` runs without unsafe raw HTML (`rawHtml = "escaped"`, the default). When the opt-in `rawHtml = "sanitized"` mode is enabled, rendered block HTML (including raw HTML) passes through `bluemonday` using a tightened safe-element/attribute allow-list (no scripts, styles, SVG, or event handlers; raster-only data image URIs; links restricted to `http`/`https`/`mailto`). In both modes, the custom renderer enforces URL schemes, rewrites local images to `/__downright_asset__?doc=...&path=...`, and replaces remote images with blocked-image placeholders unless `remoteImages` is opted in.
3. **Chunked DOM Rendering:** Large documents are partitioned into logical 30-block `<section class="dr-chunk">` containers with eager layout (`contain: style` and `overflow-anchor: none`) rather than `content-visibility: auto` so `scrollHeight` stays invariant while dragging the native scrollbar. Incremental edits patch only changed blocks/chunks without blocking input frames. Document panes (`PreviewPane` and `EditorPane`) also apply progressive mouse and trackpad scroll acceleration (`scrollAcceleration` in `config.toml`, enabled by default and toggleable in **Settings → Editor & Typography**) via direct non-passive `wheel` listeners that ramp up speed during sustained scrolling while keeping slow drags, gentle flick momentum tails, native scrollbar drags, horizontal scrolling, pinch-to-zoom, and `0 px` `scrollHeight` drift intact.
4. **Offline Math & Diagrams:** `katex` and `mermaid` are bundled locally inside `frontend/dist` (zero CDN fetches). Mermaid runs with `securityLevel: 'strict'`; KaTeX disables remote font/image fetches and unsafe HTML macros.

## 4. CSP & Trust Boundary

Every `.md` file, frontmatter block, embedded HTML snippet, SVG, Mermaid diagram, and external CLI file argument is treated as **untrusted data**:

- **Zero Untrusted Network Bytes:** `internal/ui/middleware.go` enforces a strict Content Security Policy on Wails-served responses:
  - `default-src 'none'`
  - `script-src 'self'`
  - `style-src 'self' 'unsafe-inline'` (scoped to design tokens and KaTeX/Mermaid layout)
  - `font-src 'self' data:`
  - `img-src 'self' data:` (plus `https: http:` only when remote images are explicitly opted in)
  - `connect-src 'self'` (local Wails IPC only; external origins remain disallowed)
  - `object-src 'none'`, `frame-src 'none'`, `form-action 'none'`, `base-uri 'none'`
  - Standalone exported HTML uses an even stricter meta CSP (`default-src 'none'`, `script-src 'none'`, `connect-src 'none'`, `font-src 'none'`, `img-src data:`, `style-src 'unsafe-inline'`).
- **Local Asset Sandbox:** Relative Markdown images (`./images/diagram.png`) are rewritten to same-origin `/__downright_asset__?doc=...&path=...` URLs and served by the Wails asset middleware. `ResolveLocalAsset` and `ValidateAssetFile` enforce canonical directory containment within the active document's directory, reject path traversal (`..`), symlink escapes, non-image files, and oversized assets, and bind existing asset URLs to the current document ID.
- **External Links:** Clicking `http://` or `https://` links opens in the OS default browser via an explicit user-click handler with scheme validation (`http`/`https`/`mailto` only; `javascript:` and `file:` script triggers blocked).

## 5. Theming (`v1` Schema)

Downright ships four built-in WCAG 2.2 AA themes defined in CSS custom properties (`--dr-*`, `--tok-*`, `--font-*`):

- `alabaster` (Editorial Ink & Paper — default light)
- `charcoal` (Dark studio)
- `sepia` (Warm archival)
- `high-contrast` (Maximum legibility)

User-defined themes follow a versioned `v1` schema stored in `os.UserConfigDir()/downright/themes/*.json` (`.toml` is also accepted). The version may be set with the documented `schema_version: 1` field or the legacy `version: 1` alias; conflicts or unsupported versions are rejected. Token keys are restricted to the `SemanticTokenKeys` allowlist, token values must pass a strict safe CSS value policy (no CSS breakouts, escapes, or external URLs) with unsafe or missing tokens falling back to the chosen base theme (`alabaster` or `charcoal`), and all UI components consume tokens exclusively rather than hardcoded hex colors. To prevent light/white startup flashes, window creation applies the active theme's background color and OS appearance (`BackgroundColour`, macOS `NSAppearanceNameDarkAqua`/`Aqua`, Windows Dark/Light) while holding native window reveal until first navigation completes, and `SecurityMiddlewareWithTheme` injects initial `data-theme` attributes and sanitized `#dr-boot-theme` tokens into served `index.html` before first paint.

## 6. OS `.md` File-Association Architecture

- **macOS:** `Info.plist` declares `CFBundleDocumentTypes` (`public.plain-text`, `net.daringfireball.markdown`, `.md`, `.markdown`, `.mdown`, `.mkd`) and handles `application:openFile:` / Wails `OnFileOpen` events for Finder double-clicks and drag-to-dock.
- **Windows:** NSIS installer registers `HKCU\Software\Classes\.md` (and `.markdown`) with a `Downright.Markdown` ProgID and `OpenWithProgids` entry, passing `%1` on launch and forwarding to an existing instance via single-instance IPC when active.
- **Linux:** `.desktop` entry declares `MimeType=text/markdown;text/x-markdown;`, search `Keywords=`, `StartupWMClass=downright`, and `%F` argument handling with bundled `hicolor` SVG + 256×256 / 512×512 PNG icons and `postinstall.sh` cache refreshes across `.pkg.tar.zst` (Arch/Omarchy), `.deb`, `.rpm`, and `.AppImage` packages. For no-AUR user installs, `scripts/install-desktop.sh` (also bundled in `Downright-<ver>-linux-<arch>-desktop-installer.tar.gz`, separate from the single-binary CLI/updater `.tar.gz`) writes `~/.local/share/applications/downright.desktop` with an absolute `Exec=` path so Walker (`Super + Space`) and other launchers find it immediately.

## 7. Ed25519 Auto-Updater

- Automatic update checks are **enabled by default** (`autoCheckUpdates = true` in `config.toml` and `DEFAULT_SETTINGS`). The desktop app defers the check asynchronously about 1.5 s after launch so it never blocks cold start or document rendering.
- Users can disable automatic checks with one toggle: **Settings → Updates & Verification → Automatic Update Checks** (or set `autoCheckUpdates = false` in `config.toml`). Manual checks remain available from **Settings → Check for Updates** and `downright update --check`.
- Fetches release metadata, the `SHA256SUMS` checksum asset, and the selected platform archive's sibling `<artifact>.sig` sidecar from the allow-listed GitHub Releases endpoint (`github.com/crueber/downright`).
- The released artifacts are accompanied by per-artifact `<artifact>.sig` files (raw Ed25519 signatures over each artifact's 32-byte SHA-256 digest) and `SHA256SUMS` (which lists every artifact and `.sig` sidecar). The updater validates the downloaded archive against the expected digest from `SHA256SUMS` and verifies the Ed25519 `.sig` signature over the computed artifact SHA-256 digest against the compile-time embedded `DOWNRIGHT_UPDATE_PUBKEY_HEX` before presenting an install prompt. Unverified, unsigned, or tampered releases are reported as unavailable and are never installable (fail closed).

## 8. CLI Surface & Intentionally N/A Agent Surfaces

The `downright` binary exposes a scriptable CLI directly over `internal/ops` (`downright <file.md|dir>`, `downright render`/`export`, `downright check`, `downright themes`, `downright assoc status|register`, `downright update --check`, `downright version`) with `--json` output, diagnostics on `stderr`, and standard exit codes (`0` success, `1` operational error, `2` usage error).

**OIDC and MCP are intentionally N/A:** Downright is a strictly offline single-user local desktop application with no accounts, remote server, or multi-tenant state. See [docs/DECISIONS/0002-agent-surfaces.md](DECISIONS/0002-agent-surfaces.md) for the recorded rationale.
