<script lang="ts">
  import { tick } from 'svelte';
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

    tick().then(() => {
      const firstItem = popoverEl?.querySelector<HTMLButtonElement>('.recent-open-btn');
      firstItem?.focus();
    });

    const handleDocClick = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (popoverEl && target && !popoverEl.contains(target)) {
        const trigger = document.getElementById('btn-recent-files');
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
    if (!popoverEl || (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp')) return;
    const items = Array.from(popoverEl.querySelectorAll<HTMLButtonElement>('.recent-open-btn'));
    if (items.length === 0) return;
    ev.preventDefault();
    const curIdx = items.indexOf(document.activeElement as HTMLButtonElement);
    const delta = ev.key === 'ArrowDown' ? 1 : -1;
    const nextIdx = curIdx === -1 ? 0 : (curIdx + delta + items.length) % items.length;
    items[nextIdx]?.focus();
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
    <ul class="recent-list">
      {#each files as file, i (file.path)}
        {@const isOpen = openPaths.has(file.path)}
        {@const parentDir = formatParentDir(file.path)}
        <li class="recent-row" class:is-open-tab={isOpen}>
          <button
            type="button"
            class="recent-open-btn"
            role="menuitem"
            title={file.path}
            onclick={() => onOpenFile(file.path)}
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
