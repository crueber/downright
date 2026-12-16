<script lang="ts">
  import { tick } from 'svelte';
  import type { TabDocument } from '../lib/types';

  interface Props {
    open: boolean;
    tabs: TabDocument[];
    activeTabId: string;
    onSelectTab: (id: string) => void;
    onCloseTab: (id: string) => void;
    onClose: () => void;
  }

  let { open, tabs, activeTabId, onSelectTab, onCloseTab, onClose }: Props = $props();

  let popoverEl: HTMLDivElement | undefined = $state();
  let filterEl: HTMLInputElement | undefined = $state();
  let query = $state('');

  const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent);
  const shortcutHint = isMac ? '⌘⇧[ / ]' : 'Ctrl+Tab';

  const indexedTabs = $derived(tabs.map((tab, idx) => ({ tab, tabNumber: idx + 1 })));
  const showFilter = $derived(tabs.length >= 5);

  const filteredTabs = $derived.by(() => {
    const q = query.trim().toLowerCase();
    if (!q) return indexedTabs;
    return indexedTabs.filter(
      ({ tab }) =>
        tab.title.toLowerCase().includes(q) || (tab.path && tab.path.toLowerCase().includes(q))
    );
  });

  function formatParentDir(filePath: string): string {
    if (!filePath) return '';
    const normalized = filePath.replace(/\\/g, '/');
    const idx = normalized.lastIndexOf('/');
    if (idx <= 0) return '';
    const dir = normalized.slice(0, idx);
    const segments = dir.split('/').filter(Boolean);
    if (segments.length <= 2) return dir;
    return `…/${segments.slice(-2).join('/')}`;
  }

  $effect(() => {
    if (!open) return;
    query = '';

    void tick().then(() => {
      if (showFilter && filterEl) {
        filterEl.focus();
      } else {
        const activeBtn = popoverEl?.querySelector<HTMLButtonElement>('.open-tab-select-btn.is-active');
        const firstBtn = popoverEl?.querySelector<HTMLButtonElement>('.open-tab-select-btn');
        (activeBtn ?? firstBtn)?.focus();
      }
    });

    const handleDocClick = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (popoverEl && target && !popoverEl.contains(target)) {
        const trigger = document.getElementById('btn-open-tabs');
        if (trigger && (target === trigger || trigger.contains(target))) return;
        onClose();
      }
    };
    document.addEventListener('click', handleDocClick);
    return () => document.removeEventListener('click', handleDocClick);
  });

  function handleKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'Escape') {
      ev.stopPropagation();
      onClose();
      return;
    }

    if (ev.key === 'Enter' && document.activeElement === filterEl && filteredTabs.length > 0) {
      ev.preventDefault();
      onSelectTab(filteredTabs[0].tab.id);
      onClose();
      return;
    }

    if (!popoverEl || (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp')) return;
    const items = Array.from(popoverEl.querySelectorAll<HTMLButtonElement>('.open-tab-select-btn'));
    if (items.length === 0) return;

    ev.preventDefault();
    const curIdx = items.indexOf(document.activeElement as HTMLButtonElement);
    if (document.activeElement === filterEl) {
      if (ev.key === 'ArrowDown') {
        items[0]?.focus();
      } else {
        items[items.length - 1]?.focus();
      }
      return;
    }
    if (ev.key === 'ArrowUp' && curIdx === 0 && showFilter && filterEl) {
      filterEl.focus();
      return;
    }
    const delta = ev.key === 'ArrowDown' ? 1 : -1;
    const nextIdx = curIdx === -1 ? 0 : (curIdx + delta + items.length) % items.length;
    items[nextIdx]?.focus();
  }
</script>

<div
  bind:this={popoverEl}
  class="open-tabs-popover"
  class:is-open={open}
  id="open-tabs-popover"
  role="menu"
  aria-label="All open tabs"
  tabindex="-1"
  onkeydown={handleKeydown}
>
  <div class="recent-popover-header">
    <span class="popover-title">Open Tabs ({tabs.length})</span>
    <span class="open-tabs-shortcut-hint">{shortcutHint}</span>
  </div>

  {#if showFilter}
    <div class="tabs-filter-wrap">
      <input
        bind:this={filterEl}
        bind:value={query}
        type="search"
        class="tabs-filter-input"
        id="open-tabs-filter"
        placeholder="Filter open tabs…"
        aria-label="Filter open tabs"
      />
    </div>
  {/if}

  {#if filteredTabs.length === 0}
    <div class="recent-empty" id="open-tabs-empty">
      No open tabs match “{query.trim()}”.
    </div>
  {:else}
    <ul class="recent-list">
      {#each filteredTabs as { tab, tabNumber } (tab.id)}
        {@const isActive = tab.id === activeTabId}
        {@const parentDir = formatParentDir(tab.path)}
        <li class="recent-row open-tab-row" class:is-active={isActive}>
          <button
            type="button"
            class="recent-open-btn open-tab-select-btn"
            class:is-active={isActive}
            role="menuitem"
            title={tab.path || tab.title}
            onclick={() => {
              onSelectTab(tab.id);
              onClose();
            }}
          >
            <span class="recent-index" aria-hidden="true">{tabNumber}</span>
            <span class="recent-meta">
              <span class="recent-title-line">
                {#if tab.dirty}
                  <span class="tab-dirty" aria-label="Unsaved changes"></span>
                {/if}
                <span class="recent-title">{tab.title}</span>
                {#if isActive}
                  <span class="open-tab-check" aria-hidden="true">&#10003;</span>
                {/if}
                {#if tab.kind === 'plaintext'}
                  <span class="recent-open-pill">Plain Text</span>
                {/if}
              </span>
              {#if parentDir}
                <span class="recent-path">{parentDir}</span>
              {/if}
            </span>
          </button>
          {#if tabs.length > 1 || tab.dirty}
            <button
              type="button"
              class="recent-remove-btn open-tab-close-btn"
              aria-label={`Close ${tab.title}`}
              title={`Close ${tab.title}`}
              onclick={(ev) => {
                ev.stopPropagation();
                onCloseTab(tab.id);
              }}
            >
              &times;
            </button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>
