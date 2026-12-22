# Downright Operations Guide

This guide covers installation, first-run verification on self-signed macOS/Windows builds, configuration and custom themes, setting Downright as the default `.md` handler, and updates/rollbacks.

## 1. Installation

Download the artifact for your platform from [GitHub Releases](https://github.com/crueber/downright/releases) and verify its checksum against `SHA256SUMS`:

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

Each release artifact also has a detached Ed25519 signature sidecar named `<artifact>.sig` containing a signature over that artifact's raw SHA-256 digest. `SHA256SUMS` covers every artifact and `.sig` sidecar; the in-app updater verifies both the SHA-256 digest and the `.sig` signature before installing.

| Platform | Artifact | Install Location |
|---|---|---|
| macOS (Apple Silicon / Intel) | `Downright-<version>-darwin-*.dmg` | Drag `Downright.app` to `/Applications` |
| Windows (x64 / ARM64) | `Downright-<version>-windows-*-setup.exe` | Run NSIS installer (per-user install supported) |
| Linux / Omarchy (user install) | `install-desktop.sh` / `Downright-<version>-linux-*-desktop-installer.tar.gz` | `~/.local/bin`, `~/.local/share/icons/hicolor`, `~/.local/share/applications/downright.desktop` |
| Linux (Arch / Omarchy) | `Downright-<version>-linux-*.pkg.tar.zst` | `sudo pacman -U Downright-<version>-linux-<arch>.pkg.tar.zst` |
| Linux (Debian / Ubuntu) | `Downright-<version>-linux-*.deb` | `sudo apt install ./Downright-<version>-linux-<arch>.deb` |
| Linux (Fedora / RHEL) | `Downright-<version>-linux-*.rpm` | `sudo dnf install ./Downright-<version>-linux-<arch>.rpm` |
| Linux (portable desktop) | `Downright-<version>-linux-*.AppImage` | `chmod +x *.AppImage` |
| Linux (CLI / self-updater) | `Downright-<version>-linux-*.tar.gz` | Single binary only (kept separate from `-desktop-installer.tar.gz`) |

### Linux / Omarchy Desktop Install (no AUR required)

Install Downright for the current user so it appears immediately in Omarchy's Walker launcher (`Super + Space`) and other freedesktop launchers:

```bash
curl -fsSL https://raw.githubusercontent.com/crueber/downright/main/scripts/install-desktop.sh | sh
```

The installer resolves the latest release tag via GitHub's HTTP redirect (never the rate-limited API), verifies `SHA256SUMS`, installs the binary to `~/.local/bin/downright` plus scalable SVG and 256×256 / 512×512 PNG icons into `~/.local/share/icons/hicolor`, writes `~/.local/share/applications/downright.desktop` with an **absolute `Exec=` path** (so GUI launchers work even if `~/.local/bin` is absent from GUI `PATH`), refreshes desktop/icon caches, and checks for `gtk3` + `webkit2gtk-4.1` with distro-specific install hints if missing.

- **Offline / downloaded archive:** `sh scripts/install-desktop.sh --from-archive Downright-<version>-linux-<arch>-desktop-installer.tar.gz --checksums SHA256SUMS`
- **Uninstall (keeps `~/.config/downright` and `.md` files):** `curl -fsSL https://raw.githubusercontent.com/crueber/downright/main/scripts/install-desktop.sh | sh -s -- --uninstall`
- **Native system packages:** `sudo pacman -U Downright-<version>-linux-<arch>.pkg.tar.zst`, `sudo apt install ./Downright-<version>-linux-<arch>.deb`, or `sudo dnf install ./Downright-<version>-linux-<arch>.rpm` (each declares `gtk3`/`webkit2gtk-4.1`/`hicolor-icon-theme` dependencies and refreshes desktop/icon caches automatically).

## 2. Self-Signed First-Run Steps (macOS & Windows)

Release builds prior to commercial Apple Developer / Authenticode certificates may be ad-hoc or self-signed.

### macOS Gatekeeper First-Run

If macOS displays *"Downright cannot be opened because the developer cannot be verified"*:

1. **Finder method:** Control-click (or right-click) `/Applications/Downright.app`, choose **Open**, and confirm **Open** in the dialog. macOS records the exception and subsequent launches open normally.
2. **Terminal method (if quarantined by browser download):**

```bash
xattr -dr com.apple.quarantine /Applications/Downright.app
```

### Windows SmartScreen First-Run

If Windows Defender SmartScreen displays *"Windows protected your PC"*:

1. Click **More info**.
2. Verify the application name and release SHA-256 checksum you downloaded.
3. Click **Run anyway**.

## 3. Configuration & Custom Themes Paths

Downright never modifies or moves your `.md` files out of their original folders. Only app preferences, recent-file paths, window geometry, and user themes (`v1` JSON) are stored in the OS user configuration directory:

| OS | Config Directory | Custom Themes Folder |
|---|---|---|
| macOS | `~/Library/Application Support/downright/` | `~/Library/Application Support/downright/themes/` |
| Windows | `%AppData%\downright\` | `%AppData%\downright\themes\` |
| Linux | `$XDG_CONFIG_HOME/downright/` (default `~/.config/downright/`) | `~/.config/downright/themes/` |

The config directory holds `config.toml` (TOML preferences), `recent.json` (recent-file history), and `themes/` (custom v1 theme files). To reset Downright preferences without affecting any Markdown files, remove `config.toml` from the config directory above.

## 4. Setting `.md` as Default Handler

### macOS

1. Select any `.md` file in Finder and press **Cmd + I** (*Get Info*).
2. Expand **Open with:** and select **Downright.app**.
3. Click **Change All...** to apply to all `.md` files.

### Windows

1. Right-click any `.md` file → **Open with** → **Choose another app**.
2. Select **Downright** and check **Always use this app to open .md files**.

### Linux (XDG Desktop)

```bash
xdg-mime default downright.desktop text/markdown
xdg-mime default downright.desktop text/x-markdown
```

Verify the active handler:

```bash
xdg-mime query default text/markdown
```

## 5. Updates & Rollback

- **Checking for updates:** Automatic update checks are **enabled by default**. About 1.5 s after launch, Downright asynchronously checks allow-listed GitHub Releases for a newer signed release (never blocking startup). For the platform archive, the updater reads the expected SHA-256 digest from `SHA256SUMS`, validates the downloaded archive against that digest, and verifies the Ed25519 signature in the matching `<artifact>.sig` sidecar over the artifact's SHA-256 digest against the embedded public key; unverified or unsigned releases fail closed and are never offered. You can turn automatic checks off with one toggle in **Settings → Updates & Verification → Automatic Update Checks** (or set `autoCheckUpdates = false` in `config.toml`). Manual checks are available from **Settings → Check for Updates** or `downright update --check`.
- **Upgrading:** Download or apply the verified release package over your existing install. Your `.md` documents and `config.toml` / `themes/` directory remain intact.
- **Rolling back:** Reinstall the prior version's `.dmg`, installer, `.deb`/`.rpm`, or `.AppImage` from [GitHub Releases](https://github.com/crueber/downright/releases). Config schemas (`v1`) are forward-compatible and additive within a major version.
