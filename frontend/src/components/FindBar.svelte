<script lang="ts">
  import { tick } from 'svelte';

  interface Props {
    open: boolean;
    query: string;
    activeIdx: number;
    total: number;
    onQueryChange: (q: string) => void;
    onPrev: () => void;
    onNext: () => void;
    onClose: () => void;
  }

  let { open, query, activeIdx, total, onQueryChange, onPrev, onNext, onClose }: Props = $props();

  let inputEl: HTMLInputElement | undefined = $state();

  export async function focusInput() {
    await tick();
    inputEl?.focus();
    inputEl?.select();
  }

  function handleKeydown(ev: KeyboardEvent) {
    if (ev.key === 'Enter') {
      ev.preventDefault();
      if (ev.shiftKey) onPrev();
      else onNext();
    } else if (ev.key === 'Escape') {
      ev.preventDefault();
      onClose();
    }
  }
</script>

<div class="find-bar" class:is-open={open} id="find-bar" role="search" aria-label="Find in document">
  <input
    bind:this={inputEl}
    type="text"
    class="find-input"
    id="find-input"
    placeholder="Find in document…"
    aria-label="Find query"
    value={query}
    oninput={(ev) => onQueryChange((ev.currentTarget as HTMLInputElement).value)}
    onkeydown={handleKeydown}
  />
  <span class="find-count" id="find-count">
    {total > 0 ? `${activeIdx + 1} / ${total}` : '0 / 0'}
  </span>
  <button
    type="button"
    class="find-btn"
    id="find-prev"
    title="Previous match (Shift+Enter)"
    aria-label="Previous match"
    onclick={onPrev}
  >
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
      <polyline points="18 15 12 9 6 15" />
    </svg>
  </button>
  <button
    type="button"
    class="find-btn"
    id="find-next"
    title="Next match (Enter)"
    aria-label="Next match"
    onclick={onNext}
  >
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
      <polyline points="6 9 12 15 18 9" />
    </svg>
  </button>
  <button
    type="button"
    class="find-btn"
    id="find-close"
    title="Close Find (Esc)"
    aria-label="Close find"
    onclick={onClose}
  >
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
      <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
    </svg>
  </button>
</div>
