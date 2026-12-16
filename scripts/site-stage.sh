#!/usr/bin/env bash
# site-stage.sh - stage the static GitHub Pages site into dist/site exactly as served.
#
#   scripts/site-stage.sh [OUT_DIR]          # default ./dist/site (git-ignored)
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
OUT=${1:-$ROOT/dist/site}

[ -f "$ROOT/site/index.html" ] || { echo "site/index.html is missing" >&2; exit 1; }
[ -n "$OUT" ] || { echo "empty output directory" >&2; exit 2; }

mkdir -p "$OUT"
OUT=$(cd -- "$OUT" && pwd)
case "$OUT" in
  /|"${HOME:-}"|"$ROOT"|"$ROOT/site"|"$ROOT/site/"*|"$ROOT/docs"|"$ROOT/docs/"*)
    echo "refusing to stage into $OUT" >&2
    exit 2
    ;;
esac
case "$ROOT" in
  "$OUT"/*)
    echo "refusing to stage into $OUT (it contains the repository)" >&2
    exit 2
    ;;
esac

rm -rf "$OUT"
mkdir -p "$OUT"
cp -R "$ROOT/site/." "$OUT/"
touch "$OUT/.nojekyll"

echo "staged $(find "$OUT" -type f | wc -l | tr -d ' ') files, $(du -sk "$OUT" | cut -f1) KB -> $OUT"
