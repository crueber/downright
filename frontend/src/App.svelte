<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import ConflictBanner from './components/ConflictBanner.svelte';
  import EditorPane from './components/EditorPane.svelte';
  import FindBar from './components/FindBar.svelte';
  import PreviewPane from './components/PreviewPane.svelte';
  import SettingsSheet from './components/SettingsSheet.svelte';
  import StatusBar from './components/StatusBar.svelte';
  import ThemePopover from './components/ThemePopover.svelte';
  import TocRail from './components/TocRail.svelte';
  import TopBar from './components/TopBar.svelte';
  import UpdateBanner from './components/UpdateBanner.svelte';
  import { bridge } from './lib/bridge';
  import { BUILTIN_THEMES, DEFAULT_SETTINGS, applyTheme, applyTypographyAndWidth } from './lib/theme';
  import type {
    DocStats,
    FileAssocStatus,
    MarkdownSettings,
    MenuActionType,
    RenderResult,
    TabDocument,
    ThemeInfo,
    TocItem,
    UpdateStatus,
    ViewMode
  } from './lib/types';

  let tabs = $state<TabDocument[]>([]);
  let activeTabId = $state('');
  let mode = $state<ViewMode>('viewer');
  let tocOpen = $state(false);
  let settingsOpen = $state(false);
  let themeMenuOpen = $state(false);
  let findOpen = $state(false);
  let findQuery = $state('');
  let findActiveIdx = $state(0);
  let findTotal = $state(0);

  let settings = $state<MarkdownSettings>({ ...DEFAULT_SETTINGS });
  let themes = $state<ThemeInfo[]>([...BUILTIN_THEMES]);
  let isDark = $state(false);
  let themeVersion = $state('alabaster:0');
  let themeApplySeq = 0;

  let fileAssoc = $state<FileAssocStatus>({
    registered: false,
    supported: true,
    platform: '',
    extensions: ['.md', '.markdown', '.mdown', '.mkd'],
    message:
      'Double-clicking Markdown files opens them directly in Downright (macOS Launch Services / Linux xdg-mime / Windows Default Apps).'
  });
  let updateStatus = $state<UpdateStatus | null>(null);
  let checkingUpdates = $state(false);
  let isWails = $state(false);

  let splitRatio = $state(0.48);
  let sashDragging = $state(false);
  let readProgressPct = $state(0);
  let activeHeadingId = $state('');

  let stageEl: HTMLElement | undefined = $state();
  let editorComp: EditorPane | undefined = $state();
  let previewComp: PreviewPane | undefined = $state();
  let findBarComp: FindBar | undefined = $state();

  // Scroll sync lock
  let syncLockOwner: 'editor' | 'preview' | null = null;
  let syncLockUntil = 0;

  // Single-flight coalescing render queue so incremental patches never arrive out of order
  let renderInFlight = false;
  let pendingRender: { tab: TabDocument; forceFull: boolean; revealLine?: number } | null = null;
  let unsubEvents: (() => void) | undefined;

  const activeTab = $derived.by(
    () => tabs.find((t) => t.id === activeTabId) ?? tabs[0] ?? null
  );

  const activeRender = $derived<RenderResult | null>(activeTab?.lastRender ?? null);

  const activeStats = $derived<DocStats>(
    activeRender?.stats ?? {
      lines: 0,
      words: 0,
      bytes: 0,
      blocks: 0,
      readMinutes: 1,
      remoteImagesBlocked: 0,
      hasMath: false,
      hasMermaid: false
    }
  );

  const activeToc = $derived<TocItem[]>(activeRender?.toc ?? []);

  const activeTheme = $derived.by(
    () => themes.find((t) => t.id === settings.theme) ?? themes[0] ?? BUILTIN_THEMES[0]
  );

  const isFluidActive = $derived.by(() => {
    if (mode === 'viewer') return settings.viewerWidth === 'fluid';
    if (mode === 'editor') return settings.editorWidth === 'fluid';
    return settings.viewerWidth === 'fluid' && settings.editorWidth === 'fluid';
  });

  const widthTooltip = $derived.by(() => {
    const vLabel = settings.viewerWidth === 'fluid' ? 'Fluid' : `${settings.viewerMaxWidth}px`;
    const eLabel = settings.editorWidth === 'fluid' ? 'Fluid' : `${settings.editorMaxWidth}px`;
    return `Toggle fluid/static width (Alt+W) — Viewer: ${vLabel} · Editor: ${eLabel}`;
  });

  const hasDirtyTabs = $derived(tabs.some((t) => t.dirty));

  const editorFlexStyle = $derived(
    mode === 'split' ? `flex: 0 0 ${Math.max(22, Math.min(78, splitRatio * 100)).toFixed(2)}%;` : ''
  );
  const previewFlexStyle = $derived(mode === 'split' ? 'flex: 1 1 0%;' : '');

  async function renderTab(tab: TabDocument, forceFull = false, revealLine?: number): Promise<void> {
    if (renderInFlight) {
      pendingRender = {
        tab,
        forceFull: Boolean(pendingRender?.tab.id === tab.id && pendingRender.forceFull) || forceFull,
        revealLine: revealLine ?? (pendingRender?.tab.id === tab.id ? pendingRender.revealLine : undefined)
      };
      return;
    }

    renderInFlight = true;
    try {
      let current: { tab: TabDocument; forceFull: boolean; revealLine?: number } | null = {
        tab,
        forceFull,
        revealLine
      };
      while (current) {
        const { tab: currentTab, forceFull: currentForce, revealLine: currentRevealLine } = current;
        const result = await bridge.renderDocument(
          currentTab.id,
          currentTab.content,
          settings,
          currentForce
        );
        currentTab.lastRender = result;
        if (
          currentTab.id === activeTabId &&
          result.toc.length > 0 &&
          !result.toc.some((h) => h.id === activeHeadingId)
        ) {
          activeHeadingId = result.toc[0].id;
        }

        if (
          mode === 'split' &&
          settings.scrollSync &&
          currentRevealLine !== undefined &&
          currentTab.id === activeTabId
        ) {
          await tick();
          syncLockOwner = 'editor';
          syncLockUntil = Date.now() + 200;
          previewComp?.revealLine(currentRevealLine, editorComp?.getCursorViewportRatio() ?? 0.35);
        }

        current = pendingRender;
        pendingRender = null;
      }

      if (findOpen && findQuery.trim()) {
        await runFind(findActiveIdx);
      }
    } finally {
      renderInFlight = false;
    }
  }

  async function applyActiveTheme(themeId: string): Promise<void> {
    let def = themes.find((t) => t.id === themeId);
    if (!def || (!def.builtin && !def.tokens)) {
      const fetched = await bridge.getTheme(themeId);
      if (fetched) def = fetched;
    }
    isDark = applyTheme(themeId, def);
    themeVersion = `${themeId}:${++themeApplySeq}`;
  }

  function updateSetting<K extends keyof MarkdownSettings>(
    key: K,
    value: MarkdownSettings[K]
  ): void {
    settings = { ...settings, [key]: value };
    applyTypographyAndWidth(settings);
    void bridge.updateConfig({ [key]: value });

    const renderAffecting: Array<keyof MarkdownSettings> = [
      'frontmatter',
      'callouts',
      'math',
      'mermaid',
      'rawHtml',
      'remoteImages'
    ];
    if (renderAffecting.includes(key) && activeTab) {
      void renderTab(activeTab, true);
    }
  }

  async function selectTheme(themeId: string): Promise<void> {
    settings = { ...settings, theme: themeId };
    await applyActiveTheme(themeId);
    void bridge.updateConfig({ theme: themeId });
  }

  function selectTab(id: string): void {
    activeTabId = id;
    readProgressPct = 0;
    const tab = tabs.find((t) => t.id === id);
    if (!tab) return;
    if (!tab.lastRender || tab.lastRender.incremental) {
      void renderTab(tab, true);
    } else {
      activeHeadingId = tab.lastRender.toc[0]?.id ?? '';
      if (findOpen && findQuery.trim()) {
        queueMicrotask(() => void runFind(0));
      }
    }
  }

  async function closeTab(id: string): Promise<void> {
    if (tabs.length <= 1) return;
    const idx = tabs.findIndex((t) => t.id === id);
    if (idx === -1) return;

    await bridge.closeDocument(id);
    editorComp?.dropTabState(id);
    tabs = tabs.filter((t) => t.id !== id);
    if (activeTabId === id) {
      const next = tabs[Math.max(0, idx - 1)];
      if (next) selectTab(next.id);
    }
  }

  async function createNewTab(): Promise<void> {
    const doc = await bridge.newDocument();
    tabs = [...tabs, doc];
    selectTab(doc.id);
    if (mode === 'viewer') setMode('split');
    queueMicrotask(() => editorComp?.focus());
  }

  async function openFile(): Promise<void> {
    const doc = await bridge.openFileDialog();
    if (!doc) return;
    const existing = tabs.find((t) => t.path && doc.path && t.path === doc.path && t.id === doc.id);
    if (existing) {
      selectTab(existing.id);
      return;
    }
    tabs = [...tabs, doc];
    selectTab(doc.id);
  }

  async function openStressDoc(): Promise<void> {
    const existing = tabs.find((t) => t.id === 'tab-stress-400kb');
    if (existing) {
      selectTab(existing.id);
      return;
    }
    const doc = await bridge.getStressDocument();
    tabs = [...tabs, doc];
    selectTab(doc.id);
  }

  async function saveActiveTab(saveAs = false): Promise<void> {
    const tab = activeTab;
    if (!tab) return;
    const res = saveAs
      ? await bridge.saveDocumentAs(tab.id, tab.content)
      : await bridge.saveDocument(tab.id, tab.content);
    if (!res) return;
    tab.dirty = res.dirty;
    if (res.path) tab.path = res.path;
    if (res.title) tab.title = res.title;
    tab.externalModified = false;
  }

  function setMode(nextMode: ViewMode): void {
    const prevMode = mode;
    const prevPreviewLine = prevMode === 'viewer' ? (previewComp?.getTopLine() ?? 1) : 1;
    const prevEditorLine = prevMode === 'editor' ? (editorComp?.getScrollInfo().topLine ?? 1) : 1;

    mode = nextMode;
    readProgressPct = 0;
    requestAnimationFrame(() => {
      if (nextMode === 'split' || nextMode === 'editor') {
        editorComp?.requestMeasure();
      }
      if (nextMode === 'split' && settings.scrollSync) {
        if (prevMode === 'viewer') {
          syncLockOwner = 'preview';
          syncLockUntil = Date.now() + 200;
          editorComp?.scrollToLineTop(prevPreviewLine);
        } else if (prevMode === 'editor') {
          syncLockOwner = 'editor';
          syncLockUntil = Date.now() + 200;
          previewComp?.scrollToLine(prevEditorLine);
        }
      }

      if (nextMode === 'editor' && editorComp) {
        const info = editorComp.getScrollInfo();
        readProgressPct = info.maxScroll > 0 ? (info.scrollTop / info.maxScroll) * 100 : 0;
      } else if (previewComp) {
        const info = previewComp.getScrollInfo();
        readProgressPct = info.maxScroll > 0 ? (info.scrollTop / info.maxScroll) * 100 : 0;
      }
      if (findOpen && findQuery.trim()) {
        void runFind(findActiveIdx);
      }
    });
  }

  function toggleWidthContextual(): void {
    if (mode === 'viewer') {
      updateSetting('viewerWidth', settings.viewerWidth === 'fluid' ? 'static' : 'fluid');
    } else if (mode === 'editor') {
      updateSetting('editorWidth', settings.editorWidth === 'fluid' ? 'static' : 'fluid');
    } else {
      const targetFluid = settings.viewerWidth !== 'fluid' || settings.editorWidth !== 'fluid';
      const next: 'fluid' | 'static' = targetFluid ? 'fluid' : 'static';
      settings = { ...settings, viewerWidth: next, editorWidth: next };
      applyTypographyAndWidth(settings);
      void bridge.updateConfig({ viewerWidth: next, editorWidth: next });
    }
  }

  function handleEditorChange(nextContent: string, cursorLine: number): void {
    const tab = activeTab;
    if (!tab) return;
    tab.content = nextContent;
    if (!tab.dirty) tab.dirty = true;
    void renderTab(tab, false, cursorLine);
  }

  function handleEditorScroll(info: {
    scrollTop: number;
    maxScroll: number;
    topLine: number;
    topLineFloat: number;
    totalLines: number;
  }): void {
    if (mode === 'editor') {
      readProgressPct = info.maxScroll > 0 ? Math.min(100, (info.scrollTop / info.maxScroll) * 100) : 0;
      const toc = activeToc;
      if (toc.length > 0) {
        let active = toc[0].id;
        for (const item of toc) {
          if (item.lineStart <= info.topLine + 2) active = item.id;
          else break;
        }
        activeHeadingId = active;
      }
      return;
    }

    if (mode === 'split' && settings.scrollSync && previewComp) {
      const now = Date.now();
      if (syncLockOwner === 'preview' && now < syncLockUntil) return;
      syncLockOwner = 'editor';
      syncLockUntil = now + 180;

      if (info.scrollTop <= 1) {
        previewComp.scrollToRatio(0);
      } else if (info.maxScroll > 0 && info.scrollTop >= info.maxScroll - 1) {
        previewComp.scrollToRatio(1);
      } else {
        previewComp.scrollToLine(info.topLineFloat);
      }
    }
  }

  function handlePreviewScroll(info: {
    scrollTop: number;
    maxScroll: number;
    topLine: number;
  }): void {
    if (mode !== 'editor') {
      readProgressPct = info.maxScroll > 0 ? Math.min(100, (info.scrollTop / info.maxScroll) * 100) : 0;
    }

    if (mode === 'split' && settings.scrollSync && editorComp) {
      const now = Date.now();
      if (syncLockOwner === 'editor' && now < syncLockUntil) return;
      syncLockOwner = 'preview';
      syncLockUntil = now + 180;

      if (info.scrollTop <= 1) {
        editorComp.scrollToRatio(0);
      } else if (info.maxScroll > 0 && info.scrollTop >= info.maxScroll - 1) {
        editorComp.scrollToRatio(1);
      } else {
        editorComp.scrollToLineTop(info.topLine);
      }
    }
  }

  function handleJumpToHeading(item: TocItem): void {
    if (mode === 'viewer' || mode === 'split') {
      previewComp?.scrollToHeading(item.id);
    }
    if (mode === 'editor' || mode === 'split') {
      editorComp?.scrollToLine(item.lineStart, mode === 'editor');
    }
    activeHeadingId = item.id;
  }

  function openFind(): void {
    findOpen = true;
    void findBarComp?.focusInput();
    if (findQuery.trim()) {
      void runFind(findActiveIdx);
    }
  }

  function closeFind(): void {
    findOpen = false;
    previewComp?.clearFindHighlights();
    findTotal = 0;
    findActiveIdx = 0;
  }

  async function runFind(targetIdx: number): Promise<void> {
    const tab = activeTab;
    const q = findQuery.trim();
    if (!tab || !q) {
      previewComp?.clearFindHighlights();
      findTotal = 0;
      findActiveIdx = 0;
      return;
    }

    if (mode === 'editor') {
      previewComp?.clearFindHighlights();
      const res = await bridge.searchDocument(tab.id, tab.content, q);
      findTotal = res.count;
      if (res.count === 0) {
        findActiveIdx = 0;
        return;
      }
      findActiveIdx = ((targetIdx % res.count) + res.count) % res.count;
      const match = res.matches[findActiveIdx];
      if (match) {
        editorComp?.selectRange(match.index, match.index + q.length);
      }
    } else {
      const count = previewComp?.applyFindHighlights(q, targetIdx) ?? 0;
      findTotal = count;
      findActiveIdx = count === 0 ? 0 : ((targetIdx % count) + count) % count;
    }
  }

  async function handleExportHtml(): Promise<void> {
    const tab = activeTab;
    if (!tab) return;
    const html = activeRender?.html ?? '';
    await bridge.exportHtml(tab, html, settings);
  }

  async function handleReloadActive(): Promise<void> {
    const tab = activeTab;
    if (!tab) return;
    const reloaded = await bridge.reloadDocument(tab.id);
    if (reloaded) {
      tab.content = reloaded.content;
      tab.dirty = false;
      tab.externalModified = false;
      await renderTab(tab, true);
    } else {
      tab.externalModified = false;
    }
  }

  async function handleRegisterAssoc(): Promise<void> {
    fileAssoc = await bridge.registerFileAssociations();
  }

  async function handleResetAssocPreview(): Promise<void> {
    fileAssoc = await bridge.resetFileAssociationsPreview();
  }

  async function handleCheckUpdates(): Promise<void> {
    checkingUpdates = true;
    try {
      updateStatus = await bridge.checkForUpdates();
    } finally {
      checkingUpdates = false;
    }
  }

  async function handleInstallUpdate(): Promise<void> {
    if (!updateStatus) return;
    updateStatus = { ...updateStatus, installing: true };
    try {
      await bridge.installUpdate();
    } catch (err) {
      updateStatus = {
        ...updateStatus,
        installing: false,
        error: err instanceof Error ? err.message : 'Update failed'
      };
    }
  }

  function handleMenuAction(action: MenuActionType): void {
    switch (action) {
      case 'new':
        void createNewTab();
        break;
      case 'open':
        void openFile();
        break;
      case 'save':
        void saveActiveTab(false);
        break;
      case 'save-as':
        void saveActiveTab(true);
        break;
      case 'close-tab':
        if (activeTab) void closeTab(activeTab.id);
        break;
      case 'find':
        openFind();
        break;
      case 'toggle-toc':
        tocOpen = !tocOpen;
        break;
      case 'toggle-width':
        toggleWidthContextual();
        break;
      case 'mode-viewer':
        setMode('viewer');
        break;
      case 'mode-split':
        setMode('split');
        break;
      case 'mode-editor':
        setMode('editor');
        break;
      case 'export-html':
        void handleExportHtml();
        break;
      case 'print':
        window.print();
        break;
      case 'settings':
        settingsOpen = !settingsOpen;
        break;
    }
  }

  // Split sash dragging
  function startSashDrag(ev: MouseEvent): void {
    ev.preventDefault();
    sashDragging = true;
    document.body.style.cursor = 'col-resize';
  }

  function handleWindowMouseMove(ev: MouseEvent): void {
    if (!sashDragging || !stageEl) return;
    const rect = stageEl.getBoundingClientRect();
    if (rect.width <= 0) return;
    const ratio = (ev.clientX - rect.left) / rect.width;
    splitRatio = Math.max(0.24, Math.min(0.76, ratio));
  }

  function handleWindowMouseUp(): void {
    if (!sashDragging) return;
    sashDragging = false;
    document.body.style.cursor = '';
  }

  function handleSashKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'ArrowLeft') {
      ev.preventDefault();
      splitRatio = Math.max(0.24, splitRatio - 0.03);
    } else if (ev.key === 'ArrowRight') {
      ev.preventDefault();
      splitRatio = Math.min(0.76, splitRatio + 0.03);
    }
  }

  function handleGlobalKeydown(ev: KeyboardEvent): void {
    const mod = ev.metaKey || ev.ctrlKey;
    if (mod && !ev.altKey) {
      if (ev.key === '1') {
        ev.preventDefault();
        setMode('viewer');
        return;
      }
      if (ev.key === '2') {
        ev.preventDefault();
        setMode('split');
        return;
      }
      if (ev.key === '3') {
        ev.preventDefault();
        setMode('editor');
        return;
      }
      if (ev.key === '\\') {
        ev.preventDefault();
        tocOpen = !tocOpen;
        return;
      }
      if (ev.key.toLowerCase() === 'f') {
        ev.preventDefault();
        openFind();
        return;
      }
      if (ev.key === ',') {
        ev.preventDefault();
        settingsOpen = !settingsOpen;
        return;
      }
      if (ev.key.toLowerCase() === 'o') {
        ev.preventDefault();
        void openFile();
        return;
      }
      if (ev.key.toLowerCase() === 's') {
        ev.preventDefault();
        void saveActiveTab(ev.shiftKey);
        return;
      }
      if (ev.key.toLowerCase() === 'n') {
        ev.preventDefault();
        void createNewTab();
        return;
      }
    }

    if (ev.altKey && !ev.metaKey && !ev.ctrlKey && ev.key.toLowerCase() === 'w') {
      ev.preventDefault();
      toggleWidthContextual();
      return;
    }

    if (ev.key === 'Escape') {
      if (settingsOpen) {
        settingsOpen = false;
      } else if (themeMenuOpen) {
        themeMenuOpen = false;
      } else if (findOpen) {
        closeFind();
      }
    }
  }

  onMount(async () => {
    window.addEventListener('mousemove', handleWindowMouseMove);
    window.addEventListener('mouseup', handleWindowMouseUp);
    document.addEventListener('keydown', handleGlobalKeydown);

    const boot = await bridge.bootstrap();
    isWails = boot.isWails;
    settings = boot.config;
    themes = boot.themes;
    fileAssoc = boot.fileAssoc;
    tabs = boot.tabs;

    applyTypographyAndWidth(settings);
    await applyActiveTheme(settings.theme);

    const firstId = boot.activeTabId || boot.tabs[0]?.id || '';
    if (firstId) {
      selectTab(firstId);
    }

    unsubEvents = bridge.subscribeEvents({
      onOpenFile(doc) {
        const existing = tabs.find((t) => t.id === doc.id || (t.path && doc.path && t.path === doc.path));
        if (existing) {
          existing.content = doc.content;
          existing.dirty = doc.dirty;
          selectTab(existing.id);
          void renderTab(existing, true);
        } else {
          tabs = [...tabs, doc];
          selectTab(doc.id);
        }
      },
      onExternalChange(payload) {
        const target = tabs.find((t) => t.id === payload.id || (t.path && t.path === payload.path));
        if (!target) return;
        if (!target.dirty && typeof payload.content === 'string') {
          target.content = payload.content;
          target.externalModified = false;
          void renderTab(target, true);
        } else {
          target.externalModified = true;
        }
      },
      onUpdateAvailable(status) {
        updateStatus = status;
      },
      onMenuAction(action) {
        handleMenuAction(action);
      }
    });
  });

  onDestroy(() => {
    window.removeEventListener('mousemove', handleWindowMouseMove);
    window.removeEventListener('mouseup', handleWindowMouseUp);
    document.removeEventListener('keydown', handleGlobalKeydown);
    unsubEvents?.();
  });
</script>

<div class="app-shell">
  <TopBar
    {tabs}
    activeTabId={activeTab?.id ?? ''}
    {mode}
    {tocOpen}
    {findOpen}
    {settingsOpen}
    {themeMenuOpen}
    {activeTheme}
    {isFluidActive}
    {widthTooltip}
    {readProgressPct}
    onSelectTab={selectTab}
    onCloseTab={(id) => void closeTab(id)}
    onNewTab={() => void createNewTab()}
    onOpenFile={() => void openFile()}
    onOpenStressDoc={() => void openStressDoc()}
    onSetMode={setMode}
    onToggleToc={() => (tocOpen = !tocOpen)}
    onToggleFind={() => (findOpen ? closeFind() : openFind())}
    onToggleWidth={toggleWidthContextual}
    onToggleThemeMenu={() => (themeMenuOpen = !themeMenuOpen)}
    onExportHtml={() => void handleExportHtml()}
    onPrint={() => window.print()}
    onOpenSettings={() => (settingsOpen = true)}
  />

  <UpdateBanner
    status={updateStatus}
    {hasDirtyTabs}
    onInstall={() => void handleInstallUpdate()}
    onDismiss={() => (updateStatus = null)}
  />

  <ConflictBanner
    visible={Boolean(activeTab?.externalModified)}
    fileName={activeTab?.title ?? ''}
    dirty={Boolean(activeTab?.dirty)}
    onReload={() => void handleReloadActive()}
    onKeep={() => {
      if (activeTab) activeTab.externalModified = false;
    }}
  />

  <div class="workspace">
    <TocRail
      open={tocOpen}
      items={activeToc}
      activeId={activeHeadingId}
      onJump={handleJumpToHeading}
    />

    <main bind:this={stageEl} class="stage" id="stage" data-mode={mode}>
      <FindBar
        bind:this={findBarComp}
        open={findOpen}
        query={findQuery}
        activeIdx={findActiveIdx}
        total={findTotal}
        onQueryChange={(q) => {
          findQuery = q;
          void runFind(0);
        }}
        onPrev={() => void runFind(findActiveIdx - 1)}
        onNext={() => void runFind(findActiveIdx + 1)}
        onClose={closeFind}
      />

      <EditorPane
        bind:this={editorComp}
        tabId={activeTab?.id ?? ''}
        content={activeTab?.content ?? ''}
        lineNumbers={settings.lineNumbers}
        lineWrap={settings.lineWrap}
        flexStyle={editorFlexStyle}
        onChange={handleEditorChange}
        onScroll={handleEditorScroll}
      />

      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="split-sash"
        class:is-dragging={sashDragging}
        id="split-sash"
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize editor and preview"
        tabindex="0"
        onmousedown={startSashDrag}
        onkeydown={handleSashKeydown}
      ></div>

      <PreviewPane
        bind:this={previewComp}
        tabId={activeTab?.id ?? ''}
        renderResult={activeRender}
        mathEnabled={settings.math}
        mermaidEnabled={settings.mermaid}
        {themeVersion}
        {isDark}
        flexStyle={previewFlexStyle}
        onActiveHeadingChange={(id) => (activeHeadingId = id)}
        onScroll={handlePreviewScroll}
        onOpenExternalUrl={(url) => void bridge.openExternalUrl(url)}
      />
    </main>
  </div>

  <StatusBar
    path={activeTab?.path || activeTab?.title || ''}
    stats={activeStats}
    parseMs={activeRender?.parseMs ?? 0}
    {settings}
    {mode}
  />
</div>

<ThemePopover
  open={themeMenuOpen}
  {themes}
  activeThemeId={settings.theme}
  onSelectTheme={(id) => void selectTheme(id)}
  onClose={() => (themeMenuOpen = false)}
/>

<SettingsSheet
  open={settingsOpen}
  {settings}
  {fileAssoc}
  {updateStatus}
  {checkingUpdates}
  {isWails}
  onUpdateSetting={updateSetting}
  onRegisterAssoc={() => void handleRegisterAssoc()}
  onResetAssocPreview={() => void handleResetAssocPreview()}
  onCheckUpdates={() => void handleCheckUpdates()}
  onInstallUpdate={() => void handleInstallUpdate()}
  onClose={() => (settingsOpen = false)}
/>
