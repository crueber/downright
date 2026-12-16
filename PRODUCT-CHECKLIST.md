# Product checklist

What a shipped web surface must have. Applied to the Downright GitHub Pages marketing site (`site/`) and repository surface (`README.md`).

- Check an item against the production surface (`https://crueber.github.io/downright/`), not only the local build.
- Mark an item `N/A` with a written reason. An unchecked required item is a release blocker before declaring live production verification complete.
- Legal text, the consent position, and the analytics choice are owner decisions (`@crueber`).
- Re-run the list for a new page, form, script, or dependency, not only at launch.

## Answers

| Question | Answer |
|---|---|
| Public origin | `https://crueber.github.io/downright/` |
| Product in one sentence | Pure-Go + Wails v3 offline desktop Markdown viewer, editor, and split-view workspace for macOS, Linux, and Windows. |
| Primary call to action | Download Latest Release (`https://github.com/crueber/downright/releases/latest`) |
| Collects personal data, accounts or payments | No — static GitHub Pages marketing site with zero forms, accounts, cookies, localStorage writes, analytics, or payments. |
| OIDC issuer(s); Passage is the reference | `N/A` — offline desktop app and static documentation site have no accounts or identity store. |
| Agent surfaces: API / MCP / CLI | Local CLI (`cmd/downright` over `internal/ops`); MCP & HTTP API are intentionally `N/A` (see [docs/DECISIONS/0002-agent-surfaces.md](docs/DECISIONS/0002-agent-surfaces.md)). |
| Privacy policy URL | none (`N/A — zero collection`) |
| Terms URL | none (`N/A — no accounts, payments, or acceptable-use rules; MIT License`) |
| Owner who approves legal text (when published) | Christopher Rueber (`@crueber`) |
| Legal contact address (when published) | GitHub repository / `@crueber` (`N/A` while no privacy/terms pages are required) |
| Analytics provider and property | none (`N/A — zero analytics`) |
| Consent regime (EEA/UK, US state, other) | none; essential only (zero cookies or client storage) |
| Cookie inventory owner | Christopher Rueber (`@crueber`) — zero cookies set or read |
| Spam protection in use | `N/A — zero public forms or submission endpoints` |
| Oldest supported browser and screen | Evergreen Chromium, Firefox, Safari (plus WKWebView / WebKit2GTK 4.1 / WebView2 in desktop app); `320 px` minimum viewport width |
| Budgets: LCP / INP / CLS | `2.5 s` / `200 ms` / `0.1` |
| Accessibility target | WCAG 2.2 AA |

## Legal and trust

1. [x] **Privacy policy.** `N/A — no collection.` Static GitHub Pages site collects no personal data, has no accounts, takes no payments, runs no analytics, sets no cookies, and embeds no third-party scripts or frames.
2. [x] **Terms & conditions.** `N/A — no accounts, payments, or acceptable-use rules.` Software and documentation are licensed under the [MIT License](LICENSE).
3. [x] **Cookie consent banner.** `N/A — essential only (zero cookies, zero localStorage writes, zero non-essential scripts).` Theme preview buttons mutate only in-memory DOM state (`data-theme`).
4. [x] **Analytics setup.** `N/A — no analytics provider or telemetry tags.`

## Security

5. [x] **Remove frontend secrets.** `site/` contains only static HTML, CSS, SVG/PNG media, and `site.js` for screenshot tab switching and theme previews. Zero keys, tokens, `.env` files, or secrets exist anywhere in `site/` or `frontend/dist/`.
6. [x] **Enforce HTTPS.** Verified `http://crueber.github.io/downright/` returns `301 Moved Permanently` -> `https://crueber.github.io/downright/`, `https://crueber.github.io/downright/` returns HTTP/2 `200`, and GitHub Pages API reports `"https_enforced": true`.

## Discoverability

7. [x] **Meta titles and descriptions.** `site/index.html` sets `<title>` (52 chars `<= 60`), `<meta name="description">` (141 chars `<= 160`), canonical URL `https://crueber.github.io/downright/`, and Open Graph + Twitter tags. `site/404.html` sets `<meta name="robots" content="noindex">`.
8. [x] **Social preview image.** Canonical vector icon master `assets/brand/icon.svg` and social card `assets/social/card.svg` -> `assets/social/card.png` (`1200×630`, `44,072 bytes` < `300 KB`), mirrored to `site/img/og.png` by `scripts/social-card.sh`.
9. [x] **Sitemap & robots.** `site/robots.txt` allows crawling and points to `https://crueber.github.io/downright/sitemap.xml`; `site/sitemap.xml` lists `https://crueber.github.io/downright/`, gated by `scripts/site-check.sh`.

## Compatibility & reachability

10. [x] **Mobile responsiveness.** Tested layout rules down to `320 px` (`clamp()` headings, responsive grids, mobile navigation behavior, zero horizontal overflow).
11. [x] **Zero external CDNs.** Verified by `scripts/site-check.sh` and Obscura `--dump assets`: system font stacks only, zero off-origin scripts, stylesheets, fonts, or images.
12. [x] **Accessible markup & contrast.** Single `<h1>` per page, skip link `#main`, keyboard arrow navigation on screenshot tabs (`role="tablist"`), `:focus-visible` indicators, non-empty `alt` text on all images, and WCAG 2.2 AA contrast across all 4 themes.
13. [ ] **Live Lighthouse & Core Web Vitals.** Run 3x production mobile Lighthouse / CWV checks against `https://crueber.github.io/downright/` (`lighthouse` CLI not installed locally; total site payload measured at `569,037 bytes` across 12 files and live Obscura inspection confirmed zero external scripts/assets and zero broken images).
14. [x] **Semantic landmarks & forms.** Clean `<header>`, `<nav>`, `<main id="main">`, `<section>`, `<footer>` landmarks; zero forms (`N/A` form validation/spam).
15. [x] **App metadata & icons.** `site/favicon.svg`, `site/site.webmanifest`, and `README.md` reference locked Split Folio Ribbon icon assets cleanly.
16. [x] **Custom 404 route.** Verified live `https://crueber.github.io/downright/nonexistent` returns HTTP/2 `404` serving `site/404.html`.
17. [x] **Production link & asset crawl.** Crawled all live links and assets on `https://crueber.github.io/downright/` plus `https://github.com/crueber/downright/releases/latest` (`302` -> `v0.1.0` -> `200`): all pages, assets, and repository links returned HTTP `200`, with zero external CDNs (`obscura --dump assets`), `overflowX: 0`, and zero broken images.
18. [x] **Weight budget.** Entire `site/` tree enforced under `1.5 MiB` (`1572864` bytes) by `scripts/site-check.sh`.
19. [x] **Canonical desktop screenshots.** `site/img/shot-split-light.png`, `site/img/shot-read-light.png`, `site/img/shot-focus-light.png`, and `site/img/shot-split-dark.png` captured cleanly via Obscura from built `frontend/dist` and shared by both `site/` and `README.md`.
20. [x] **Single operation layer parity.** Local CLI (`cmd/downright`) calls `internal/ops` identically to the desktop app; static `site/` carries no backend state.

## Launch gate

- Static `site/`, `scripts/site-check.sh`, `scripts/check-product.sh`, `assets/brand/icon.svg`, `assets/social/card.png`, and `README.md` verified locally (`make check`) and in GitHub Actions (`ci`, `release`, `Deploy GitHub Pages`).
- Live checks verified on `https://crueber.github.io/downright/` (`6`, `16`, `17`) and `https://github.com/crueber/downright/releases/tag/v0.1.0` (15 assets + `SHA256SUMS`); item `13` (3x mobile Lighthouse) remains open until run from an environment with `lighthouse`.
