#!/bin/sh
# install-desktop.sh - user-level Linux/Omarchy desktop installer for Downright.
#
# Installs Downright into ~/.local/bin, hicolor icons into ~/.local/share/icons/hicolor,
# and downright.desktop into ~/.local/share/applications with an absolute Exec= path so
# launchers like Omarchy's Walker (Super + Space) find and launch it immediately.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/crueber/downright/main/scripts/install-desktop.sh | sh
#   sh scripts/install-desktop.sh [--version vX.Y.Z] [--prefix DIR] [--repo OWNER/REPO]
#   sh scripts/install-desktop.sh --from-archive PATH [--checksums PATH] [--prefix DIR]
#   sh scripts/install-desktop.sh --uninstall [--prefix DIR]
set -eu

REPO="${DOWNRIGHT_REPO:-crueber/downright}"
VERSION="${DOWNRIGHT_VERSION:-}"
PREFIX="${HOME}/.local"
PREFIX_SET=0
FROM_ARCHIVE=""
CHECKSUMS_FILE=""
UNINSTALL=0

usage() {
  cat <<'EOF'
Install or uninstall Downright for the current Linux desktop user (no AUR required).

Options:
  --version <vX.Y.Z|X.Y.Z>  Install a specific GitHub Release version (default: latest via redirect)
  --from-archive <path>     Install offline from a local Downright Linux desktop .tar.gz archive
  --checksums <path>        Verify --from-archive against a local SHA256SUMS file
  --prefix <dir>            Install root (default: ~/.local; sets <dir>/bin and <dir>/share)
  --repo <owner/name>       GitHub repository (default: crueber/downright)
  --uninstall               Remove binary, desktop entry, and icons (keeps user config & .md files)
  -h, --help                Show this help text
EOF
}

err() {
  printf 'install-desktop: %s\n' "$*" >&2
  exit 1
}

warn() {
  printf 'install-desktop: warning: %s\n' "$*" >&2
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version)
      [ $# -ge 2 ] || err "--version requires a value"
      VERSION="$2"
      shift 2
      ;;
    --from-archive)
      [ $# -ge 2 ] || err "--from-archive requires a path"
      FROM_ARCHIVE="$2"
      shift 2
      ;;
    --checksums)
      [ $# -ge 2 ] || err "--checksums requires a path"
      CHECKSUMS_FILE="$2"
      shift 2
      ;;
    --prefix)
      [ $# -ge 2 ] || err "--prefix requires a directory"
      PREFIX="$2"
      PREFIX_SET=1
      shift 2
      ;;
    --repo)
      [ $# -ge 2 ] || err "--repo requires owner/name"
      REPO="$2"
      shift 2
      ;;
    --uninstall)
      UNINSTALL=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      err "unknown option: $1 (try --help)"
      ;;
  esac
done

case "$REPO" in
  */*) ;;
  *) err "invalid --repo '$REPO': expected owner/name" ;;
esac

[ -n "$PREFIX" ] || err "--prefix must not be empty"
PREFIX="${PREFIX%/}"
[ -n "$PREFIX" ] || PREFIX="/"
if [ "$PREFIX" = "/" ]; then
  BIN_DIR="/bin"
  SHARE_DIR="/share"
else
  BIN_DIR="${PREFIX}/bin"
  SHARE_DIR="${PREFIX}/share"
fi

if [ "$PREFIX_SET" -eq 1 ]; then
  DATA_HOME="$SHARE_DIR"
else
  DATA_HOME="${XDG_DATA_HOME:-$SHARE_DIR}"
fi
DATA_HOME="${DATA_HOME%/}"
[ -n "$DATA_HOME" ] || DATA_HOME="/"

APP_DIR="${DATA_HOME}/applications"
ICON_DIR="${DATA_HOME}/icons/hicolor"
DESKTOP_FILE="${APP_DIR}/downright.desktop"
CONFIG_DIR="${XDG_CONFIG_HOME:-${HOME}/.config}/downright"

refresh_caches() {
  if command -v update-desktop-database >/dev/null 2>&1 && [ -d "$APP_DIR" ]; then
    update-desktop-database -q "$APP_DIR" 2>/dev/null || true
  fi
  if [ -d "$ICON_DIR" ]; then
    if command -v gtk-update-icon-cache >/dev/null 2>&1; then
      gtk-update-icon-cache -q -t -f "$ICON_DIR" 2>/dev/null || true
    elif command -v gtk4-update-icon-cache >/dev/null 2>&1; then
      gtk4-update-icon-cache -q -t -f "$ICON_DIR" 2>/dev/null || true
    fi
  fi
}

if [ "$UNINSTALL" -eq 1 ]; then
  rm -f \
    "${BIN_DIR}/downright" \
    "$DESKTOP_FILE" \
    "${ICON_DIR}/scalable/apps/downright.svg" \
    "${ICON_DIR}/256x256/apps/downright.png" \
    "${ICON_DIR}/512x512/apps/downright.png"
  refresh_caches
  printf 'Removed Downright desktop files from %s and %s.\n' "$BIN_DIR" "$DATA_HOME"
  printf 'Kept user configuration and data under %s and all Markdown documents.\n' "$CONFIG_DIR"
  exit 0
fi

sha256_file() {
  target="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$target" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$target" | awk '{print $1}'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$target" | awk '{print $NF}'
  else
    err "no SHA-256 tool found (need sha256sum, shasum, or openssl)"
  fi
}

verify_checksum() {
  archive_path="$1"
  sums_path="$2"
  expected_name="$3"

  [ -s "$sums_path" ] || err "checksum file missing or empty: $sums_path"
  expected_hex=$(awk -v target="$expected_name" '
    NF >= 2 {
      name = $2
      sub(/^\*/, "", name)
      sub(/^\.\//, "", name)
      if (name == target) {
        print tolower($1)
        exit
      }
    }
  ' "$sums_path")

  [ -n "$expected_hex" ] || err "no SHA256SUMS entry found for ${expected_name}"
  case "$expected_hex" in
    *[!0-9a-f]*|"")
      err "invalid SHA-256 digest in SHA256SUMS for ${expected_name}"
      ;;
  esac
  if [ "${#expected_hex}" -ne 64 ]; then
    err "invalid SHA-256 digest length in SHA256SUMS for ${expected_name}"
  fi

  actual_hex=$(sha256_file "$archive_path" | tr '[:upper:]' '[:lower:]')
  if [ "$actual_hex" != "$expected_hex" ]; then
    err "SHA-256 verification failed for ${expected_name} (expected ${expected_hex}, got ${actual_hex})"
  fi
}

download_file() {
  url="$1"
  out="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --retry-delay 1 -o "$out" "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$out" "$url"
  else
    err "curl or wget is required to download release artifacts"
  fi
}

resolve_latest_tag() {
  latest_url="https://github.com/${REPO}/releases/latest"
  final_url=""
  if command -v curl >/dev/null 2>&1; then
    final_url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$latest_url") ||
      err "failed to resolve latest release redirect from ${latest_url}"
  elif command -v wget >/dev/null 2>&1; then
    final_url=$(wget --server-response --spider --max-redirect=10 "$latest_url" 2>&1 |
      awk 'tolower($1) == "location:" { loc = $2 } END { gsub(/\r/, "", loc); print loc }') ||
      err "failed to resolve latest release redirect from ${latest_url}"
  else
    err "curl or wget is required to resolve the latest release"
  fi

  tag=$(printf '%s\n' "$final_url" | sed -n 's|.*/releases/tag/\([^/?#]*\).*|\1|p')
  [ -n "$tag" ] || err "could not determine latest release tag from redirect URL: ${final_url}"
  printf '%s\n' "$tag"
}

validate_version() {
  raw="$1"
  stripped="${raw#v}"
  printf '%s\n' "$stripped" | awk '/^[0-9]+\.[0-9]+\.[0-9]+([+-][A-Za-z0-9._-]+)?$/ { ok=1 } END { exit (ok ? 0 : 1) }' ||
    err "invalid version '${raw}': expected vX.Y.Z"
  printf '%s\n' "$stripped"
}

escape_desktop_exec_value() {
  # Escapes freedesktop Exec argument metacharacters when quoting is required.
  # shellcheck disable=SC2016
  printf '%s' "$1" | sed \
    -e 's/\\/\\\\/g' \
    -e 's/"/\\"/g' \
    -e 's/\$/\\$/g' \
    -e 's/`/\\`/g' \
    -e 's/%/%%/g'
}

format_exec_line() {
  bin_path="$1"
  case "$bin_path" in
    *[[:space:]\"\'\\\$\`\&\|\;\<\>\(\)\{\}\*\?\#\~%\!]*)
      escaped=$(escape_desktop_exec_value "$bin_path")
      printf 'Exec="%s" %%F\n' "$escaped"
      ;;
    *)
      printf 'Exec=%s %%F\n' "$bin_path"
      ;;
  esac
}

write_desktop_entry() {
  src_desktop="$1"
  dst_desktop="$2"
  exec_line="$3"
  tmp_desktop="${dst_desktop}.tmp.$$"

  if [ -f "$src_desktop" ]; then
    awk -v exec_line="$exec_line" '
      BEGIN { replaced = 0 }
      /^Exec=/ {
        if (!replaced) {
          print exec_line
          replaced = 1
        }
        next
      }
      { print }
      END {
        if (!replaced) {
          print exec_line
        }
      }
    ' "$src_desktop" > "$tmp_desktop"
  else
    cat > "$tmp_desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Downright
GenericName=Markdown Viewer and Editor
Comment=Snappy offline Markdown viewer and editor
Keywords=markdown;md;viewer;editor;notes;preview;docs;documentation;writing;prose;split;
${exec_line}
Icon=downright
Terminal=false
Categories=Utility;TextEditor;Office;
MimeType=text/markdown;text/x-markdown;
StartupNotify=true
StartupWMClass=downright
EOF
  fi

  chmod 0644 "$tmp_desktop"
  mv -f "$tmp_desktop" "$dst_desktop"
}

install_file_atomic() {
  src="$1"
  dst="$2"
  mode="$3"
  mkdir -p "$(dirname "$dst")"
  tmp_dst="${dst}.tmp.$$"
  cp "$src" "$tmp_dst"
  chmod "$mode" "$tmp_dst"
  mv -f "$tmp_dst" "$dst"
}

has_soname() {
  soname="$1"
  for ldcfg in ldconfig /sbin/ldconfig /usr/sbin/ldconfig; do
    if command -v "$ldcfg" >/dev/null 2>&1; then
      if "$ldcfg" -p 2>/dev/null | grep -Fq "$soname"; then
        return 0
      fi
      break
    fi
  done
  for dir in \
    /usr/lib \
    /usr/lib64 \
    /lib \
    /lib64 \
    /usr/lib/x86_64-linux-gnu \
    /usr/lib/aarch64-linux-gnu \
    /lib/x86_64-linux-gnu \
    /lib/aarch64-linux-gnu; do
    if [ -e "${dir}/${soname}" ]; then
      return 0
    fi
  done
  return 1
}

check_runtime_libs() {
  [ "$(uname -s)" = "Linux" ] || return 0
  missing=""
  if ! has_soname "libgtk-3.so.0"; then
    missing="${missing} libgtk-3.so.0"
  fi
  if ! has_soname "libwebkit2gtk-4.1.so.0"; then
    missing="${missing} libwebkit2gtk-4.1.so.0"
  fi
  if [ -n "$missing" ]; then
    warn "missing runtime libraries:${missing}"
    printf 'Install GTK3 and WebKit2GTK 4.1 for your distribution:\n' >&2
    printf '  Arch / Omarchy:  sudo pacman -S gtk3 webkit2gtk-4.1\n' >&2
    printf '  Debian / Ubuntu: sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0\n' >&2
    printf '  Fedora:          sudo dnf install gtk3 webkit2gtk4.1\n' >&2
  fi
}

TMPDIR_WORK=$(mktemp -d "${TMPDIR:-/tmp}/downright-install.XXXXXX")
cleanup() {
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT INT TERM

if [ -n "$FROM_ARCHIVE" ]; then
  [ -f "$FROM_ARCHIVE" ] || err "archive not found: ${FROM_ARCHIVE}"
  ARCHIVE_PATH="$FROM_ARCHIVE"
  ARCHIVE_NAME=$(basename "$ARCHIVE_PATH")
  if [ -n "$CHECKSUMS_FILE" ]; then
    verify_checksum "$ARCHIVE_PATH" "$CHECKSUMS_FILE" "$ARCHIVE_NAME"
  fi
else
  HOST_OS=$(uname -s)
  [ "$HOST_OS" = "Linux" ] || err "direct download supports Linux only (detected ${HOST_OS}); use --from-archive for offline testing"

  HOST_ARCH=$(uname -m)
  case "$HOST_ARCH" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) err "unsupported Linux architecture: ${HOST_ARCH} (supported: x86_64, aarch64)" ;;
  esac

  if [ -z "$VERSION" ]; then
    TAG=$(resolve_latest_tag)
  else
    CLEAN_VER=$(validate_version "$VERSION")
    TAG="v${CLEAN_VER}"
  fi
  CLEAN_VER=$(validate_version "$TAG")

  ARCHIVE_NAME="Downright-${CLEAN_VER}-linux-${ARCH}-desktop-installer.tar.gz"
  BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
  ARCHIVE_PATH="${TMPDIR_WORK}/${ARCHIVE_NAME}"
  SUMS_PATH="${TMPDIR_WORK}/SHA256SUMS"

  printf 'Downloading %s (%s)...\n' "$ARCHIVE_NAME" "$TAG"
  download_file "${BASE_URL}/${ARCHIVE_NAME}" "$ARCHIVE_PATH" ||
    err "failed to download ${BASE_URL}/${ARCHIVE_NAME}"
  download_file "${BASE_URL}/SHA256SUMS" "$SUMS_PATH" ||
    err "failed to download ${BASE_URL}/SHA256SUMS"
  verify_checksum "$ARCHIVE_PATH" "$SUMS_PATH" "$ARCHIVE_NAME"
fi

EXTRACT_DIR="${TMPDIR_WORK}/extract"
mkdir -p "$EXTRACT_DIR"
tar -xzf "$ARCHIVE_PATH" -C "$EXTRACT_DIR" || err "failed to extract ${ARCHIVE_PATH}"

BIN_SRC=$(find "$EXTRACT_DIR" -type f -name downright | head -n 1 || true)
[ -n "$BIN_SRC" ] || err "archive did not contain a 'downright' binary"

DESKTOP_SRC=$(find "$EXTRACT_DIR" -type f -name downright.desktop | head -n 1 || true)

mkdir -p "$BIN_DIR" "$APP_DIR"
ABS_BIN_DIR=$(cd "$BIN_DIR" && pwd)
EXEC_BIN="${ABS_BIN_DIR}/downright"

install_file_atomic "$BIN_SRC" "${BIN_DIR}/downright" 0755

for rel in \
  "icons/hicolor/scalable/apps/downright.svg" \
  "icons/hicolor/256x256/apps/downright.png" \
  "icons/hicolor/512x512/apps/downright.png"; do
  icon_src=$(find "$EXTRACT_DIR" -path "*/${rel}" -type f | head -n 1 || true)
  if [ -n "$icon_src" ]; then
    install_file_atomic "$icon_src" "${DATA_HOME}/${rel}" 0644
  fi
done

EXEC_LINE=$(format_exec_line "$EXEC_BIN")
write_desktop_entry "$DESKTOP_SRC" "$DESKTOP_FILE" "$EXEC_LINE"
refresh_caches
check_runtime_libs

printf 'Installed Downright:\n'
printf '  Binary:  %s\n' "$EXEC_BIN"
printf '  Desktop: %s\n' "$DESKTOP_FILE"
printf '  Icons:   %s\n' "$ICON_DIR"
printf 'Launch immediately from Walker (Super + Space) by searching "Downright" or "markdown".\n'

case ":${PATH:-}:" in
  *":${ABS_BIN_DIR}:"*) ;;
  *)
    printf 'Note: %s is not in your shell PATH. GUI launchers still work via the absolute Exec= path.\n' "$ABS_BIN_DIR"
    # shellcheck disable=SC2016
    printf 'To use the CLI directly, add: export PATH="%s:$PATH"\n' "$ABS_BIN_DIR"
    ;;
esac

printf 'To set Downright as your default .md handler: %s assoc register\n' "$EXEC_BIN"
printf 'To uninstall (keeping user config/data):    %s\n' "curl -fsSL https://raw.githubusercontent.com/${REPO}/main/scripts/install-desktop.sh | sh -s -- --uninstall"
