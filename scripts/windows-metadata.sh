#!/usr/bin/env bash
# Generates or verifies Windows PE version resources (info.json, manifest, and
# committed rsrc_windows_*.syso) from a release version.
#   windows-metadata.sh --verify <version>
#   windows-metadata.sh --sync <version>
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

mode="${1:-}"
version="${2:-}"
case "$mode" in
  --verify|--sync) ;;
  *)
    echo "Usage: $0 (--verify|--sync) <version>" >&2
    exit 2
    ;;
esac
version="${version#v}"
[ -n "$version" ] || { echo "ERROR: version is required" >&2; exit 2; }
if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([+-][A-Za-z0-9._-]+)?$ ]]; then
  echo "ERROR: invalid Windows version '$version': expected X.Y.Z (optional -prerelease/+build)" >&2
  exit 2
fi

sync_files() {
  python3 - "$version" <<'PY'
import json, re, sys
from pathlib import Path

version = sys.argv[1]
core = re.split(r'[-+]', version, maxsplit=1)[0]
win_version = f"{core}.0"

info_path = Path("packaging/windows/info.json")
info = json.loads(info_path.read_text(encoding="utf-8"))
info.setdefault("fixed", {})["file_version"] = win_version
info.setdefault("info", {}).setdefault("0409", {})["ProductVersion"] = version
info_path.write_text(json.dumps(info, indent="\t", ensure_ascii=False) + "\n", encoding="utf-8")

manifest_path = Path("packaging/windows/downright.exe.manifest")
manifest = manifest_path.read_text(encoding="utf-8")
manifest_new, count = re.subn(
    r'(<assemblyIdentity type="win32" name="Downright\.App" version=")[^"]*(")',
    lambda m: m.group(1) + win_version + m.group(2),
    manifest,
    count=1,
)
if count != 1:
    print("windows-metadata: could not locate Downright.App assemblyIdentity in manifest", file=sys.stderr)
    sys.exit(1)
manifest_path.write_text(manifest_new, encoding="utf-8")
PY
}

build_syso() {
  local arch="$1"
  local out="cmd/downright/rsrc_windows_${arch}.syso"
  if ! command -v wails3 >/dev/null 2>&1; then
    return 1
  fi
  wails3 generate syso \
    -arch "$arch" \
    -icon assets/brand/icon.ico \
    -manifest packaging/windows/downright.exe.manifest \
    -info packaging/windows/info.json \
    -out "$out" >/dev/null
  [ -s "$out" ] || { echo "ERROR: wails3 did not produce $out" >&2; exit 1; }
}

verify_files() {
  python3 - "$version" <<'PY'
import json, re, sys
from pathlib import Path

version = sys.argv[1]
core = re.split(r'[-+]', version, maxsplit=1)[0]
win_version = f"{core}.0"
errors = []

info_path = Path("packaging/windows/info.json")
try:
    info = json.loads(info_path.read_text(encoding="utf-8"))
except Exception as exc:
    print(f"windows-metadata: read {info_path}: {exc}", file=sys.stderr)
    sys.exit(1)
file_version = info.get("fixed", {}).get("file_version")
product_version = info.get("info", {}).get("0409", {}).get("ProductVersion")
if file_version not in (core, win_version):
    errors.append(f"{info_path}: fixed.file_version={file_version!r}, want {core!r} or {win_version!r}")
if product_version != version:
    errors.append(f"{info_path}: info.0409.ProductVersion={product_version!r}, want {version!r}")

manifest_path = Path("packaging/windows/downright.exe.manifest")
manifest = manifest_path.read_text(encoding="utf-8")
m = re.search(r'<assemblyIdentity type="win32" name="Downright\.App" version="([^"]*)"', manifest)
if not m:
    errors.append(f"{manifest_path}: missing Downright.App assemblyIdentity")
elif m.group(1) not in (core, win_version):
    errors.append(f"{manifest_path}: Downright.App version={m.group(1)!r}, want {core!r} or {win_version!r}")

expected_machines = {"amd64": 0x8664, "arm64": 0xAA64}
for arch, machine in expected_machines.items():
    syso_path = Path(f"cmd/downright/rsrc_windows_{arch}.syso")
    if not syso_path.is_file() or syso_path.stat().st_size == 0:
        errors.append(f"{syso_path}: missing or empty")
        continue
    raw = syso_path.read_bytes()
    if len(raw) < 60:
        errors.append(f"{syso_path}: too small ({len(raw)} bytes)")
        continue
    actual_machine = int.from_bytes(raw[0:2], "little")
    if actual_machine != machine:
        errors.append(f"{syso_path}: COFF machine=0x{actual_machine:x}, want 0x{machine:x}")
    if b".rsrc" not in raw:
        errors.append(f"{syso_path}: missing .rsrc section")
    if version.encode("utf-16le") not in raw:
        errors.append(f"{syso_path}: version UTF-16LE string {version!r} not found")
    if f'version="{win_version}"'.encode() not in raw and f'version="{core}.0"'.encode() not in raw and f'version="{core}"'.encode() not in raw:
        errors.append(f"{syso_path}: manifest version {win_version!r} not embedded")

if errors:
    for e in errors:
        print(f"windows-metadata: {e}", file=sys.stderr)
    sys.exit(1)
PY
}

if [ "$mode" = "--sync" ]; then
  echo "==> Syncing Windows version metadata to ${version}"
  sync_files
  if command -v wails3 >/dev/null 2>&1; then
    for arch in amd64 arm64; do
      build_syso "$arch"
    done
  else
    echo "WARN: wails3 not found; verifying checked-in Windows .syso resources instead of rebuilding" >&2
  fi
  verify_files
else
  verify_files
fi

echo "windows-metadata: Windows version resources verified for ${version}"
