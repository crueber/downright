# ADR 0003: Editorial Ink & Paper Design System and Brand Master

- **Status:** Accepted
- **Date:** 2026-12-16
- **Deciders:** Christopher Rueber (`crueber`)

## Context

Downright needs a cohesive visual identity and UI token system that prioritizes long-form reading comfort, crisp Markdown hierarchy, WCAG 2.2 AA accessibility, and zero dependence on external web fonts or CDN assets. Four design explorations were prototyped in `designs/` (`01-editorial-paper`, `02-precision-workbench`, `03-command-glass`, `04-swiss-signal`).

## Decision

1. **Selected Visual Direction — Editorial Ink & Paper (`01-editorial-paper`):**
   - Grounded in warm archival paper and crisp ink contrast for calm, distraction-free reading and writing.
2. **Brand Mark (`assets/brand/icon.svg`):**
   - A warm charcoal (`#1C1B18`) squircle framing an alabaster (`#FAF8F4`) open split folio (source bars on the left, editorial heading and prose on the right) divided by a terracotta (`#C2452B` / `#A3351F`) downward bookmark ribbon chevron, using bold geometric shapes and zero text so it remains legible down to 16×16 px.
   - Brand colors: `#FAF8F4` (Alabaster paper), `#1C1B18` (Editorial ink), `#8C3B2B` / `#C2452B` (Terracotta accent).
   - Clear space: minimum `6%` outer padding around the squircle (`64 px` on a `1024×1024` canvas); never stretched or redrawn manually per size (all app icons, favicons, and `assets/social/card.png` derive from `icon.svg`).
3. **Typography:**
   - **Prose (default Serif):** `"Iowan Old Style", "Charter", Georgia, serif` (toggleable to UI Sans via `data-prose="sans"`).
   - **UI Chrome (Sans):** `-apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif`.
   - **Code & Technical (Mono):** `ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace`.
   - System font stacks only; zero remote font requests.
4. **Four Built-in WCAG 2.2 AA Themes (CSS Custom Properties):**
   - `alabaster` (default): `#FAF8F4` bg, `#1C1B18` text, `#59564E` muted, `#8C3B2B` accent.
   - `charcoal`: `#18181B` bg, `#EBEAE4` text, `#A5A39B` muted, `#E07A5F` accent.
   - `sepia`: `#F4ECD8` bg, `#2D241C` text, `#655544` muted, `#8B4513` accent.
   - `high-contrast`: `#FFFFFF` bg, `#000000` text, `#2E3440` muted, `#1D4ED8` accent.
   - All UI and syntax tokens (`--dr-*`, `--tok-*`) are defined centrally and shared across viewer, CodeMirror 6 editor, callouts, and modals.

## Consequences

- **Positive:** Guaranteed offline typography, instant theme switching via `data-theme` attributes, WCAG 2.2 AA compliance across all built-in palettes, and a single source of truth for brand assets.
- **Constraint:** No ad-hoc colors or inline un-tokenized styles in Svelte components; custom user themes (`v1` JSON) map strictly onto `--dr-*` and `--tok-*` tokens.
