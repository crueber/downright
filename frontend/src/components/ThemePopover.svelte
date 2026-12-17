<script lang="ts">
  import { tick } from 'svelte';
  import { focusAdjacentFrom, focusElementById } from '../lib/focusTrap';
  import type { ThemeInfo } from '../lib/types';

  interface Props {
    open: boolean;
    themes: ThemeInfo[];
    activeThemeId: string;
    onSelectTheme: (id: string) => void;
    onClose: () => void;
  }

  let { open, themes, activeThemeId, onSelectTheme, onClose }: Props = $props();

  const TRIGGER_ID = 'btn-theme';

  let popoverEl: HTMLDivElement | undefined = $state();

  function getOptions(): HTMLButtonElement[] {
    if (!popoverEl) return [];
    return Array.from(popoverEl.querySelectorAll<HTMLButtonElement>('.theme-option'));
  }

  function focusOption(items: HTMLButtonElement[], idx: number): void {
    if (items.length === 0) return;
    const clamped = ((idx % items.length) + items.length) % items.length;
    items.forEach((item, i) => item.setAttribute('tabindex', i === clamped ? '0' : '-1'));
    items[clamped]?.focus({ preventScroll: true });
  }

  function closeAndRestoreFocus(): void {
    onClose();
    focusElementById(TRIGGER_ID);
  }

  function handleKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      closeAndRestoreFocus();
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

    const items = getOptions();
    if (items.length === 0) return;
    const current = items.indexOf(document.activeElement as HTMLButtonElement);
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      focusOption(items, current === -1 ? 0 : current + 1);
    } else if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      focusOption(items, current === -1 ? items.length - 1 : current - 1);
    } else if (ev.key === 'Home') {
      ev.preventDefault();
      focusOption(items, 0);
    } else if (ev.key === 'End') {
      ev.preventDefault();
      focusOption(items, items.length - 1);
    }
  }

  $effect(() => {
    if (!open) return;
    void tick().then(() => {
      if (!open) return;
      const items = getOptions();
      if (items.length === 0) return;
      const activeIdx = items.findIndex((item) => item.getAttribute('aria-checked') === 'true');
      focusOption(items, activeIdx === -1 ? 0 : activeIdx);
    });
    const handleDocClick = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (popoverEl && target && !popoverEl.contains(target)) {
        const themeBtn = document.getElementById(TRIGGER_ID);
        if (themeBtn && (target === themeBtn || themeBtn.contains(target))) return;
        onClose();
      }
    };
    document.addEventListener('click', handleDocClick);
    return () => document.removeEventListener('click', handleDocClick);
  });
</script>

<div
  bind:this={popoverEl}
  class="theme-popover"
  class:is-open={open}
  id="theme-popover"
  role="menu"
  aria-label="Select theme"
  tabindex="-1"
  onkeydown={handleKeydown}
>
  <div class="popover-title">Paper &amp; Ink Themes</div>
  {#each themes as theme (theme.id)}
    <button
      type="button"
      class="theme-option"
      class:is-active={theme.id === activeThemeId}
      role="menuitemradio"
      aria-checked={theme.id === activeThemeId}
      tabindex={theme.id === activeThemeId ? 0 : -1}
      onclick={() => {
        onSelectTheme(theme.id);
        closeAndRestoreFocus();
      }}
    >
      <span class="theme-option-left">
        <span class="swatch-preview" style={`background:${theme.bg};`}>
          <span class="swatch-inner" style={`background:${theme.accent};`}></span>
        </span>
        <span>{theme.name}</span>
      </span>
      <span class="theme-aa">{theme.badge}</span>
    </button>
  {/each}
</div>
