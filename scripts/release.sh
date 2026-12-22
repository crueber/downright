#!/usr/bin/env bash
# Cross-compiles, packages, self-signs, and checksums all Downright release artifacts on Linux.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

RAW_VERSION="${DOWNRIGHT_VERSION:-$(git describe --tags --always 2>/dev/null || echo 0.1.0-dev)}"
VERSION="${RAW_VERSION#v}"
PUBKEY_HEX="$(printf '%s' "${DOWNRIGHT_UPDATE_PUBKEY_HEX:-}" | tr -d '[:space:]')"
PRIVKEY_HEX="$(printf '%s' "${DOWNRIGHT_UPDATE_PRIVKEY_HEX:-}" | tr -d '[:space:]')"

validate_hex_key() {
  local name="$1" value="$2"
  shift 2
  if [ -z "$value" ]; then
    echo "ERROR: $name is required for release builds" >&2
    exit 1
  fi
  if ! [[ "$value" =~ ^[0-9a-fA-F]+$ ]]; then
    echo "ERROR: $name must be hex-encoded" >&2
    exit 1
  fi
  local len="${#value}" want
  for want in "$@"; do
    if [ "$len" -eq "$want" ]; then
      return 0
    fi
  done
  echo "ERROR: $name has invalid length ${len} hex chars (expected: $*)" >&2
  exit 1
}

validate_hex_key DOWNRIGHT_UPDATE_PUBKEY_HEX "$PUBKEY_HEX" 64
validate_hex_key DOWNRIGHT_UPDATE_PRIVKEY_HEX "$PRIVKEY_HEX" 64 128

LDFLAGS="-s -w -X github.com/crueber/downright/internal/updater.Version=${VERSION} -X github.com/crueber/downright/internal/updater.UpdatePubKeyHex=${PUBKEY_HEX}"

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "ERROR: required release tool '$1' not found in PATH" >&2
    exit 1
  fi
}

for cmd in npm go zip tar makensis nfpm appimagetool; do
  require_cmd "$cmd"
done
if [ "$(uname -s)" = "Darwin" ]; then
  require_cmd hdiutil
  if ! command -v codesign >/dev/null 2>&1 && ! command -v rcodesign >/dev/null 2>&1; then
    echo "ERROR: required code-signing tool 'codesign' or 'rcodesign' not found in PATH" >&2
    exit 1
  fi
else
  for cmd in genisoimage dmg rcodesign; do
    require_cmd "$cmd"
  done
fi

echo "==> Syncing Windows version metadata for ${VERSION}"
bash scripts/windows-metadata.sh --sync "${VERSION}"

echo "==> Building frontend bundle"
npm --prefix frontend run build

rm -rf dist bin/release
mkdir -p dist bin/release

echo "==> Building release signer"
go build -o bin/release/downright-sign ./cmd/downright-sign

build_target() {
  local os="$1" arch="$2" tags="$3" ext="$4"
  local out="bin/release/downright-${os}-${arch}${ext}"
  echo "==> Cross-compiling ${os}/${arch} (CGO_ENABLED=0, tags=${tags})"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -tags "$tags" -ldflags "$LDFLAGS" -o "$out" ./cmd/downright
}

build_target darwin arm64 "purego,production" ""
build_target darwin amd64 "purego,production" ""
build_target windows amd64 "production" ".exe"
build_target windows arm64 "production" ".exe"
build_target linux amd64 "purego,gtk3,production" ""
build_target linux arm64 "purego,gtk3,production" ""

echo "==> Packaging macOS DMGs and updater app archives"
for arch in arm64 amd64; do
  bash packaging/macos/build-dmg.sh \
    "bin/release/downright-darwin-${arch}" \
    "$VERSION" \
    "dist/Downright-${VERSION}-darwin-${arch}.dmg" \
    "dist/Downright-${VERSION}-darwin-${arch}-app.zip"
done

echo "==> Packaging Windows NSIS installers & portable archives"
ROOT_ABS="$(pwd)"
for arch in amd64 arm64; do
  bin="${ROOT_ABS}/bin/release/downright-windows-${arch}.exe"
  out_exe="${ROOT_ABS}/dist/Downright-${VERSION}-windows-${arch}-setup.exe"
  makensis -DVERSION="$VERSION" -DBIN_PATH="$bin" -DOUT_FILE="$out_exe" -DICON_PATH="${ROOT_ABS}/assets/brand/icon.ico" packaging/windows/installer.nsi
  [ -s "$out_exe" ] || { echo "ERROR: NSIS did not produce $out_exe" >&2; exit 1; }
  cp "$bin" bin/release/downright.exe
  (cd bin/release && zip -q "${ROOT_ABS}/dist/Downright-${VERSION}-windows-${arch}.zip" "downright.exe")
  rm -f bin/release/downright.exe
done

echo "==> Packaging Linux .tar.gz, desktop installer .tar.gz, .deb, .rpm, .pkg.tar.zst, and AppImage"
for arch in amd64 arm64; do
  bin="bin/release/downright-linux-${arch}"
  cp "$bin" bin/release/downright
  tar -czf "dist/Downright-${VERSION}-linux-${arch}.tar.gz" -C "${ROOT_ABS}/bin/release" downright
  rm -f bin/release/downright

  desktop_stage="bin/release/desktop-${arch}"
  rm -rf "$desktop_stage"
  mkdir -p \
    "${desktop_stage}/icons/hicolor/scalable/apps" \
    "${desktop_stage}/icons/hicolor/256x256/apps" \
    "${desktop_stage}/icons/hicolor/512x512/apps"
  install -m 0755 "$bin" "${desktop_stage}/downright"
  install -m 0644 packaging/linux/downright.desktop "${desktop_stage}/downright.desktop"
  install -m 0755 scripts/install-desktop.sh "${desktop_stage}/install-desktop.sh"
  install -m 0644 LICENSE "${desktop_stage}/LICENSE"
  install -m 0644 assets/brand/icon.svg "${desktop_stage}/icons/hicolor/scalable/apps/downright.svg"
  install -m 0644 assets/brand/icon-256.png "${desktop_stage}/icons/hicolor/256x256/apps/downright.png"
  install -m 0644 assets/brand/icon-512.png "${desktop_stage}/icons/hicolor/512x512/apps/downright.png"
  tar -czf "dist/Downright-${VERSION}-linux-${arch}-desktop-installer.tar.gz" -C "${ROOT_ABS}/${desktop_stage}" .
  rm -rf "$desktop_stage"

  nfpm_cfg="bin/release/nfpm-${arch}.yaml"
  sed -e "s|\${NFPM_ARCH}|${arch}|g" \
      -e "s|\${DOWNRIGHT_VERSION}|${VERSION}|g" \
      -e "s|\${NFPM_BIN}|${bin}|g" \
      packaging/linux/nfpm.yaml > "$nfpm_cfg"
  nfpm package --config "$nfpm_cfg" --packager deb --target "dist/Downright-${VERSION}-linux-${arch}.deb"
  nfpm package --config "$nfpm_cfg" --packager rpm --target "dist/Downright-${VERSION}-linux-${arch}.rpm"
  nfpm package --config "$nfpm_cfg" --packager archlinux --target "dist/Downright-${VERSION}-linux-${arch}.pkg.tar.zst"
  rm -f "$nfpm_cfg"
  bash packaging/linux/build-appimage.sh "$bin" "$arch" "dist/Downright-${VERSION}-linux-${arch}.AppImage"
done

echo "==> Signing release artifacts with Ed25519"
for f in dist/*; do
  [ -f "$f" ] || continue
  case "$f" in
    *.sig|*/SHA256SUMS) continue ;;
  esac
  DOWNRIGHT_UPDATE_PRIVKEY_HEX="$PRIVKEY_HEX" ./bin/release/downright-sign "$f"
done

echo "==> Generating dist/SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
  (cd dist && find . -maxdepth 1 -type f ! -name SHA256SUMS -exec basename {} \; | LC_ALL=C sort | xargs sha256sum > ../bin/release/SHA256SUMS)
else
  (cd dist && find . -maxdepth 1 -type f ! -name SHA256SUMS -exec basename {} \; | LC_ALL=C sort | xargs shasum -a 256 > ../bin/release/SHA256SUMS)
fi
mv bin/release/SHA256SUMS dist/SHA256SUMS

echo "==> Verifying release artifact matrix, checksums, and signatures"
DOWNRIGHT_UPDATE_PUBKEY_HEX="$PUBKEY_HEX" DOWNRIGHT_VERSION="$VERSION" bash scripts/verify-release.sh dist

ls -lh dist/
