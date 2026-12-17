#!/usr/bin/env bash
# Offline dependency license allowlist and NOTICE coverage check.
#
# Verifies:
#   1. Every direct module in go.mod (non-indirect) is listed in NOTICE.
#   2. Every direct dependency/devDependency in frontend/package.json is listed in NOTICE.
#   3. Every package in frontend/package-lock.json resolves to an allowed license.
#
# License allowlist rationale:
#   Downright is distributed under MIT. The allowlist accepts permissive licenses
#   compatible with MIT redistribution:
#     MIT, ISC, Apache-2.0, BSD-2-Clause, BSD-3-Clause, Unlicense, 0BSD, CC0-1.0.
#   SPDX OR expressions are accepted when at least one branch is allowed (for
#   example "(MPL-2.0 OR Apache-2.0)" may be used under Apache-2.0). SPDX AND
#   expressions require every branch to be allowed. Any new license or exception
#   must be explicitly reviewed and added here.
#
# Known package-lock metadata exception:
#   khroma 2.1.0 ships an MIT LICENSE file in the package tarball but omits the
#   package.json "license" field (so npm records no license in package-lock.json).
#   The exception is pinned to the exact package path and version; upgrading it
#   requires re-review.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

python3 - <<'PY'
import json
import re
import sys
from pathlib import Path

status = 0


def fail(msg):
    global status
    print(f"check-licenses: {msg}", file=sys.stderr)
    status = 1


ALLOWED_LICENSES = {
    "MIT",
    "ISC",
    "Apache-2.0",
    "BSD-2-Clause",
    "BSD-3-Clause",
    "Unlicense",
    "0BSD",
    "CC0-1.0",
}

MISSING_LICENSE_EXCEPTIONS = {
    ("node_modules/khroma", "2.1.0"): (
        "ships MIT license file but omits package.json license field"
    ),
}


def tokenize_spdx(expr):
    return re.findall(r"\(|\)|[^\s()]+", expr)


def license_allowed(expr):
    if not isinstance(expr, str) or not expr.strip():
        return False
    tokens = tokenize_spdx(expr.strip())
    pos = 0

    def parse_atom():
        nonlocal pos
        if pos >= len(tokens):
            raise ValueError("unexpected end of expression")
        tok = tokens[pos]
        if tok == "(":
            pos += 1
            value = parse_or()
            if pos >= len(tokens) or tokens[pos] != ")":
                raise ValueError("unbalanced parentheses")
            pos += 1
            return value
        if tok == ")" or tok.upper() in ("AND", "OR"):
            raise ValueError(f"unexpected token {tok!r}")
        pos += 1
        base = tok in ALLOWED_LICENSES
        if pos < len(tokens) and tokens[pos].upper() == "WITH":
            # License exceptions require explicit review; none are allowlisted today.
            pos += 1
            if pos >= len(tokens) or tokens[pos] in ("(", ")"):
                raise ValueError("missing license exception after WITH")
            pos += 1
            return False
        return base

    def parse_and():
        nonlocal pos
        value = parse_atom()
        while pos < len(tokens) and tokens[pos].upper() == "AND":
            pos += 1
            rhs = parse_atom()
            value = value and rhs
        return value

    def parse_or():
        nonlocal pos
        value = parse_and()
        while pos < len(tokens) and tokens[pos].upper() == "OR":
            pos += 1
            rhs = parse_and()
            value = value or rhs
        return value

    try:
        result = parse_or()
        return result and pos == len(tokens)
    except ValueError:
        return False


def notice_mentions(notice, name):
    pattern = re.compile(r"(?m)^- " + re.escape(name) + r"(?:\s|$)")
    return pattern.search(notice) is not None


def parse_go_mod_direct(text):
    direct = []
    in_block = False
    for raw in text.splitlines():
        stripped = raw.strip()
        code = stripped.split("//", 1)[0].strip()
        if not code:
            continue
        if code.startswith("require ("):
            in_block = True
            continue
        if in_block:
            if code == ")":
                in_block = False
                continue
            if "// indirect" in stripped:
                continue
            parts = code.split()
            if parts:
                direct.append(parts[0])
            continue
        if code.startswith("require "):
            if "// indirect" in stripped:
                continue
            parts = code[len("require "):].split()
            if parts:
                direct.append(parts[0])
    return direct


def parse_frontend_direct(text):
    pkg = json.loads(text)
    names = []
    for section in ("dependencies", "devDependencies", "optionalDependencies"):
        deps = pkg.get(section) or {}
        if isinstance(deps, dict):
            for name in deps:
                if name not in names:
                    names.append(name)
    return names


notice_path = Path("NOTICE")
if not notice_path.is_file():
    fail("NOTICE is missing")
    notice = ""
else:
    notice = notice_path.read_text(encoding="utf-8")

go_mod = Path("go.mod")
if not go_mod.is_file():
    fail("go.mod is missing")
    go_direct = []
else:
    go_direct = parse_go_mod_direct(go_mod.read_text(encoding="utf-8"))

pkg_path = Path("frontend/package.json")
if not pkg_path.is_file():
    fail("frontend/package.json is missing")
    frontend_direct = []
else:
    frontend_direct = parse_frontend_direct(pkg_path.read_text(encoding="utf-8"))

for module in go_direct:
    if not notice_mentions(notice, module):
        fail(f"NOTICE is missing direct Go module: {module}")

for package in frontend_direct:
    if not notice_mentions(notice, package):
        fail(f"NOTICE is missing direct frontend package: {package}")

lock_path = Path("frontend/package-lock.json")
lock_count = 0
if not lock_path.is_file():
    fail("frontend/package-lock.json is missing")
else:
    lock = json.loads(lock_path.read_text(encoding="utf-8"))
    packages = lock.get("packages")
    if not isinstance(packages, dict):
        fail("frontend/package-lock.json has no packages map")
    else:
        for path, meta in packages.items():
            if not path:
                continue
            if not isinstance(meta, dict):
                continue
            lock_count += 1
            license_field = meta.get("license")
            version = str(meta.get("version", ""))
            if not license_field:
                exception = MISSING_LICENSE_EXCEPTIONS.get((path, version))
                if exception:
                    continue
                fail(
                    f"package-lock entry {path}@{version} has no license field "
                    "(add an explicit reviewed exception or update the lockfile)"
                )
                continue
            if not license_allowed(license_field):
                fail(
                    f"package-lock entry {path}@{version} has disallowed license "
                    f"{license_field!r}"
                )

if status == 0:
    print(
        "check-licenses: ok — "
        f"{len(go_direct)} Go direct modules and {len(frontend_direct)} frontend direct "
        f"dependencies listed in NOTICE; {lock_count} lockfile packages within allowlist"
    )
sys.exit(status)
PY
