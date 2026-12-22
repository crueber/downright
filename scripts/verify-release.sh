#!/usr/bin/env bash
# Verifies the exact release artifact matrix, SHA256SUMS coverage/integrity, and
# a valid Ed25519 .sig sidecar for every artifact using DOWNRIGHT_UPDATE_PUBKEY_HEX.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

DIST="${1:-dist}"
fail() {
  echo "verify-release: $*" >&2
  exit 1
}

RAW_VERSION="${DOWNRIGHT_VERSION:-$(git describe --tags --always 2>/dev/null || true)}"
VERSION="${RAW_VERSION#v}"
[ -n "$VERSION" ] || fail "DOWNRIGHT_VERSION is required to verify the release artifact matrix"

[ -d "$DIST" ] || fail "missing release directory: $DIST"
[ -s "$DIST/SHA256SUMS" ] || fail "missing or empty $DIST/SHA256SUMS"

PUBKEY_HEX="$(printf '%s' "${DOWNRIGHT_UPDATE_PUBKEY_HEX:-}" | tr -d '[:space:]')"
[ -n "$PUBKEY_HEX" ] || fail "DOWNRIGHT_UPDATE_PUBKEY_HEX is required to verify release signatures"

expected_artifacts=()
for arch in arm64 amd64; do
  expected_artifacts+=(
    "Downright-${VERSION}-darwin-${arch}.dmg"
    "Downright-${VERSION}-darwin-${arch}-app.zip"
  )
done
for arch in amd64 arm64; do
  expected_artifacts+=(
    "Downright-${VERSION}-windows-${arch}-setup.exe"
    "Downright-${VERSION}-windows-${arch}.zip"
  )
done
for arch in amd64 arm64; do
  expected_artifacts+=(
    "Downright-${VERSION}-linux-${arch}.tar.gz"
    "Downright-${VERSION}-linux-${arch}-desktop-installer.tar.gz"
    "Downright-${VERSION}-linux-${arch}.deb"
    "Downright-${VERSION}-linux-${arch}.rpm"
    "Downright-${VERSION}-linux-${arch}.pkg.tar.zst"
    "Downright-${VERSION}-linux-${arch}.AppImage"
  )
done

expected_files=("${expected_artifacts[@]}")
for a in "${expected_artifacts[@]}"; do
  expected_files+=("${a}.sig")
done
expected_files+=("SHA256SUMS")

tmp="$(mktemp -d "${TMPDIR:-/tmp}/verify-release.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

printf '%s\n' "${expected_files[@]}" | LC_ALL=C sort > "$tmp/expected"
(cd "$DIST" && find . -maxdepth 1 -type f -exec basename {} \; | LC_ALL=C sort) > "$tmp/actual"
if ! diff -u "$tmp/expected" "$tmp/actual" > "$tmp/matrix.diff"; then
  echo "verify-release: release artifact matrix mismatch for ${VERSION}:" >&2
  cat "$tmp/matrix.diff" >&2
  exit 1
fi

for a in "${expected_artifacts[@]}"; do
  [ -s "$DIST/$a" ] || fail "missing or empty release artifact: $DIST/$a"
  [ -s "$DIST/$a.sig" ] || fail "missing or empty signature sidecar: $DIST/$a.sig"
done

if command -v sha256sum >/dev/null 2>&1; then
  (cd "$DIST" && sha256sum -c SHA256SUMS >/dev/null) || fail "SHA256SUMS verification failed"
else
  (cd "$DIST" && shasum -a 256 -c SHA256SUMS >/dev/null) || fail "SHA256SUMS verification failed"
fi

printf '%s\n' "${expected_files[@]}" | grep -v '^SHA256SUMS$' | LC_ALL=C sort > "$tmp/expected-sums"
awk '
  NF != 2 { exit 1 }
  {
    name = $2
    sub(/^\*/, "", name)
    print name
  }
' "$DIST/SHA256SUMS" | LC_ALL=C sort > "$tmp/actual-sums" || fail "malformed SHA256SUMS entry"
if ! diff -u "$tmp/expected-sums" "$tmp/actual-sums" > "$tmp/sums.diff"; then
  echo "verify-release: SHA256SUMS entries do not match the expected release artifact matrix:" >&2
  cat "$tmp/sums.diff" >&2
  exit 1
fi

artifacts=()
for a in "${expected_artifacts[@]}"; do
  artifacts+=("$DIST/$a")
done
DOWNRIGHT_UPDATE_PUBKEY_HEX="$PUBKEY_HEX" go run ./cmd/downright-sign -verify "${artifacts[@]}" >/dev/null

echo "verify-release: verified ${#expected_artifacts[@]} artifacts, SHA256SUMS, and Ed25519 signatures for ${VERSION}"
