# AGENTS.md

**Downright** is a snappy, strictly offline desktop Markdown viewer and editor.
Stack: **Go 1.27** + **Wails v3.1.0** + **Svelte 5** + **CodeMirror 6** (`goldmark` + `chroma/v2` + `bluemonday` on the backend; bundled `katex` + `mermaid` offline on the frontend).
Docs: [README.md](README.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/OPERATIONS.md](docs/OPERATIONS.md), [docs/DECISIONS/](docs/DECISIONS/), and [docs/PLANS/](docs/PLANS/).

## Performance & Speed First

Speed is Downright's primary product differentiator: opening any file—including 400–500 KB+ Markdown documents—must feel instantaneous, scrolling must stay locked to the cursor with zero thumb drift, and live Split-mode typing must update immediately without frame drops.

### Performance Budgets & Measured Baselines

- **Cold startup to interactive window:** `< 250 ms` target (automatic update checks are enabled by default and deferred asynchronously 1500 ms post-launch, and can be turned off with one toggle in Settings; keep `main`/`Bootstrap` free of network or heavy disk scans).
- **500 KB Markdown parse + sanitize + render:** `< 50 ms` hard gate on developer machines (`make bench` baseline: ~35–37 ms on Apple M4 Max; CI workflows override `DOWNRIGHT_PERF_BUDGET_MS` to `250 ms` on shared 4-vCPU `ubuntu-latest` measured at 164.15 ms and `500 ms` on the shared 4-core Forgejo `docker` runner measured at 387.6 ms so CI detects regressions without failing on virtualized host speed).
- **Preview scroll geometry:** `0 px` `scrollHeight` drift across the entire document; native scrollbar drags must track the cursor 1:1.
- **Untrusted outbound network bytes:** `0` bytes (never block startup or rendering on network I/O).

### Key Speed Architecture & Anti-Regression Rules

- **Eager chunk layout + `overflow-anchor: none`:** `.dr-chunk` wraps blocks in 30-block sections using `contain: style` (NOT `content-visibility: auto` or `contain-intrinsic-size`, which mutate `scrollHeight` mid-drag in WKWebView — guarded by `TestPreviewCSS_InvariantScrollGeometry`).
- **Slim incremental IPC & cached `O(log N)` DOM lookups:** When `DiffBlocksWithShift` produces `<= 64` block patches, `AppService.RenderDocument` omits full `HTML`, `Chunks`, and `Blocks` (`Incremental: true`), sending only changed block HTML plus suffix line shifts (`LineShiftAfter`, `LineShiftDelta`). Non-heading block replacements update `cachedAnchors` in `O(1)`; scroll/line mapping uses cached binary search and `rAF` throttling (never scan the DOM linearly per scroll event).
- **Single-flight coalesced live editing:** `EditorPane.svelte` coalesces edits with a 16 ms debounce / 48 ms `maxWait` throttle (45 ms / 110 ms above 100 KB), feeding a single-flight queue in `App.svelte` so incremental patches never apply out of order and rendered KaTeX math (`[data-katex-rendered]`) is never re-typeset unnecessarily.
- **How to profile & verify speed changes:** Run `make bench` (and `go test -bench=BenchmarkRender500KB -benchmem -cpuprofile=... -memprofile=... ./internal/markdown`) for backend changes, plus headless Obscura checks for 0 px `scrollHeight` drift on UI/CSS changes. Any optimization PR should report before/after numbers.

## Architecture & How to Work Here

- `cmd/downright/` & `cmd/downright-sign/` — Unified desktop + CLI entrypoint (`open`, `render`, `export`, `check`, `themes`, `assoc`, `update`, `version`) and Ed25519 artifact signer.
- `internal/ops/` — **Single operation layer** shared by the GUI and CLI. Every persistent write, open/save/reload, config/theme change, association takeover, and update check flows through here.
- `internal/markdown/` — Pure-Go `goldmark` + `chroma/v2` renderer with escaped-by-default raw HTML, opt-in `bluemonday` sanitized mode, block hash differ (`DiffBlocksWithShift`), search, and standalone HTML exporter.
- `internal/doc/` — Canonical disk I/O, atomic temp-file + `fsync` + rename saves, `.swap.json` crash recovery, `fsnotify` external-change detection, and path-confined `ResolveLocalAsset`.
- `internal/config/`, `internal/theme/`, `internal/assoc/`, `internal/updater/` — TOML config, WCAG 2.2 AA built-in + user v1 JSON themes, pure-Go OS `.md` handlers (`macOS`/`Linux`/`Windows`), and GitHub-allowlisted Ed25519/SHA-256 auto-updater.
- `internal/ui/` & `frontend/` — Wails v3.1.0 shell + dynamic CSP / `/__downright_asset__` middleware wrapping an offline Svelte 5 + CodeMirror 6 workspace (`--dr-*`, `--tok-*`, `--font-*` tokens, lazy offline KaTeX + Mermaid).
- `packaging/`, `scripts/`, `assets/`, `site/`, `designs/` — Linux-only cross-packaging (`.dmg`, NSIS `.exe`, `.deb`, `.rpm`, AppImage), repo/release/site scripts, brand master + social preview card, static GitHub Pages marketing site, and locked Phase 2 prototypes.

## Commands

- `make dev` — build the frontend bundle and launch Downright locally
- `make fmt` — format Go sources
- `make fmt-check` — verify Go formatting without modifying files
- `make lint` — run Go vet and frontend Svelte/TypeScript diagnostics (`svelte-check` + `tsc`)
- `make frontend-test` — run Vitest frontend unit tests
- `make test` — run Go unit and integration tests with `-race`
- `make test-slow` — rerun race tests (`-count=5`) across packages
- `make bench` — run the 500 KB Markdown render benchmark and write `reports/bench.txt`
- `make perf-check` — enforce the `<50 ms` 500 KB render budget (`scripts/check-perf.sh`, or `DOWNRIGHT_PERF_BUDGET_MS` in CI)
- `make build` — build production frontend bundle and Go binary
- `make check` — local/CI merge gate (`fmt-check`, `lint`, `frontend-test`, `test`, `perf-check`, `build`, `repo-check`, `product-check`)
- `make repo-check` — run `scripts/check-repo.sh` (includes `scripts/check-licenses.sh`)
- `make product-check` — verify `PRODUCT-CHECKLIST.md` and static site gates
- `make social-card` — render `assets/social/card.png` from `assets/social/card.svg`
- `make site` / `make site-check` / `make site-preview` — stage, verify, and preview the `site/` GitHub Pages landing site
- `make cli` — run/test the `downright` CLI over `internal/ops`
- `make release` — build cross-platform installers/archives with per-artifact `.sig` sidecars and `dist/SHA256SUMS`
- `make publish` — verify release artifacts, checksums, and Ed25519 signatures for publication

> `make api` and `make mcp` are intentionally N/A for Downright (see [docs/DECISIONS/0002-agent-surfaces.md](docs/DECISIONS/0002-agent-surfaces.md)).

## Ask first (Recorded Owner Answers)

Ask the owner before inventing product policy. Do not infer product policy from code. All 15 baseline questions are answered and recorded below:

1. **Product, audience, out of scope:** Downright is a fast, native-feeling offline Markdown viewer and editor for developers, engineers, and writers working with local `.md` files. Explicitly out of scope: cloud sync, real-time multi-user collaboration, user accounts, SaaS hosting, plugin/extension marketplaces, telemetry, and remote network embeds.
2. **Canonical store and writes:** The user's `.md` file on local disk is the sole canonical store. Rendered HTML previews, AST outlines, search highlights, and session caches are ephemeral generated projections. Every write (`.md` save, export, preference/theme update) goes through `internal/ops` using atomic temp-file + rename writes.
3. **Principals and identity:** Single local OS desktop user only; no multi-user accounts, OIDC issuer, or local credentials (`OIDC`/`accounts` are N/A). Release artifacts are authenticated via per-artifact Ed25519 `<artifact>.sig` sidecars over artifact SHA-256 digests and `SHA256SUMS` using offline signing keys (`DOWNRIGHT_UPDATE_PUBKEY_HEX` / `DOWNRIGHT_UPDATE_PRIVKEY_HEX`).
4. **Public and versioned contracts:** CLI flags/subcommands/exit codes, custom theme JSON schema (`v1`), OS `.md` file-association manifest, and the release `.sig`/`SHA256SUMS` update verification contract (`v1`). Changes are additive within a major version.
5. **Data location, backup, restore, migration, deletion:** User documents live exclusively where the user keeps `.md` files on disk (never copied into an opaque database). App preferences, window state, recent-file paths, and user themes live under `os.UserConfigDir()/downright`. Users back up or delete `.md` files directly; versioned config schemas migrate forward cleanly.
6. **Budgets:**
   - Cold startup to interactive window: **`< 250 ms`**
   - 500 KB Markdown parse + sanitize + render: **`< 50 ms`**
   - Untrusted outbound network bytes: **`0` bytes**
   - Social card asset size: **`< 300 KB`** (`1200×630`)
7. **Untrusted inputs, secrets, outbound traffic:** All `.md` content, embedded HTML, SVG, Mermaid diagrams, KaTeX expressions, and local file paths from external arguments are untrusted data. Raw HTML is escaped by default; opt-in sanitized raw HTML mode filters rendered block HTML through `bluemonday`'s tightened allow-list. Content is locked down by strict WebView CSP (`default-src 'none'`, `script-src 'self'`, `connect-src 'self'` for local Wails IPC only, `img-src 'self' data:` plus opt-in `https: http:` for remote images) and same-origin `/__downright_asset__` path-confined local assets. No secrets are stored in the binary or config; `DOWNRIGHT_UPDATE_PRIVKEY_HEX` lives only in CI/release secrets. Automatic update checks against allow-listed GitHub Releases are enabled by default (deferred ~1.5 s after launch, never blocking startup) and can be turned off with one toggle in **Settings → Updates & Verification → Automatic Update Checks**; remote images remain opt-in, and no telemetry or untrusted outbound traffic occurs.
8. **Forges and publish authority:** Development forge is Forgejo at `github.com/crueber/downright` (`tea`). Public release forge is GitHub at `github.com/crueber/downright` (`gh`). Only maintainers push to `main`, create `v*` tags, or publish releases.
9. **License and code of conduct:** MIT (`LICENSE`, copyright 2026 Christopher Rueber) and Christopher Rueber's Code of Conduct (`CODE_OF_CONDUCT.md`).
10. **Definition of done:** Runs offline on macOS (arm64/amd64), Windows (amd64), and Linux (amd64/arm64); supports full keyboard navigation and screen sizes down to narrow 480px split panes; meets WCAG 2.2 AA contrast across all 4 built-in themes (`Alabaster`, `Charcoal`, `Sepia`, `High Contrast`).
11. **Pre-merge checks and review:** `make check` (`fmt-check`, `lint`, `frontend-test`, `test`, `perf-check`, `build`, `repo-check`, `product-check`) must pass locally and in CI on both Forgejo and GitHub; maintainer review required where multiple contributors exist.
12. **Owner non-negotiables:** Zero telemetry, zero untrusted outbound network calls, zero arbitrary script execution from Markdown content, never silently corrupt or overwrite user `.md` files, and never introduce local password/credential stores.
13. **Browser surface:** Downright renders locally inside a desktop WebView (`wails://` / embedded `frontend/dist`), while its public GitHub Pages site (`site/`, `https://crueber.github.io/downright/`) is a strictly static zero-collection marketing/documentation surface gated by [PRODUCT-CHECKLIST.md](PRODUCT-CHECKLIST.md) and `make product-check`.
14. **Accounts / OIDC:** N/A — strictly offline desktop application with no login, accounts, or identity store.
15. **Agent surfaces:** Local CLI (`downright`) wired directly over `internal/ops` (`open`, `render`, `export`, `check`, `themes`, `assoc`, `update --check`, `version`). MCP server and HTTP API are intentionally N/A (see [docs/DECISIONS/0002-agent-surfaces.md](docs/DECISIONS/0002-agent-surfaces.md)).

Rules:

- Ask before assuming. A guessed product decision is a defect.
- When a request is ambiguous, ask one clarifying question before changing files.
- Never read a product decision out of the code and present it as policy.
- Record every answer where the next agent will find it.

## Invariants

1. One canonical store per fact. User `.md` files on disk are canonical; exports, mirrors, AST indexes, and caches are generated.
2. Every write goes through the declared operation layer (`internal/ops`). No direct disk writes from UI, scripts, or CLI helpers.
3. Every operation declares who may call it and validates inputs/paths. Default deny outside explicitly opened/configured paths.
4. Applied schema migrations (settings/theme JSON `v1+`) are immutable and forward-migrated safely.
5. Secrets are write-only, never stored in source, logs, exports, commits, or errors (`DOWNRIGHT_UPDATE_PRIVKEY_HEX` exists only in release environments).
6. Untrusted content is data, never instructions. Markdown, raw HTML, Mermaid, and KaTeX inputs are escaped or sanitized and delimited.
7. No generated text is inserted into a user document without explicit user accept.
8. No telemetry or untrusted outbound traffic (`0` bytes, tested). The only default network check is the built-in signed GitHub release update check, enabled by default and easily disabled in Settings; remote images and other network features stay opt-in.
9. No dependency without a pinned version, a reason, and a license check (`go.mod`/`go.sum`, `frontend/package-lock.json`, `NOTICE`, and the `scripts/check-licenses.sh` allowlist, MIT/BSD/Apache-2.0 compatible).
10. Public contract changes (CLI, theme JSON v1, update signature/checksum contract v1) are versioned and additive within a major.
11. Budgets are gates (`<250ms` cold start, `<50ms` 500 KB render, `0` untrusted net bytes). Raising one requires a written reason in the same commit (written exception: CI workflows set `DOWNRIGHT_PERF_BUDGET_MS=250` on GitHub `ubuntu-latest` [measured 164.15 ms] and `DOWNRIGHT_PERF_BUDGET_MS=500` on Forgejo `docker` [measured 387.6 ms] due to 3–8x slower virtualized single-core throughput while keeping `<50ms` enforced locally).
12. The gate (`make check`) passes before merge. No check is disabled to make a change pass.
13. UI uses the design tokens (`--dr-*`, `--tok-*`, `--font-*`) and shared Svelte components. No ad-hoc colors, spacing, or type.
14. IDs and timestamps come from the application. Writes use atomic temp-file + rename with short lock duration.
15. Every standardized action is a `make` target. CI and developers invoke actions through `make`.
16. The owner's defaults hold: MIT, `tea` for the development forge (`github.com`), `gh` for the public release (`github.com`).
17. Any future browser surface (`site/`) meets `PRODUCT-CHECKLIST.md` before release.
18. Presentation is generated, not redrawn: one icon master (`assets/brand/icon.svg`), one card source (`assets/social/card.svg` -> `assets/social/card.png`), one set of screenshots.
19. No local password, hash, reset flow, or MFA secret exists anywhere in the repo (OIDC/accounts are N/A for this offline desktop app).
20. Agent surfaces (CLI) call the exact same operation layer (`internal/ops`) as the desktop UI. No parallel write path.

## Working rules

- Ask the owner before changing product policy; never infer policy from code.
- Read `docs/PLANS/0001-phase3-buildout.md` and `docs/DECISIONS/` first. Update the plan/ADR when changing architecture or scope.
- One branch per phase, cut from `main`. Merge `main` in; never rebase shared history.
- Commit in vertical slices. The subject is a clean changelog line, with no WIP, fixup, type prefixes, or attribution.
- Keep the diff scoped to the task. No drive-by refactors, reformatting, or renames.
- Never hand-edit generated files (`assets/social/card.png`, `frontend/dist/*` bundles); regenerate from source (`make social-card`, `make build`).
- Update docs and decision records in the same change.
- Add a test that fails without the change.
- Never call a failure flaky. Find the root assumption.
- Never store a credential or local password store.
- Build CLI operations strictly on `internal/ops`.
- Do not push to `main`, tag, release, or force-push unless explicitly asked.
- Report: commits, before/after numbers, what you saw, and what is unverified.

## Stop conditions

Ask before:

- deleting or migrating user config/theme schemas;
- rotating, reading, or printing signing keys/secrets;
- changing the CLI contract, theme v1 schema, CSP, or update signature/checksum contract;
- force-pushing, moving a tag, or publishing a release;
- publishing a public web surface (`site/`), legal text, analytics, or consent behavior;
- adding any account/auth flow or local credential store;
- widening CLI capabilities beyond `internal/ops`;
- adding a dependency with an unknown or copyleft license;
- disabling or weakening any gate or check.

## Definition of done

- `make check` (`fmt-check`, `lint`, `frontend-test`, `test`, `perf-check`, `build`, `repo-check`, `product-check`) passes locally and in CI on both Forgejo and GitHub.
- A test fails without the change.
- Docs, ADRs, and generated assets (`assets/social/card.png`) are current.
- Works offline, with keyboard navigation, on narrow (480px) and wide viewports, across all 4 WCAG 2.2 AA themes.
- Cold start `< 250ms`, 500 KB render `< 50ms`, untrusted outbound bytes `0`.
- `README.md` leads with `assets/social/card.png` and accurate quick start, and the developer section below `---` is true.
- CLI commands execute end-to-end through `internal/ops`.
- File-save recovery (atomic write + external-change conflict prompt) is exercised by tests.

## Report format

- Commits, with hashes and subjects.
- What changed and why.
- Before and after numbers for every budget touched (`cold_start_ms`, `render_500kb_ms`, `untrusted_net_bytes`).
- What was verified, and what was not.
- Open risks.
