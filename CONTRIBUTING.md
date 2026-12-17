# Contributing to Downright

Thank you for contributing to Downright! Development takes place on the Forgejo development forge (`github.com/crueber/downright`, accessed via `tea`), and releases are published to GitHub (`github.com/crueber/downright`, accessed via `gh`).

Please read [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) and [AGENTS.md](AGENTS.md) before opening an issue or pull request.

## Prerequisites

- **Go 1.27+**
- **Node.js 22+** and **npm** (for the Svelte 5 + CodeMirror 6 frontend)
- **make** and **git**
- Platform WebView dependencies required by Wails v3 (on Linux: `webkit2gtk-4.1`, `gtk3`, `pkg-config`)

## Local Setup

```bash
git clone https://github.com/crueber/downright.git
cd downright
cd frontend && npm ci && cd ..
make check
```

Run Downright locally (builds the frontend bundle, then launches the desktop binary):

```bash
make dev
```

## Verification Gate

Every change must pass the same gate locally that runs in CI:

```bash
make check
```

`make check` runs `fmt-check`, `lint`, `test`, `perf-check`, `build`, `repo-check`, and `product-check` in order. Do not disable or weaken checks to make a branch pass. `repo-check` also runs `scripts/check-licenses.sh`, which verifies that direct Go and frontend dependencies are listed in `NOTICE` and that every `frontend/package-lock.json` license is on the documented allowlist.

## Commit & Merge Rules

- **Branching:** Cut one branch per task or phase from `main`. Merge `main` forward when needed; do not rebase shared branches.
- **Merge strategy:** Squash-merge (one clean commit per change on `main`).
- **Commit subjects:** Write concise, imperative changelog-style subjects (no `WIP`, `fixup`, or type prefixes).
- **Tests & Docs:** Include a regression test that fails without your fix, and update `docs/` and `CHANGELOG.md` (`Unreleased`) in the same change when user-visible behavior or contracts change.
- **No direct pushes to `main`:** All changes go through pull requests and require green CI checks.

## Architecture & Decision Records

Before changing the architecture, theme schema, CSP, or CLI surface, check:

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- [docs/DECISIONS/](docs/DECISIONS/)
- [docs/PLANS/](docs/PLANS/)

Significant architectural changes require a new numbered ADR under `docs/DECISIONS/`.
