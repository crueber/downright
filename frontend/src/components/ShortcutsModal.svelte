<script lang="ts">
  import { tick } from 'svelte';
  import { SHORTCUT_GROUPS, formatShortcutCompact, formatShortcutKeys, isMacPlatform } from '../lib/shortcuts';

  interface Props {
    open: boolean;
    onClose: () => void;
  }

  let { open, onClose }: Props = $props();

  const isMac = isMacPlatform();
  const toggleHint = formatShortcutCompact(['Mod', '/'], isMac);

  let closeBtnEl: HTMLButtonElement | undefined = $state();

  $effect(() => {
    if (open) {
      tick().then(() => closeBtnEl?.focus());
    }
  });

  function handleBackdropClick(ev: MouseEvent) {
    if (ev.target === ev.currentTarget) {
      onClose();
    }
  }
</script>

<div
  class="modal-backdrop is-shortcuts"
  class:is-open={open}
  id="shortcuts-backdrop"
  role="dialog"
  aria-modal="true"
  aria-labelledby="shortcuts-title"
  tabindex="-1"
  onclick={handleBackdropClick}
  onkeydown={(ev) => {
    if (ev.key === 'Escape') {
      ev.stopPropagation();
      onClose();
    }
  }}
>
  <div class="shortcuts-sheet">
    <div class="sheet-header">
      <div class="shortcuts-header-left">
        <h2 class="sheet-title" id="shortcuts-title">Keyboard Shortcuts</h2>
        <span class="shortcuts-platform-badge">{isMac ? 'macOS' : 'Windows / Linux'}</span>
      </div>
      <button
        bind:this={closeBtnEl}
        type="button"
        class="icon-btn"
        id="btn-shortcuts-close"
        aria-label="Close keyboard shortcuts"
        title="Close (Esc)"
        onclick={onClose}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
          <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <div class="sheet-body">
      <div class="shortcuts-grid">
        {#each SHORTCUT_GROUPS as group}
          <section class="shortcuts-group" aria-label={group.title}>
            <div class="sheet-section-label">{group.title}</div>
            {#each group.items as item}
              <div class="shortcut-row">
                <div class="shortcut-label-wrap">
                  <span class="shortcut-label">{item.label}</span>
                  {#if item.note}
                    <span class="shortcut-note">{item.note}</span>
                  {/if}
                </div>
                <div class="shortcut-keys">
                  <span class="shortcut-combo">
                    {#each formatShortcutKeys(item.keys, isMac) as keyLabel}
                      <kbd class="kbd-key">{keyLabel}</kbd>
                    {/each}
                  </span>
                  {#if item.altKeys}
                    <span class="shortcut-or" aria-hidden="true">/</span>
                    <span class="shortcut-combo">
                      {#each formatShortcutKeys(item.altKeys, isMac) as keyLabel}
                        <kbd class="kbd-key">{keyLabel}</kbd>
                      {/each}
                    </span>
                  {/if}
                </div>
              </div>
            {/each}
          </section>
        {/each}
      </div>
    </div>

    <div class="sheet-footer">
      <span>Press <kbd class="kbd-key kbd-inline">{toggleHint}</kbd> anytime to toggle</span>
      <button type="button" class="sheet-done-btn" id="btn-shortcuts-done" onclick={onClose}>Done</button>
    </div>
  </div>
</div>
