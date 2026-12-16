<script lang="ts">
  import type { ThemeInfo } from '../lib/types';

  interface Props {
    open: boolean;
    themes: ThemeInfo[];
    activeThemeId: string;
    onSelectTheme: (id: string) => void;
    onClose: () => void;
  }

  let { open, themes, activeThemeId, onSelectTheme, onClose }: Props = $props();

  let popoverEl: HTMLDivElement | undefined = $state();

  $effect(() => {
    if (!open) return;
    const handleDocClick = (ev: MouseEvent) => {
      const target = ev.target as Node | null;
      if (popoverEl && target && !popoverEl.contains(target)) {
        const themeBtn = document.getElementById('btn-theme');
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
>
  <div class="popover-title">Paper &amp; Ink Themes</div>
  {#each themes as theme (theme.id)}
    <button
      type="button"
      class="theme-option"
      class:is-active={theme.id === activeThemeId}
      role="menuitemradio"
      aria-checked={theme.id === activeThemeId}
      onclick={() => {
        onSelectTheme(theme.id);
        onClose();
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
