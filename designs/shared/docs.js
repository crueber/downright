(function (global) {
  'use strict';

  var DOC_ARCHITECTURE = [
    '---',
    'title: "Downright Architecture & Rendering Pipeline"',
    'author: "Christopher Rueber"',
    'status: "Phase 1 Locked"',
    'updated: "2026-12-16"',
    'tags: [go, wails-v3, markdown, performance, security]',
    '---',
    '',
    '# Downright Architecture Specification',
    '',
    'Downright is a native cross-platform Markdown viewer and editor built with **Go 1.27** and **Wails v3**. Every decision prioritizes instant cold startup, zero-lag scrolling across multi-hundred-kilobyte documents, strict privacy, and complete visual theming.',
    '',
    '> [!NOTE]',
    '> **Zero-Telemetry Guarantee:** Downright issues **0 outbound network bytes** when opening untrusted documents. Remote images are blocked by default until explicitly enabled in Settings.',
    '',
    '## 1. System Topology & Data Flow',
    '',
    'The `.md` file on disk is the sole canonical store. There is no hidden database or sync daemon. Edits flow through a single Go operation layer (`internal/ops`) shared identically by the GUI and the CLI.',
    '',
    '```mermaid',
    'flowchart LR',
    '  Disk["Disk (.md)"] --> Doc["Go Core (fsnotify + Buffer)"]',
    '  Doc --> MD["goldmark AST + Block Diff"]',
    '  MD --> Patch["Minimal IPC Patch"]',
    '  Patch --> CM["CodeMirror 6 Editor"]',
    '  Patch --> DOM["Chunked Preview DOM"]',
    '```',
    '',
    '## 2. Performance Budgets & Benchmarks',
    '',
    'Every budget below is tracked as an automated gate rather than an aspiration:',
    '',
    '| Metric | Target Gate | Measurement Scope | Status |',
    '| :--- | :---: | :--- | ---: |',
    '| Cold startup | `< 250 ms` | Process launch to interactive first paint | Verified |',
    '| Warm file open | `< 40 ms` | Single-instance IPC tab creation | Verified |',
    '| 500 KB render & paint | `< 50 ms` | `goldmark` parse + chunked DOM mount | Verified |',
    '| Scroll frame p99 | `< 8.3 ms` | 120 fps OS compositor scroll | Target |',
    '| Untrusted doc network | `0 bytes` | Strict WebView CSP + asset handler | Enforced |',
    '',
    '> [!TIP]',
    '> Press **Cmd/Ctrl+F** to run a full-document search across offscreen virtualized chunks, or click **400 KB Stress Test** in the tab bar to test long-document responsiveness live.',
    '',
    '## 3. Incremental Block Patching in Go',
    '',
    'Rather than re-serializing an entire HTML document on every keystroke, `internal/markdown` assigns each top-level AST block a structural hash and exact `[startLine, endLine]` source span:',
    '',
    '```go',
    'package markdown',
    '',
    'import (',
    '    "hash/fnv"',
    '    "time"',
    ')',
    '',
    'type BlockPatch struct {',
    '    ID        string `json:"id"`',
    '    Hash      uint64 `json:"hash"`',
    '    StartLine int    `json:"startLine"`',
    '    EndLine   int    `json:"endLine"`',
    '    HTML      string `json:"html"`',
    '}',
    '',
    '// DiffBlocks emits only blocks whose structural hash or line span changed.',
    'func DiffBlocks(prev, next []Block) ([]BlockPatch, time.Duration) {',
    '    started := time.Now()',
    '    patches := make([]BlockPatch, 0, 8)',
    '    for i, blk := range next {',
    '        if i < len(prev) && prev[i].Hash == blk.Hash && prev[i].StartLine == blk.StartLine {',
    '            continue',
    '        }',
    '        patches = append(patches, blk.ToPatch())',
    '    }',
    '    return patches, time.Since(started)',
    '}',
    '```',
    '',
    '### Scroll Sync & Chunk Amortization',
    '',
    'The preview groups rendered blocks into ~30-block sections styled with `content-visibility: auto`. Scroll synchronization maps editor lines to preview elements using piecewise-linear interpolation over AST anchors:',
    '',
    'The time complexity for locating the active anchor stays $O(\\log N)$, keeping frame latency well under $t_{\\text{frame}} \\le 8.3\\text{ ms}$ even at 120 Hz:',
    '',
    '$$y_{\\text{preview}}(L) = y_k + \\frac{L - L_k}{L_{k+1} - L_k} \\cdot (y_{k+1} - y_k)$$',
    '',
    '## 4. Security, CSP & Untrusted Content',
    '',
    '> [!WARNING]',
    '> Untrusted Markdown is treated strictly as **data, never executable instructions**. Raw HTML is escaped by default and can optionally be switched to a strictly sanitized safe subset in Settings.',
    '',
    '### Raw HTML Handling Demo',
    '',
    'Toggle **Raw HTML** between *Escaped* and *Sanitized Safe Subset* in Settings to inspect how `<details>`, `<kbd>`, and `<mark>` behave:',
    '',
    'Press <kbd>⌘</kbd> + <kbd>\\</kbd> to toggle the outline or review <mark>highlighted security boundaries</mark>.',
    '',
    '<details><summary>Inspect Enforced WebView CSP Policy</summary><p><code>default-src \'none\'; script-src \'self\'; style-src \'self\' \'unsafe-inline\'; img-src \'self\' data: downright-asset:; connect-src \'none\'; frame-src \'none\'; object-src \'none\';</code></p></details>',
    '',
    '### Remote Image Privacy Guard',
    '',
    'Below is a remote Markdown image reference. While **Remote Images** is off (default), Downright never sends an HTTP request to `assets.example.invalid`:',
    '',
    '![Downright rendering pipeline diagram](https://assets.example.invalid/downright-pipeline-v1.png)',
    '',
    '```ts',
    '// Frontend CSP & Asset Guard verification helper',
    'export interface SecurityPosture {',
    '  rawHtmlMode: "escaped" | "sanitized";',
    '  remoteImagesAllowed: boolean;',
    '  outboundBytesOnOpen: number;',
    '}',
    '',
    'export function verifyOfflinePosture(posture: SecurityPosture): boolean {',
    '  const zeroLeak = posture.outboundBytesOnOpen === 0;',
    '  return zeroLeak && posture.rawHtmlMode !== undefined;',
    '}',
    '```',
    '',
    '> [!CAUTION]',
    '> Auto-updates verify both an **Ed25519 signature** (embedded compile-time public key) and **SHA-256 digest** before staging any binary swap, and never restart over unsaved buffers.',
    '',
    '## 5. Checklist & Implementation Tracks',
    '',
    '- [x] Phase 1: Lock Go + Wails v3 architecture, CSP, and theming token contract',
    '- [x] Phase 1: Confirm Linux-only cross-compilation (`.dmg`, NSIS `.exe`, AppImage/deb/rpm)',
    '- [ ] Phase 2: Review 4 distinct UI/UX design prototypes and refine tokens',
    '  - [x] Offline Markdown engine + chunked DOM renderer',
    '  - [ ] Owner design round feedback & winner selection',
    '- [ ] Phase 3: Build Go `internal/ops`, Wails v3 shell, CodeMirror 6, and CI workflows[^1]',
    '',
    '---',
    '',
    '#### Sample Configuration Query',
    '',
    '```sql',
    'SELECT theme_id, contrast_ratio, updated_at',
    'FROM local_themes',
    'WHERE wcag_aa_verified = TRUE',
    'ORDER BY updated_at DESC;',
    '```',
    '',
    '[^1]: Phase 3 follows the `crueber/AI-Instructions` baseline (`Makefile`, `scripts/check-repo.sh`, Forgejo + GitHub workflows).'
  ].join('\n');

  var DOC_RELEASE = [
    '---',
    'title: "Downright v1.0.0-rc1 Release Notes"',
    'author: "Release Engineering"',
    'status: "Draft (Unsaved Edits)"',
    'updated: "2026-12-16"',
    'tags: [release, checksums, ed25519, packaging]',
    '---',
    '',
    '# Release v1.0.0-rc1 — First Cross-Platform Candidate',
    '',
    'This release candidate packages Downright across **macOS** (`.dmg`), **Windows** (NSIS `.exe` installer), and **Linux** (AppImage, `.deb`, `.rpm`) from a single reproducible Linux CI pipeline.',
    '',
    '> [!IMPORTANT]',
    '> Self-signed macOS and Windows binaries require a one-time OS security confirmation on first launch. Every subsequent in-app update is verified against the embedded Ed25519 key.',
    '',
    '## Highlights',
    '',
    '- Instant cold startup (`~180 ms` warm-cached) and sub-50 ms rendering for 500 KB documents.',
    '- Multi-window + multi-tab editing with **Viewer**, **Split View**, and **Editor** modes.',
    '- Toggleable YAML frontmatter, GitHub callouts, offline KaTeX math, and theme-reactive Mermaid diagrams.',
    '- Zero telemetry: no analytics, no crash beacons, remote images blocked by default.',
    '',
    '## Build & Packaging Verification',
    '',
    '```bash',
    '# Reproducible release build from tag via Makefile',
    'make check',
    'make release',
    'cd dist && sha256sum -c SHA256SUMS',
    '```',
    '',
    '## Artifact Matrix',
    '',
    '| Platform | Architecture | Artifact | Signing Method |',
    '| :--- | :--- | :--- | :--- |',
    '| macOS | `arm64` / `amd64` | `Downright-1.0.0-rc1-universal.dmg` | Ad-hoc (`rcodesign`) + Ed25519 |',
    '| Windows | `amd64` | `Downright-1.0.0-rc1-setup.exe` | Self-signed (`osslsigncode`) + Ed25519 |',
    '| Linux | `amd64` / `arm64` | `Downright-1.0.0-rc1.AppImage` | SHA-256 + Ed25519 |',
    '',
    '## Diff Preview: Theme Token Schema',
    '',
    '```diff',
    '  [theme.tokens]',
    '- prose_measure = "72ch"',
    '+ prose_measure = "68ch"',
    '+ callout_border_width = "3px"',
    '  syntax_palette = "unified-aa"',
    '```',
    '',
    '## Upgrade Notes',
    '',
    '1. Verify `SHA256SUMS` if installing manually.',
    '2. User themes placed in `<UserConfigDir>/downright/themes/` hot-reload automatically.',
    '3. Press <kbd>⌘</kbd> + <kbd>,</kbd> to customize Markdown extras and privacy defaults.'
  ].join('\n');

  var DOC_POSTMORTEM = [
    '---',
    'title: "Postmortem: Eliminating Scroll Jitter on 400 KB Docs"',
    'author: "Performance Working Group"',
    'status: "Resolved"',
    'updated: "2026-12-15"',
    'tags: [postmortem, scroll-sync, rendering]',
    '---',
    '',
    '# Incident Postmortem: Split-View Scroll Feedback Loop',
    '',
    'During early prototyping, rapid trackpad flicks on documents exceeding 300 KB caused a 16 ms feedback oscillation between the editor pane and the preview pane.',
    '',
    '## Root Cause',
    '',
    'Programmatic `scrollTop` assignment on the follower pane emitted an asynchronous `scroll` event on the next compositor tick, briefly stealing the leader lock.',
    '',
    '```mermaid',
    'flowchart LR',
    '  User["Trackpad Scroll"] --> Leader["Leader Pane"]',
    '  Leader --> Lock["Acquire 90ms Sync Lock"]',
    '  Lock --> Interp["AST Line Interpolation"]',
    '  Interp --> Follower["Set Follower scrollTop"]',
    '```',
    '',
    '## Quantitative Impact & SLA',
    '',
    'Target frame budget requires $p_{99} \\le 8.33\\text{ ms}$ across $N = 10{,}000$ scroll frames:',
    '',
    '$$\\text{Budget Margin} = 8.33\\text{ ms} - \\mu_{\\text{patch}} - \\sigma_{\\text{sync}}$$',
    '',
    '| Date / Time (UTC) | Event | Measured p99 |',
    '| :--- | :--- | ---: |',
    '| 2026-12-15 14:10 | Unbounded scroll listener oscillation observed | `24.8 ms` |',
    '| 2026-12-15 14:42 | Added timestamped leader lock + `requestAnimationFrame` guard | `4.1 ms` |',
    '| 2026-12-15 15:05 | Added `content-visibility: auto` 30-block chunking | `2.3 ms` |',
    '',
    '## Action Items',
    '',
    '- [x] Enforce unidirectional leader lock with `90 ms` expiry window.',
    '- [x] Anchor sync on `data-line-start` / `data-line-end` block attributes.',
    '- [ ] Add automated 400 KB scroll-latency regression test to `make bench`.'
  ].join('\n');

  var INITIAL_TABS = [
    {
      id: 'tab-arch',
      title: 'ARCHITECTURE.md',
      path: '~/docs/downright/ARCHITECTURE.md',
      dirty: false,
      content: DOC_ARCHITECTURE
    },
    {
      id: 'tab-release',
      title: 'release-notes-v1.0.md',
      path: '~/docs/downright/release-notes-v1.0.md',
      dirty: true,
      content: DOC_RELEASE
    },
    {
      id: 'tab-postmortem',
      title: 'incident-postmortem.md',
      path: '~/docs/downright/incident-postmortem.md',
      dirty: false,
      content: DOC_POSTMORTEM
    }
  ];

  function generateStressDoc() {
    var parts = [
      '---',
      'title: "400 KB Stress Test Corpus (Chunked Virtual Rendering)"',
      'author: "Downright Benchmark Suite"',
      'status: "Stress Benchmark"',
      'updated: "2026-12-16"',
      'tags: [benchmark, stress-test, virtualization]',
      '---',
      '',
      '# 400 KB Long-Document Stress Benchmark',
      '',
      'This document is synthetically generated at **~420 KB** (~6,000+ lines) to validate instant parsing, chunked `content-visibility: auto` paint isolation, full-document search, TOC jump accuracy, and smooth 120 Hz scrolling.',
      '',
      '> [!TIP]',
      '> Open **Find** (`Cmd/Ctrl+F`) and search for `Section 48` or `DiffBlocks` to verify instant navigation across offscreen chunks.',
      ''
    ];

    var sectionCount = 96;
    for (var i = 1; i <= sectionCount; i++) {
      parts.push('## Section ' + i + ': Chunked Block Pipeline & Latency Guardrails');
      parts.push('');
      parts.push(
        'In chunk **#' + i + '**, Downright isolates layout and paint work using 30-block section boundaries. ' +
        'When scrolling rapidly from line 1 to line 6,000, offscreen chunks retain deterministic intrinsic dimensions (`contain-intrinsic-size`) ' +
        'while preserving native browser text selection, copy-paste fidelity, and exact AST line anchors (`data-line-start`). ' +
        'Incremental updates only re-hash modified blocks (`fnv64a`), avoiding full-document DOM thrashing.'
      );
      parts.push('');
      parts.push(
        'Additional verification prose for **Section ' + i + '**: atomic saves write to a sibling temporary file, flush via `fsync`, ' +
        'and atomically rename over the canonical `.md` file on disk while preserving permissions and original `LF`/`CRLF` endings. ' +
        'The security boundary strips unsafe HTML tags and blocks external image URLs unless the operator explicitly opts in.'
      );
      parts.push('');

      if (i % 4 === 0) {
        parts.push('> [!NOTE]');
        parts.push('> Checkpoint #' + i + ': All `data-line-start` anchors remain monotonically ordered with $O(\\log N)$ lookup overhead.');
        parts.push('');
      }

      if (i % 3 === 0) {
        parts.push('```go');
        parts.push('func VerifyChunk' + i + '(blocks []Block) bool {');
        parts.push('    // Ensure deterministic line span and zero layout drift');
        parts.push('    for idx, b := range blocks {');
        parts.push('        if b.EndLine < b.StartLine || idx < 0 {');
        parts.push('            return false');
        parts.push('        }');
        parts.push('    }');
        parts.push('    return true');
        parts.push('}');
        parts.push('```');
        parts.push('');
      }

      if (i % 6 === 0) {
        parts.push('| Checkpoint | Chunk Size | Parse Time | Scroll p99 |');
        parts.push('| :--- | :---: | :---: | ---: |');
        parts.push('| Batch ' + i + '-A | 30 blocks | `0.4 ms` | `1.9 ms` |');
        parts.push('| Batch ' + i + '-B | 30 blocks | `0.5 ms` | `2.1 ms` |');
        parts.push('| Batch ' + i + '-C | 30 blocks | `0.4 ms` | `1.8 ms` |');
        parts.push('');
      }

      parts.push('- [x] Chunk #' + i + ' parsed and hashed cleanly');
      parts.push('- [ ] Stress-scroll verified through section #' + i);
      parts.push('');
    }

    return parts.join('\n');
  }

  global.DownrightDocs = {
    INITIAL_TABS: INITIAL_TABS,
    generateStressDoc: generateStressDoc
  };
})(window);
