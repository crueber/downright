#!/usr/bin/env bash
# Builds a self-signed macOS Downright.app bundle and .dmg disk image rootlessly on Linux or macOS.
set -euo pipefail

if [ "$#" -lt 3 ]; then
  echo "Usage: $0 <binary-path> <version> <out-dmg-path> [out-app-zip-path]" >&2
  exit 2
fi

BIN_PATH="$1"
VERSION="$2"
OUT_DMG="$3"
OUT_ZIP="${4:-}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

ICNS_SRC="$ROOT_DIR/assets/brand/icon.icns"
if [ ! -s "$ICNS_SRC" ]; then
  echo "ERROR: missing or empty $ICNS_SRC (run 'make icons')" >&2
  exit 1
fi

APP_DIR="$WORK_DIR/staging/Downright.app"
mkdir -p "$APP_DIR/Contents/MacOS" "$APP_DIR/Contents/Resources"

cp "$BIN_PATH" "$APP_DIR/Contents/MacOS/downright"
chmod 0755 "$APP_DIR/Contents/MacOS/downright"
cp "$ICNS_SRC" "$APP_DIR/Contents/Resources/AppIcon.icns"
cp "$ROOT_DIR/assets/brand/icon.svg" "$APP_DIR/Contents/Resources/icon.svg"

sed "s/__VERSION__/${VERSION#v}/g" "$ROOT_DIR/packaging/macos/Info.plist.tmpl" > "$APP_DIR/Contents/Info.plist"
ln -s /Applications "$WORK_DIR/staging/Applications"

# Ad-hoc / self-sign Mach-O bundle so Apple Silicon executes cleanly
if command -v rcodesign >/dev/null 2>&1; then
  rcodesign sign "$APP_DIR"
elif command -v codesign >/dev/null 2>&1; then
  codesign --force --deep -s - "$APP_DIR"
else
  echo "WARN: neither rcodesign nor codesign found; bundle is unsigned" >&2
fi

if [ -n "$OUT_ZIP" ]; then
  if ! command -v zip >/dev/null 2>&1; then
    echo "ERROR: zip is required to package $OUT_ZIP" >&2
    exit 1
  fi
  mkdir -p "$(dirname "$OUT_ZIP")"
  OUT_ZIP_ABS="$(cd "$(dirname "$OUT_ZIP")" && pwd)/$(basename "$OUT_ZIP")"
  rm -f "$OUT_ZIP_ABS"
  (cd "$WORK_DIR/staging" && zip -q -r -y "$OUT_ZIP_ABS" Downright.app)
  echo "Created $OUT_ZIP"
fi

mkdir -p "$(dirname "$OUT_DMG")"
if command -v hdiutil >/dev/null 2>&1 && [ "$(uname -s)" = "Darwin" ]; then
  hdiutil create -volname "Downright" -srcfolder "$WORK_DIR/staging" -ov -format UDZO "$OUT_DMG" >/dev/null
elif command -v genisoimage >/dev/null 2>&1 && command -v dmg >/dev/null 2>&1; then
  RAW_ISO="$WORK_DIR/downright.iso"
  genisoimage -V "Downright" -D -R -apple -no-pad -o "$RAW_ISO" "$WORK_DIR/staging" >/dev/null 2>&1
  dmg dmg "$RAW_ISO" "$OUT_DMG"
else
  echo "ERROR: packaging .dmg on Linux requires hdiutil (macOS) or both genisoimage and dmg (libdmg-hfsplus)" >&2
  exit 1
fi

if [ ! -s "$OUT_DMG" ]; then
  echo "ERROR: .dmg output is missing or empty: $OUT_DMG" >&2
  exit 1
fi
if [ "$(LC_ALL=C tail -c 512 "$OUT_DMG" 2>/dev/null | LC_ALL=C head -c 4 || true)" != "koly" ]; then
  echo "ERROR: $OUT_DMG is not a valid UDIF .dmg (missing koly trailer at EOF-512)" >&2
  exit 1
fi

echo "Created $OUT_DMG"
