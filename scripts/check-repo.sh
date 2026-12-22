#!/usr/bin/env bash
# Verifies Downright repository baseline files, workflows, contracts, and hygiene.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

status=0
fail() { echo "FAIL: $*" >&2; status=1; }
need() { [ -s "$1" ] || fail "missing or empty: $1"; }

# 1. Required baseline files
required_files=(
  README.md
  AGENTS.md
  CONTRIBUTING.md
  SECURITY.md
  CHANGELOG.md
  CODE_OF_CONDUCT.md
  LICENSE
  NOTICE
  Makefile
  .editorconfig
  .gitattributes
  .gitignore
  .env.example
  go.mod
  go.sum
  frontend/package.json
  frontend/package-lock.json
  docs/ARCHITECTURE.md
  docs/OPERATIONS.md
  docs/DECISIONS/0001-architecture.md
  docs/DECISIONS/0002-agent-surfaces.md
  docs/DECISIONS/0003-design-system.md
  assets/brand/icon.svg
  assets/brand/icon.png
  assets/brand/icon-256.png
  assets/brand/icon-512.png
  assets/brand/icon.icns
  assets/brand/icon.ico
  cmd/downright/rsrc_windows_amd64.syso
  cmd/downright/rsrc_windows_arm64.syso
  packaging/windows/downright.exe.manifest
  packaging/windows/info.json
  assets/social/card.svg
  assets/social/card.png
  scripts/brand-icons.sh
  scripts/social-card.sh
  scripts/check-repo.sh
  scripts/check-licenses.sh
  scripts/release.sh
  scripts/verify-release.sh
  scripts/windows-metadata.sh
  scripts/install-desktop.sh
  packaging/linux/downright.desktop
  packaging/linux/nfpm.yaml
  packaging/linux/postinstall.sh
)
for f in "${required_files[@]}"; do
  need "$f"
done

[ ! -d docs/PLANS ] || need docs/PLANS/0001-phase3-buildout.md

# 2. License & social card pairing
if [ -s LICENSE ]; then
  grep -q "MIT License" LICENSE || fail "LICENSE is not the MIT text"
fi

if [ -f assets/social/card.svg ]; then
  need assets/social/card.png
fi
if [ -f assets/social/card.png ]; then
  need assets/social/card.svg
fi

grep -q "<key>CFBundleIconFile</key>" packaging/macos/Info.plist.tmpl || \
  fail "packaging/macos/Info.plist.tmpl missing CFBundleIconFile"

# 3. AGENTS.md required sections
if [ -s AGENTS.md ]; then
  for sec in "## Invariants" "## Working rules" "## Definition of done"; do
    grep -q "^${sec}$" AGENTS.md || fail "AGENTS.md missing section: ${sec}"
  done
fi

# 4. Workflow YAML structure & Makefile target parity
for f in .github/workflows/*.yml .forgejo/workflows/*.yml; do
  [ -e "$f" ] || continue
  grep -q "^jobs:" "$f" || fail "$f has no jobs:"
  for key in runs-on timeout-minutes steps; do
    grep -q "^[[:space:]]*${key}:" "$f" || fail "$f has no ${key}:"
  done
  if [ -s Makefile ]; then
    while IFS= read -r target; do
      [ -z "$target" ] && continue
      grep -qE "^${target}:" Makefile || fail "$f references 'make ${target}' which is missing from Makefile"
    done < <(grep -oE '\bmake [a-zA-Z0-9_-]+' "$f" | awk '{print $2}' | sort -u)
  fi
done

for f in .forgejo/workflows/*.yml; do
  [ -e "$f" ] || continue
  if grep -qE "^[[:space:]]*sudo " "$f"; then
    fail "$f uses bare sudo inside container runner; guard with SUDO check"
  fi
  if grep -qE "^[[:space:]]*tea " "$f"; then
    fail "$f invokes tea CLI which is not installed/authenticated in runner image"
  fi
done

for f in .github/workflows/release.yml .forgejo/workflows/release.yml; do
  [ -f "$f" ] || continue
  if ! grep -q "CGO_ENABLED=0 go install -tags purego,gtk3 github.com/wailsapp/wails/v3/cmd/wails3@" "$f"; then
    fail "$f must install wails3 with CGO_ENABLED=0 -tags purego,gtk3 on GTK3 Linux runners"
  fi
done

if [ -f .forgejo/scripts/publish-release.sh ] || [ -f .forgejo/scripts/publish-release.test.mjs ]; then
  [ -x .forgejo/scripts/publish-release.sh ] || fail ".forgejo/scripts/publish-release.sh must be executable"
  [ -s .forgejo/scripts/publish-release.test.mjs ] || fail ".forgejo/scripts/publish-release.test.mjs missing or empty"
  node --test .forgejo/scripts/publish-release.test.mjs || fail "release publisher tests failed"
fi

if [ -f scripts/release-tools.test.mjs ]; then
  [ -x scripts/verify-release.sh ] || fail "scripts/verify-release.sh must be executable"
  [ -x scripts/install-desktop.sh ] || fail "scripts/install-desktop.sh must be executable"
  node --test scripts/release-tools.test.mjs || fail "release tooling tests failed"
fi

if [ -s packaging/windows/info.json ]; then
  win_version="$(node -e 'const fs=require("fs");const i=JSON.parse(fs.readFileSync("packaging/windows/info.json","utf8"));process.stdout.write((i.info&&i.info["0409"]&&i.info["0409"].ProductVersion)||(i.fixed&&i.fixed.file_version)||"")')"
  if [ -z "$win_version" ]; then
    fail "packaging/windows/info.json missing ProductVersion or fixed.file_version"
  elif ! bash scripts/windows-metadata.sh --verify "$win_version" >/dev/null; then
    fail "Windows version metadata (info.json, manifest, rsrc_windows_*.syso) is inconsistent"
  fi
fi

# 4b. Dependency license allowlist and NOTICE coverage
if [ -f scripts/check-licenses.sh ]; then
  [ -x scripts/check-licenses.sh ] || fail "scripts/check-licenses.sh must be executable"
  bash scripts/check-licenses.sh || fail "dependency license/NOTICE check failed"
else
  fail "missing scripts/check-licenses.sh"
fi

# 5. Secret pattern scan (split literals so this script never self-matches)
p_aws="AK""IA[0-9A-Z]{16}"
p_key="BEGIN [A-Z ]*PRIVATE ""KEY"
p_ghp="gh""p_[A-Za-z0-9]{20,}"
if grep -rnE "($p_aws|$p_key|$p_ghp)" . \
  --exclude-dir=.git \
  --exclude-dir=node_modules \
  --exclude-dir=dist \
  --exclude-dir=bin \
  --exclude=check-repo.sh >/dev/null 2>&1; then
  fail "potential secret material detected in repository"
fi

# 6. No local password / credential store in application code
for code_dir in cmd internal frontend/src; do
  [ -d "$code_dir" ] || continue
  if grep -rnE "(password_hash|bcrypt|argon2|scrypt|pbkdf2|reset_token|mfa_secret)" "$code_dir" >/dev/null 2>&1; then
    fail "disallowed local credential/password pattern found in $code_dir"
  fi
done

if [ "$status" -eq 0 ]; then
  echo "repo-check: ok"
fi
exit "$status"
