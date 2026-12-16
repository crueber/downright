# Changelog

All notable user-visible changes to Downright are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-16

### Added
- Pure-Go `goldmark` + `chroma/v2` + `bluemonday` Markdown engine (`internal/markdown`) rendering 500 KB documents in ~37 ms with incremental block diffing (`DiffBlocksWithShift`) and standalone HTML export.
- Native offline Wails v3.1.0 + Svelte 5 + CodeMirror 6 workspace (`internal/ui`, `frontend/`) with Read, Edit, and live synchronized Split modes, invariant scroll geometry (`0 px` drift), toggleable Table of Contents, and offline KaTeX + Mermaid rendering.
- Four WCAG 2.2 AA themes (`Alabaster`, `Charcoal`, `Sepia`, `High Contrast`) plus custom JSON v1 theme loading and reader/editor width controls (`internal/theme`, `internal/config`).
- Canonical disk document manager (`internal/doc`) with atomic saves, `.swap.json` crash recovery, `fsnotify` external-change detection, and OS `.md` file-association takeover for macOS, Linux, and Windows (`internal/assoc`).
- Shared operation layer (`internal/ops`) backing both the desktop GUI and CLI (`open`, `render`, `export`, `check`, `themes`, `assoc`, `update`, `version`).
- GitHub-allowlisted Ed25519/SHA-256 updater (`internal/updater`), offline release signer (`cmd/downright-sign`), cross-OS Linux packaging (`scripts/release.sh`), Split Folio brand icon and social card (`assets/`), and static GitHub Pages marketing site (`site/`).
- Repository baseline: MIT license, Code of Conduct, `AGENTS.md`, `CONTRIBUTING.md`, `SECURITY.md`, `NOTICE`, `README.md`, and Forgejo/GitHub CI, nightly, Pages, and release workflows.
