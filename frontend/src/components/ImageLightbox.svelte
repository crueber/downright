<script lang="ts">
  import { tick } from 'svelte';
  import type { LightboxImage } from '../lib/types';

  interface Props {
    open: boolean;
    images: LightboxImage[];
    index: number;
    onNavigate: (nextIndex: number) => void;
    onClose: () => void;
  }

  let { open, images, index, onNavigate, onClose }: Props = $props();

  let closeBtnEl: HTMLButtonElement | undefined = $state();
  let displayW = $state(0);
  let displayH = $state(0);

  const current = $derived(images[index] ?? null);
  const hasMultiple = $derived(images.length > 1);
  const caption = $derived(
    current?.alt?.trim() || current?.title?.trim() || deriveFilenameFromSrc(current?.src || '')
  );

  function deriveFilenameFromSrc(rawSrc: string): string {
    if (!rawSrc || rawSrc.startsWith('data:')) return '';
    try {
      const url = new URL(rawSrc, 'http://downright.local');
      if (url.pathname === '/__downright_asset__') {
        const relPath = url.searchParams.get('path') || '';
        const seg = relPath.split(/[\\/]/).filter(Boolean).pop() || '';
        return decodeURIComponent(seg);
      }
      const seg = url.pathname.split('/').filter(Boolean).pop() || '';
      return decodeURIComponent(seg);
    } catch {
      return '';
    }
  }

  $effect(() => {
    const img = current;
    displayW = img?.naturalWidth ?? 0;
    displayH = img?.naturalHeight ?? 0;
  });

  $effect(() => {
    if (open && current) {
      void tick().then(() => closeBtnEl?.focus());
    }
  });

  function handleImgLoad(ev: Event): void {
    const el = ev.currentTarget as HTMLImageElement | null;
    if (!el) return;
    if (el.naturalWidth > 0 && el.naturalHeight > 0) {
      displayW = el.naturalWidth;
      displayH = el.naturalHeight;
    }
  }

  function handleBackdropClick(ev: MouseEvent): void {
    if (ev.target === ev.currentTarget) {
      onClose();
    }
  }

  function handleKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      onClose();
      return;
    }
    if (ev.key === 'ArrowLeft' && hasMultiple) {
      ev.preventDefault();
      ev.stopPropagation();
      onNavigate((index - 1 + images.length) % images.length);
      return;
    }
    if (ev.key === 'ArrowRight' && hasMultiple) {
      ev.preventDefault();
      ev.stopPropagation();
      onNavigate((index + 1) % images.length);
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="lightbox-backdrop"
  class:is-open={open && current !== null}
  id="image-lightbox"
  role="dialog"
  aria-modal="true"
  aria-label={caption ? `Image preview: ${caption}` : 'Image preview'}
  tabindex="-1"
  onclick={handleBackdropClick}
  onkeydown={handleKeydown}
>
  {#if open && current}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="lightbox-bar" onclick={(ev) => ev.stopPropagation()}>
      <div class="lightbox-caption-group">
        {#if caption}
          <span class="lightbox-caption" title={caption}>{caption}</span>
        {:else}
          <span class="lightbox-caption">Image preview</span>
        {/if}
        {#if displayW > 0 && displayH > 0}
          <span class="lightbox-meta" id="lightbox-dims">{displayW} &times; {displayH}</span>
        {/if}
        {#if hasMultiple}
          <span class="lightbox-meta" id="lightbox-counter">{index + 1} / {images.length}</span>
        {/if}
      </div>

      <button
        bind:this={closeBtnEl}
        type="button"
        class="lightbox-close-btn"
        id="btn-lightbox-close"
        aria-label="Close image preview"
        title="Close (Esc)"
        onclick={onClose}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
          <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="lightbox-stage" onclick={handleBackdropClick}>
      {#if hasMultiple}
        <button
          type="button"
          class="lightbox-nav-btn is-prev"
          id="btn-lightbox-prev"
          aria-label="Previous image"
          title="Previous image (←)"
          onclick={(ev) => {
            ev.stopPropagation();
            onNavigate((index - 1 + images.length) % images.length);
          }}
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="15 18 9 12 15 6" />
          </svg>
        </button>
      {/if}

      <img
        class="lightbox-img"
        id="lightbox-img"
        src={current.src}
        alt={current.alt}
        onclick={(ev) => ev.stopPropagation()}
        onload={handleImgLoad}
      />

      {#if hasMultiple}
        <button
          type="button"
          class="lightbox-nav-btn is-next"
          id="btn-lightbox-next"
          aria-label="Next image"
          title="Next image (→)"
          onclick={(ev) => {
            ev.stopPropagation();
            onNavigate((index + 1) % images.length);
          }}
        >
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="9 18 15 12 9 6" />
          </svg>
        </button>
      {/if}
    </div>
  {/if}
</div>
