<script lang="ts">
  import { tick } from 'svelte';
  import type { CloseConfirmScope, DirtyDocSummary } from '../lib/types';

  interface Props {
    open: boolean;
    scope: CloseConfirmScope;
    docs: DirtyDocSummary[];
    saving: boolean;
    errorMessage: string;
    onSave: () => void;
    onDiscard: () => void;
    onCancel: () => void;
  }

  let { open, scope, docs, saving, errorMessage, onSave, onDiscard, onCancel }: Props = $props();

  let dialogEl: HTMLDivElement | undefined = $state();
  let saveBtnEl: HTMLButtonElement | undefined = $state();

  const isMulti = $derived(docs.length > 1);
  const firstDoc = $derived(docs[0]);

  const headingText = $derived.by(() => {
    if (scope === 'switch') {
      return isMulti
        ? `Save changes to ${docs.length} documents before switching?`
        : firstDoc
          ? `Save changes to “${firstDoc.title}” before switching?`
          : 'Save changes before switching?';
    }
    if (scope === 'folder') {
      return isMulti
        ? `Save changes to ${docs.length} documents before closing folder?`
        : firstDoc
          ? `Save changes to “${firstDoc.title}” before closing folder?`
          : 'Save changes before closing folder?';
    }
    if (scope === 'tab' && firstDoc) {
      return `Save changes to “${firstDoc.title}”?`;
    }
    if (scope === 'app') {
      return isMulti
        ? `Save changes to ${docs.length} documents before quitting?`
        : firstDoc
          ? `Save changes to “${firstDoc.title}” before quitting?`
          : 'Save changes before quitting Downright?';
    }
    return isMulti
      ? `Save changes to ${docs.length} documents before closing?`
      : firstDoc
        ? `Save changes to “${firstDoc.title}” before closing?`
        : 'Save changes before closing window?';
  });

  const bodyText = $derived(
    isMulti
      ? 'Your recent edits are kept in memory until saved. Unsaved changes will be lost if discarded.'
      : 'Your recent edits have not been written back to the file yet. Unsaved changes will be lost if discarded.'
  );

  const primaryLabel = $derived.by(() => {
    if (saving) return 'Saving…';
    if (isMulti) return 'Save All';
    if (firstDoc?.isUntitled) return 'Save…';
    return 'Save';
  });

  $effect(() => {
    if (open) {
      tick().then(() => saveBtnEl?.focus());
    }
  });

  function handleBackdropClick(ev: MouseEvent) {
    if (!saving && ev.target === ev.currentTarget) {
      onCancel();
    }
  }

  function handleKeydown(ev: KeyboardEvent) {
    if (ev.key === 'Escape') {
      ev.stopPropagation();
      if (!saving) onCancel();
      return;
    }
    if (ev.key === 'Tab' && dialogEl) {
      const focusable = Array.from(
        dialogEl.querySelectorAll<HTMLButtonElement>('button:not([disabled])')
      );
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (ev.shiftKey && document.activeElement === first) {
        ev.preventDefault();
        last.focus();
      } else if (!ev.shiftKey && document.activeElement === last) {
        ev.preventDefault();
        first.focus();
      }
    }
  }
</script>

<div
  class="modal-backdrop is-top"
  class:is-open={open}
  id="unsaved-backdrop"
  role="alertdialog"
  aria-modal="true"
  aria-labelledby="unsaved-title"
  aria-describedby="unsaved-desc"
  tabindex="-1"
  onclick={handleBackdropClick}
  onkeydown={handleKeydown}
>
  <div bind:this={dialogEl} class="unsaved-modal">
    <div class="unsaved-header">
      <div class="unsaved-kicker">Unsaved Changes</div>
      <h2 class="unsaved-title" id="unsaved-title">{headingText}</h2>
      <p class="unsaved-desc" id="unsaved-desc">{bodyText}</p>
    </div>

    {#if docs.length > 0}
      <ul class="unsaved-file-list" aria-label="Documents with unsaved changes">
        {#each docs as doc (doc.id)}
          <li class="unsaved-file-item">
            <span class="unsaved-file-title">{doc.title}</span>
            {#if doc.isUntitled}
              <span class="unsaved-file-badge">Untitled</span>
            {:else if doc.path}
              <span class="unsaved-file-path" title={doc.path}>{doc.path}</span>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    {#if errorMessage}
      <div class="unsaved-error" role="alert">{errorMessage}</div>
    {/if}

    <div class="unsaved-actions">
      <button
        type="button"
        class="unsaved-btn unsaved-btn-danger"
        id="btn-unsaved-discard"
        disabled={saving}
        onclick={onDiscard}
      >
        Discard Changes
      </button>
      <div class="unsaved-actions-right">
        <button
          type="button"
          class="unsaved-btn"
          id="btn-unsaved-cancel"
          disabled={saving}
          onclick={onCancel}
        >
          Cancel
        </button>
        <button
          bind:this={saveBtnEl}
          type="button"
          class="unsaved-btn unsaved-btn-primary"
          id="btn-unsaved-save"
          disabled={saving}
          onclick={onSave}
        >
          {primaryLabel}
        </button>
      </div>
    </div>
  </div>
</div>
