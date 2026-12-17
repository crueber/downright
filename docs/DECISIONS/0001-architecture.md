# ADR 0001: Core Desktop & Rendering Architecture

- **Status:** Accepted
- **Date:** 2026-12-16
- **Deciders:** Christopher Rueber (`crueber`)

## Context

Downright aims to replace slow Electron-based Markdown viewers/editors and cloud-coupled note apps with a native-feeling, strictly offline `.md` opener and editor that launches in `< 250 ms` and renders 500 KB documents in `< 50 ms` with `0` untrusted network bytes.

## Decision

1. **Desktop Runtime — Go 1.27 + Wails v3.1.0:**
   - Uses OS-native WebViews (WKWebView on macOS, WebView2 on Windows, WebKitGTK on Linux) instead of bundling Chromium.
   - Keeps binary size small and cold startup under `< 250 ms`.
2. **Frontend — Svelte 5 + CodeMirror 6:**
   - Svelte 5 compiles away framework runtime overhead for fast mount and low memory usage.
   - CodeMirror 6 provides responsive Markdown editing, search/replace, keybindings, and large-file viewport virtualization.
3. **Markdown Rendering & Sanitization — `goldmark` + `chroma/v2` + `bluemonday` (Go):**
   - Heavyweight CommonMark/GFM parsing, syntax highlighting, raw HTML escaping (default) / `bluemonday` sanitization (opt-in sanitized mode) run in compiled Go before content enters the WebView.
   - Large documents are delivered in AST-aligned chunks so DOM updates stay responsive.
   - `katex` and `mermaid` are bundled offline inside `frontend/dist` with zero CDN dependencies.
4. **Canonical Store & Operation Layer (`internal/ops`):**
   - User `.md` files on local disk are the sole canonical store; no SQLite document vault or cloud mirror.
   - All reads, atomic saves, exports, theme loads, and update checks go through `internal/ops`.

## Consequences

- **Positive:** Sub-second startup, predictable memory footprint, single Go+WebView build pipeline, and clean testability of `internal/ops` without launching a GUI.
- **Trade-offs:** Platform WebView rendering differences (font smoothing, scrollbars, print-to-PDF dialogs) require testing across macOS, Windows, and Linux WebView engines.
