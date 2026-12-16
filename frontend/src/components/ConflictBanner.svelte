<script lang="ts">
  interface Props {
    visible: boolean;
    fileName: string;
    dirty: boolean;
    onReload: () => void;
    onKeep: () => void;
  }

  let { visible, fileName, dirty, onReload, onKeep }: Props = $props();
</script>

{#if visible}
  <div class="editorial-banner is-warning" role="alert">
    <div class="banner-msg">
      <span class="banner-badge">Modified on Disk</span>
      <span>
        <strong>{fileName}</strong> changed outside Downright{dirty ? ' while you have unsaved edits' : ''}.
      </span>
    </div>
    <div class="banner-actions">
      <button type="button" class="banner-btn" onclick={onKeep}>Keep My Edits</button>
      <button type="button" class="banner-btn is-primary" onclick={onReload}>Reload from Disk</button>
    </div>
  </div>
{/if}
