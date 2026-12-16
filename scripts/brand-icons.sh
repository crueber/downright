#!/usr/bin/env bash
# Generates all platform icon assets from assets/brand/icon.svg:
#   - assets/brand/icon.png           (1024x1024 transparent RGBA PNG)
#   - assets/brand/icon-512.png         (512x512 transparent RGBA PNG)
#   - assets/brand/icon-256.png         (256x256 transparent RGBA PNG)
#   - assets/brand/icon.icns            (multi-resolution macOS .icns)
#   - assets/brand/icon.ico             (multi-resolution Windows .ico: 256..16px)
#   - cmd/downright/rsrc_windows_*.syso (Windows PE icon + DPI manifest + versioninfo)
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC_SVG="$ROOT_DIR/assets/brand/icon.svg"
OUT_PNG="$ROOT_DIR/assets/brand/icon.png"
OUT_PNG_512="$ROOT_DIR/assets/brand/icon-512.png"
OUT_PNG_256="$ROOT_DIR/assets/brand/icon-256.png"
OUT_ICNS="$ROOT_DIR/assets/brand/icon.icns"
OUT_ICO="$ROOT_DIR/assets/brand/icon.ico"
WIN_MANIFEST="$ROOT_DIR/packaging/windows/downright.exe.manifest"
WIN_INFO="$ROOT_DIR/packaging/windows/info.json"
SYSO_AMD64="$ROOT_DIR/cmd/downright/rsrc_windows_amd64.syso"
SYSO_ARM64="$ROOT_DIR/cmd/downright/rsrc_windows_arm64.syso"

if [ ! -s "$SRC_SVG" ]; then
  echo "FAIL: missing or empty $SRC_SVG" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

RAW_PNG="$TMP_DIR/raw.png"

if command -v rsvg-convert >/dev/null 2>&1; then
  rsvg-convert -w 1024 -h 1024 "$SRC_SVG" -o "$RAW_PNG"
elif [ "$(uname -s)" = "Darwin" ] && command -v swift >/dev/null 2>&1; then
  swift - "$SRC_SVG" "$RAW_PNG" <<'SWIFT'
import Cocoa
import WebKit

let svgPath = CommandLine.arguments[1]
let outPath = CommandLine.arguments[2]
let app = NSApplication.shared
app.setActivationPolicy(.prohibited)

class Delegate: NSObject, WKNavigationDelegate {
    let outPath: String
    init(_ outPath: String) { self.outPath = outPath }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        let cfg = WKSnapshotConfiguration()
        cfg.rect = CGRect(x: 0, y: 0, width: 1024, height: 1024)
        cfg.snapshotWidth = 1024
        webView.takeSnapshot(with: cfg) { img, err in
            guard let img = img, let tiff = img.tiffRepresentation,
                  let rep = NSBitmapImageRep(data: tiff),
                  let png = rep.representation(using: .png, properties: [:]) else {
                fputs("snapshot failed: \(String(describing: err))\n", stderr)
                exit(1)
            }
            do {
                try png.write(to: URL(fileURLWithPath: self.outPath))
                exit(0)
            } catch {
                fputs("write failed: \(error)\n", stderr)
                exit(1)
            }
        }
    }
}

let svg = try String(contentsOfFile: svgPath, encoding: .utf8)
let html = """
<!doctype html><html><head><style>
html,body{margin:0;padding:0;width:1024px;height:1024px;background:transparent;overflow:hidden;}
svg{display:block;width:1024px;height:1024px;}
</style></head><body>\(svg)</body></html>
"""
let wv = WKWebView(frame: CGRect(x: 0, y: 0, width: 1024, height: 1024))
wv.setValue(false, forKey: "drawsBackground")
let del = Delegate(outPath)
wv.navigationDelegate = del
wv.loadHTMLString(html, baseURL: nil)
RunLoop.main.run(until: Date(timeIntervalSinceNow: 15))
fputs("timed out rendering icon.svg via WKWebView\n", stderr)
exit(1)
SWIFT
else
  echo "FAIL: need rsvg-convert (or macOS swift + WebKit) to render $SRC_SVG cleanly with alpha" >&2
  exit 1
fi

# Normalize to 1024x1024 RGBA, verify transparent corners + opaque center, and emit 512px & 256px Linux PNGs.
python3 - "$RAW_PNG" "$OUT_PNG" "$OUT_PNG_512" "$OUT_PNG_256" <<'PY'
import sys
from PIL import Image

raw_path, out_1024, out_512, out_256 = sys.argv[1:5]
im = Image.open(raw_path).convert("RGBA")
if im.size != (1024, 1024):
    im = im.resize((1024, 1024), Image.Resampling.LANCZOS)

for pt in [(0, 0), (1023, 0), (0, 1023), (1023, 1023)]:
    r, g, b, a = im.getpixel(pt)
    if a != 0:
        raise SystemExit(f"FAIL: expected transparent corner at {pt}, got alpha={a}")

if im.getpixel((512, 512))[3] != 255:
    raise SystemExit("FAIL: expected opaque center pixel at (512, 512)")

im.save(out_1024, format="PNG", optimize=True)
im.resize((512, 512), Image.Resampling.LANCZOS).save(out_512, format="PNG", optimize=True)
im.resize((256, 256), Image.Resampling.LANCZOS).save(out_256, format="PNG", optimize=True)
PY

# macOS .icns
if command -v iconutil >/dev/null 2>&1; then
  ICONSET="$TMP_DIR/Downright.iconset"
  mkdir -p "$ICONSET"
  python3 - "$OUT_PNG" "$ICONSET" <<'PY'
import os, sys
from PIL import Image

src_path, iconset_dir = sys.argv[1], sys.argv[2]
base = Image.open(src_path).convert("RGBA")

entries = [
    ("icon_16x16.png", 16),
    ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32),
    ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128),
    ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256),
    ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512),
    ("icon_512x512@2x.png", 1024),
]
for name, size in entries:
    out = base if size == 1024 else base.resize((size, size), Image.Resampling.LANCZOS)
    out.save(os.path.join(iconset_dir, name), format="PNG", optimize=True)
PY
  iconutil -c icns "$ICONSET" -o "$OUT_ICNS"
else
  python3 - "$OUT_PNG" "$OUT_ICNS" <<'PY'
import io, struct, sys
from PIL import Image

src_path, icns_path = sys.argv[1], sys.argv[2]
base = Image.open(src_path).convert("RGBA")

chunks_spec = [
    (b"icp4", 16),
    (b"icp5", 32),
    (b"icp6", 64),
    (b"ic07", 128),
    (b"ic08", 256),
    (b"ic09", 512),
    (b"ic10", 1024),
    (b"ic11", 32),
    (b"ic12", 64),
    (b"ic13", 256),
    (b"ic14", 512),
]

body = bytearray()
for ostype, size in chunks_spec:
    img = base if size == 1024 else base.resize((size, size), Image.Resampling.LANCZOS)
    buf = io.BytesIO()
    img.save(buf, format="PNG", optimize=True)
    data = buf.getvalue()
    body.extend(ostype)
    body.extend(struct.pack(">I", 8 + len(data)))
    body.extend(data)

total = 8 + len(body)
with open(icns_path, "wb") as f:
    f.write(b"icns")
    f.write(struct.pack(">I", total))
    f.write(body)
PY
fi

# Windows .ico (256, 128, 64, 48, 32, 16) + COFF PE resource files (.syso)
if command -v wails3 >/dev/null 2>&1; then
  wails3 generate icons \
    -input "$OUT_PNG" \
    -windowsfilename "$OUT_ICO" \
    -macfilename "$TMP_DIR/unused.icns" \
    -sizes "256,128,64,48,32,16"
  wails3 generate syso \
    -arch amd64 \
    -icon "$OUT_ICO" \
    -manifest "$WIN_MANIFEST" \
    -info "$WIN_INFO" \
    -out "$SYSO_AMD64"
  wails3 generate syso \
    -arch arm64 \
    -icon "$OUT_ICO" \
    -manifest "$WIN_MANIFEST" \
    -info "$WIN_INFO" \
    -out "$SYSO_ARM64"
else
  python3 - "$OUT_PNG" "$OUT_ICO" <<'PY'
import sys
from PIL import Image

src_path, ico_path = sys.argv[1], sys.argv[2]
im = Image.open(src_path).convert("RGBA")
im.save(ico_path, format="ICO", sizes=[(256, 256), (128, 128), (64, 64), (48, 48), (32, 32), (16, 16)])
PY
  echo "WARN: wails3 not found; skipped regenerating rsrc_windows_*.syso" >&2
fi

python3 - "$OUT_ICNS" <<'PY'
import struct, sys
data = open(sys.argv[1], "rb").read()
assert data[:4] == b"icns", f"invalid icns magic: {data[:4]!r}"
total = struct.unpack(">I", data[4:8])[0]
assert total == len(data), f"icns header size {total} != file size {len(data)}"
pos = 8
chunks = []
while pos < len(data):
    ctype = data[pos:pos + 4].decode("latin1")
    clen = struct.unpack(">I", data[pos + 4:pos + 8])[0]
    chunks.append((ctype, clen))
    pos += clen
print("icns chunks:", ", ".join(f"{t}({n}B)" for t, n in chunks))
PY

ls -lh "$OUT_PNG" "$OUT_PNG_512" "$OUT_PNG_256" "$OUT_ICNS" "$OUT_ICO" "$SYSO_AMD64" "$SYSO_ARM64"
