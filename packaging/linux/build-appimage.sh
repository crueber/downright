#!/usr/bin/env bash
# Builds a self-contained AppDir (and AppImage if appimagetool is available, otherwise tarball).
set -euo pipefail

if [ "$#" -lt 3 ]; then
  echo "Usage: $0 <binary-path> <arch> <out-path>" >&2
  exit 2
fi

BIN_PATH="$1"
ARCH="$2"
OUT_PATH="$3"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

APPDIR="$WORK_DIR/Downright.AppDir"
mkdir -p \
  "$APPDIR/usr/bin" \
  "$APPDIR/usr/share/applications" \
  "$APPDIR/usr/share/icons/hicolor/scalable/apps" \
  "$APPDIR/usr/share/icons/hicolor/256x256/apps" \
  "$APPDIR/usr/share/icons/hicolor/512x512/apps"

cp "$BIN_PATH" "$APPDIR/usr/bin/downright"
chmod 0755 "$APPDIR/usr/bin/downright"
cp "$ROOT_DIR/packaging/linux/downright.desktop" "$APPDIR/downright.desktop"
cp "$ROOT_DIR/packaging/linux/downright.desktop" "$APPDIR/usr/share/applications/downright.desktop"
cp "$ROOT_DIR/assets/brand/icon.svg" "$APPDIR/downright.svg"
cp "$ROOT_DIR/assets/brand/icon.svg" "$APPDIR/usr/share/icons/hicolor/scalable/apps/downright.svg"
cp "$ROOT_DIR/assets/brand/icon-256.png" "$APPDIR/.DirIcon"
cp "$ROOT_DIR/assets/brand/icon-256.png" "$APPDIR/downright.png"
cp "$ROOT_DIR/assets/brand/icon-256.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/downright.png"
cp "$ROOT_DIR/assets/brand/icon-512.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/downright.png"

cat > "$APPDIR/AppRun" <<'EOF'
#!/usr/bin/env sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/downright" "$@"
EOF
chmod 0755 "$APPDIR/AppRun"

mkdir -p "$(dirname "$OUT_PATH")"
if command -v appimagetool >/dev/null 2>&1; then
  APPIMAGE_EXTRACT_AND_RUN=1 ARCH="$ARCH" appimagetool "$APPDIR" "$OUT_PATH"
else
  # Fallback portable AppDir bundle if appimagetool isn't installed on host
  tar -czf "${OUT_PATH%.AppImage}-appdir.tar.gz" -C "$WORK_DIR" Downright.AppDir
fi
