<script lang="ts">
  import { tick } from 'svelte';
  import { focusAdjacentFrom, focusElementById } from '../lib/focusTrap';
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

  const TRIGGER_ID = 'btn-open-tabs';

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
      if (!open) return;
      if (showFilter && filterEl) {
        filterEl.focus({ preventScroll: true });
      } else {
        const activeBtn = popoverEl?.querySelector<HTMLButtonElement>('.open-tab-select-btn.is-active');
        const firstBtn = popoverEl?.querySelector<HTMLButtonElement>('.open-tab-select-btn');
        (activeBtn ?? firstBtn ?? popoverEl)?.focus({ preventScroll: true });
      }
    });

    const handleDocClick = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (popoverEl && target && !popoverEl.contains(target)) {
        const trigger = document.getElementById(TRIGGER_ID);
        if (trigger && (target === trigger || trigger.contains(target))) return;
        onClose();
      }
    };
    document.addEventListener('click', handleDocClick);
    return () => document.removeEventListener('click', handleDocClick);
  });

  function getMenuItems(): HTMLButtonElement[] {
    if (!popoverEl) return [];
    return Array.from(popoverEl.querySelectorAll<HTMLButtonElement>('button:not([disabled])'));
  }

  function handleKeydown(ev: KeyboardEvent): void {
    const active = document.activeElement;
    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      onClose();
      focusElementById(TRIGGER_ID);
      return;
    }

    if (ev.key === 'Enter' && active === filterEl && filteredTabs.length > 0) {
      ev.preventDefault();
      onSelectTab(filteredTabs[0].tab.id);
      onClose();
      focusElementById(TRIGGER_ID);
      return;
    }

    const items = getMenuItems();
    if (ev.key === 'Tab') {
      if (active === filterEl && !ev.shiftKey) {
        if (items.length === 0) ev.preventDefault();
        return;
      }
      if (ev.shiftKey && showFilter && items.length > 0 && active === items[0]) return;
      const trigger = document.getElementById(TRIGGER_ID);
      if (trigger instanceof HTMLElement) {
        ev.preventDefault();
        onClose();
        void tick().then(() => {
          if (document.body.contains(trigger)) {
            focusAdjacentFrom(trigger, ev.shiftKey);
          }
        });
      }
      return;
    }

    if (items.length === 0) return;
    let nextIdx = -1;
    if (active === filterEl) {
      if (ev.key === 'ArrowDown') nextIdx = 0;
      else if (ev.key === 'ArrowUp') nextIdx = items.length - 1;
    } else {
      const curIdx = items.indexOf(active as HTMLButtonElement);
      if (ev.key === 'ArrowDown') nextIdx = curIdx === -1 ? 0 : (curIdx + 1) % items.length;
      else if (ev.key === 'ArrowUp') {
        if (curIdx === 0 && showFilter && filterEl) {
          ev.preventDefault();
          filterEl.focus({ preventScroll: true });
          return;
        }
        nextIdx = curIdx === -1 ? items.length - 1 : (curIdx - 1 + items.length) % items.length;
      } else if (ev.key === 'Home') nextIdx = 0;
      else if (ev.key === 'End') nextIdx = items.length - 1;
    }
    if (nextIdx === -1) return;
    ev.preventDefault();
    items[nextIdx]?.focus({ preventScroll: true });
  }

  async function handleRowClose(rowIdx: number, tabId: string): Promise<void> {
    onCloseTab(tabId);
    await tick();
    if (!open || !popoverEl) return;
    const active = document.activeElement;
    if (active && active !== document.body && active !== document.documentElement) {
      return;
    }
    const buttons = popoverEl.querySelectorAll<HTMLButtonElement>('.open-tab-select-btn');
    const nextBtn = buttons[Math.min(rowIdx, Math.max(0, buttons.length - 1))] ?? filterEl ?? popoverEl;
    nextBtn?.focus({ preventScroll: true });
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
    <ul class="recent-list" role="presentation">
      {#each filteredTabs as { tab, tabNumber }, rowIdx (tab.id)}
        {@const isActive = tab.id === activeTabId}
        {@const parentDir = formatParentDir(tab.path)}
        <li class="recent-row open-tab-row" class:is-active={isActive} role="none">
          <button
            type="button"
            class="recent-open-btn open-tab-select-btn"
            class:is-active={isActive}
            role="menuitem"
            title={tab.path || tab.title}
            onclick={() => {
              onSelectTab(tab.id);
              onClose();
              focusElementById(TRIGGER_ID);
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
              role="menuitem"
              onclick={(ev) => {
                ev.stopPropagation();
                void handleRowClose(rowIdx, tab.id);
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
