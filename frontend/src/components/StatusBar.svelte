<script lang="ts">
  import type { DocStats, DocumentKind, MarkdownSettings, ViewMode } from '../lib/types';

  interface Props {
    path: string;
    kind?: DocumentKind;
    stats: DocStats;
    parseMs: number;
    settings: MarkdownSettings;
    mode: ViewMode;
  }

  let { path, kind = 'markdown', stats, parseMs, settings, mode }: Props = $props();

  const privacyLabel = $derived.by(() => {
    if (kind === 'plaintext') {
      return 'Plain Text';
    }
    if (stats.remoteImagesBlocked > 0) {
      return `${stats.remoteImagesBlocked} remote img blocked`;
    }
    if (settings.remoteImages) {
      return 'Remote images allowed';
    }
    return '0 remote requests';
  });

  const widthLabel = $derived.by(() => {
    const vLabel = settings.viewerWidth === 'fluid' ? 'Fluid' : `${settings.viewerMaxWidth}px`;
    const eLabel = settings.editorWidth === 'fluid' ? 'Fluid' : `${settings.editorMaxWidth}px`;
    if (mode === 'viewer') return `Width: ${vLabel}`;
    if (mode === 'editor') return `Editor: ${eLabel}`;
    return `E:${eLabel} · V:${vLabel}`;
  });
</script>

<footer class="statusbar" role="status">
  <div class="status-left">
    <span id="status-path">{path}</span>
    <span class="status-dot" aria-hidden="true">&middot;</span>
    <span id="status-privacy">{privacyLabel}</span>
    {#if settings.autoSave}
      <span class="status-dot" aria-hidden="true">&middot;</span>
      <span id="status-autosave">Auto-save</span>
    {/if}
  </div>
  <div class="status-right">
    <span id="status-width">{widthLabel}</span>
    <span class="status-dot" aria-hidden="true">&middot;</span>
    {#if kind === 'plaintext'}
      <span id="status-lines">{stats.lines.toLocaleString()} lines</span>
    {:else}
      <span id="status-readtime">{stats.readMinutes} min read</span>
    {/if}
    <span class="status-dot" aria-hidden="true">&middot;</span>
    <span id="status-words">{stats.words.toLocaleString()} words</span>
    {#if kind !== 'plaintext'}
      <span class="status-dot" aria-hidden="true">&middot;</span>
      <span id="status-parse">{parseMs.toFixed(1)} ms parse</span>
    {/if}
    <span class="status-dot" aria-hidden="true">&middot;</span>
    <span class="offline-pill">
      <span class="offline-led" aria-hidden="true"></span>
      <span>Offline &middot; 0 requests</span>
    </span>
  </div>
</footer>
