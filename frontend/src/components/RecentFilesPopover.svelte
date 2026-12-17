<script lang="ts">
  import { tick } from 'svelte';
  import { focusAdjacentFrom, focusElementById } from '../lib/focusTrap';
  import type { RecentFile } from '../lib/types';

  interface Props {
    open: boolean;
    files: RecentFile[];
    openPaths: Set<string>;
    errorMessage: string;
    onOpenFile: (path: string) => void;
    onRemoveFile: (path: string) => void;
    onClearAll: () => void;
    onClose: () => void;
  }

  let { open, files, openPaths, errorMessage, onOpenFile, onRemoveFile, onClearAll, onClose }: Props =
    $props();

  let popoverEl: HTMLDivElement | undefined = $state();

  const TRIGGER_ID = 'btn-recent-files';

  function formatParentDir(filePath: string): string {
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

    void tick().then(() => {
      if (!open) return;
      const firstItem = popoverEl?.querySelector<HTMLButtonElement>('.recent-open-btn');
      (firstItem ?? popoverEl)?.focus({ preventScroll: true });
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
    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      onClose();
      focusElementById(TRIGGER_ID);
      return;
    }
    if (ev.key === 'Tab') {
      const trigger = document.getElementById(TRIGGER_ID);
      if (trigger instanceof HTMLElement) {
        ev.preventDefault();
        onClose();
        focusAdjacentFrom(trigger, ev.shiftKey);
      }
      return;
    }

    const items = getMenuItems();
    if (items.length === 0) return;
    const curIdx = items.indexOf(document.activeElement as HTMLButtonElement);
    let nextIdx = -1;
    if (ev.key === 'ArrowDown') nextIdx = curIdx === -1 ? 0 : (curIdx + 1) % items.length;
    else if (ev.key === 'ArrowUp') nextIdx = curIdx === -1 ? items.length - 1 : (curIdx - 1 + items.length) % items.length;
    else if (ev.key === 'Home') nextIdx = 0;
    else if (ev.key === 'End') nextIdx = items.length - 1;
    if (nextIdx === -1) return;
    ev.preventDefault();
    items[nextIdx]?.focus({ preventScroll: true });
  }
</script>

<div
  bind:this={popoverEl}
  class="recent-popover"
  class:is-open={open}
  id="recent-popover"
  role="menu"
  aria-label="Recent Markdown files"
  tabindex="-1"
  onkeydown={handleKeydown}
>
  <div class="recent-popover-header">
    <span class="popover-title">Recent Files ({files.length})</span>
    {#if files.length > 0}
      <button
        type="button"
        class="recent-clear-btn"
        id="btn-recent-clear"
        role="menuitem"
        onclick={onClearAll}
      >
        Clear
      </button>
    {/if}
  </div>

  {#if errorMessage}
    <div class="recent-error" role="alert">{errorMessage}</div>
  {/if}

  {#if files.length === 0}
    <div class="recent-empty" id="recent-empty">
      No recently opened files yet. Open any local Markdown file to keep the last 10 within reach.
    </div>
  {:else}
    <ul class="recent-list" role="presentation">
      {#each files as file, i (file.path)}
        {@const isOpen = openPaths.has(file.path)}
        {@const parentDir = formatParentDir(file.path)}
        <li class="recent-row" class:is-open-tab={isOpen} role="none">
          <button
            type="button"
            class="recent-open-btn"
            role="menuitem"
            title={file.path}
            onclick={() => {
              onOpenFile(file.path);
              focusElementById(TRIGGER_ID);
            }}
          >
            <span class="recent-index" aria-hidden="true">{i + 1}</span>
            <span class="recent-meta">
              <span class="recent-title-line">
                <span class="recent-title">{file.title}</span>
                {#if isOpen}
                  <span class="recent-open-pill">Open</span>
                {/if}
              </span>
              {#if parentDir}
                <span class="recent-path">{parentDir}</span>
              {/if}
            </span>
          </button>
          <button
            type="button"
            class="recent-remove-btn"
            aria-label={`Remove ${file.title} from recent files`}
            title="Remove from recent files"
            role="menuitem"
            onclick={(ev) => {
              ev.stopPropagation();
              onRemoveFile(file.path);
            }}
          >
            &times;
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>
