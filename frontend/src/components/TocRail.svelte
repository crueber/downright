<script lang="ts">
  import type { TocItem } from '../lib/types';

  interface Props {
    open: boolean;
    items: TocItem[];
    activeId: string;
    width?: number;
    resizing?: boolean;
    onJump: (item: TocItem) => void;
  }

  let { open, items, activeId, width = 248, resizing = false, onJump }: Props = $props();

  let listEl: HTMLDivElement | undefined = $state();
  let barTop = $state(0);
  let barHeight = $state(0);

  $effect(() => {
    const currentId = activeId;
    const count = items.length;
    if (!listEl || count === 0) {
      barTop = 0;
      barHeight = 0;
      return;
    }
    const activeBtn = listEl.querySelector<HTMLElement>(`[data-target-id="${CSS.escape(currentId)}"]`);
    if (activeBtn) {
      barTop = activeBtn.offsetTop;
      barHeight = activeBtn.offsetHeight;
    } else {
      const firstBtn = listEl.querySelector<HTMLElement>('.toc-item');
      barTop = firstBtn ? firstBtn.offsetTop : 0;
      barHeight = firstBtn ? firstBtn.offsetHeight : 0;
    }
  });
</script>

<aside
  class="toc-rail"
  class:is-collapsed={!open}
  class:is-resizing={resizing}
  id="toc-rail"
  aria-label="Document outline"
  style={open ? `width: ${width}px; min-width: ${width}px;` : ''}
>
  <div class="toc-header">
    <span>Outline</span>
    <span id="toc-count">{items.length}</span>
  </div>
  <div class="toc-scroll-wrap">
    <div class="toc-track">
      <div
        class="toc-progress-bar"
        aria-hidden="true"
        style={`top: ${barTop}px; height: ${barHeight}px;`}
      ></div>
      <div bind:this={listEl}>
        {#if items.length === 0}
          <div class="toc-empty">No headings in document</div>
        {:else}
          {#each items as item (item.id)}
            <button
              type="button"
              class="toc-item"
              class:is-active={item.id === activeId}
              data-level={item.level}
              data-target-id={item.id}
              data-line-start={item.lineStart}
              title={item.text}
              onclick={() => onJump(item)}
            >
              {item.text}
            </button>
          {/each}
        {/if}
      </div>
    </div>
  </div>
</aside>
