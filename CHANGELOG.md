# Changelog

All notable user-visible changes to Downright are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.6] - 2026-12-22

### Added
- **No-AUR Linux/Omarchy desktop installer & native Arch package:** Added POSIX `scripts/install-desktop.sh` (also bundled in `Downright-<ver>-linux-<arch>-desktop-installer.tar.gz`, kept separate from the single-entry CLI/updater `.tar.gz`), which resolves the latest GitHub release via redirect, verifies `SHA256SUMS`, installs into `~/.local/bin` + `hicolor` SVG/256/512 PNG icons, writes `~/.local/share/applications/downright.desktop` with an absolute `Exec=` path and Walker search `Keywords=`, refreshes desktop/icon caches, checks `gtk3`/`webkit2gtk-4.1` with distro hints, and supports `--uninstall` while preserving user config and Markdown files. Added native Arch `.pkg.tar.zst` packaging alongside `.deb` and `.rpm` in `nfpm.yaml` (with `gtk3`, `webkit2gtk-4.1`, `hicolor-icon-theme`, and `postinstall.sh` cache refresh), expanded release verification to the exact 20-artifact matrix, and updated `README.md`, `docs/OPERATIONS.md`, `docs/ARCHITECTURE.md`, and `site/index.html`.

## [0.3.5] - 2026-12-22

### Added
- **Progressive mouse and trackpad scroll acceleration:** Added opt-out progressive scroll acceleration (`scrollAcceleration` in `config.toml`, enabled by default and toggleable in **Settings → Editor & Typography**) across `PreviewPane` and `EditorPane`, ramping up rapidly during sustained mouse wheel rolls, brisk trackpad drags, and repeated trackpad swipes while preserving `1x` precision for single notches, slow reading crawls, gentle flick momentum tails, native scrollbar dragging, horizontal scrolling, pinch-to-zoom, and `0 px` `scrollHeight` drift.

## [0.3.4] - 2026-12-20

### Fixed
- **Linux desktop crash on recent-menu updates:** Dispatched `Open Recent` menu rebuilds and `mainMenu.Update()` onto the GTK main thread with `application.InvokeSync` in `internal/ui`, preventing `SIGSEGV` crashes in Wails v3 `menuBarNew` when opening files, launching a second instance, or changing recent history from background event handlers.

## [0.3.3] - 2026-12-17

### Fixed
- **Linux release cross-packaging workflows:** Built `wails3@v3.1.0` with `CGO_ENABLED=0 -tags purego,gtk3` in both GitHub and Forgejo release workflows (avoiding GTK4/WebKitGTK-6 `pkg-config` errors on GTK3 Linux runners), installed `file`, `squashfs-tools`, and `desktop-file-utils` for `appimagetool`, and added a `scripts/check-repo.sh` guard.

## [0.3.2] - 2026-12-17

### Security
- **Custom theme and CSS sanitization:** Added custom theme token key/value allowlists, `schema_version` / `version` validation, `\\\r?\n` line-continuation and escape decoding before `</style` stripping, SVG `data:` URI blocking, and balanced `image-set(...)` sanitization across Go and frontend validators (`internal/theme`, `frontend/src/lib/theme.ts`), plus `ReplaceAllLiteralString` boot-style injection and standalone HTML export CSP headers.
- **Sandboxed local assets & HTML sanitization:** Enabled local `.svg` image serving via single-descriptor `doc.OpenValidatedAsset` (closing TOCTOU races) with `Content-Type: image/svg+xml`, `X-Content-Type-Options: nosniff`, and strict `default-src 'none'; style-src 'unsafe-inline'; sandbox` CSP headers; enforced raster-only `data:` image URLs, `<a>` data-URL stripping, and current-document `/__downright_asset__` rebinding (`internal/doc`, `internal/markdown`, `internal/ui`).
- **Unified `mailto:` & file-input validation:** Shared `markdown.ValidateMailtoURL` across Markdown rendering, `bluemonday`, external link opening (`internal/ops`), and browser preview fallbacks (supporting `mailto:?subject=...` and `body=` newlines while blocking `attach`/`attachment`, header CRLF, and malformed recipients); constrained test-only update host overrides; enforced canonical symlink containment in folder scans plus regular-file and byte limits (`16 MiB` doc/stdin, `64 MiB` asset).
- **Fail-closed release signing & update verification:** Enforced fail-closed Ed25519 + SHA-256 verification across the updater client, release packaging, exact 16-artifact matrix verification, and pinned `appimagetool`/`rcodesign` checksums; preserved automatic update checks enabled by default (deferred 1.5 s post-launch, one-toggle off in Settings).

### Added
- **Startup crash recovery & conflict detection:** Automatically scan and restore validated `.swap.json` recovery buffers as dirty tabs on startup, detect post-crash external disk edits (`ExternalModified`) to prevent unsafe auto-saves, clear stale swap files matching disk, and consume one-time startup/recovery notices cleanly (`internal/doc`, `internal/ops`, `internal/ui`).
- **Frontend verification & performance budget gates:** Added `svelte-check` typechecking and Vitest unit tests (`make frontend-test`), wired automated `make perf-check` (`<50 ms` local 500 KB render gate) and core `<250 ms` startup budget assertions into CI workflows, and added offline license/`NOTICE` verification (`scripts/check-licenses.sh`).

### Fixed
- **Rendering, editor sync & watcher stability:** Moved live Markdown rendering to a single-pass server-owned path (`ops.Service.UpdateDocument`), preserved zero-valued `lineShiftAfter` anchor shifts (including full cache refreshes in `PreviewPane`), short-circuited unmodified normalized `UpdateContent` calls and programmatic CodeMirror reloads, fixed `watchedDirs` refcounts and `watchLoop` `AfterFunc` shutdown synchronization, and degraded gracefully on corrupt `recent.json` or theme-watcher errors.
- **CLI, accessibility, UI errors & cross-packaging:** Made static CLI commands (`version`, `themes`) lightweight and one-shot commands (`assoc`, `update`, `render`, `check`) non-mutating and swap-bypassing with non-zero exit when `update --check` reports errors; fixed stacked modal focus traps (`focusTrap.ts`), `OpenTabsPopover` keyboard routing, dirty-tab update gating (`SettingsSheet`/`UpdateBanner`), visible UI error notices across handlers, UDIF `koly` trailer checks at `EOF-512` (`build-dmg.sh`), `APPIMAGE_ARCH` mapping, and prerelease-safe Windows metadata/NSIS cleanup.

## [0.3.1] - 2026-12-17

### Fixed
- **Shut down application when last window closes:** Enabled `ApplicationShouldTerminateAfterLastWindowClosed: true` on macOS (matching Linux and Windows `DisableQuitOnLastWindowClosed: false`), coordinated last-window `WindowClosing` approval with `ShouldQuit()`, and removed the obsolete windowless Dock reopen handler (`internal/ui`).
- **Clean Forgejo release & nightly workflows:** Replaced missing `tea` CLI calls in `.forgejo/workflows/release.yml` with an idempotent Forgejo REST API publisher (`.forgejo/scripts/publish-release.sh` with `--check` preflight, atomic asset upload/replacement, exact byte-size verification, and `workflow_dispatch` support), fixed root-`sudo` in `.forgejo/workflows/nightly.yml`, and added unit tests and `scripts/check-repo.sh` guards.

## [0.3.0] - 2026-12-16

### Added
- **Minor feature milestone (Folder workspace mode & Auto-Save):** Promotes the far-left theme-matched project folder sidebar (`FolderRail`, canonical containment, single-buffer project switching, switch-away close confirmation), opt-in **Auto-Save Edits** (`30 s` idle debounce + save-on-switch/close), and static GitHub Pages FAQ (`#faq`) into the `0.3` minor release series.

### Changed
- **Documentation & site refresh:** Updated `README.md` and `site/index.html` to document Folder workspace mode (`Cmd/Ctrl+Alt+O`, `Cmd/Ctrl+B`, `downright ./docs`), Auto-Save Edits, and recent-Markdown startup behavior.

## [0.2.5] - 2026-12-16

### Added
- **Folder workspace sidebar & single-buffer project switching:** Open any folder (`File → Open Folder…` `Cmd/Ctrl+Alt+O`, top-bar `Folder…`, CLI `downright <dir>`, or drag-and-drop directory) to display a resizable, theme-matched far-left project sidebar (`FolderRail`, `Cmd/Ctrl+B`) to the left of the Outline rail, with canonical root containment (`internal/ops/folder.go`), single-buffer switching without top-bar tab clutter, and switch-away unsaved-changes confirmation (`Save` / `Discard Changes` / `Cancel`).
- **Auto-Save Edits setting:** Added opt-in `autoSave` preference (**Settings → Editor & Typography → Auto-Save Edits**) with a `30 s` idle debounce for disk-backed edits and immediate automatic saving when switching away from an open file or closing/quitting.
- **Static GitHub Pages FAQ:** Added a 7-question native `<details>` FAQ accordion (`#faq`) with navigation/footer links, sticky-header scroll offset, and a matching `Read the FAQ` button on `404.html` styled across all 4 themes on `site/`.

## [0.2.4] - 2026-12-16

### Added
- **Default reopen of most recent Markdown document:** Automatically reopen the most recently opened Markdown file from history when launched without an explicit file or stdin argument, skipping plain-text and missing entries without mutating history and falling back to `Welcome.md`.

### Fixed
- **Eliminated white startup flash on dark and tinted themes:** Seed native window background color and OS appearance (`NSAppearanceNameDarkAqua`/`Aqua`, Windows `Dark`/`Light`) from the active theme, remove premature `win.Show()` before navigation finishes, inject theme tokens and `data-theme*` into the initial HTML response (`Cache-Control: no-store`), and sync native window background live on theme switches.

## [0.2.3] - 2026-12-16

### Added
- **Image lightbox viewer:** Click any standalone image in rendered Markdown prose to open an aspect-ratio-preserving lightbox fitted cleanly inside the window viewport with caption metadata, natural dimensions, keyboard navigation (`←` / `→` for multi-image documents), and `Esc`/backdrop dismissal (`ImageLightbox`, `PreviewPane`).
- **Focus mode for reading & writing:** Hide top bar, tab bar, TOC outline + sash, and status bar across Read, Split, Write, and Plain-Text modes via `Cmd/Ctrl+Shift+F`, **View → Focus Mode**, or the top-bar focus button, keeping a 2 px top reading-progress hairline and a quiet hover-reveal `Exit Focus` pill (`Esc` closes overlays/Find first before exiting Focus Mode while restoring outline state).
- **OS-aware Keyboard Shortcuts modal:** Open a categorized shortcut reference modal (`Cmd+/` on macOS, `Ctrl+/` on Windows/Linux, **Help → Keyboard Shortcuts**, or the **Settings** footer button) with platform-native keycap labels; filtered CodeMirror's `Mod-/` comment binding so `Cmd/Ctrl+/` toggles shortcuts safely without mutating the editor buffer.

### Changed
- **Documentation & showcase refresh:** Updated `README.md`, static GitHub Pages marketing site (`site/`), `PRODUCT-CHECKLIST.md`, and canonical `1280×720` screenshots (adding Focus Mode) for `v0.2.3`.

## [0.2.2] - 2026-12-16

### Fixed
- **Standalone HTML export naming:** Default the **Export Standalone HTML** Save dialog filename and starting directory to match the open document's filename (`<name>.html`) instead of hardcoded `document.html`, without marking clean buffers dirty (`internal/ops`, `internal/ui`).
- **Native printing & dark/plain-text print stylesheets:** Wired the **Print** button, **File → Print…**, and `Cmd/Ctrl+P` to Wails `Window.Print()` (`NSPrintOperation` on macOS and native webview print on Linux/Windows), forced black-on-white print color tokens regardless of active theme, and enabled multi-page printing in Plain Text editor mode.
- **Top-of-document scroll reset on tab switch:** Reset both preview and CodeMirror scrollbars to line 1 (`scrollTop = 0`) with rAF + cross-pane scroll-sync guards whenever opening a new file or switching tabs so deep scroll positions never bleed across documents.
- **TOC heading indentation & resizable outline sidebar:** Added distinct visual indentation across heading levels `H1`–`H4` with shared deepest indentation for `H5`/`H6`, plus a draggable (`#toc-sash`), keyboard-accessible, double-click-resettable outline sidebar resizer persisted across sessions (`180 px`–`520 px`, responsively clamped on narrow windows).

## [0.2.1] - 2026-12-16

### Added
- **Dedicated multi-tab bar & Open Tabs switcher:** Single-document windows stay on one compact top row; opening 2 or more tabs reveals a full-width slim tab bar with active-tab auto-scroll, horizontal wheel scrolling, overflow edge fades, and an **All Open Tabs** popover (filter search for 5+ tabs, active/dirty indicators, and direct per-row close).
- **Tab navigation shortcuts:** Added `Cmd/Ctrl+Shift+[` (`Show Previous Tab`), `Cmd/Ctrl+Shift+]` (`Show Next Tab`), and `Ctrl+Tab` / `Ctrl+Shift+Tab` cycling across native menus, Wails key bindings, and WebView keyboard handlers.

### Changed
- **Cleaner top bar:** Moved the **400 KB Stress Test** launcher into **Settings → Diagnostics & Benchmarks** (`Cmd/Ctrl+,`) so the top bar stays focused on document navigation.

## [0.2.0] - 2026-12-16

### Added
- **Drag-and-drop file opening:** Drop Markdown or plain-text files directly onto any Downright window (`EnableFileDrop` / `WindowFilesDropped`) to open them as tabs automatically; unsupported or binary files are rejected with a clear dismissible explanation banner.
- **Plain-text editor mode:** Plain-text files (`.txt`, `.text`, `.log`, and valid UTF-8 extensionless text files) open as dedicated plain-text editor tabs without Markdown rendering, syntax highlighting, TOC outline, or HTML export, displaying line counts and a `Plain Text` status indicator.

## [0.1.4] - 2026-12-16

### Added
- **Unsaved-changes confirmation:** Prompt to **Save** / **Save All**, **Discard Changes**, or **Cancel** before closing dirty tabs (`×` or `Cmd/Ctrl+W`), closing the last window with unsaved edits, or quitting the app (`Cmd/Ctrl+Q` / Quit), preserving untitled drafts cleanly if **Save As** is cancelled.
- **Last 10 recent files:** Persist up to 10 recently opened/saved-as Markdown paths in `recent.json` under the user config directory and surface them in both the native **File → Open Recent** submenu (with duplicate-filename disambiguation) and the top-bar **Recent** popover (`Cmd/Ctrl+Shift+O`).

### Fixed
- **Debounced crash-recovery swap persistence:** Moved `.swap.json` writes off the synchronous live-typing path into a background per-document writer (`2 s` idle debounce / `5 s` `maxWait`) serialized against `Save`, `SaveAs`, `Reload`, `Close`, and `CloseAll`.

## [0.1.3] - 2026-12-16

### Fixed
- **Cross-OS Wails v3 auto-updater:** Added signed single-entry `Downright-<ver>-darwin-<arch>-app.zip` macOS updater archives alongside `.dmg`, single-entry Windows `.zip` (`downright.exe`) and Linux `.tar.gz` (`downright`) archives, `MatchReleaseAsset` exact platform archive matching (`internal/updater`), `SetOnQuit` wired to `app.Quit`, `wailsupdater.HandleHelperMode()` startup handling in `cmd/downright/main.go`, and macOS LaunchServices `-psn_*` flag handling.

## [0.1.2] - 2026-12-16

### Fixed
- **Percent-encoded local asset URLs:** Updated `doc.Manager.ResolveLocalAsset` (`internal/doc/doc.go`) to strip URL `?query`/`#fragment` suffixes and leniently decode `%HH` escape sequences (such as `maps%20and%20illustrations/illustration-p006-1.jpg` or `%23` in filenames) while preserving literal `+` and invalid `%` characters, failing closed on any decoded traversal, absolute/drive path, or null-byte escape, and falling back on `ENOENT` for literal `%20` filenames.

## [0.1.1] - 2026-12-16

### Fixed
- **macOS icons:** Generated multi-resolution `assets/brand/icon.icns` and transparent `assets/brand/icon.png` from `assets/brand/icon.svg`, wired `CFBundleIconFile` and `CFBundleTypeIconFile` (`AppIcon`) in `packaging/macos/Info.plist.tmpl`, installed `AppIcon.icns` into `Downright.app/Contents/Resources/` via `build-dmg.sh`, and passed `brand.IconPNG` to Wails `application.Options.Icon`.
- **Windows icons:** Generated multi-resolution `assets/brand/icon.ico` and COFF PE resources (`cmd/downright/rsrc_windows_{amd64,arm64}.syso`) with `RT_ICON`, `downright.exe.manifest`, and `info.json`, and wired NSIS `Icon`, `UninstallIcon`, and Add/Remove Programs `DisplayIcon`.
- **Linux icons:** Added `256x256` and `512x512` transparent PNGs alongside `scalable` SVG in `.deb`/`.rpm` (`nfpm.yaml`) and AppDir (`.DirIcon` + `downright.png` in `build-appimage.sh`), added `Icon=downright` to generated `.desktop` entries, and installed XDG hicolor icons during Linux `.md` association registration.

## [0.1.0] - 2026-12-16

### Added
- Pure-Go `goldmark` + `chroma/v2` + `bluemonday` Markdown engine (`internal/markdown`) rendering 500 KB documents in ~37 ms with incremental block diffing (`DiffBlocksWithShift`) and standalone HTML export.
- Native offline Wails v3.1.0 + Svelte 5 + CodeMirror 6 workspace (`internal/ui`, `frontend/`) with Read, Edit, and live synchronized Split modes, invariant scroll geometry (`0 px` drift), toggleable Table of Contents, and offline KaTeX + Mermaid rendering.
- Four WCAG 2.2 AA themes (`Alabaster`, `Charcoal`, `Sepia`, `High Contrast`) plus custom JSON v1 theme loading and reader/editor width controls (`internal/theme`, `internal/config`).
- Canonical disk document manager (`internal/doc`) with atomic saves, `.swap.json` crash recovery, `fsnotify` external-change detection, and OS `.md` file-association takeover for macOS, Linux, and Windows (`internal/assoc`).
- Shared operation layer (`internal/ops`) backing both the desktop GUI and CLI (`open`, `render`, `export`, `check`, `themes`, `assoc`, `update`, `version`).
- GitHub-allowlisted Ed25519/SHA-256 updater (`internal/updater`), offline release signer (`cmd/downright-sign`), cross-OS Linux packaging (`scripts/release.sh`), Split Folio brand icon and social card (`assets/`), and static GitHub Pages marketing site (`site/`).
- Repository baseline: MIT license, Code of Conduct, `AGENTS.md`, `CONTRIBUTING.md`, `SECURITY.md`, `NOTICE`, `README.md`, and Forgejo/GitHub CI, nightly, Pages, and release workflows.
