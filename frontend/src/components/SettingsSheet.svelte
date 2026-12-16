<script lang="ts">
  import { tick } from 'svelte';
  import type { FileAssocStatus, MarkdownSettings, UpdateStatus } from '../lib/types';

  interface Props {
    open: boolean;
    settings: MarkdownSettings;
    fileAssoc: FileAssocStatus;
    updateStatus: UpdateStatus | null;
    checkingUpdates: boolean;
    isWails: boolean;
    onUpdateSetting: <K extends keyof MarkdownSettings>(key: K, value: MarkdownSettings[K]) => void;
    onRegisterAssoc: () => void;
    onResetAssocPreview: () => void;
    onCheckUpdates: () => void;
    onInstallUpdate: () => void;
    onOpenStressDoc: () => void;
    onOpenShortcuts: () => void;
    onClose: () => void;
  }

  let {
    open,
    settings,
    fileAssoc,
    updateStatus,
    checkingUpdates,
    isWails,
    onUpdateSetting,
    onRegisterAssoc,
    onResetAssocPreview,
    onCheckUpdates,
    onInstallUpdate,
    onOpenStressDoc,
    onOpenShortcuts,
    onClose
  }: Props = $props();

  let closeBtnEl: HTMLButtonElement | undefined = $state();

  $effect(() => {
    if (open) {
      tick().then(() => closeBtnEl?.focus());
    }
  });

  function handleBackdropClick(ev: MouseEvent) {
    if (ev.target === ev.currentTarget) {
      onClose();
    }
  }
</script>

<div
  class="modal-backdrop"
  class:is-open={open}
  id="settings-backdrop"
  role="dialog"
  aria-modal="true"
  aria-labelledby="settings-title"
  tabindex="-1"
  onclick={handleBackdropClick}
  onkeydown={(ev) => {
    if (ev.key === 'Escape') {
      ev.stopPropagation();
      onClose();
    }
  }}
>
  <div class="settings-sheet">
    <div class="sheet-header">
      <h2 class="sheet-title" id="settings-title">Reader &amp; Editor Preferences</h2>
      <button
        bind:this={closeBtnEl}
        type="button"
        class="icon-btn"
        id="btn-settings-close"
        aria-label="Close settings"
        onclick={onClose}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
          <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
        </svg>
      </button>
    </div>

    <div class="sheet-body">
      <!-- Markdown & Extensions -->
      <div>
        <div class="sheet-section-label">Markdown &amp; Extensions</div>
        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">YAML Frontmatter</span>
            <span class="setting-desc">Render document metadata header card</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-frontmatter"
              checked={settings.frontmatter}
              onchange={(ev) => onUpdateSetting('frontmatter', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">GitHub Callouts</span>
            <span class="setting-desc">Style [!NOTE], [!TIP], [!WARNING], [!CAUTION] blocks</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-callouts"
              checked={settings.callouts}
              onchange={(ev) => onUpdateSetting('callouts', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Offline KaTeX Math</span>
            <span class="setting-desc">Typeset $inline$ and $$display$$ equations locally</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-math"
              checked={settings.math}
              onchange={(ev) => onUpdateSetting('math', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Mermaid Diagrams</span>
            <span class="setting-desc">Render theme-reactive offline SVG flowcharts</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-mermaid"
              checked={settings.mermaid}
              onchange={(ev) => onUpdateSetting('mermaid', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>
      </div>

      <!-- Security & Privacy -->
      <div>
        <div class="sheet-section-label">Security &amp; Privacy</div>
        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Raw HTML Handling</span>
            <span class="setting-desc">Escape all HTML or allow safe subset (&lt;details&gt;, &lt;kbd&gt;, &lt;mark&gt;)</span>
          </div>
          <div class="seg-control" role="group" aria-label="Raw HTML handling">
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.rawHtml === 'escaped'}
              id="set-raw-escaped"
              onclick={() => onUpdateSetting('rawHtml', 'escaped')}
            >
              Escaped
            </button>
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.rawHtml === 'sanitized'}
              id="set-raw-sanitized"
              onclick={() => onUpdateSetting('rawHtml', 'sanitized')}
            >
              Sanitized
            </button>
          </div>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Remote Images</span>
            <span class="setting-desc">Block external URLs (0 outbound bytes) or allow proxied fetch</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-remote-images"
              checked={settings.remoteImages}
              onchange={(ev) => onUpdateSetting('remoteImages', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>
      </div>

      <!-- Editor & Typography -->
      <div>
        <div class="sheet-section-label">Editor &amp; Typography</div>
        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Prose Typeface</span>
            <span class="setting-desc">Editorial book serif or quiet system sans-serif</span>
          </div>
          <div class="seg-control" role="group" aria-label="Prose typeface">
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.proseFont === 'serif'}
              id="set-prose-serif"
              onclick={() => onUpdateSetting('proseFont', 'serif')}
            >
              Serif
            </button>
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.proseFont === 'sans'}
              id="set-prose-sans"
              onclick={() => onUpdateSetting('proseFont', 'sans')}
            >
              Sans
            </button>
          </div>
        </div>

        <div class="setting-row has-subrow">
          <div class="setting-info">
            <span class="setting-name">Viewer Width</span>
            <span class="setting-desc">Centered reading measure or full-pane fluid width</span>
          </div>
          <div class="seg-control" role="group" aria-label="Viewer width mode">
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.viewerWidth === 'static'}
              id="set-viewer-width-static"
              onclick={() => onUpdateSetting('viewerWidth', 'static')}
            >
              Static
            </button>
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.viewerWidth === 'fluid'}
              id="set-viewer-width-fluid"
              onclick={() => onUpdateSetting('viewerWidth', 'fluid')}
            >
              Fluid
            </button>
          </div>
        </div>
        <div class="setting-subrow" class:is-disabled={settings.viewerWidth === 'fluid'} id="row-viewer-max-width">
          <span class="setting-subrow-label">Viewer static width</span>
          <div class="range-wrap">
            <input
              type="range"
              id="set-viewer-max-width"
              min="540"
              max="1060"
              step="20"
              value={settings.viewerMaxWidth}
              disabled={settings.viewerWidth === 'fluid'}
              aria-label="Viewer static width in pixels"
              oninput={(ev) => onUpdateSetting('viewerMaxWidth', Number((ev.currentTarget as HTMLInputElement).value))}
            />
            <span class="range-val" id="set-viewer-max-width-val">{settings.viewerMaxWidth}px</span>
          </div>
        </div>

        <div class="setting-row has-subrow">
          <div class="setting-info">
            <span class="setting-name">Editor Width</span>
            <span class="setting-desc">Centered source column or full-pane fluid width</span>
          </div>
          <div class="seg-control" role="group" aria-label="Editor width mode">
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.editorWidth === 'static'}
              id="set-editor-width-static"
              onclick={() => onUpdateSetting('editorWidth', 'static')}
            >
              Static
            </button>
            <button
              type="button"
              class="seg-btn"
              class:is-active={settings.editorWidth === 'fluid'}
              id="set-editor-width-fluid"
              onclick={() => onUpdateSetting('editorWidth', 'fluid')}
            >
              Fluid
            </button>
          </div>
        </div>
        <div class="setting-subrow" class:is-disabled={settings.editorWidth === 'fluid'} id="row-editor-max-width">
          <span class="setting-subrow-label">Editor static width</span>
          <div class="range-wrap">
            <input
              type="range"
              id="set-editor-max-width"
              min="560"
              max="1200"
              step="20"
              value={settings.editorMaxWidth}
              disabled={settings.editorWidth === 'fluid'}
              aria-label="Editor static width in pixels"
              oninput={(ev) => onUpdateSetting('editorMaxWidth', Number((ev.currentTarget as HTMLInputElement).value))}
            />
            <span class="range-val" id="set-editor-max-width-val">{settings.editorMaxWidth}px</span>
          </div>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Auto-Save Edits</span>
            <span class="setting-desc">Save changes automatically after 30 s idle or when switching away from an open file</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-auto-save"
              checked={settings.autoSave}
              onchange={(ev) => onUpdateSetting('autoSave', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Split Scroll Sync</span>
            <span class="setting-desc">Keep editor and preview aligned on AST anchors</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-scroll-sync"
              checked={settings.scrollSync}
              onchange={(ev) => onUpdateSetting('scrollSync', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Editor Line Numbers</span>
            <span class="setting-desc">Show monospace line gutter in Split and Write modes</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-line-numbers"
              checked={settings.lineNumbers}
              onchange={(ev) => onUpdateSetting('lineNumbers', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Editor Line Wrap</span>
            <span class="setting-desc">Wrap long prose lines inside the editor pane</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-line-wrap"
              checked={settings.lineWrap}
              onchange={(ev) => onUpdateSetting('lineWrap', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Font Scale</span>
            <span class="setting-desc">Adjust reading and editing scale (85%&ndash;130%)</span>
          </div>
          <div class="range-wrap">
            <input
              type="range"
              id="set-font-scale"
              min="85"
              max="130"
              step="5"
              value={settings.fontScale}
              aria-label="Font scale percentage"
              oninput={(ev) => onUpdateSetting('fontScale', Number((ev.currentTarget as HTMLInputElement).value))}
            />
            <span class="range-val" id="set-font-scale-val">{settings.fontScale}%</span>
          </div>
        </div>
      </div>

      <!-- System & File Associations -->
      <div>
        <div class="sheet-section-label">System &amp; File Associations</div>
        <div class="setting-row has-subrow">
          <div class="setting-info">
            <span class="setting-name">Default Markdown App</span>
            <span class="setting-desc">Take over Markdown extensions in your file browser</span>
          </div>
          <div class="assoc-action-wrap">
            <span class="assoc-status-pill" class:is-active={fileAssoc.registered} id="assoc-status-pill">
              <span class="assoc-status-dot" aria-hidden="true"></span>
              <span id="assoc-status-text">{fileAssoc.registered ? 'Default ✓' : 'Not default'}</span>
            </span>
            <button
              type="button"
              class="assoc-btn"
              class:is-registered={fileAssoc.registered}
              id="btn-set-default-md"
              aria-pressed={fileAssoc.registered}
              onclick={onRegisterAssoc}
            >
              {fileAssoc.registered ? 'Re-apply' : 'Set as Default'}
            </button>
          </div>
        </div>
        <div class="assoc-meta-row">
          <div class="assoc-ext-list" aria-label="Supported Markdown file extensions">
            {#each fileAssoc.extensions as ext (ext)}
              <span class="assoc-ext-chip">{ext}</span>
            {/each}
          </div>
          <div class="assoc-note" id="assoc-feedback">
            {fileAssoc.message}
            {#if !isWails && fileAssoc.registered}
              <button type="button" class="assoc-reset-link" onclick={onResetAssocPreview}>Reset preview</button>
            {/if}
          </div>
        </div>
      </div>

      <!-- Software Updates -->
      <div>
        <div class="sheet-section-label">Updates &amp; Verification</div>
        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Automatic Update Checks</span>
            <span class="setting-desc">Periodically check signed releases (opt-in, Ed25519 verified)</span>
          </div>
          <label class="toggle-switch">
            <input
              type="checkbox"
              id="set-auto-updates"
              checked={settings.autoCheckUpdates}
              onchange={(ev) => onUpdateSetting('autoCheckUpdates', (ev.currentTarget as HTMLInputElement).checked)}
            />
            <span class="toggle-slider"></span>
          </label>
        </div>

        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">Check for Updates</span>
            <span class="setting-desc">
              {#if updateStatus?.error}
                {updateStatus.error}
              {:else if updateStatus?.available}
                Version {updateStatus.latestVersion} ready to install
              {:else if updateStatus?.checkedAt}
                Up to date ({updateStatus.currentVersion}) · checked {updateStatus.checkedAt}
              {:else}
                Verify release manifest signature &amp; SHA-256 digest
              {/if}
            </span>
          </div>
          <div class="assoc-action-wrap">
            {#if updateStatus?.available}
              <button type="button" class="assoc-btn" onclick={onInstallUpdate}>Install</button>
            {/if}
            <button
              type="button"
              class="assoc-btn is-registered"
              id="btn-check-updates"
              disabled={checkingUpdates}
              onclick={onCheckUpdates}
            >
              {checkingUpdates ? 'Checking…' : 'Check for Updates'}
            </button>
          </div>
        </div>
      </div>
      <!-- Diagnostics & Benchmarks -->
      <div>
        <div class="sheet-section-label">Diagnostics &amp; Benchmarks</div>
        <div class="setting-row">
          <div class="setting-info">
            <span class="setting-name">400 KB Stress Test Document</span>
            <span class="setting-desc">Open a synthetic ~420 KB corpus to verify instant render &amp; scroll lock</span>
          </div>
          <div class="assoc-action-wrap">
            <button
              type="button"
              class="assoc-btn is-registered"
              id="btn-stress-doc"
              onclick={() => {
                onOpenStressDoc();
                onClose();
              }}
            >
              Open Stress Doc
            </button>
          </div>
        </div>
      </div>
    </div>

    <div class="sheet-footer">
      <div class="sheet-footer-left">
        <span>All settings apply live &middot; 100% offline</span>
        <button type="button" class="sheet-link-btn" id="btn-settings-shortcuts" onclick={onOpenShortcuts}>
          Keyboard Shortcuts
        </button>
      </div>
      <button type="button" class="sheet-done-btn" id="btn-settings-done" onclick={onClose}>Done</button>
    </div>
  </div>
</div>
