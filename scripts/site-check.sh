#!/usr/bin/env bash
# site-check.sh - verify static GitHub Pages site markup, weight, zero off-origin assets, and SEO metadata.
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
SITE="$ROOT/site"

fail=0
bad() { echo "site-check: $*" >&2; fail=1; }

# Publish-gate strings assembled without literal self-matches in exported site files.
ESTATE="pack""den"
CI_PROSE="Forgejo"" Actions"

for f in "$SITE" "$ROOT/scripts/site-stage.sh" "$ROOT/scripts/site-check.sh"; do
  if [ -e "$f" ] && grep -rIn -e "$ESTATE" -e "$CI_PROSE" "$f" >/dev/null 2>&1; then
    grep -rIn -e "$ESTATE" -e "$CI_PROSE" "$f" >&2 || true
    bad "private-estate reference under $f"
  fi
done

for f in index.html 404.html style.css site.js favicon.svg robots.txt sitemap.xml site.webmanifest img/og.png; do
  [ -f "$SITE/$f" ] || bad "site/$f is missing"
done

site_bytes=0
if [ -d "$SITE" ]; then
  while IFS= read -r f; do
    size=$(wc -c < "$f" | tr -d ' ')
    site_bytes=$((site_bytes + size))
  done < <(find "$SITE" -type f)
fi
[ "$site_bytes" -le 1572864 ] || bad "site/ is ${site_bytes} B; budget is 1.5 MiB (1572864 B)"

python3 - "$SITE" <<'PY' || fail=1
import glob, html.parser, os, sys
import xml.etree.ElementTree as ET

site = sys.argv[1]
site_real = os.path.realpath(site)
errors = []
base_url = "https://crueber.github.io/downright/"

robots_path = os.path.join(site, "robots.txt")
if not os.path.isfile(robots_path):
    errors.append("site/robots.txt is missing")
else:
    with open(robots_path, encoding="utf-8") as fh:
        robots_txt = fh.read()
    expected_sitemap = f"Sitemap: {base_url}sitemap.xml"
    if expected_sitemap not in robots_txt:
        errors.append(f"site/robots.txt does not reference {expected_sitemap}")

sitemap = os.path.join(site, "sitemap.xml")
if not os.path.isfile(sitemap):
    errors.append("site/sitemap.xml is missing")

og = os.path.join(site, "img", "og.png")
if not os.path.isfile(og):
    errors.append("site/img/og.png is missing")
else:
    if os.path.getsize(og) > 307200:
        errors.append(f"site/img/og.png is {os.path.getsize(og)} B; card budget is 300 KiB")
    with open(og, "rb") as fh:
        head = fh.read(24)
    if head[:8] != b"\x89PNG\r\n\x1a\n" or head[12:16] != b"IHDR":
        errors.append("site/img/og.png is not a PNG")
    else:
        w = int.from_bytes(head[16:20], "big")
        h = int.from_bytes(head[20:24], "big")
        if (w, h) != (1200, 630):
            errors.append(f"site/img/og.png is {w}x{h}; card must be 1200x630")


class Check(html.parser.HTMLParser):
    def __init__(self, page):
        super().__init__(convert_charrefs=True)
        self.page = page
        self.h1 = 0
        self.imgs = 0
        self.alt = 0
        self.local_refs = []
        self.offsite = []

    def err(self, msg):
        errors.append(f"{self.page}: {msg}")

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "h1":
            self.h1 += 1
        if tag == "img":
            self.imgs += 1
            if (a.get("alt") or "").strip():
                self.alt += 1
            else:
                self.err("an <img> has no non-empty alt")
            src = a.get("src") or ""
            if src.startswith(("http://", "https://", "//")):
                self.offsite.append(src)
            elif src and not src.startswith("data:"):
                self.local_refs.append(src)
        if tag in ("img", "source"):
            for candidate in (a.get("srcset") or "").split(","):
                parts = candidate.strip().split()
                if not parts:
                    continue
                url = parts[0]
                if url.startswith(("http://", "https://", "//")):
                    self.offsite.append(url)
                elif not url.startswith("data:"):
                    self.local_refs.append(url)
        if tag == "script" and a.get("src"):
            src = a["src"]
            if src.startswith(("http://", "https://", "//")):
                self.offsite.append(src)
            else:
                self.local_refs.append(src)
        if tag == "link" and a.get("href"):
            rel = (a.get("rel") or "").lower().split()
            href = a["href"]
            if any(r in rel for r in ("stylesheet", "icon", "preload", "prefetch", "manifest")):
                if href.startswith(("http://", "https://", "//")):
                    self.offsite.append(href)
                elif not href.startswith("data:"):
                    self.local_refs.append(href)


pages = sorted(glob.glob(os.path.join(site, "**", "*.html"), recursive=True))
if not pages:
    errors.append("no HTML pages found in site/")

for page in pages:
    rel_page = os.path.relpath(page, site)
    with open(page, encoding="utf-8") as fh:
        doc = fh.read()
    p = Check(rel_page)
    p.feed(doc)
    p.close()

    if p.h1 != 1:
        p.err(f"found {p.h1} <h1> tags (expected exactly 1)")
    if rel_page == "index.html" and p.imgs == 0:
        p.err("no images found")
    if p.alt != p.imgs:
        p.err(f"{p.imgs - p.alt} image(s) without non-empty alt")
    if p.offsite:
        p.err("off-origin asset(s): " + ", ".join(p.offsite))
    if 'href="#main"' not in doc:
        p.err('no skip link to #main')

    for ref in sorted(set(p.local_refs)):
        ref = ref.split("?")[0].split("#")[0]
        if not ref:
            continue
        target = os.path.realpath(os.path.join(site, ref))
        if not (target.startswith(site_real + os.sep) and os.path.isfile(target)):
            p.err(f"referenced asset is missing: {ref}")

locs = set()
if os.path.isfile(sitemap):
    try:
        for el in ET.parse(sitemap).getroot().iter():
            if el.tag.endswith("loc") and el.text:
                locs.add(el.text.strip())
    except Exception as exc:
        errors.append(f"site/sitemap.xml is not valid XML: {exc}")

for page in pages:
    rel_page = os.path.relpath(page, site)
    if rel_page == "404.html":
        continue
    want = base_url if rel_page == "index.html" else base_url + rel_page
    if want not in locs:
        errors.append(f"site/sitemap.xml does not list {want}")

for loc in sorted(locs):
    if not loc.startswith(base_url):
        errors.append(f"site/sitemap.xml has an out-of-tree URL: {loc}")
        continue
    rel_loc = loc[len(base_url):] or "index.html"
    if not os.path.isfile(os.path.join(site, rel_loc)):
        errors.append(f"site/sitemap.xml lists a missing page: {loc}")

for e in errors:
    print("site-check: " + e, file=sys.stderr)
sys.exit(1 if errors else 0)
PY

if [ "$fail" -ne 0 ]; then
  echo "site-check: FAILED" >&2
  exit 1
fi

echo "site-check: ok — $(find "$SITE" -type f | wc -l | tr -d ' ') files, ${site_bytes} bytes ($((site_bytes / 1024)) KiB)"
