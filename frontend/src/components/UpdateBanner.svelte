<script lang="ts">
  import { canInstallUpdate, updateBannerKind } from '../lib/updatePolicy';
  import type { UpdateStatus } from '../lib/types';

  interface Props {
    status: UpdateStatus | null;
    hasDirtyTabs: boolean;
    onInstall: () => void;
    onDismiss: () => void;
  }

  let { status, hasDirtyTabs, onInstall, onDismiss }: Props = $props();

  const bannerKind = $derived(updateBannerKind(status));
</script>

{#if status && bannerKind !== 'hidden'}
  <div
    class="editorial-banner"
    class:is-info={bannerKind === 'verified'}
    class:is-warning={bannerKind !== 'verified'}
    role={bannerKind === 'verified' ? 'status' : 'alert'}
  >
    {#if bannerKind === 'verified'}
      <div class="banner-msg">
        <span class="banner-badge">Update Ready</span>
        <span>
          Downright <strong>{status.latestVersion ?? 'latest'}</strong> is available (verified Ed25519 + SHA-256).
          {#if hasDirtyTabs}
            Save unsaved tabs before restarting.
          {/if}
          {#if status.error}
            {status.error}
          {/if}
        </span>
      </div>
      <div class="banner-actions">
        <button type="button" class="banner-btn" onclick={onDismiss}>Later</button>
        <button
          type="button"
          class="banner-btn is-primary"
          disabled={!canInstallUpdate(status, hasDirtyTabs)}
          title={hasDirtyTabs ? 'Save or close dirty tabs before installing update' : 'Install verified update and restart'}
          onclick={onInstall}
        >
          {status.installing ? 'Installing…' : 'Install & Restart'}
        </button>
      </div>
    {:else}
      <div class="banner-msg">
        <span class="banner-badge">Unverified Update</span>
        <span>
          Update <strong>{status.latestVersion ?? 'unknown'}</strong> could not be verified (Ed25519 + SHA-256), so installation is disabled.
          {status.error ?? status.message ?? ''}
        </span>
      </div>
      <div class="banner-actions">
        <button type="button" class="banner-btn" onclick={onDismiss}>Dismiss</button>
      </div>
    {/if}
  </div>
{/if}
