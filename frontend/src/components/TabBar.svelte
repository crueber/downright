<script lang="ts">
  import { tick } from 'svelte';
  import type { TabDocument } from '../lib/types';

  interface Props {
    tabs: TabDocument[];
    activeTabId: string;
    openTabsOpen: boolean;
    readProgressPct: number;
    onSelectTab: (id: string) => void;
    onCloseTab: (id: string) => void;
    onToggleOpenTabs: () => void;
  }

  let {
    tabs,
    activeTabId,
    openTabsOpen,
    readProgressPct,
    onSelectTab,
    onCloseTab,
    onToggleOpenTabs
  }: Props = $props();

  let stripEl: HTMLElement | undefined = $state();
  let isOverflowing = $state(false);
  let canScrollLeft = $state(false);
  let canScrollRight = $state(false);

  function updateOverflow(): void {
    if (!stripEl) {
      isOverflowing = false;
      canScrollLeft = false;
      canScrollRight = false;
      return;
    }
    const { scrollLeft, clientWidth, scrollWidth } = stripEl;
    isOverflowing = scrollWidth > clientWidth + 2;
    canScrollLeft = scrollLeft > 2;
    canScrollRight = scrollLeft + clientWidth < scrollWidth - 2;
  }

  function handleTabKeydown(ev: KeyboardEvent, tabId: string): void {
    if (ev.key === 'Enter' || ev.key === ' ') {
      ev.preventDefault();
      onSelectTab(tabId);
    }
  }

  function handleWheel(ev: WheelEvent): void {
    if (!stripEl || stripEl.scrollWidth <= stripEl.clientWidth) return;
    if (Math.abs(ev.deltaY) > Math.abs(ev.deltaX)) {
      ev.preventDefault();
      stripEl.scrollLeft += ev.deltaY;
    }
  }

  // Recompute overflow state whenever container resizes or tab labels change
  $effect(() => {
    const el = stripEl;
    const _sig = tabs.map((t) => `${t.id}:${t.title}:${t.dirty ? '1' : '0'}`).join('|');
    void _sig;
    if (!el) return;

    let cancelled = false;
    void tick().then(() => {
      if (!cancelled) updateOverflow();
    });

    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(() => {
        updateOverflow();
      });
      ro.observe(el);
      return () => {
        cancelled = true;
        ro.disconnect();
      };
    }

    return () => {
      cancelled = true;
    };
  });

  // Auto-scroll active tab into view when switching tabs or opening/closing tabs
  $effect(() => {
    const currentId = activeTabId;
    const count = tabs.length;
    void count;
    const el = stripEl;
    if (!el || !currentId) return;

    let cancelled = false;
    void tick().then(() => {
      if (cancelled) return;
      const escaped = typeof CSS !== 'undefined' && typeof CSS.escape === 'function'
        ? CSS.escape(currentId)
        : currentId.replace(/"/g, '\\"');
      const activeEl = el.querySelector<HTMLElement>(`[data-tab-id="${escaped}"]`);
      if (activeEl) {
        activeEl.scrollIntoView({ behavior: 'auto', block: 'nearest', inline: 'nearest' });
      }
      updateOverflow();
    });

    return () => {
      cancelled = true;
    };
  });
</script>

<div class="tabbar" id="tabbar">
  <div
    class="tabbar-scroll-wrap"
    class:has-overflow-left={canScrollLeft}
    class:has-overflow-right={canScrollRight}
  >
    <div
      bind:this={stripEl}
      class="tab-strip"
      role="tablist"
      aria-label="Open documents"
      onscroll={updateOverflow}
      onwheel={handleWheel}
    >
      {#each tabs as tab (tab.id)}
        <div
          class="tab-item"
          class:is-active={tab.id === activeTabId}
          data-tab-id={tab.id}
          role="tab"
          aria-selected={tab.id === activeTabId}
          tabindex="0"
          title={tab.path || tab.title}
          onclick={() => onSelectTab(tab.id)}
          onauxclick={(ev) => {
            if (ev.button === 1 && (tabs.length > 1 || tab.dirty)) {
              ev.preventDefault();
              onCloseTab(tab.id);
            }
          }}
          onkeydown={(ev) => handleTabKeydown(ev, tab.id)}
        >
          {#if tab.dirty}
            <span class="tab-dirty" aria-label="Unsaved changes"></span>
          {/if}
          {#if tab.kind === 'plaintext'}
            <span class="tab-kind-badge" aria-label="Plain text">TXT</span>
          {/if}
          <span class="tab-title">{tab.title}</span>
          {#if tabs.length > 1 || tab.dirty}
            <button
              type="button"
              class="tab-close"
              aria-label={`Close ${tab.title}`}
              onclick={(ev) => {
                ev.stopPropagation();
                onCloseTab(tab.id);
              }}
            >
              &times;
            </button>
          {/if}
        </div>
      {/each}
    </div>
  </div>

  <div class="tabbar-controls">
    <button
      type="button"
      class="tabbar-dropdown-btn"
      class:is-active={openTabsOpen}
      class:is-overflowing={isOverflowing}
      id="btn-open-tabs"
      aria-haspopup="menu"
      aria-expanded={openTabsOpen}
      aria-label={`All open tabs (${tabs.length})`}
      title="All open tabs (⌘⇧[ / ⌘⇧] or Ctrl+Tab to switch)"
      onclick={(ev) => {
        ev.stopPropagation();
        onToggleOpenTabs();
      }}
    >
      <span class="tabbar-count">{tabs.length}</span>
      <svg
        width="12"
        height="12"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2.2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <polyline points="6 9 12 15 18 9" />
      </svg>
    </button>
  </div>

  <div class="read-progress-track" aria-hidden="true">
    <div class="read-progress-fill" style={`width: ${readProgressPct.toFixed(1)}%`}></div>
  </div>
</div>
