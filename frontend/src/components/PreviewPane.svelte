<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { applyAnchorLineShift } from '../lib/anchorShift';
  import { clearDomHighlights, highlightDomMatches } from '../lib/previewEngine';
  import { attachAcceleratedWheel, type AcceleratedWheelHandle } from '../lib/scrollAcceleration';
  import type { LightboxImage, RenderResult } from '../lib/types';

  interface Props {
    tabId: string;
    renderResult: RenderResult | null;
    mathEnabled: boolean;
    mermaidEnabled: boolean;
    themeVersion: string;
    isDark: boolean;
    scrollAcceleration?: boolean;
    flexStyle?: string;
    onActiveHeadingChange: (headingId: string) => void;
    onScroll?: (info: { scrollTop: number; maxScroll: number; topLine: number }) => void;
    onOpenExternalUrl: (url: string) => void;
    onOpenImage?: (images: LightboxImage[], index: number) => void;
  }

  let {
    tabId,
    renderResult,
    mathEnabled,
    mermaidEnabled,
    themeVersion,
    isDark,
    scrollAcceleration = true,
    flexStyle = '',
    onActiveHeadingChange,
    onScroll,
    onOpenExternalUrl,
    onOpenImage
  }: Props = $props();

  let paneEl: HTMLElement | undefined = $state();
  let proseEl: HTMLElement | undefined = $state();

  let lastRenderedTabId = '';
  let lastRenderObj: RenderResult | null = null;
  let lastThemeVersion = '';
  let lastActiveHeadingId = '';
  let cachedHeadings: HTMLElement[] = [];
  let cachedAnchors: Array<{ el: HTMLElement; line: number; endLine?: number }> = [];
  let scrollRafId: number | null = null;
  let isPointerInteracting = false;
  let suppressScrollUntilRaf = 0;
  let hydrationSeq = 0;
  let wheelHandle: AcceleratedWheelHandle | null = null;

  function htmlToElement(html: string): Element | null {
    const tpl = document.createElement('template');
    tpl.innerHTML = html.trim();
    return tpl.content.firstElementChild;
  }

  function chunksToHtml(result: RenderResult): string {
    if (result.chunks?.length) {
      return result.chunks.map((c) => (typeof c === 'string' ? c : c.html)).join('\n');
    }
    return result.html;
  }

  function locateBlockAtIndex(flatIndex: number): { chunk: Element; block: Element | null } | null {
    if (!proseEl) return null;
    let remaining = flatIndex;
    const chunks = Array.from(proseEl.children);
    for (const chunk of chunks) {
      const count = chunk.children.length;
      if (remaining < count) {
        return { chunk, block: chunk.children[remaining] ?? null };
      }
      remaining -= count;
    }
    const lastChunk = chunks[chunks.length - 1];
    return lastChunk ? { chunk: lastChunk, block: null } : null;
  }

  function applyDomPatches(result: RenderResult, isTabSwitch: boolean): boolean {
    if (!proseEl) return false;

    const isIncremental = Boolean(result.incremental);
    const useFull =
      isTabSwitch ||
      result.fullReplace ||
      (!isIncremental && !result.patches) ||
      proseEl.children.length === 0;
    if (useFull) {
      const tpl = document.createElement('template');
      tpl.innerHTML = chunksToHtml(result);
      proseEl.replaceChildren(tpl.content);
      return true;
    }

    const patches = result.patches ?? [];
    if (patches.length === 0) {
      applyAnchorShift(result);
      return false;
    }

    // Detect Go block-level patches (patch.block or op === 'remove') vs chunk-level patches
    const isBlockLevel = patches.some((p) => p.block !== undefined || p.op === 'remove');
    if (isBlockLevel) {
      let needsFullCacheRefresh = cachedAnchors.length === 0;
      for (const patch of patches) {
        if (patch.op === 'remove' || patch.op === 'delete') {
          needsFullCacheRefresh = true;
          const hit = locateBlockAtIndex(patch.index);
          if (hit?.block) {
            hit.chunk.removeChild(hit.block);
            if (hit.chunk.children.length === 0 && hit.chunk.parentElement === proseEl) {
              proseEl.removeChild(hit.chunk);
            }
          }
          continue;
        }

        const blockHtml = patch.block?.html ?? patch.html ?? '';
        const newEl = htmlToElement(blockHtml);
        if (!newEl) {
          needsFullCacheRefresh = true;
          continue;
        }

        if (patch.op === 'insert') {
          needsFullCacheRefresh = true;
          const hit = locateBlockAtIndex(patch.index);
          if (hit) {
            hit.chunk.insertBefore(newEl, hit.block);
          } else {
            const sec = document.createElement('section');
            sec.className = 'dr-chunk';
            sec.dataset.chunkIndex = String(proseEl.children.length);
            sec.appendChild(newEl);
            proseEl.appendChild(sec);
          }
        } else {
          const hit = locateBlockAtIndex(patch.index);
          if (hit?.block) {
            const oldEl = hit.block;
            const isHeadingTag = (el: Element): boolean =>
              /^H[1-6]$/.test(el.tagName) ||
              Boolean(el.querySelector('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]'));
            if (isHeadingTag(oldEl) || isHeadingTag(newEl)) {
              needsFullCacheRefresh = true;
            }
            hit.chunk.replaceChild(newEl, oldEl);
            if (!needsFullCacheRefresh && cachedAnchors[patch.index]) {
              const newElData = (newEl as HTMLElement).dataset;
              cachedAnchors[patch.index] = {
                el: newEl as HTMLElement,
                line: patch.block?.startLine ?? (Number(newElData.lineStart) || 1),
                endLine: newElData.lineEnd ? Number(newElData.lineEnd) : undefined
              };
            } else {
              needsFullCacheRefresh = true;
            }
          } else if (hit) {
            needsFullCacheRefresh = true;
            hit.chunk.appendChild(newEl);
          }
        }
      }
      if (!needsFullCacheRefresh) {
        applyAnchorShift(result);
      }
      return needsFullCacheRefresh;
    }

    // Chunk-level patches
    const deletes = patches.filter((p) => p.op === 'delete' || p.op === 'remove').sort((a, b) => b.index - a.index);
    for (const del of deletes) {
      const target: Element | null =
        (del.id ? proseEl.querySelector(`#${CSS.escape(del.id)}`) : null) ??
        proseEl.children[del.index] ?? null;
      if (target && target.parentElement === proseEl) {
        proseEl.removeChild(target);
      }
    }

    const updates = patches.filter((p) => p.op !== 'delete' && p.op !== 'remove').sort((a, b) => a.index - b.index);
    for (const patch of updates) {
      const newEl = htmlToElement(patch.html ?? '');
      if (!newEl) continue;

      if (patch.op === 'insert') {
        const refNode = proseEl.children[patch.index] ?? null;
        proseEl.insertBefore(newEl, refNode);
      } else {
        const existing: Element | null =
          (patch.id ? proseEl.querySelector(`#${CSS.escape(patch.id)}`) : null) ??
          proseEl.children[patch.index] ?? null;
        if (existing && existing.parentElement === proseEl) {
          proseEl.replaceChild(newEl, existing);
        } else {
          const refNode = proseEl.children[patch.index] ?? null;
          proseEl.insertBefore(newEl, refNode);
        }
      }
    }
    return true;
  }

  function applyAnchorShift(result: RenderResult): void {
    applyAnchorLineShift(cachedAnchors, result, (item) => {
      item.el.dataset.lineStart = String(item.line);
      if (item.endLine !== undefined) {
        item.el.dataset.lineEnd = String(item.endLine);
      }
    });
  }

  async function hydrateExtensions(forceMermaidRerender = false): Promise<void> {
    if (!proseEl) return;
    const seq = ++hydrationSeq;

    if (mathEnabled && proseEl.querySelector('.dr-math-inline:not([data-katex-rendered]), .dr-math-block:not([data-katex-rendered])')) {
      const { renderMathElements } = await import('../lib/math');
      if (seq !== hydrationSeq || !proseEl) return;
      renderMathElements(proseEl);
    }

    const mermaidSelector = forceMermaidRerender
      ? '.dr-mermaid-pending, .dr-mermaid-rendered'
      : '.dr-mermaid-pending';
    if (mermaidEnabled && proseEl.querySelector(mermaidSelector)) {
      const { renderMermaidElements } = await import('../lib/diagrams');
      if (seq !== hydrationSeq || !proseEl) return;
      await renderMermaidElements(proseEl, isDark, forceMermaidRerender);
    }
  }

  function deriveImageLabel(img: HTMLImageElement): string {
    const alt = img.getAttribute('alt')?.trim();
    if (alt) return alt;
    const title = img.getAttribute('title')?.trim();
    if (title) return title;
    const rawSrc = img.currentSrc || img.getAttribute('src') || '';
    if (!rawSrc || rawSrc.startsWith('data:')) return 'image';
    try {
      const url = new URL(rawSrc, 'http://downright.local');
      let name = '';
      if (url.pathname === '/__downright_asset__') {
        const relPath = url.searchParams.get('path') || '';
        name = relPath.replace(/\\/g, '/').split('/').filter(Boolean).pop() || '';
      } else {
        name = url.pathname.split('/').filter(Boolean).pop() || '';
      }
      return decodeURIComponent(name) || 'image';
    } catch {
      return 'image';
    }
  }

  function decoratePreviewImages(): void {
    if (!proseEl) return;
    for (const img of Array.from(proseEl.querySelectorAll<HTMLImageElement>('img'))) {
      if (img.closest('a')) continue;
      if (!(img.getAttribute('src') || '').trim()) continue;
      img.setAttribute('role', 'button');
      img.setAttribute('tabindex', '0');
      img.setAttribute('aria-haspopup', 'dialog');
      img.dataset.downrightLightbox = 'true';
      if (!img.getAttribute('aria-label')?.trim()) {
        img.setAttribute('aria-label', `Open image preview: ${deriveImageLabel(img)}`);
      }
    }
  }

  function refreshDomCaches(): void {
    if (!proseEl) {
      cachedHeadings = [];
      cachedAnchors = [];
      return;
    }
    cachedHeadings = Array.from(
      proseEl.querySelectorAll<HTMLElement>('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]')
    );
    const blockAnchors = Array.from(
      proseEl.querySelectorAll<HTMLElement>(':scope > .dr-chunk > [data-line-start]')
    );
    const rawAnchors =
      blockAnchors.length > 0
        ? blockAnchors
        : Array.from(proseEl.querySelectorAll<HTMLElement>('[data-line-start]:not(.dr-chunk)'));
    cachedAnchors = rawAnchors.map((el) => ({
      el,
      line: Number(el.dataset.lineStart) || 1,
      endLine: el.dataset.lineEnd ? Number(el.dataset.lineEnd) : undefined
    }));
  }

  function findLastIndexBeforeY<T>(
    items: T[],
    getRelTop: (item: T) => number,
    thresholdY: number
  ): number {
    let lo = 0;
    let hi = items.length - 1;
    let best = -1;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (getRelTop(items[mid]) <= thresholdY) {
        best = mid;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    return best;
  }

  function setProgrammaticScrollTop(nextTop: number): void {
    if (!paneEl || isPointerInteracting) return;
    wheelHandle?.cancelGlide();
    const maxScroll = Math.max(0, paneEl.scrollHeight - paneEl.clientHeight);
    const clamped = Math.max(0, Math.min(maxScroll, nextTop));
    if (Math.abs(paneEl.scrollTop - clamped) < 0.5) return;
    suppressScrollUntilRaf++;
    paneEl.scrollTop = clamped;
    requestAnimationFrame(() => {
      suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
    });
  }

  export function resetScrollTop(): void {
    wheelHandle?.reset();
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId);
      scrollRafId = null;
    }
    lastActiveHeadingId = '';
    suppressScrollUntilRaf++;
    if (paneEl) {
      paneEl.scrollTop = 0;
    }
    requestAnimationFrame(() => {
      if (paneEl) {
        paneEl.scrollTop = 0;
      }
      requestAnimationFrame(() => {
        suppressScrollUntilRaf = Math.max(0, suppressScrollUntilRaf - 1);
      });
    });
  }

  function flushScrollMetrics(notifyParent: boolean): void {
    if (!paneEl || !proseEl) return;
    const paneTop = paneEl.getBoundingClientRect().top;

    if (cachedHeadings.length > 0) {
      const idx = findLastIndexBeforeY(
        cachedHeadings,
        (h) => h.getBoundingClientRect().top - paneTop,
        52
      );
      const activeId = idx >= 0 ? cachedHeadings[idx].id : cachedHeadings[0].id;
      if (activeId && activeId !== lastActiveHeadingId) {
        lastActiveHeadingId = activeId;
        onActiveHeadingChange(activeId);
      }
    }

    let topLine = 1;
    if (cachedAnchors.length > 0) {
      const idx = findLastIndexBeforeY(
        cachedAnchors,
        (a) => a.el.getBoundingClientRect().top - paneTop,
        28
      );
      topLine = idx >= 0 ? cachedAnchors[idx].line : cachedAnchors[0].line;
    }

    if (notifyParent) {
      const maxScroll = Math.max(0, paneEl.scrollHeight - paneEl.clientHeight);
      onScroll?.({ scrollTop: paneEl.scrollTop, maxScroll, topLine });
    }
  }

  // Immediately reset scroll position whenever active tab changes
  $effect(() => {
    const nextTab = tabId;
    if (!paneEl || !nextTab || nextTab === lastRenderedTabId) return;
    resetScrollTop();
  });

  // Imperatively patch DOM when renderResult or tabId changes
  $effect(() => {
    const currentTab = tabId;
    const result = renderResult;
    if (!proseEl || !result) return;
    if (result === lastRenderObj && currentTab === lastRenderedTabId) return;

    const isTabSwitch = currentTab !== lastRenderedTabId;
    lastRenderedTabId = currentTab;
    lastRenderObj = result;

    if (isTabSwitch) {
      resetScrollTop();
    }

    const needsCacheRefresh = applyDomPatches(result, isTabSwitch);
    if (needsCacheRefresh) {
      refreshDomCaches();
      if (!isTabSwitch && result.incremental && result.lineShiftDelta) {
        applyAnchorShift(result);
      }
    }
    decoratePreviewImages();
    if (isTabSwitch && paneEl) {
      paneEl.scrollTop = 0;
    }
    flushScrollMetrics(false);
    void hydrateExtensions(false);
  });

  // Re-render Mermaid SVGs when theme changes (without re-parsing Markdown)
  $effect(() => {
    const nextThemeVer = themeVersion;
    if (!proseEl) return;
    if (!lastThemeVersion) {
      lastThemeVersion = nextThemeVer;
      return;
    }
    if (nextThemeVer !== lastThemeVersion) {
      lastThemeVersion = nextThemeVer;
      if (mermaidEnabled && proseEl.querySelector('.dr-mermaid-pending, .dr-mermaid-rendered')) {
        void hydrateExtensions(true);
      }
    }
  });

  $effect(() => {
    void scrollAcceleration;
    wheelHandle?.reset();
  });

  function handlePointerDown(): void {
    isPointerInteracting = true;
    wheelHandle?.reset();
  }

  function handleWindowPointerEnd(): void {
    isPointerInteracting = false;
  }

  onMount(() => {
    if (paneEl) {
      wheelHandle = attachAcceleratedWheel(paneEl, {
        isEnabled: () => scrollAcceleration,
        isPointerInteracting: () => isPointerInteracting
      });
    }
    window.addEventListener('pointerup', handleWindowPointerEnd);
    window.addEventListener('pointercancel', handleWindowPointerEnd);
  });

  onDestroy(() => {
    wheelHandle?.destroy();
    wheelHandle = null;
    if (scrollRafId !== null) {
      cancelAnimationFrame(scrollRafId);
      scrollRafId = null;
    }
    window.removeEventListener('pointerup', handleWindowPointerEnd);
    window.removeEventListener('pointercancel', handleWindowPointerEnd);
  });

  function handleScroll(): void {
    if (suppressScrollUntilRaf > 0) return;
    if (scrollRafId !== null) return;
    scrollRafId = requestAnimationFrame(() => {
      scrollRafId = null;
      flushScrollMetrics(true);
    });
  }

  function openLightboxForImage(img: HTMLImageElement): boolean {
    if (!proseEl || !proseEl.contains(img) || img.closest('a')) {
      return false;
    }
    const clickedSrc = img.currentSrc || img.getAttribute('src') || '';
    if (!clickedSrc || (img.complete && img.naturalWidth === 0)) {
      return false;
    }
    const allImgs = Array.from(proseEl.querySelectorAll<HTMLImageElement>('img')).filter((el) => {
      if (el.closest('a')) return false;
      const s = el.currentSrc || el.getAttribute('src') || '';
      if (!s) return false;
      if (el.complete && el.naturalWidth === 0) return false;
      return true;
    });
    const clickedIdx = allImgs.indexOf(img);
    if (clickedIdx === -1) return false;
    const gallery: LightboxImage[] = allImgs.map((el) => ({
      src: el.currentSrc || el.getAttribute('src') || '',
      alt: el.getAttribute('alt') || '',
      title: el.getAttribute('title') || '',
      naturalWidth: el.naturalWidth || 0,
      naturalHeight: el.naturalHeight || 0
    }));
    onOpenImage?.(gallery, clickedIdx);
    return true;
  }

  function handleClick(ev: MouseEvent): void {
    const target = ev.target as HTMLElement | null;
    const link = target?.closest('a');
    if (link) {
      const href = link.getAttribute('href') || '';
      if (href.startsWith('#')) {
        const id = href.slice(1);
        const dest = proseEl?.querySelector<HTMLElement>(`#${CSS.escape(id)}`) ?? document.getElementById(id);
        if (dest) {
          ev.preventDefault();
          dest.scrollIntoView({ behavior: 'smooth', block: 'start' });
        }
        return;
      }

      ev.preventDefault();
      if (href && href !== '#blocked-unsafe-scheme') {
        onOpenExternalUrl(href);
      }
      return;
    }

    const img = target?.closest('img');
    if (img && proseEl?.contains(img) && openLightboxForImage(img)) {
      ev.preventDefault();
    }
  }

  function handlePreviewKeydown(ev: KeyboardEvent): void {
    if (ev.defaultPrevented || ev.repeat || ev.altKey || ev.ctrlKey || ev.metaKey) return;
    if (ev.key !== 'Enter' && ev.key !== ' ' && ev.key !== 'Spacebar') return;
    const target = ev.target;
    if (!(target instanceof HTMLImageElement)) return;
    if (target.dataset.downrightLightbox !== 'true') return;
    if (openLightboxForImage(target)) {
      ev.preventDefault();
    }
  }

  export function scrollToHeading(id: string): void {
    wheelHandle?.cancelGlide();
    const dest = proseEl?.querySelector<HTMLElement>(`#${CSS.escape(id)}`) ?? document.getElementById(id);
    dest?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  function measureLineOffset(targetLine: number): { relTop: number; absTop: number } | null {
    if (!paneEl || !proseEl || cachedAnchors.length === 0) return null;
    let lo = 0;
    let hi = cachedAnchors.length - 1;
    let prevIdx = 0;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (cachedAnchors[mid].line <= targetLine) {
        prevIdx = mid;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    const nextIdx = Math.min(cachedAnchors.length - 1, prevIdx + 1);
    const prevA = cachedAnchors[prevIdx];
    const nextA = cachedAnchors[nextIdx];

    const paneTop = paneEl.getBoundingClientRect().top;
    const rel1 = prevA.el.getBoundingClientRect().top - paneTop;
    const rel2 = nextA.el.getBoundingClientRect().top - paneTop;
    const rawFrac = nextA.line > prevA.line ? (targetLine - prevA.line) / (nextA.line - prevA.line) : 0;
    const frac = Math.max(0, Math.min(1, rawFrac));
    const relTop = rel1 + frac * (rel2 - rel1);
    return { relTop, absTop: paneEl.scrollTop + relTop };
  }

  export function scrollToLine(targetLine: number): void {
    if (!paneEl || !proseEl) return;
    if (cachedAnchors.length < 2) {
      const maxScroll = Math.max(0, paneEl.scrollHeight - paneEl.clientHeight);
      setProgrammaticScrollTop(maxScroll * Math.min(1, Math.max(0, (targetLine - 1) / 100)));
      return;
    }
    const m = measureLineOffset(targetLine);
    if (m) {
      setProgrammaticScrollTop(m.absTop - 24);
    }
  }

  export function revealLine(targetLine: number, viewportRatio = 0.35): void {
    if (!paneEl || !proseEl || isPointerInteracting) return;
    const m = measureLineOffset(targetLine);
    if (!m) return;
    const ratio = Math.max(0.15, Math.min(0.80, viewportRatio));
    const desiredY = ratio * paneEl.clientHeight;
    const targetScrollTop = m.absTop - desiredY;
    if (
      m.relTop >= 36 &&
      m.relTop <= paneEl.clientHeight - 72 &&
      Math.abs(targetScrollTop - paneEl.scrollTop) < 96
    ) {
      return;
    }
    setProgrammaticScrollTop(targetScrollTop);
  }

  export function getTopLine(): number {
    if (!paneEl || cachedAnchors.length === 0) return 1;
    const paneTop = paneEl.getBoundingClientRect().top;
    const idx = findLastIndexBeforeY(
      cachedAnchors,
      (a) => a.el.getBoundingClientRect().top - paneTop,
      28
    );
    return idx >= 0 ? cachedAnchors[idx].line : cachedAnchors[0].line;
  }

  export function scrollToRatio(ratio: number): void {
    if (!paneEl) return;
    const maxScroll = Math.max(0, paneEl.scrollHeight - paneEl.clientHeight);
    setProgrammaticScrollTop(ratio * maxScroll);
  }

  export function getScrollInfo(): { scrollTop: number; maxScroll: number } {
    if (!paneEl) return { scrollTop: 0, maxScroll: 0 };
    return {
      scrollTop: paneEl.scrollTop,
      maxScroll: Math.max(0, paneEl.scrollHeight - paneEl.clientHeight)
    };
  }

  export function applyFindHighlights(query: string, activeIdx: number): number {
    return highlightDomMatches(proseEl ?? null, query, activeIdx);
  }

  export function clearFindHighlights(): void {
    clearDomHighlights(proseEl ?? null);
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<section
  bind:this={paneEl}
  class="preview-pane"
  id="preview-pane"
  aria-label="Rendered document"
  style={flexStyle}
  onpointerdown={handlePointerDown}
  onscroll={handleScroll}
  onclick={handleClick}
  onkeydown={handlePreviewKeydown}
>
  <article bind:this={proseEl} class="dr-prose" id="preview-prose"></article>
</section>
