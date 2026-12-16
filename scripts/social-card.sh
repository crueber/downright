#!/usr/bin/env bash
# Render assets/social/card.png (1200x630, <300 KB) from assets/social/card.svg.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC_SVG="$ROOT_DIR/assets/social/card.svg"
OUT_PNG="$ROOT_DIR/assets/social/card.png"

if [ ! -s "$SRC_SVG" ]; then
  echo "FAIL: missing or empty $SRC_SVG" >&2
  exit 1
fi

OBSCURA_BIN="${OBSCURA_BIN:-}"
if [ -z "$OBSCURA_BIN" ]; then
  if [ -x "$HOME/.local/bin/obscura" ]; then
    OBSCURA_BIN="$HOME/.local/bin/obscura"
  elif command -v obscura >/dev/null 2>&1; then
    OBSCURA_BIN="$(command -v obscura)"
  fi
fi

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

if [ -n "$OBSCURA_BIN" ]; then
  raw_png="$tmp_dir/raw.png"
  "$OBSCURA_BIN" fetch --wait 1 --screenshot "$raw_png" "file://$SRC_SVG"
  python3 - "$raw_png" "$OUT_PNG" <<'PYEOF'
import struct, sys, zlib

src_path, dst_path = sys.argv[1], sys.argv[2]
with open(src_path, "rb") as f:
    data = f.read()

assert data[:8] == b"\x89PNG\r\n\x1a\n", "not a PNG"
pos = 8
idat = bytearray()
w = h = bd = ct = 0
while pos < len(data):
    length = struct.unpack(">I", data[pos:pos + 4])[0]
    ctype = data[pos + 4:pos + 8]
    chunk = data[pos + 8:pos + 8 + length]
    pos += 12 + length
    if ctype == b"IHDR":
        w, h, bd, ct = struct.unpack(">IIBB", chunk[:10])
    elif ctype == b"IDAT":
        idat.extend(chunk)

if bd != 8 or ct not in (2, 6):
    raise SystemExit(f"unsupported PNG format: bit_depth={bd}, color_type={ct}")

bpp = 4 if ct == 6 else 3
stride = 1 + w * bpp
raw = zlib.decompress(bytes(idat))

def paeth(a, b, c):
    p = a + b - c
    pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
    return a if pa <= pb and pa <= pc else (b if pb <= pc else c)

rows = []
prev = bytearray(w * bpp)
for y in range(h):
    flt = raw[y * stride]
    src = raw[y * stride + 1:(y + 1) * stride]
    out = bytearray(w * bpp)
    for i in range(w * bpp):
        a = out[i - bpp] if i >= bpp else 0
        b = prev[i]
        c = prev[i - bpp] if i >= bpp else 0
        if flt == 0:
            val = src[i]
        elif flt == 1:
            val = (src[i] + a) & 0xFF
        elif flt == 2:
            val = (src[i] + b) & 0xFF
        elif flt == 3:
            val = (src[i] + ((a + b) >> 1)) & 0xFF
        elif flt == 4:
            val = (src[i] + paeth(a, b, c)) & 0xFF
        else:
            raise SystemExit(f"unsupported PNG filter {flt}")
        out[i] = val
    rows.append(out)
    prev = out

# Detect default browser body margin (typically 8px) if viewport > 1200x630.
target_w, target_h = 1200, 630
ox, oy = 0, 0
if w > target_w or h > target_h:
    for y in range(min(h, 64)):
        row = rows[y]
        found = False
        for x in range(min(w, 64)):
            px = tuple(row[x * bpp:x * bpp + 3])
            if px != (255, 255, 255):
                ox, oy = x, y
                found = True
                break
        if found:
            break

if ox + target_w > w or oy + target_h > h:
    ox, oy = 0, 0

out_raw = bytearray()
for y in range(oy, oy + target_h):
    out_raw.append(0)
    out_raw.extend(rows[y][ox * bpp:(ox + target_w) * bpp])

def make_chunk(ctype, payload):
    return (
        struct.pack(">I", len(payload))
        + ctype
        + payload
        + struct.pack(">I", zlib.crc32(ctype + payload) & 0xFFFFFFFF)
    )

ihdr = struct.pack(">IIBBBBB", target_w, target_h, 8, ct, 0, 0, 0)
compressed = zlib.compress(bytes(out_raw), 9)
with open(dst_path, "wb") as f:
    f.write(b"\x89PNG\r\n\x1a\n")
    f.write(make_chunk(b"IHDR", ihdr))
    f.write(make_chunk(b"IDAT", compressed))
    f.write(make_chunk(b"IEND", b""))
PYEOF
elif command -v rsvg-convert >/dev/null 2>&1; then
  rsvg-convert -w 1200 -h 630 "$SRC_SVG" -o "$OUT_PNG"
elif command -v qlmanage >/dev/null 2>&1; then
  qlmanage -t -s 1200 -o "$tmp_dir" "$SRC_SVG" >/dev/null 2>&1
  ql_out="$tmp_dir/$(basename "$SRC_SVG").png"
  if [ ! -s "$ql_out" ]; then
    echo "FAIL: qlmanage did not produce PNG" >&2
    exit 1
  fi
  cp "$ql_out" "$OUT_PNG"
else
  echo "FAIL: no renderer found (install obscura, rsvg-convert, or qlmanage)" >&2
  exit 1
fi

size_bytes="$(wc -c < "$OUT_PNG" | tr -d ' ')"
if [ "$size_bytes" -ge 307200 ]; then
  echo "FAIL: $OUT_PNG is ${size_bytes} bytes (must be < 307200 bytes)" >&2
  exit 1
fi

if [ -d "$ROOT_DIR/site/img" ]; then
  cp "$OUT_PNG" "$ROOT_DIR/site/img/og.png"
fi

echo "social-card: wrote $OUT_PNG (${size_bytes} bytes)"
