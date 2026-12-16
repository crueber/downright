<script lang="ts">
  import type { UpdateStatus } from '../lib/types';

  interface Props {
    status: UpdateStatus | null;
    hasDirtyTabs: boolean;
    onInstall: () => void;
    onDismiss: () => void;
  }

  let { status, hasDirtyTabs, onInstall, onDismiss }: Props = $props();
</script>

{#if status?.available}
  <div class="editorial-banner is-info" role="status">
    <div class="banner-msg">
      <span class="banner-badge">Update Ready</span>
      <span>
        Downright <strong>{status.latestVersion ?? 'latest'}</strong> is available (verified Ed25519 + SHA-256).
        {#if hasDirtyTabs}
          Save unsaved tabs before restarting.
        {/if}
      </span>
    </div>
    <div class="banner-actions">
      <button type="button" class="banner-btn" onclick={onDismiss}>Later</button>
      <button
        type="button"
        class="banner-btn is-primary"
        disabled={hasDirtyTabs || status.installing}
        title={hasDirtyTabs ? 'Save or close dirty tabs before installing update' : 'Install verified update and restart'}
        onclick={onInstall}
      >
        {status.installing ? 'Installing…' : 'Install & Restart'}
      </button>
    </div>
  </div>
{/if}
