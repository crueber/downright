<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte';
  import ConflictBanner from './components/ConflictBanner.svelte';
  import EditorPane from './components/EditorPane.svelte';
  import FindBar from './components/FindBar.svelte';
  import FolderRail from './components/FolderRail.svelte';
  import ImageLightbox from './components/ImageLightbox.svelte';
  import OpenTabsPopover from './components/OpenTabsPopover.svelte';
  import PreviewPane from './components/PreviewPane.svelte';
  import RecentFilesPopover from './components/RecentFilesPopover.svelte';
  import SettingsSheet from './components/SettingsSheet.svelte';
  import ShortcutsModal from './components/ShortcutsModal.svelte';
  import StatusBar from './components/StatusBar.svelte';
  import TabBar from './components/TabBar.svelte';
  import ThemePopover from './components/ThemePopover.svelte';
  import TocRail from './components/TocRail.svelte';
  import TopBar from './components/TopBar.svelte';
  import UnsavedChangesModal from './components/UnsavedChangesModal.svelte';
  import UpdateBanner from './components/UpdateBanner.svelte';
  import { bridge, classifyFileNameAndBytes, formatUnsupportedDropNotice } from './lib/bridge';
  import { formatShortcutCompact, isMacPlatform } from './lib/shortcuts';
  import { canInstallUpdate } from './lib/updatePolicy';
  import { BUILTIN_THEMES, DEFAULT_SETTINGS, applyTheme, applyTypographyAndWidth } from './lib/theme';
  import type {
    CloseConfirmRequest,
    CloseConfirmScope,
    DirtyDocSummary,
    DocStats,
    FileAssocStatus,
    FolderNode,
    FolderTree,
    LightboxState,
    MarkdownSettings,
    MenuActionType,
    RecentFile,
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
  let focusMode = $state(false);
  let settingsOpen = $state(false);
  let shortcutsOpen = $state(false);
  let themeMenuOpen = $state(false);
  let recentOpen = $state(false);
  let openTabsOpen = $state(false);
  let recentFiles = $state<RecentFile[]>([]);
  let recentError = $state('');
  let findOpen = $state(false);
  let lightbox = $state<LightboxState | null>(null);
  let findQuery = $state('');
  let findActiveIdx = $state(0);
  let findTotal = $state(0);

  const bootRoot = typeof document !== 'undefined' ? document.documentElement : null;
  const bootThemeId = bootRoot?.getAttribute('data-theme') || DEFAULT_SETTINGS.theme;
  const bootIsDark = bootRoot?.getAttribute('data-theme-mode') === 'dark';

  let settings = $state<MarkdownSettings>({
    ...DEFAULT_SETTINGS,
    theme: bootThemeId,
    proseFont: bootRoot?.getAttribute('data-prose') === 'sans' ? 'sans' : DEFAULT_SETTINGS.proseFont,
    viewerWidth: bootRoot?.getAttribute('data-viewer-width') === 'fluid' ? 'fluid' : DEFAULT_SETTINGS.viewerWidth,
    editorWidth: bootRoot?.getAttribute('data-editor-width') === 'fluid' ? 'fluid' : DEFAULT_SETTINGS.editorWidth
  });
  let themes = $state<ThemeInfo[]>([...BUILTIN_THEMES]);
  let isDark = $state(bootIsDark);
  let themeVersion = $state(`${bootThemeId}:0`);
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

  let folderTree = $state<FolderTree | null>(null);
  let folderSidebarOpen = $state(false);
  let unsavedPrompt = $state<{
    scope: CloseConfirmScope;
    targetTabId?: string;
    windowName?: string;
    docs: DirtyDocSummary[];
    pendingAction?: PendingFolderAction;
    restoreFolderOnCancel?: string | null;
  } | null>(null);
  let unsavedSaving = $state(false);
  let unsavedError = $state('');

  type PendingFolderAction =
    | { type: 'open-file'; path: string }
    | { type: 'open-folder-path'; path: string }
    | { type: 'open-folder-tree'; tree: FolderTree }
    | { type: 'close-folder' }
    | { type: 'close-buffer'; tabId: string }
    | { type: 'open-external-doc'; doc: TabDocument }
    | { type: 'new-doc' };

  const AUTO_SAVE_DEBOUNCE_MS = 30_000;
  const autoSaveTimers = new Map<string, ReturnType<typeof setTimeout>>();
  const autoSaveInFlight = new Map<string, Promise<boolean>>();

  const FOLDER_WIDTH_STORAGE_KEY = 'downright.ui.folderWidth';
  const DEFAULT_FOLDER_WIDTH = 248;
  const MIN_FOLDER_WIDTH = 176;
  const MAX_FOLDER_WIDTH = 420;

  function loadSavedFolderWidth(): number {
    if (typeof localStorage === 'undefined') return DEFAULT_FOLDER_WIDTH;
    try {
      const raw = Number(localStorage.getItem(FOLDER_WIDTH_STORAGE_KEY));
      if (Number.isFinite(raw) && raw >= MIN_FOLDER_WIDTH && raw <= MAX_FOLDER_WIDTH) {
        return Math.round(raw);
      }
    } catch {
      // Ignore storage failures
    }
    return DEFAULT_FOLDER_WIDTH;
  }

  function saveFolderWidth(width: number): void {
    if (typeof localStorage === 'undefined') return;
    try {
      localStorage.setItem(FOLDER_WIDTH_STORAGE_KEY, String(Math.round(width)));
    } catch {
      // Ignore storage failures
    }
  }

  let dropNotice = $state('');
  let dropNoticeTimer: ReturnType<typeof setTimeout> | undefined;
  let errorNotice = $state('');
  let errorNoticeTimer: ReturnType<typeof setTimeout> | undefined;
  let booted = $state(false);
  let browserDragDepth = $state(0);
  let isBrowserDragOver = $state(false);

  const TOC_WIDTH_STORAGE_KEY = 'downright.ui.tocWidth';
  const DEFAULT_TOC_WIDTH = 248;
  const MIN_TOC_WIDTH = 180;
  const MAX_TOC_WIDTH = 520;

  function loadSavedTocWidth(): number {
    if (typeof localStorage === 'undefined') return DEFAULT_TOC_WIDTH;
    try {
      const raw = Number(localStorage.getItem(TOC_WIDTH_STORAGE_KEY));
      if (Number.isFinite(raw) && raw >= MIN_TOC_WIDTH && raw <= MAX_TOC_WIDTH) {
        return Math.round(raw);
      }
    } catch {
      // Ignore storage failures
    }
    return DEFAULT_TOC_WIDTH;
  }

  function saveTocWidth(width: number): void {
    if (typeof localStorage === 'undefined') return;
    try {
      localStorage.setItem(TOC_WIDTH_STORAGE_KEY, String(Math.round(width)));
    } catch {
      // Ignore storage failures
    }
  }

  let splitRatio = $state(0.48);
  let sashDragging = $state(false);
  let folderWidth = $state(loadSavedFolderWidth());
  let folderSashDragging = $state(false);
  let tocWidth = $state(loadSavedTocWidth());
  let tocSashDragging = $state(false);
  let workspaceWidth = $state(1240);
  let readProgressPct = $state(0);
  let activeHeadingId = $state('');

  let workspaceEl: HTMLDivElement | undefined = $state();
  let stageEl: HTMLElement | undefined = $state();
  let editorComp: EditorPane | undefined = $state();
  let previewComp: PreviewPane | undefined = $state();
  let findBarComp: FindBar | undefined = $state();

  // Scroll sync lock & tab-switch bleed guard
  let syncLockOwner: 'editor' | 'preview' | null = null;
  let syncLockUntil = 0;
  let tabSwitchGuardUntil = 0;

  // Single-flight coalescing render queue so incremental patches never arrive out of order
  let renderInFlight = false;
  let pendingRender: { tab: TabDocument; forceFull: boolean; revealLine?: number } | null = null;
  let unsubEvents: (() => void) | undefined;

  const activeTab = $derived.by(
    () => tabs.find((t) => t.id === activeTabId) ?? tabs[0] ?? null
  );
  const folderActive = $derived(folderTree !== null);
  const hasTabBar = $derived(tabs.length >= 2);
  const isPlainText = $derived(activeTab?.kind === 'plaintext');
  const effectiveMode = $derived<ViewMode>(isPlainText ? 'editor' : mode);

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
    if (effectiveMode === 'viewer') return settings.viewerWidth === 'fluid';
    if (effectiveMode === 'editor') return settings.editorWidth === 'fluid';
    return settings.viewerWidth === 'fluid' && settings.editorWidth === 'fluid';
  });

  const widthTooltip = $derived.by(() => {
    const vLabel = settings.viewerWidth === 'fluid' ? 'Fluid' : `${settings.viewerMaxWidth}px`;
    const eLabel = settings.editorWidth === 'fluid' ? 'Fluid' : `${settings.editorMaxWidth}px`;
    return `Toggle fluid/static width (Alt+W) — Viewer: ${vLabel} · Editor: ${eLabel}`;
  });

  const hasDirtyTabs = $derived(tabs.some((t) => t.dirty));
  const openTabPaths = $derived(new Set(tabs.map((t) => t.path).filter(Boolean)));

  const editorFlexStyle = $derived(
    effectiveMode === 'split' ? `flex: 0 0 ${Math.max(22, Math.min(78, splitRatio * 100)).toFixed(2)}%;` : ''
  );
  const previewFlexStyle = $derived(effectiveMode === 'split' ? 'flex: 1 1 0%;' : '');

  function showDropNotice(msg: string): void {
    dropNotice = msg;
    if (dropNoticeTimer) clearTimeout(dropNoticeTimer);
    dropNoticeTimer = setTimeout(() => {
      dropNotice = '';
      dropNoticeTimer = undefined;
    }, 6500);
  }

  function dismissDropNotice(): void {
    if (dropNoticeTimer) {
      clearTimeout(dropNoticeTimer);
      dropNoticeTimer = undefined;
    }
    dropNotice = '';
  }

  function showErrorNotice(msg: string): void {
    errorNotice = msg;
    if (errorNoticeTimer) clearTimeout(errorNoticeTimer);
    errorNoticeTimer = setTimeout(() => {
      errorNotice = '';
      errorNoticeTimer = undefined;
    }, 8000);
  }

  function dismissErrorNotice(): void {
    if (errorNoticeTimer) {
      clearTimeout(errorNoticeTimer);
      errorNoticeTimer = undefined;
    }
    errorNotice = '';
  }

  function describeError(err: unknown, fallback: string): string {
    return err instanceof Error && err.message ? err.message : fallback;
  }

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
    let renderFailed = false;
    try {
      let current: { tab: TabDocument; forceFull: boolean; revealLine?: number } | null = {
        tab,
        forceFull,
        revealLine
      };
      while (current) {
        const { tab: currentTab, forceFull: currentForce, revealLine: currentRevealLine } = current;
        try {
          const result = await bridge.renderDocument(
            currentTab.id,
            currentTab.content,
            settings,
            currentForce,
            currentTab.kind ?? 'markdown'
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
            currentTab.kind !== 'plaintext' &&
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
        } catch (err) {
          renderFailed = true;
          pendingRender = null;
          showErrorNotice(describeError(err, 'Unable to render document.'));
          break;
        }

        current = pendingRender;
        pendingRender = null;
      }

      if (!renderFailed && findOpen && findQuery.trim()) {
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
    const persist = bridge.updateConfig({ [key]: value });
    const onPersistError = (err: unknown): void => {
      showErrorNotice(describeError(err, 'Unable to save settings.'));
    };

    if (key === 'autoSave') {
      void persist.catch(onPersistError);
      if (value) {
        for (const t of tabs) {
          if (t.dirty && t.path && !t.externalModified) scheduleAutoSave(t);
        }
      } else {
        cancelAllAutoSaveTimers();
      }
      return;
    }

    const renderAffecting: Array<keyof MarkdownSettings> = [
      'frontmatter',
      'callouts',
      'math',
      'mermaid',
      'rawHtml',
      'remoteImages'
    ];
    if (renderAffecting.includes(key) && activeTab) {
      const tab = activeTab;
      void persist
        .then(() => renderTab(tab, true))
        .catch(onPersistError);
    } else {
      void persist.catch(onPersistError);
    }
  }

  async function selectTheme(themeId: string): Promise<void> {
    const prevTheme = settings.theme;
    settings = { ...settings, theme: themeId };
    try {
      await applyActiveTheme(themeId);
      await bridge.updateConfig({ theme: themeId });
    } catch (err) {
      settings = { ...settings, theme: prevTheme };
      try {
        await applyActiveTheme(prevTheme);
      } catch {
        // Keep the visible error notice from the failed update.
      }
      showErrorNotice(describeError(err, 'Unable to switch theme.'));
    }
  }

  let lastTabCycleAt = 0;
  let lastTabCycleSource: 'menu' | 'keydown' | null = null;
  type ToggleSource = 'ui' | 'menu' | 'keydown';
  const folderToggleGate: { at: number; source: ToggleSource | null } = { at: 0, source: null };
  const focusToggleGate: { at: number; source: ToggleSource | null } = { at: 0, source: null };
  const shortcutsToggleGate: { at: number; source: ToggleSource | null } = { at: 0, source: null };

  const isMac = isMacPlatform();
  const focusShortcutLabel = formatShortcutCompact(['Mod', 'Shift', 'F'], isMac);

  function shouldSkipCrossSourceToggle(
    gate: { at: number; source: ToggleSource | null },
    source: ToggleSource
  ): boolean {
    const now = Date.now();
    if (source !== 'ui' && gate.source && gate.source !== source && now - gate.at < 80) {
      return true;
    }
    gate.at = now;
    gate.source = source;
    return false;
  }

  function setFocusMode(next: boolean): void {
    focusMode = next;
    if (next) {
      recentOpen = false;
      themeMenuOpen = false;
      openTabsOpen = false;
    }
    requestAnimationFrame(() => {
      editorComp?.requestMeasure();
      if (next && effectiveMode === 'editor') {
        editorComp?.focus();
      }
    });
  }

  function toggleFolderSidebar(source: ToggleSource = 'ui'): void {
    if (!folderActive) return;
    if (shouldSkipCrossSourceToggle(folderToggleGate, source)) return;
    folderSidebarOpen = !folderSidebarOpen;
    requestAnimationFrame(() => editorComp?.requestMeasure());
  }

  function toggleFocusMode(source: ToggleSource = 'ui'): void {
    if (shouldSkipCrossSourceToggle(focusToggleGate, source)) return;
    setFocusMode(!focusMode);
  }

  function toggleShortcutsModal(source: ToggleSource = 'ui'): void {
    if (unsavedPrompt || lightbox) return;
    if (shouldSkipCrossSourceToggle(shortcutsToggleGate, source)) return;
    const next = !shortcutsOpen;
    if (next) {
      settingsOpen = false;
      recentOpen = false;
      themeMenuOpen = false;
      openTabsOpen = false;
    }
    shortcutsOpen = next;
  }

  $effect(() => {
    if (!hasTabBar && openTabsOpen) {
      openTabsOpen = false;
    }
  });

  function clampFolderWidth(raw: number, containerW = workspaceEl?.clientWidth || workspaceWidth || 1240): number {
    const minAllowed = containerW < 640 ? 140 : MIN_FOLDER_WIDTH;
    const maxAllowed = Math.min(MAX_FOLDER_WIDTH, Math.max(minAllowed, Math.floor(containerW * 0.38)));
    return Math.round(Math.max(minAllowed, Math.min(maxAllowed, raw)));
  }

  function clampTocWidth(raw: number, containerW = workspaceEl?.clientWidth || workspaceWidth || 1240): number {
    const folderOffset = folderActive && folderSidebarOpen ? clampFolderWidth(folderWidth, containerW) : 0;
    const avail = Math.max(240, containerW - folderOffset);
    const minAllowed = containerW < 640 ? 140 : MIN_TOC_WIDTH;
    const maxAllowed = Math.min(MAX_TOC_WIDTH, Math.max(minAllowed, Math.floor(avail * 0.45)));
    return Math.round(Math.max(minAllowed, Math.min(maxAllowed, raw)));
  }

  const effectiveFolderWidth = $derived(clampFolderWidth(folderWidth, workspaceWidth));
  const effectiveTocWidth = $derived(clampTocWidth(tocWidth, workspaceWidth));

  function cancelAutoSaveTimer(id: string): void {
    const timer = autoSaveTimers.get(id);
    if (timer) {
      clearTimeout(timer);
      autoSaveTimers.delete(id);
    }
  }

  function cancelAllAutoSaveTimers(): void {
    for (const timer of autoSaveTimers.values()) {
      clearTimeout(timer);
    }
    autoSaveTimers.clear();
  }

  async function autoSaveTab(tab: TabDocument): Promise<boolean> {
    cancelAutoSaveTimer(tab.id);
    if (!tab.dirty) return true;
    if (!tab.path || tab.externalModified) return false;
    const existing = autoSaveInFlight.get(tab.id);
    if (existing) return existing;

    const promise = (async () => {
      try {
        return await saveTab(tab, false);
      } catch (err) {
        showErrorNotice(describeError(err, `Auto-save failed for ${tab.title}`));
        return false;
      } finally {
        autoSaveInFlight.delete(tab.id);
      }
    })();
    autoSaveInFlight.set(tab.id, promise);
    return promise;
  }

  function scheduleAutoSave(tab: TabDocument): void {
    cancelAutoSaveTimer(tab.id);
    if (!settings.autoSave || !tab.dirty || !tab.path || tab.externalModified) return;
    const targetId = tab.id;
    const timer = setTimeout(() => {
      autoSaveTimers.delete(targetId);
      const current = tabs.find((t) => t.id === targetId);
      if (current && settings.autoSave && current.dirty && current.path && !current.externalModified) {
        void autoSaveTab(current);
      }
    }, AUTO_SAVE_DEBOUNCE_MS);
    autoSaveTimers.set(targetId, timer);
  }

  function findFirstFolderFile(nodes: FolderNode[], wantKind?: 'markdown' | 'plaintext'): string {
    for (const n of nodes) {
      if (!n.isDir) {
        if (!wantKind || n.kind === wantKind) return n.path;
        continue;
      }
      if (n.children) {
        const nested = findFirstFolderFile(n.children, wantKind);
        if (nested) return nested;
      }
    }
    return '';
  }

  function pickInitialFolderFile(tree: FolderTree): string {
    for (const n of tree.entries) {
      if (!n.isDir && n.kind === 'markdown' && n.name.toLowerCase() === 'readme.md') {
        return n.path;
      }
    }
    for (const n of tree.entries) {
      if (!n.isDir && n.kind === 'markdown') {
        return n.path;
      }
    }
    return findFirstFolderFile(tree.entries, 'markdown') || findFirstFolderFile(tree.entries);
  }

  function isPathInsideFolder(rootPath: string, filePath: string): boolean {
    if (!rootPath || !filePath) return false;
    const normalizedRoot = rootPath.replace(/\\/g, '/').replace(/\/+$/, '');
    const normalizedFile = filePath.replace(/\\/g, '/');
    return normalizedFile.startsWith(`${normalizedRoot}/`);
  }

  function selectTab(id: string): void {
    const prevTab = activeTab;
    if (prevTab && prevTab.id !== id) {
      editorComp?.flushPending();
      if (settings.autoSave && prevTab.dirty && prevTab.path && !prevTab.externalModified) {
        void autoSaveTab(prevTab);
      }
    }
    lightbox = null;
    activeTabId = id;
    tabSwitchGuardUntil = Date.now() + 260;
    syncLockOwner = null;
    syncLockUntil = 0;
    readProgressPct = 0;
    previewComp?.resetScrollTop();
    editorComp?.resetScrollTop();
    const tab = tabs.find((t) => t.id === id);
    if (!tab) return;
    if (tab.kind === 'plaintext') {
      requestAnimationFrame(() => editorComp?.requestMeasure());
    }
    if (!tab.lastRender || tab.lastRender.incremental) {
      void renderTab(tab, true);
    } else {
      activeHeadingId = tab.lastRender.toc[0]?.id ?? '';
      if (findOpen && findQuery.trim()) {
        queueMicrotask(() => void runFind(0));
      }
    }
  }

  function cycleTab(delta: number, source: 'menu' | 'keydown' = 'keydown'): void {
    const now = Date.now();
    if (lastTabCycleSource && lastTabCycleSource !== source && now - lastTabCycleAt < 80) {
      return;
    }
    lastTabCycleAt = now;
    lastTabCycleSource = source;
    if (tabs.length < 2) return;
    const curIdx = tabs.findIndex((t) => t.id === activeTabId);
    const base = curIdx === -1 ? 0 : curIdx;
    const nextIdx = (base + delta + tabs.length) % tabs.length;
    const nextTab = tabs[nextIdx];
    if (nextTab) selectTab(nextTab.id);
  }

  async function forceCloseTab(id: string): Promise<void> {
    const idx = tabs.findIndex((t) => t.id === id);
    cancelAutoSaveTimer(id);
    await bridge.closeDocument(id);
    editorComp?.dropTabState(id);
    if (folderActive) {
      tabs = [];
      activeTabId = '';
      return;
    }
    if (tabs.length <= 1) {
      const fresh = await bridge.newDocument();
      tabs = [fresh];
      selectTab(fresh.id);
      return;
    }
    tabs = tabs.filter((t) => t.id !== id);
    if (activeTabId === id && idx !== -1) {
      const next = tabs[Math.max(0, idx - 1)];
      if (next) selectTab(next.id);
    }
  }

  async function requestCloseTab(id: string): Promise<void> {
    if (unsavedPrompt) return;
    if (id === activeTabId) {
      editorComp?.flushPending();
    }
    const tab = tabs.find((t) => t.id === id);
    if (!tab) return;

    if (tab.dirty) {
      if (settings.autoSave && tab.path && !tab.externalModified) {
        const saved = await autoSaveTab(tab);
        if (saved) {
          if (tabs.length > 1 || folderActive) {
            await forceCloseTab(tab.id);
          } else if (isWails) {
            await bridge.closeCurrentWindow();
          }
          return;
        }
      }
      unsavedError = '';
      unsavedPrompt = {
        scope: 'tab',
        targetTabId: tab.id,
        docs: [
          {
            id: tab.id,
            title: tab.title,
            path: tab.path,
            isUntitled: !tab.path
          }
        ]
      };
      return;
    }

    if (tabs.length > 1 || folderActive) {
      await forceCloseTab(tab.id);
    } else if (isWails) {
      await bridge.closeCurrentWindow();
    }
  }

  function mergeDirtyDocs(backendDocs: DirtyDocSummary[]): DirtyDocSummary[] {
    const seen = new Set<string>();
    const out: DirtyDocSummary[] = [];
    for (const tab of tabs) {
      if (!tab.dirty || seen.has(tab.id)) continue;
      seen.add(tab.id);
      out.push({
        id: tab.id,
        title: tab.title,
        path: tab.path,
        isUntitled: !tab.path
      });
    }
    for (const d of backendDocs) {
      if (seen.has(d.id)) continue;
      seen.add(d.id);
      out.push(d);
    }
    return out;
  }

  async function handleConfirmCloseRequest(req: CloseConfirmRequest): Promise<void> {
    if (unsavedPrompt) return;
    editorComp?.flushPending();
    let docs = mergeDirtyDocs(req.dirtyDocs ?? []);
    if (
      docs.length > 0 &&
      settings.autoSave &&
      docs.every((d) => !d.isUntitled && Boolean(d.path) && !tabs.find((t) => t.id === d.id)?.externalModified)
    ) {
      let allSaved = true;
      for (const d of docs) {
        const local = tabs.find((t) => t.id === d.id);
        if (local) {
          const ok = await autoSaveTab(local);
          if (!ok) {
            allSaved = false;
            break;
          }
        } else {
          try {
            const res = await bridge.saveExistingDocument(d.id);
            if (!res) {
              allSaved = false;
              break;
            }
          } catch {
            allSaved = false;
            break;
          }
        }
      }
      if (allSaved) {
        docs = [];
      }
    }
    if (docs.length === 0) {
      if (req.scope === 'app') {
        await bridge.confirmQuit();
      } else {
        await bridge.confirmCloseWindow(req.windowName);
      }
      return;
    }
    unsavedError = '';
    unsavedPrompt = {
      scope: req.scope,
      windowName: req.windowName,
      docs
    };
  }

  async function handleUnsavedSave(): Promise<void> {
    if (!unsavedPrompt || unsavedSaving) return;
    unsavedSaving = true;
    unsavedError = '';
    const prompt = unsavedPrompt;

    try {
      for (const doc of prompt.docs) {
        const local = tabs.find((t) => t.id === doc.id);
        if (local) {
          selectTab(local.id);
          await tick();
          const saved = await saveTab(local, false);
          if (!saved) {
            unsavedSaving = false;
            unsavedPrompt = null;
            return;
          }
        } else {
          const res = await bridge.saveExistingDocument(doc.id);
          if (!res) {
            unsavedSaving = false;
            unsavedPrompt = null;
            return;
          }
        }
      }
    } catch (err) {
      unsavedError = err instanceof Error ? err.message : 'Unable to save unsaved changes.';
      unsavedSaving = false;
      return;
    }

    unsavedSaving = false;
    unsavedPrompt = null;

    if (prompt.pendingAction) {
      await executePendingFolderAction(prompt.pendingAction);
      return;
    }

    if (prompt.scope === 'tab' && prompt.targetTabId) {
      await forceCloseTab(prompt.targetTabId);
    } else if (prompt.scope === 'window') {
      await bridge.confirmCloseWindow(prompt.windowName);
    } else if (prompt.scope === 'app') {
      await bridge.confirmQuit();
    }
  }

  async function handleUnsavedDiscard(): Promise<void> {
    if (!unsavedPrompt || unsavedSaving) return;
    const prompt = unsavedPrompt;
    unsavedPrompt = null;
    unsavedError = '';

    if (!prompt.pendingAction && prompt.scope === 'tab' && prompt.targetTabId) {
      await forceCloseTab(prompt.targetTabId);
      return;
    }

    cancelAllAutoSaveTimers();
    await bridge.discardDirtyDocuments();
    for (const tab of tabs) {
      if (tab.dirty) {
        tab.dirty = false;
        editorComp?.dropTabState(tab.id);
      }
    }

    if (prompt.pendingAction) {
      await executePendingFolderAction(prompt.pendingAction);
      return;
    }

    if (prompt.scope === 'window') {
      await bridge.confirmCloseWindow(prompt.windowName);
    } else if (prompt.scope === 'app') {
      await bridge.confirmQuit();
    }
  }

  function handleUnsavedCancel(): void {
    if (unsavedSaving) return;
    const prompt = unsavedPrompt;
    unsavedPrompt = null;
    unsavedError = '';
    if (prompt?.restoreFolderOnCancel !== undefined) {
      if (prompt.restoreFolderOnCancel) {
        void bridge.openFolder(prompt.restoreFolderOnCancel);
      } else {
        void bridge.closeFolder();
      }
    }
  }

  async function closeAllActiveBuffers(): Promise<void> {
    for (const tab of tabs) {
      cancelAutoSaveTimer(tab.id);
      await bridge.closeDocument(tab.id);
      editorComp?.dropTabState(tab.id);
    }
  }

  async function executePendingFolderAction(action: PendingFolderAction): Promise<void> {
    try {
      switch (action.type) {
        case 'open-file': {
          await closeAllActiveBuffers();
          const doc = await bridge.openFolderFile(action.path);
          if (!doc) return;
          tabs = [doc];
          selectTab(doc.id);
          break;
        }
        case 'open-folder-path': {
          const tree = await bridge.openFolder(action.path);
          if (!tree) return;
          await closeAllActiveBuffers();
          folderTree = tree;
          folderSidebarOpen = true;
          const firstPath = pickInitialFolderFile(tree);
          if (firstPath) {
            const doc = await bridge.openFolderFile(firstPath);
            tabs = doc ? [doc] : [];
            if (doc) selectTab(doc.id);
            else activeTabId = '';
          } else {
            tabs = [];
            activeTabId = '';
          }
          break;
        }
        case 'open-folder-tree': {
          await closeAllActiveBuffers();
          folderTree = action.tree;
          folderSidebarOpen = true;
          const firstPath = pickInitialFolderFile(action.tree);
          if (firstPath) {
            const doc = await bridge.openFolderFile(firstPath);
            tabs = doc ? [doc] : [];
            if (doc) selectTab(doc.id);
            else activeTabId = '';
          } else {
            tabs = [];
            activeTabId = '';
          }
          break;
        }
        case 'close-folder': {
          await closeAllActiveBuffers();
          await bridge.closeFolder();
          folderTree = null;
          folderSidebarOpen = false;
          const fresh = await bridge.newDocument();
          tabs = [fresh];
          selectTab(fresh.id);
          break;
        }
        case 'close-buffer': {
          await forceCloseTab(action.tabId);
          break;
        }
        case 'open-external-doc': {
          await closeAllActiveBuffers();
          await bridge.closeFolder();
          folderTree = null;
          folderSidebarOpen = false;
          tabs = [action.doc];
          selectTab(action.doc.id);
          break;
        }
        case 'new-doc': {
          await closeAllActiveBuffers();
          const doc = await bridge.newDocument();
          tabs = [doc];
          selectTab(doc.id);
          if (mode === 'viewer') setMode('split');
          queueMicrotask(() => editorComp?.focus());
          break;
        }
      }
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to switch file or folder.'));
    }
  }

  async function runWithDepartingGuard(
    scope: 'switch' | 'folder' | 'tab',
    action: PendingFolderAction,
    restoreFolderOnCancel?: string | null
  ): Promise<void> {
    if (unsavedPrompt) return;
    editorComp?.flushPending();
    const dirtyTabs = tabs.filter((t) => t.dirty);
    if (dirtyTabs.length === 0) {
      await executePendingFolderAction(action);
      return;
    }

    if (settings.autoSave && dirtyTabs.every((t) => Boolean(t.path) && !t.externalModified)) {
      let allSaved = true;
      for (const dt of dirtyTabs) {
        const ok = await autoSaveTab(dt);
        if (!ok) {
          allSaved = false;
          break;
        }
      }
      if (allSaved) {
        await executePendingFolderAction(action);
        return;
      }
    }

    unsavedError = '';
    unsavedPrompt = {
      scope,
      docs: dirtyTabs.map((t) => ({
        id: t.id,
        title: t.title,
        path: t.path,
        isUntitled: !t.path
      })),
      pendingAction: action,
      restoreFolderOnCancel
    };
  }

  async function requestOpenFolderFile(path: string): Promise<void> {
    if (!folderActive || !path) return;
    if (activeTab && activeTab.path === path) return;
    await runWithDepartingGuard('switch', { type: 'open-file', path });
  }

  async function openFolder(): Promise<void> {
    if (unsavedPrompt) return;
    try {
      const pickedPath = await bridge.pickFolderDialog();
      if (!pickedPath) return;
      await runWithDepartingGuard('switch', { type: 'open-folder-path', path: pickedPath });
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to open folder.'));
    }
  }

  async function refreshFolderTree(): Promise<void> {
    if (!folderActive) return;
    try {
      const tree = await bridge.refreshFolder();
      if (tree) folderTree = tree;
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to refresh folder.'));
    }
  }

  async function closeFolderProject(): Promise<void> {
    if (!folderActive || unsavedPrompt) return;
    await runWithDepartingGuard('folder', { type: 'close-folder' });
  }

  async function createNewTab(): Promise<void> {
    if (folderActive) {
      await runWithDepartingGuard('switch', { type: 'new-doc' });
      return;
    }
    try {
      const doc = await bridge.newDocument();
      tabs = [...tabs, doc];
      selectTab(doc.id);
      if (mode === 'viewer') setMode('split');
      queueMicrotask(() => editorComp?.focus());
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to create document.'));
    }
  }

  function openOrFocusTab(doc: TabDocument, refreshContent = false): void {
    if (folderActive) {
      if (doc.path && folderTree && isPathInsideFolder(folderTree.rootPath, doc.path)) {
        void requestOpenFolderFile(doc.path);
        return;
      }
      void runWithDepartingGuard('folder', { type: 'open-external-doc', doc });
      return;
    }
    const existing = tabs.find(
      (t) => t.id === doc.id || (t.path && doc.path && t.path === doc.path)
    );
    if (existing) {
      if (refreshContent) {
        existing.content = doc.content;
        existing.dirty = doc.dirty;
        if (doc.kind) existing.kind = doc.kind;
      }
      selectTab(existing.id);
      if (refreshContent) {
        void renderTab(existing, true);
      }
      return;
    }
    tabs = [...tabs, doc];
    selectTab(doc.id);
  }

  async function openFile(): Promise<void> {
    try {
      const doc = await bridge.openFileDialog();
      if (!doc) return;
      openOrFocusTab(doc);
      if (!isWails) {
        recentFiles = await bridge.getRecentFiles();
      }
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to open file.'));
    }
  }

  function toggleRecentMenu(): void {
    recentError = '';
    recentOpen = !recentOpen;
    if (recentOpen) {
      themeMenuOpen = false;
      openTabsOpen = false;
    }
  }

  function toggleOpenTabsMenu(): void {
    if (!hasTabBar) {
      openTabsOpen = false;
      return;
    }
    openTabsOpen = !openTabsOpen;
    if (openTabsOpen) {
      recentOpen = false;
      themeMenuOpen = false;
    }
  }

  async function handleOpenRecent(path: string): Promise<void> {
    recentError = '';
    const openLocal = tabs.find((t) => t.path && t.path === path);
    if (openLocal && !isWails) {
      selectTab(openLocal.id);
      recentOpen = false;
      recentFiles = (await bridge.openRecentFile(path)) ? await bridge.getRecentFiles() : recentFiles;
      return;
    }
    try {
      const doc = await bridge.openRecentFile(path);
      if (doc) {
        openOrFocusTab(doc);
      }
      recentOpen = false;
      if (!isWails) {
        recentFiles = await bridge.getRecentFiles();
      }
    } catch (err) {
      recentError = err instanceof Error ? err.message : 'Unable to open recent file.';
      try {
        recentFiles = await bridge.getRecentFiles();
      } catch {
        // Keep current recent list when refresh fails after an open failure.
      }
    }
  }

  async function handleRemoveRecent(path: string): Promise<void> {
    recentError = '';
    try {
      recentFiles = await bridge.removeRecentFile(path);
    } catch (err) {
      recentError = describeError(err, 'Unable to remove recent file.');
    }
  }

  async function handleClearRecent(): Promise<void> {
    recentError = '';
    try {
      await bridge.clearRecentFiles();
      recentFiles = [];
    } catch (err) {
      recentError = describeError(err, 'Unable to clear recent files.');
    }
  }

  async function openStressDoc(): Promise<void> {
    const existing = tabs.find((t) => t.id === 'tab-stress-400kb');
    if (existing) {
      selectTab(existing.id);
      return;
    }
    try {
      const doc = await bridge.getStressDocument();
      tabs = [...tabs, doc];
      selectTab(doc.id);
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to open stress document.'));
    }
  }

  async function saveTab(tab: TabDocument, saveAs = false): Promise<boolean> {
    cancelAutoSaveTimer(tab.id);
    if (tab.id === activeTabId) {
      editorComp?.flushPending();
    }
    const res = saveAs
      ? await bridge.saveDocumentAs(tab.id, tab.content)
      : await bridge.saveDocument(tab.id, tab.content);
    if (!res) return false;
    tab.dirty = res.dirty;
    if (res.path) tab.path = res.path;
    if (res.title) tab.title = res.title;
    if (res.kind) tab.kind = res.kind;
    tab.externalModified = false;
    return true;
  }

  async function saveActiveTab(saveAs = false): Promise<void> {
    if (!activeTab) return;
    try {
      await saveTab(activeTab, saveAs);
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to save document.'));
    }
  }

  function setMode(nextMode: ViewMode): void {
    if (isPlainText && nextMode !== 'editor') return;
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
    if (effectiveMode === 'viewer') {
      updateSetting('viewerWidth', settings.viewerWidth === 'fluid' ? 'static' : 'fluid');
    } else if (effectiveMode === 'editor') {
      updateSetting('editorWidth', settings.editorWidth === 'fluid' ? 'static' : 'fluid');
    } else {
      const targetFluid = settings.viewerWidth !== 'fluid' || settings.editorWidth !== 'fluid';
      const next: 'fluid' | 'static' = targetFluid ? 'fluid' : 'static';
      settings = { ...settings, viewerWidth: next, editorWidth: next };
      applyTypographyAndWidth(settings);
      void bridge
        .updateConfig({ viewerWidth: next, editorWidth: next })
        .catch((err) => showErrorNotice(describeError(err, 'Unable to save settings.')));
    }
  }

  function handleEditorChange(nextContent: string, cursorLine: number): void {
    const tab = activeTab;
    if (!tab) return;
    tab.content = nextContent;
    if (!tab.dirty) tab.dirty = true;
    scheduleAutoSave(tab);
    void renderTab(tab, false, cursorLine);
  }

  function handleEditorScroll(info: {
    scrollTop: number;
    maxScroll: number;
    topLine: number;
    topLineFloat: number;
    totalLines: number;
  }): void {
    if (Date.now() < tabSwitchGuardUntil) return;
    if (effectiveMode === 'editor') {
      readProgressPct = info.maxScroll > 0 ? Math.min(100, (info.scrollTop / info.maxScroll) * 100) : 0;
      const toc = activeToc;
      if (toc.length > 0 && !isPlainText) {
        let active = toc[0].id;
        for (const item of toc) {
          if (item.lineStart <= info.topLine + 2) active = item.id;
          else break;
        }
        activeHeadingId = active;
      }
      return;
    }

    if (effectiveMode === 'split' && settings.scrollSync && previewComp) {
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
    if (Date.now() < tabSwitchGuardUntil) return;
    if (effectiveMode !== 'editor') {
      readProgressPct = info.maxScroll > 0 ? Math.min(100, (info.scrollTop / info.maxScroll) * 100) : 0;
    }

    if (effectiveMode === 'split' && settings.scrollSync && editorComp) {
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

    if (effectiveMode === 'editor') {
      previewComp?.clearFindHighlights();
      try {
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
      } catch (err) {
        findTotal = 0;
        findActiveIdx = 0;
        showErrorNotice(describeError(err, 'Search failed.'));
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
    try {
      await bridge.exportHtml(tab, html, settings);
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to export HTML.'));
    }
  }

  async function openExternalUrl(url: string): Promise<void> {
    try {
      await bridge.openExternalUrl(url);
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to open link.'));
    }
  }

  function handlePrint(): void {
    void bridge.printDocument().catch((err) => {
      showErrorNotice(describeError(err, 'Unable to print document.'));
    });
  }

  async function handleReloadActive(): Promise<void> {
    const tab = activeTab;
    if (!tab) return;
    cancelAutoSaveTimer(tab.id);
    try {
      const reloaded = await bridge.reloadDocument(tab.id);
      if (reloaded) {
        tab.content = reloaded.content;
        tab.dirty = false;
        tab.externalModified = false;
        await renderTab(tab, true);
      } else {
        tab.externalModified = false;
      }
    } catch (err) {
      showErrorNotice(describeError(err, `Unable to reload ${tab.title}.`));
    }
  }

  async function handleRegisterAssoc(): Promise<void> {
    try {
      fileAssoc = await bridge.registerFileAssociations();
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to register file associations.'));
    }
  }

  async function handleResetAssocPreview(): Promise<void> {
    try {
      fileAssoc = await bridge.resetFileAssociationsPreview();
    } catch (err) {
      showErrorNotice(describeError(err, 'Unable to reset file associations preview.'));
    }
  }

  async function handleCheckUpdates(): Promise<void> {
    checkingUpdates = true;
    try {
      updateStatus = await bridge.checkForUpdates();
    } catch (err) {
      const message = describeError(err, 'Unable to check for updates.');
      updateStatus = {
        available: false,
        currentVersion: '',
        checkedAt: new Date().toLocaleTimeString(),
        error: message
      };
      showErrorNotice(message);
    } finally {
      checkingUpdates = false;
    }
  }

  async function handleInstallUpdate(): Promise<void> {
    if (!updateStatus || !canInstallUpdate(updateStatus, hasDirtyTabs)) return;
    updateStatus = { ...updateStatus, installing: true };
    try {
      await bridge.installUpdate();
    } catch (err) {
      const message = describeError(err, 'Update failed');
      updateStatus = {
        ...updateStatus,
        installing: false,
        error: message
      };
      showErrorNotice(message);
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
      case 'open-folder':
        void openFolder();
        break;
      case 'close-folder':
        void closeFolderProject();
        break;
      case 'toggle-folder':
        toggleFolderSidebar('menu');
        break;
      case 'save':
        void saveActiveTab(false);
        break;
      case 'save-as':
        void saveActiveTab(true);
        break;
      case 'close-tab':
        if (activeTab) void requestCloseTab(activeTab.id);
        break;
      case 'prev-tab':
        cycleTab(-1, 'menu');
        break;
      case 'next-tab':
        cycleTab(1, 'menu');
        break;
      case 'toggle-tabs-menu':
        toggleOpenTabsMenu();
        break;
      case 'find':
        openFind();
        break;
      case 'toggle-toc':
        if (!isPlainText) tocOpen = !tocOpen;
        break;
      case 'toggle-width':
        toggleWidthContextual();
        break;
      case 'toggle-focus':
        toggleFocusMode('menu');
        break;
      case 'toggle-shortcuts':
        toggleShortcutsModal('menu');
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
        if (!isPlainText) void handleExportHtml();
        break;
      case 'print':
        handlePrint();
        break;
      case 'settings':
        if (!settingsOpen) shortcutsOpen = false;
        settingsOpen = !settingsOpen;
        break;
    }
  }

  // Split sash & TOC rail dragging
  function startSashDrag(ev: MouseEvent): void {
    ev.preventDefault();
    sashDragging = true;
    document.body.style.cursor = 'col-resize';
  }

  function startFolderSashDrag(ev: MouseEvent): void {
    ev.preventDefault();
    folderSashDragging = true;
    document.body.style.cursor = 'col-resize';
  }

  function startTocSashDrag(ev: MouseEvent): void {
    ev.preventDefault();
    tocSashDragging = true;
    document.body.style.cursor = 'col-resize';
  }

  function handleWindowMouseMove(ev: MouseEvent): void {
    if (folderSashDragging && workspaceEl) {
      const rect = workspaceEl.getBoundingClientRect();
      if (rect.width > 0) {
        folderWidth = clampFolderWidth(ev.clientX - rect.left, rect.width);
      }
      return;
    }
    if (tocSashDragging && workspaceEl) {
      const rect = workspaceEl.getBoundingClientRect();
      if (rect.width > 0) {
        const folderOffset = folderActive && folderSidebarOpen ? clampFolderWidth(folderWidth, rect.width) : 0;
        tocWidth = clampTocWidth(ev.clientX - rect.left - folderOffset, rect.width);
      }
      return;
    }
    if (!sashDragging || !stageEl) return;
    const rect = stageEl.getBoundingClientRect();
    if (rect.width <= 0) return;
    const ratio = (ev.clientX - rect.left) / rect.width;
    splitRatio = Math.max(0.24, Math.min(0.76, ratio));
  }

  function handleWindowMouseUp(): void {
    if (folderSashDragging) {
      folderSashDragging = false;
      document.body.style.cursor = '';
      saveFolderWidth(folderWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
      return;
    }
    if (tocSashDragging) {
      tocSashDragging = false;
      document.body.style.cursor = '';
      saveTocWidth(tocWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
      return;
    }
    if (!sashDragging) return;
    sashDragging = false;
    document.body.style.cursor = '';
  }

  function handleFolderSashKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'ArrowLeft') {
      ev.preventDefault();
      folderWidth = clampFolderWidth(effectiveFolderWidth - 16);
      saveFolderWidth(folderWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
    } else if (ev.key === 'ArrowRight') {
      ev.preventDefault();
      folderWidth = clampFolderWidth(effectiveFolderWidth + 16);
      saveFolderWidth(folderWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
    } else if (ev.key === 'Home') {
      ev.preventDefault();
      resetFolderWidth();
    }
  }

  function resetFolderWidth(): void {
    folderWidth = clampFolderWidth(DEFAULT_FOLDER_WIDTH);
    saveFolderWidth(folderWidth);
    requestAnimationFrame(() => editorComp?.requestMeasure());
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

  function handleTocSashKeydown(ev: KeyboardEvent): void {
    if (ev.key === 'ArrowLeft') {
      ev.preventDefault();
      tocWidth = clampTocWidth(effectiveTocWidth - 16);
      saveTocWidth(tocWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
    } else if (ev.key === 'ArrowRight') {
      ev.preventDefault();
      tocWidth = clampTocWidth(effectiveTocWidth + 16);
      saveTocWidth(tocWidth);
      requestAnimationFrame(() => editorComp?.requestMeasure());
    } else if (ev.key === 'Home') {
      ev.preventDefault();
      resetTocWidth();
    }
  }

  function resetTocWidth(): void {
    tocWidth = clampTocWidth(DEFAULT_TOC_WIDTH);
    saveTocWidth(tocWidth);
    requestAnimationFrame(() => editorComp?.requestMeasure());
  }

  function handleGlobalKeydown(ev: KeyboardEvent): void {
    if (unsavedPrompt) {
      if (ev.key === 'Escape') {
        ev.preventDefault();
        handleUnsavedCancel();
      }
      return;
    }

    if (lightbox) {
      if (ev.key === 'Escape') {
        ev.preventDefault();
        lightbox = null;
        return;
      }
      if (ev.key === 'ArrowLeft' && lightbox.images.length > 1) {
        ev.preventDefault();
        lightbox = {
          ...lightbox,
          index: (lightbox.index - 1 + lightbox.images.length) % lightbox.images.length
        };
        return;
      }
      if (ev.key === 'ArrowRight' && lightbox.images.length > 1) {
        ev.preventDefault();
        lightbox = {
          ...lightbox,
          index: (lightbox.index + 1) % lightbox.images.length
        };
        return;
      }
      if (ev.key !== 'Tab') {
        return;
      }
    }

    if (ev.ctrlKey && !ev.metaKey && !ev.altKey && ev.key === 'Tab') {
      ev.preventDefault();
      cycleTab(ev.shiftKey ? -1 : 1, 'keydown');
      return;
    }

    const mod = ev.metaKey || ev.ctrlKey;
    if (mod && ev.altKey && !ev.shiftKey && ev.key.toLowerCase() === 'o') {
      ev.preventDefault();
      void openFolder();
      return;
    }
    if (mod && !ev.altKey) {
      if (!ev.shiftKey && ev.key.toLowerCase() === 'b') {
        if (folderActive) {
          ev.preventDefault();
          toggleFolderSidebar('keydown');
        }
        return;
      }
      if (ev.shiftKey && (ev.code === 'BracketLeft' || ev.key === '[' || ev.key === '{')) {
        ev.preventDefault();
        cycleTab(-1, 'keydown');
        return;
      }
      if (ev.shiftKey && (ev.code === 'BracketRight' || ev.key === ']' || ev.key === '}')) {
        ev.preventDefault();
        cycleTab(1, 'keydown');
        return;
      }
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
        if (!isPlainText) tocOpen = !tocOpen;
        return;
      }
      if (ev.key === '/' || (!ev.shiftKey && ev.code === 'Slash')) {
        ev.preventDefault();
        toggleShortcutsModal('keydown');
        return;
      }
      if (ev.shiftKey && ev.key.toLowerCase() === 'f') {
        ev.preventDefault();
        toggleFocusMode('keydown');
        return;
      }
      if (!ev.shiftKey && ev.key.toLowerCase() === 'f') {
        ev.preventDefault();
        openFind();
        return;
      }
      if (ev.key === ',') {
        ev.preventDefault();
        if (!settingsOpen) shortcutsOpen = false;
        settingsOpen = !settingsOpen;
        return;
      }
      if (ev.key.toLowerCase() === 'o') {
        ev.preventDefault();
        if (ev.shiftKey) {
          toggleRecentMenu();
        } else {
          void openFile();
        }
        return;
      }
      if (ev.key.toLowerCase() === 's') {
        ev.preventDefault();
        void saveActiveTab(ev.shiftKey);
        return;
      }
      if (!ev.shiftKey && ev.key.toLowerCase() === 'n') {
        ev.preventDefault();
        void createNewTab();
        return;
      }
      if (ev.key.toLowerCase() === 'p') {
        ev.preventDefault();
        handlePrint();
        return;
      }
      if (!isWails && ev.key.toLowerCase() === 'w') {
        if (activeTab) {
          ev.preventDefault();
          void requestCloseTab(activeTab.id);
        }
        return;
      }
    }

    if (ev.altKey && !ev.metaKey && !ev.ctrlKey && ev.key.toLowerCase() === 'w') {
      ev.preventDefault();
      toggleWidthContextual();
      return;
    }

    if (ev.key === 'Escape') {
      if (shortcutsOpen) {
        ev.preventDefault();
        shortcutsOpen = false;
      } else if (settingsOpen) {
        settingsOpen = false;
      } else if (openTabsOpen) {
        openTabsOpen = false;
      } else if (recentOpen) {
        recentOpen = false;
      } else if (themeMenuOpen) {
        themeMenuOpen = false;
      } else if (findOpen) {
        closeFind();
      } else if (dropNotice) {
        dismissDropNotice();
      } else if (focusMode && !ev.defaultPrevented && !ev.isComposing) {
        ev.preventDefault();
        setFocusMode(false);
      }
    }
  }

  function hasDroppedFilesPayload(dt: DataTransfer | null): boolean {
    if (!dt) return false;
    return Array.from(dt.types ?? []).includes('Files') || (dt.files?.length ?? 0) > 0;
  }

  function handleShellDragEnter(ev: DragEvent): void {
    if (isWails || !hasDroppedFilesPayload(ev.dataTransfer)) return;
    ev.preventDefault();
    browserDragDepth++;
    isBrowserDragOver = true;
  }

  function handleShellDragOver(ev: DragEvent): void {
    if (isWails || !hasDroppedFilesPayload(ev.dataTransfer)) return;
    ev.preventDefault();
    if (ev.dataTransfer) {
      ev.dataTransfer.dropEffect = 'copy';
    }
    isBrowserDragOver = true;
  }

  function handleShellDragLeave(ev: DragEvent): void {
    if (isWails || !hasDroppedFilesPayload(ev.dataTransfer)) return;
    ev.preventDefault();
    browserDragDepth = Math.max(0, browserDragDepth - 1);
    if (browserDragDepth === 0) {
      isBrowserDragOver = false;
    }
  }

  async function handleShellDrop(ev: DragEvent): Promise<void> {
    if (isWails || !hasDroppedFilesPayload(ev.dataTransfer)) return;
    ev.preventDefault();
    browserDragDepth = 0;
    isBrowserDragOver = false;

    const files = Array.from(ev.dataTransfer?.files ?? []);
    if (files.length === 0) return;

    const rejected: string[] = [];
    let openedAny = false;

    for (const file of files) {
      const buf = new Uint8Array(await file.arrayBuffer());
      const kind = classifyFileNameAndBytes(file.name, buf);
      if (!kind) {
        rejected.push(file.name);
        continue;
      }
      const content = new TextDecoder('utf-8').decode(buf);
      const tab: TabDocument = {
        id: `tab-drop-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        title: file.name,
        path: file.name,
        kind,
        dirty: false,
        content
      };
      openOrFocusTab(tab, true);
      openedAny = true;
    }

    if (rejected.length > 0) {
      showDropNotice(formatUnsupportedDropNotice(rejected));
    } else if (openedAny) {
      dismissDropNotice();
    }
  }

  function handleBeforeUnload(ev: BeforeUnloadEvent): void {
    if (isWails) return;
    editorComp?.flushPending();
    if (tabs.some((t) => t.dirty)) {
      ev.preventDefault();
      ev.returnValue = '';
    }
  }

  onMount(async () => {
    window.addEventListener('mousemove', handleWindowMouseMove);
    window.addEventListener('mouseup', handleWindowMouseUp);
    window.addEventListener('beforeunload', handleBeforeUnload);
    document.addEventListener('keydown', handleGlobalKeydown);

    try {
      const boot = await bridge.bootstrap();
      isWails = boot.isWails;
      settings = boot.config;
      recentFiles = boot.recentFiles ?? [];
      themes = boot.themes;
      fileAssoc = boot.fileAssoc;
      tabs = boot.tabs;
      folderTree = boot.folder ?? null;
      folderSidebarOpen = Boolean(boot.folder);

      applyTypographyAndWidth(settings);
      await applyActiveTheme(settings.theme);
      if (boot.startupNotice) {
        showErrorNotice(boot.startupNotice);
      }

      const firstId = boot.activeTabId || boot.tabs[0]?.id || '';
      if (firstId) {
        selectTab(firstId);
      }

      unsubEvents = bridge.subscribeEvents({
        onOpenFile(doc) {
          openOrFocusTab(doc, true);
        },
        onOpenFolder(tree) {
          const prevRoot = folderTree?.rootPath ?? null;
          void runWithDepartingGuard('switch', { type: 'open-folder-tree', tree }, prevRoot);
        },
        onRecentFiles(files) {
          recentFiles = files;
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
        },
        onConfirmClose(req) {
          void handleConfirmCloseRequest(req);
        },
        onDropNotice(payload) {
          showDropNotice(payload.message);
        }
      });
    } catch (err) {
      isWails = bridge.isWails();
      showErrorNotice(describeError(err, 'Unable to initialize Downright.'));
    } finally {
      booted = true;
    }
  });

  onDestroy(() => {
    cancelAllAutoSaveTimers();
    if (dropNoticeTimer) clearTimeout(dropNoticeTimer);
    if (errorNoticeTimer) clearTimeout(errorNoticeTimer);
    window.removeEventListener('mousemove', handleWindowMouseMove);
    window.removeEventListener('mouseup', handleWindowMouseUp);
    window.removeEventListener('beforeunload', handleBeforeUnload);
    document.removeEventListener('keydown', handleGlobalKeydown);
    unsubEvents?.();
  });
</script>

<div
  class="app-shell"
  class:has-tabbar={hasTabBar}
  class:is-focus-mode={focusMode}
  class:is-drag-over={isBrowserDragOver}
  data-focus={focusMode ? 'true' : 'false'}
  data-file-drop-target
  role="presentation"
  ondragenter={handleShellDragEnter}
  ondragover={handleShellDragOver}
  ondragleave={handleShellDragLeave}
  ondrop={(ev) => void handleShellDrop(ev)}
>
  <TopBar
    singleTab={!hasTabBar ? activeTab : null}
    {hasTabBar}
    {folderActive}
    {folderSidebarOpen}
    mode={effectiveMode}
    {isPlainText}
    {tocOpen}
    {findOpen}
    {settingsOpen}
    {themeMenuOpen}
    {recentOpen}
    recentCount={recentFiles.length}
    {activeTheme}
    {isFluidActive}
    {focusMode}
    {widthTooltip}
    {readProgressPct}
    onCloseTab={(id) => void requestCloseTab(id)}
    onNewTab={() => void createNewTab()}
    onOpenFile={() => void openFile()}
    onOpenFolder={() => void openFolder()}
    onToggleFolderSidebar={() => toggleFolderSidebar('ui')}
    onToggleRecent={toggleRecentMenu}
    onSetMode={setMode}
    onToggleToc={() => {
      if (!isPlainText) tocOpen = !tocOpen;
    }}
    onToggleFind={() => (findOpen ? closeFind() : openFind())}
    onToggleWidth={toggleWidthContextual}
    onToggleFocus={() => toggleFocusMode('ui')}
    onToggleThemeMenu={() => {
      recentOpen = false;
      openTabsOpen = false;
      themeMenuOpen = !themeMenuOpen;
    }}
    onExportHtml={() => {
      if (!isPlainText) void handleExportHtml();
    }}
    onPrint={handlePrint}
    onOpenSettings={() => (settingsOpen = true)}
  />

  {#if hasTabBar}
    <TabBar
      {tabs}
      activeTabId={activeTab?.id ?? ''}
      {openTabsOpen}
      {readProgressPct}
      onSelectTab={selectTab}
      onCloseTab={(id) => void requestCloseTab(id)}
      onToggleOpenTabs={toggleOpenTabsMenu}
    />
  {/if}

  <UpdateBanner
    status={updateStatus}
    {hasDirtyTabs}
    onInstall={() => void handleInstallUpdate()}
    onDismiss={() => (updateStatus = null)}
  />

  {#if errorNotice}
    <div class="editorial-banner is-warning" id="error-notice-banner" role="alert">
      <div class="banner-msg">
        <span class="banner-badge">Error</span>
        <span>{errorNotice}</span>
      </div>
      <div class="banner-actions">
        <button type="button" class="banner-btn" id="btn-error-notice-dismiss" onclick={dismissErrorNotice}>
          Dismiss
        </button>
      </div>
    </div>
  {/if}

  {#if !isWails && booted}
    <div class="editorial-banner is-warning" id="preview-mode-banner" role="status">
      <div class="banner-msg">
        <span class="banner-badge">Browser Preview</span>
        <span>Browser preview mode renders in memory only and cannot save files to disk. Run the desktop app to open and save local files.</span>
      </div>
    </div>
  {/if}

  {#if dropNotice}
    <div class="editorial-banner is-warning" id="drop-notice-banner" role="alert">
      <div class="banner-msg">
        <span class="banner-badge">Unsupported File</span>
        <span>{dropNotice}</span>
      </div>
      <div class="banner-actions">
        <button type="button" class="banner-btn" id="btn-drop-notice-dismiss" onclick={dismissDropNotice}>
          Dismiss
        </button>
      </div>
    </div>
  {/if}

  <ConflictBanner
    visible={Boolean(activeTab?.externalModified)}
    fileName={activeTab?.title ?? ''}
    dirty={Boolean(activeTab?.dirty)}
    onReload={() => void handleReloadActive()}
    onKeep={() => {
      if (activeTab) activeTab.externalModified = false;
    }}
  />

  <div bind:this={workspaceEl} bind:clientWidth={workspaceWidth} class="workspace">
    <FolderRail
      open={folderActive && folderSidebarOpen}
      tree={folderTree}
      activeFilePath={activeTab?.path ?? ''}
      activeDirty={Boolean(activeTab?.dirty)}
      width={effectiveFolderWidth}
      resizing={folderSashDragging}
      onSelectFile={(path) => void requestOpenFolderFile(path)}
      onRefresh={() => void refreshFolderTree()}
      onCloseFolder={() => void closeFolderProject()}
    />

    {#if folderActive && folderSidebarOpen}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="folder-sash"
        class:is-dragging={folderSashDragging}
        id="folder-sash"
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize project folder sidebar"
        aria-valuemin={MIN_FOLDER_WIDTH}
        aria-valuemax={MAX_FOLDER_WIDTH}
        aria-valuenow={effectiveFolderWidth}
        tabindex="0"
        onmousedown={startFolderSashDrag}
        onkeydown={handleFolderSashKeydown}
        ondblclick={resetFolderWidth}
      ></div>
    {/if}

    <TocRail
      open={tocOpen && !isPlainText}
      items={activeToc}
      activeId={activeHeadingId}
      width={effectiveTocWidth}
      resizing={tocSashDragging}
      onJump={handleJumpToHeading}
    />

    {#if tocOpen && !isPlainText}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="toc-sash"
        class:is-dragging={tocSashDragging}
        id="toc-sash"
        role="separator"
        aria-orientation="vertical"
        aria-label="Resize document outline"
        aria-valuemin={MIN_TOC_WIDTH}
        aria-valuemax={MAX_TOC_WIDTH}
        aria-valuenow={effectiveTocWidth}
        tabindex="0"
        onmousedown={startTocSashDrag}
        onkeydown={handleTocSashKeydown}
        ondblclick={resetTocWidth}
      ></div>
    {/if}

    <main
      bind:this={stageEl}
      class="stage"
      id="stage"
      data-mode={effectiveMode}
      data-plaintext={isPlainText ? 'true' : 'false'}
    >
      {#if folderActive && !activeTab}
        <div class="empty-stage" id="folder-empty-stage">
          <div class="empty-stage-card">
            <div class="empty-stage-title">{folderTree?.name ?? 'Project Folder'}</div>
            <div class="empty-stage-desc">
              {#if folderTree && folderTree.fileCount === 0}
                This folder contains no Markdown or plain-text files yet.
              {:else}
                Select a file from the folder sidebar to open it in the editor and preview.
              {/if}
            </div>
          </div>
        </div>
      {:else}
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
          kind={activeTab?.kind ?? 'markdown'}
          lineNumbers={settings.lineNumbers}
          lineWrap={settings.lineWrap}
          scrollAcceleration={settings.scrollAcceleration}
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
          scrollAcceleration={settings.scrollAcceleration}
          flexStyle={previewFlexStyle}
          onActiveHeadingChange={(id) => (activeHeadingId = id)}
          onScroll={handlePreviewScroll}
          onOpenExternalUrl={(url) => void openExternalUrl(url)}
          onOpenImage={(images, index) => {
            lightbox = { images, index };
          }}
        />
      {/if}
    </main>
  </div>

  <StatusBar
    path={activeTab?.path || activeTab?.title || ''}
    kind={activeTab?.kind ?? 'markdown'}
    stats={activeStats}
    parseMs={activeRender?.parseMs ?? 0}
    {settings}
    mode={effectiveMode}
  />

  <div class="drop-overlay" id="drop-overlay" aria-hidden="true">
    <div class="drop-overlay-card">
      <div class="drop-overlay-title">Drop file to open in Downright</div>
      <div class="drop-overlay-sub">
        Opens Markdown (<code>.md</code>) with preview or plain text (<code>.txt</code>) as a clean editor tab.
      </div>
    </div>
  </div>

  {#if focusMode}
    {#if effectiveMode !== 'editor'}
      <div class="focus-progress-track" aria-hidden="true">
        <div class="read-progress-fill" style={`width: ${readProgressPct.toFixed(1)}%`}></div>
      </div>
    {/if}
    <div class="focus-hud" class:has-find={findOpen}>
      <button
        type="button"
        class="focus-exit-pill"
        id="btn-exit-focus"
        aria-label="Exit focus mode"
        title={`Exit focus mode (${focusShortcutLabel} or Esc)`}
        onclick={() => setFocusMode(false)}
      >
        Exit Focus
      </button>
    </div>
  {/if}
</div>

<ThemePopover
  open={themeMenuOpen}
  {themes}
  activeThemeId={settings.theme}
  onSelectTheme={(id) => void selectTheme(id)}
  onClose={() => (themeMenuOpen = false)}
/>

<RecentFilesPopover
  open={recentOpen}
  files={recentFiles}
  openPaths={openTabPaths}
  errorMessage={recentError}
  onOpenFile={(path) => void handleOpenRecent(path)}
  onRemoveFile={(path) => void handleRemoveRecent(path)}
  onClearAll={() => void handleClearRecent()}
  onClose={() => (recentOpen = false)}
/>

<OpenTabsPopover
  open={openTabsOpen && hasTabBar}
  {tabs}
  activeTabId={activeTab?.id ?? ''}
  onSelectTab={selectTab}
  onCloseTab={(id) => void requestCloseTab(id)}
  onClose={() => (openTabsOpen = false)}
/>

<SettingsSheet
  open={settingsOpen}
  {settings}
  {fileAssoc}
  {updateStatus}
  {checkingUpdates}
  {hasDirtyTabs}
  {isWails}
  onUpdateSetting={updateSetting}
  onRegisterAssoc={() => void handleRegisterAssoc()}
  onResetAssocPreview={() => void handleResetAssocPreview()}
  onCheckUpdates={() => void handleCheckUpdates()}
  onInstallUpdate={() => void handleInstallUpdate()}
  onOpenStressDoc={() => void openStressDoc()}
  onOpenShortcuts={() => {
    settingsOpen = false;
    shortcutsOpen = true;
  }}
  onClose={() => (settingsOpen = false)}
/>

<ShortcutsModal
  open={shortcutsOpen}
  onClose={() => (shortcutsOpen = false)}
/>

<ImageLightbox
  open={lightbox !== null}
  images={lightbox?.images ?? []}
  index={lightbox?.index ?? 0}
  onNavigate={(nextIdx) => {
    if (lightbox) {
      lightbox = { ...lightbox, index: nextIdx };
    }
  }}
  onClose={() => (lightbox = null)}
/>

<UnsavedChangesModal
  open={unsavedPrompt !== null}
  scope={unsavedPrompt?.scope ?? 'tab'}
  docs={unsavedPrompt?.docs ?? []}
  saving={unsavedSaving}
  errorMessage={unsavedError}
  onSave={() => void handleUnsavedSave()}
  onDiscard={() => void handleUnsavedDiscard()}
  onCancel={handleUnsavedCancel}
/>
