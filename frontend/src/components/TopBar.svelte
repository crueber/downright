<script lang="ts">
  import type { TabDocument, ThemeInfo, ViewMode } from '../lib/types';

  interface Props {
    singleTab: TabDocument | null;
    hasTabBar: boolean;
    folderActive: boolean;
    folderSidebarOpen: boolean;
    mode: ViewMode;
    isPlainText: boolean;
    tocOpen: boolean;
    findOpen: boolean;
    settingsOpen: boolean;
    themeMenuOpen: boolean;
    recentOpen: boolean;
    recentCount: number;
    activeTheme: ThemeInfo;
    isFluidActive: boolean;
    focusMode: boolean;
    widthTooltip: string;
    readProgressPct: number;
    onCloseTab: (id: string) => void;
    onNewTab: () => void;
    onOpenFile: () => void;
    onOpenFolder: () => void;
    onToggleFolderSidebar: () => void;
    onToggleRecent: () => void;
    onSetMode: (mode: ViewMode) => void;
    onToggleToc: () => void;
    onToggleFind: () => void;
    onToggleWidth: () => void;
    onToggleFocus: () => void;
    onToggleThemeMenu: () => void;
    onExportHtml: () => void;
    onPrint: () => void;
    onOpenSettings: () => void;
  }

  let {
    singleTab,
    hasTabBar,
    folderActive,
    folderSidebarOpen,
    mode,
    isPlainText,
    tocOpen,
    findOpen,
    settingsOpen,
    themeMenuOpen,
    recentOpen,
    recentCount,
    activeTheme,
    isFluidActive,
    focusMode,
    widthTooltip,
    readProgressPct,
    onCloseTab,
    onNewTab,
    onOpenFile,
    onOpenFolder,
    onToggleFolderSidebar,
    onToggleRecent,
    onSetMode,
    onToggleToc,
    onToggleFind,
    onToggleWidth,
    onToggleFocus,
    onToggleThemeMenu,
    onExportHtml,
    onPrint,
    onOpenSettings
  }: Props = $props();
</script>

<header class="topbar">
  <div class="topbar-left">
    <span class="brand-mark" title="Downright — Editorial Markdown">
      <span class="brand-dot" aria-hidden="true"></span>
      <span>Downright</span>
    </span>
    <span class="topbar-sep" aria-hidden="true"></span>

    {#if !hasTabBar && singleTab && (!folderActive || !folderSidebarOpen)}
      <div class="single-doc-pill" title={singleTab.path || singleTab.title}>
        {#if singleTab.dirty}
          <span class="tab-dirty" aria-label="Unsaved changes"></span>
        {/if}
        {#if singleTab.kind === 'plaintext'}
          <span class="tab-kind-badge" aria-label="Plain text">TXT</span>
        {/if}
        <span class="single-doc-title">{singleTab.title}</span>
        {#if singleTab.dirty}
          <button
            type="button"
            class="tab-close"
            aria-label={`Close ${singleTab.title}`}
            onclick={() => onCloseTab(singleTab.id)}
          >
            &times;
          </button>
        {/if}
      </div>
    {/if}

    <button
      type="button"
      class="tab-action-btn"
      id="btn-new-tab"
      title="New document (⌘/Ctrl+N)"
      aria-label="New document"
      onclick={onNewTab}
    >
      +
    </button>
    <button
      type="button"
      class="tab-action-btn"
      id="btn-open-file"
      title="Open Markdown file (⌘/Ctrl+O)"
      onclick={onOpenFile}
    >
      Open&hellip;
    </button>
    <button
      type="button"
      class="tab-action-btn"
      class:is-active={folderActive && folderSidebarOpen}
      id="btn-open-folder"
      title="Open folder workspace (⌘/Ctrl+Alt+O)"
      onclick={onOpenFolder}
    >
      Folder&hellip;
    </button>
    <button
      type="button"
      class="tab-action-btn"
      class:is-active={recentOpen}
      id="btn-recent-files"
      aria-haspopup="menu"
      aria-expanded={recentOpen}
      title="Recent files (⌘/Ctrl+Shift+O)"
      onclick={(ev) => {
        ev.stopPropagation();
        onToggleRecent();
      }}
    >
      Recent{#if recentCount > 0} ({recentCount}){/if}
    </button>
  </div>

  <div class="topbar-right">
    {#if isPlainText}
      <div class="mode-pill mode-pill-plaintext" role="status" aria-label="Plain text editor mode">
        <span class="mode-plaintext-label">Plain Text</span>
      </div>
    {:else}
      <div class="mode-pill" role="group" aria-label="View mode">
        <button
          type="button"
          class="mode-btn"
          class:is-active={mode === 'viewer'}
          id="mode-viewer"
          title="Read mode (⌘/Ctrl+1)"
          onclick={() => onSetMode('viewer')}
        >
          Read
        </button>
        <button
          type="button"
          class="mode-btn"
          class:is-active={mode === 'split'}
          id="mode-split"
          title="Split mode (⌘/Ctrl+2)"
          onclick={() => onSetMode('split')}
        >
          Split
        </button>
        <button
          type="button"
          class="mode-btn"
          class:is-active={mode === 'editor'}
          id="mode-editor"
          title="Write mode (⌘/Ctrl+3)"
          onclick={() => onSetMode('editor')}
        >
          Write
        </button>
      </div>
    {/if}

    <div class="icon-group">
      {#if folderActive}
        <button
          type="button"
          class="icon-btn"
          class:is-active={folderSidebarOpen}
          id="btn-folder-sidebar"
          aria-pressed={folderSidebarOpen}
          title="Toggle folder sidebar (⌘/Ctrl+B)"
          aria-label="Toggle folder sidebar"
          onclick={onToggleFolderSidebar}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M3 7v11a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-7l-2-2H5a2 2 0 0 0-2 2z" />
          </svg>
        </button>
      {/if}
      {#if !isPlainText}
        <button
          type="button"
          class="icon-btn"
          id="btn-toc"
          aria-pressed={tocOpen}
          title="Toggle outline (⌘/Ctrl+\)"
          aria-label="Toggle outline"
          onclick={onToggleToc}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <line x1="8" y1="6" x2="21" y2="6" /><line x1="8" y1="12" x2="21" y2="12" /><line x1="8" y1="18" x2="21" y2="18" />
            <circle cx="4" cy="6" r="1" /><circle cx="4" cy="12" r="1" /><circle cx="4" cy="18" r="1" />
          </svg>
        </button>
      {/if}

      <button
        type="button"
        class="icon-btn"
        id="btn-find"
        aria-pressed={findOpen}
        title="Find in document (⌘/Ctrl+F)"
        aria-label="Find in document"
        onclick={onToggleFind}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
          <circle cx="11" cy="11" r="7" /><line x1="20" y1="20" x2="16.2" y2="16.2" />
        </svg>
      </button>

      <button
        type="button"
        class="icon-btn"
        class:is-active={isFluidActive}
        id="btn-width-toggle"
        aria-pressed={isFluidActive}
        title={widthTooltip}
        aria-label="Toggle fluid or static width"
        onclick={onToggleWidth}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <line x1="4" y1="5" x2="4" y2="19" /><line x1="20" y1="5" x2="20" y2="19" />
          <polyline points="9 9 6 12 9 15" /><polyline points="15 9 18 12 15 15" />
          <line x1="6.5" y1="12" x2="17.5" y2="12" />
        </svg>
      </button>

      <button
        type="button"
        class="icon-btn"
        class:is-active={focusMode}
        id="btn-focus"
        aria-pressed={focusMode}
        title="Focus mode (⌘/Ctrl+Shift+F)"
        aria-label="Toggle focus mode"
        onclick={onToggleFocus}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M4 9V5a1 1 0 0 1 1-1h4" />
          <path d="M15 4h4a1 1 0 0 1 1 1v4" />
          <path d="M20 15v4a1 1 0 0 1-1 1h-4" />
          <path d="M9 20H5a1 1 0 0 1-1-1v-4" />
          <circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none" />
        </svg>
      </button>

      <button
        type="button"
        class="icon-btn theme-btn"
        id="btn-theme"
        aria-haspopup="menu"
        aria-expanded={themeMenuOpen}
        title="Theme & Typography"
        aria-label="Choose theme"
        onclick={(ev) => {
          ev.stopPropagation();
          onToggleThemeMenu();
        }}
      >
        <span class="theme-swatch-dot" aria-hidden="true"></span>
        <span>{activeTheme.shortName}</span>
      </button>

      {#if !isPlainText}
        <button
          type="button"
          class="icon-btn"
          id="btn-export"
          title="Export standalone HTML"
          aria-label="Export standalone HTML"
          onclick={onExportHtml}
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" />
          </svg>
        </button>
      {/if}

      <button
        type="button"
        class="icon-btn"
        id="btn-print"
        title="Print document"
        aria-label="Print document"
        onclick={onPrint}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <polyline points="6 9 6 2 18 2 18 9" /><path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2" /><rect x="6" y="14" width="12" height="8" />
        </svg>
      </button>

      <button
        type="button"
        class="icon-btn"
        id="btn-settings"
        aria-pressed={settingsOpen}
        title="Settings (⌘/Ctrl+,)"
        aria-label="Settings"
        onclick={onOpenSettings}
      >
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="3" /><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
        </svg>
      </button>
    </div>
  </div>

  {#if !hasTabBar}
    <div class="read-progress-track" aria-hidden="true">
      <div class="read-progress-fill" style={`width: ${readProgressPct.toFixed(1)}%`}></div>
    </div>
  {/if}
</header>
