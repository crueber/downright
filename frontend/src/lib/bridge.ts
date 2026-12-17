import { Call, Events, Window } from '@wailsio/runtime';
import {
  createInitialFallbackTabs,
  exportStandaloneHtmlFallback,
  generateStressDoc,
  renderMarkdownFallback,
  resetPreviewCache,
  searchMatchesFallback
} from './previewEngine';
import { BUILTIN_THEMES, DEFAULT_SETTINGS } from './theme';
import type {
  BootstrapState,
  CloseConfirmRequest,
  DocumentKind,
  DropNotice,
  FileAssocStatus,
  FolderTree,
  MarkdownSettings,
  MenuActionType,
  RecentFile,
  RenderResult,
  SaveResult,
  SearchResult,
  TabDocument,
  ThemeInfo,
  UpdateStatus
} from './types';

const MARKDOWN_EXTS = new Set(['.md', '.markdown', '.mdown', '.mkd', '.mkdn', '.mdwn']);
const PLAINTEXT_EXTS = new Set(['.txt', '.text', '.log']);

function isPlainTextBytes(bytes: Uint8Array): boolean {
  const truncated = bytes.length > 8192;
  const sample = truncated ? bytes.subarray(0, 8192) : bytes;
  let end = sample.length;
  if (truncated && end > 0) {
    // Strip partial UTF-8 sequence at boundary if any
    let back = 0;
    while (back < 3 && end - 1 - back >= 0 && (sample[end - 1 - back] & 0xc0) === 0x80) {
      back++;
    }
    if (back < 3 && end - 1 - back >= 0) {
      const lead = sample[end - 1 - back];
      const expectedLen = lead >= 0xf0 ? 4 : lead >= 0xe0 ? 3 : lead >= 0xc0 ? 2 : 1;
      if (back + 1 < expectedLen) {
        end -= back + 1;
      }
    }
  }
  const view = sample.subarray(0, end);
  for (let i = 0; i < view.length; i++) {
    const b = view[i];
    if (b < 0x20 && b !== 9 && b !== 10 && b !== 13 && b !== 12 && b !== 11) {
      return false;
    }
  }
  try {
    new TextDecoder('utf-8', { fatal: true }).decode(view);
    return true;
  } catch {
    return false;
  }
}

export function classifyFileNameAndBytes(name: string, bytes: Uint8Array): DocumentKind | null {
  const base = name.split(/[\\/]/).pop() ?? '';
  if (!base || base === '.' || base === '..') return null;
  const dot = base.lastIndexOf('.');
  if (dot > 0) {
    const ext = base.slice(dot).toLowerCase();
    if (MARKDOWN_EXTS.has(ext)) return 'markdown';
    if (PLAINTEXT_EXTS.has(ext)) return isPlainTextBytes(bytes) ? 'plaintext' : null;
    return null;
  }
  if (dot === 0 || base.startsWith('.')) return null;
  return isPlainTextBytes(bytes) ? 'plaintext' : null;
}

export function formatUnsupportedDropNotice(rejectedNames: string[]): string {
  if (rejectedNames.length === 0) return '';
  if (rejectedNames.length === 1) {
    return `Downright only opens Markdown (.md) and plain text (.txt) files — “${rejectedNames[0]}” cannot be opened.`;
  }
  const preview = rejectedNames.slice(0, 3).join(', ');
  const suffix = rejectedNames.length > 3 ? ', …' : '';
  return `Downright only opens Markdown (.md) and plain text (.txt) files — skipped ${rejectedNames.length} unsupported files (${preview}${suffix}).`;
}

export function buildPlainTextRenderResult(content: string): RenderResult {
  let lines = 0;
  if (content.length > 0) {
    lines = content.split('\n').length;
    if (content.endsWith('\n')) lines = Math.max(1, lines - 1);
  }
  const words = content.trim() ? content.trim().split(/\s+/).length : 0;
  return {
    html: '',
    chunks: [],
    blocks: [],
    toc: [],
    stats: {
      lines,
      words,
      bytes: new TextEncoder().encode(content).length,
      blocks: 0,
      readMinutes: Math.max(1, Math.ceil(words / 200)),
      remoteImagesBlocked: 0,
      hasMath: false,
      hasMermaid: false
    },
    parseMs: 0
  };
}

const SERVICE = 'github.com/crueber/downright/internal/ui.AppService';
const CONFIG_STORAGE_KEY = 'downright.preview.config.v1';
const RECENT_STORAGE_KEY = 'downright.preview.recent.v1';
const MAX_RECENT_FILES = 10;

interface WailsGlobalProbe {
  chrome?: { webview?: { postMessage?: unknown } };
  webkit?: { messageHandlers?: { external?: { postMessage?: unknown } } };
  wails?: { invoke?: unknown };
  _wails?: { environment?: unknown; flags?: unknown };
}

function detectWailsEnvironment(): boolean {
  if (typeof window === 'undefined') return false;
  const w = window as unknown as WailsGlobalProbe;
  if (window.location.protocol === 'wails:' || window.location.hostname === 'wails.localhost') {
    return true;
  }
  if (w.chrome?.webview?.postMessage || w.webkit?.messageHandlers?.external?.postMessage || w.wails?.invoke) {
    return true;
  }
  if (w._wails?.environment) {
    return true;
  }
  return false;
}

let wailsActive = detectWailsEnvironment();
let fallbackConfig: MarkdownSettings = loadFallbackConfig();
let fallbackAssoc: FileAssocStatus = {
  registered: false,
  supported: true,
  platform: 'browser-preview',
  extensions: ['.md', '.markdown', '.mdown', '.mkd'],
  message:
    'Double-clicking Markdown files opens them directly in Downright (macOS Launch Services / Linux xdg-mime / Windows Default Apps).'
};
let untitledCounter = 1;
let currentWindowName = '';
let fallbackActiveFolder: FolderTree | null = null;

const PREVIEW_FOLDER_ROOT = '~/Projects/downright-docs';

const INITIAL_PREVIEW_FOLDER_FILES: Record<string, { title: string; kind: DocumentKind; content: string }> = {
  [`${PREVIEW_FOLDER_ROOT}/README.md`]: {
    title: 'README.md',
    kind: 'markdown',
    content: [
      '---',
      'title: "Downright Documentation"',
      'status: "Offline Workspace"',
      '---',
      '',
      '# Downright Documentation',
      '',
      'Open any folder to browse its Markdown and plain-text files from the far-left project sidebar without cluttering the top tab bar.',
      '',
      '## Project Mode Rules',
      '',
      '- **Single Active Buffer:** Selecting another file replaces the open buffer instead of accumulating tabs.',
      '- **Switch-Away Guard:** Departing a modified file prompts to **Save** or **Discard Changes** unless **Auto-Save Edits** is turned on.',
      '- **Auto-Save:** Saves edits automatically after **30 seconds** idle or immediately when switching away from the open file.',
      '',
      '## Quick Checklist',
      '',
      '1. Pick `docs/getting-started.md` or `architecture.md` in the left folder sidebar.',
      '2. Toggle **Outline** alongside the folder sidebar — both rails sit cleanly side by side.'
    ].join('\n')
  },
  [`${PREVIEW_FOLDER_ROOT}/architecture.md`]: {
    title: 'architecture.md',
    kind: 'markdown',
    content: [
      '# Architecture Overview',
      '',
      'Downright routes all file operations, folder scanning, and atomic disk writes through `internal/ops`.',
      '',
      '## Storage Model',
      '',
      '- Local `.md` and `.txt` files remain canonical on disk.',
      '- Directory scanning validates canonical roots and ignores `.git` and `node_modules`.',
      '',
      '## Rendering Pipeline',
      '',
      'Every buffer renders in sub-millisecond incremental blocks with zero scroll drift.'
    ].join('\n')
  },
  [`${PREVIEW_FOLDER_ROOT}/docs/getting-started.md`]: {
    title: 'getting-started.md',
    kind: 'markdown',
    content: [
      '# Getting Started',
      '',
      '## Keyboard Navigation',
      '',
      '- `Cmd/Ctrl+Alt+O` opens a folder workspace.',
      '- `Cmd/Ctrl+B` toggles the folder sidebar visibility.',
      '- `Cmd/Ctrl+\\` toggles the Markdown outline sidebar.'
    ].join('\n')
  },
  [`${PREVIEW_FOLDER_ROOT}/docs/auto-save-guide.md`]: {
    title: 'auto-save-guide.md',
    kind: 'markdown',
    content: [
      '# Auto-Save Behavior',
      '',
      'Enable **Auto-Save Edits** in **Settings** (`Cmd/Ctrl+,`) to write disk-backed files:',
      '',
      '- After **30 seconds** without typing.',
      '- Immediately whenever switching away to another file or closing the folder.'
    ].join('\n')
  },
  [`${PREVIEW_FOLDER_ROOT}/notes/changelog.txt`]: {
    title: 'changelog.txt',
    kind: 'plaintext',
    content: [
      'Downright Folder Workspace Notes',
      '--------------------------------',
      '- Plain text files open cleanly without Markdown parsing.',
      '- Switching away honors the same unsaved-changes and auto-save rules.'
    ].join('\n')
  }
};

let fallbackFolderStore: Record<string, { title: string; kind: DocumentKind; content: string }> = structuredClone(
  INITIAL_PREVIEW_FOLDER_FILES
);
let fallbackOpenDocs = new Map<string, { path: string; title: string; kind: DocumentKind; content: string }>();

function buildPreviewFolderTree(): FolderTree {
  return {
    rootPath: PREVIEW_FOLDER_ROOT,
    name: 'downright-docs',
    fileCount: 5,
    entries: [
      {
        name: 'docs',
        path: `${PREVIEW_FOLDER_ROOT}/docs`,
        relPath: 'docs',
        isDir: true,
        children: [
          {
            name: 'auto-save-guide.md',
            path: `${PREVIEW_FOLDER_ROOT}/docs/auto-save-guide.md`,
            relPath: 'docs/auto-save-guide.md',
            isDir: false,
            kind: 'markdown'
          },
          {
            name: 'getting-started.md',
            path: `${PREVIEW_FOLDER_ROOT}/docs/getting-started.md`,
            relPath: 'docs/getting-started.md',
            isDir: false,
            kind: 'markdown'
          }
        ]
      },
      {
        name: 'notes',
        path: `${PREVIEW_FOLDER_ROOT}/notes`,
        relPath: 'notes',
        isDir: true,
        children: [
          {
            name: 'changelog.txt',
            path: `${PREVIEW_FOLDER_ROOT}/notes/changelog.txt`,
            relPath: 'notes/changelog.txt',
            isDir: false,
            kind: 'plaintext'
          }
        ]
      },
      {
        name: 'architecture.md',
        path: `${PREVIEW_FOLDER_ROOT}/architecture.md`,
        relPath: 'architecture.md',
        isDir: false,
        kind: 'markdown'
      },
      {
        name: 'README.md',
        path: `${PREVIEW_FOLDER_ROOT}/README.md`,
        relPath: 'README.md',
        isDir: false,
        kind: 'markdown'
      }
    ]
  };
}

function loadFallbackConfig(): MarkdownSettings {
  try {
    const raw = localStorage.getItem(CONFIG_STORAGE_KEY);
    if (!raw) return { ...DEFAULT_SETTINGS };
    return { ...DEFAULT_SETTINGS, ...JSON.parse(raw) };
  } catch {
    return { ...DEFAULT_SETTINGS };
  }
}

function saveFallbackConfig(cfg: MarkdownSettings): void {
  try {
    localStorage.setItem(CONFIG_STORAGE_KEY, JSON.stringify(cfg));
  } catch {
    // Ignore storage quota errors
  }
}

function normalizeFallbackRecent(items: RecentFile[]): RecentFile[] {
  const seen = new Set<string>();
  const out: RecentFile[] = [];
  for (const item of items) {
    const path = String(item.path ?? '').trim();
    if (!path || seen.has(path)) continue;
    seen.add(path);
    const parts = path.split(/[\\/]/);
    const base = parts[parts.length - 1] || path;
    out.push({
      path,
      title: String(item.title ?? '').trim() || base,
      openedAt: item.openedAt
    });
    if (out.length >= MAX_RECENT_FILES) break;
  }
  return out;
}

function loadFallbackRecent(): RecentFile[] {
  try {
    const raw = localStorage.getItem(RECENT_STORAGE_KEY);
    if (raw !== null) {
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) {
        return normalizeFallbackRecent(parsed as RecentFile[]);
      }
    }
  } catch {
    // Fall back to seeded tabs
  }
  return normalizeFallbackRecent(
    createInitialFallbackTabs()
      .filter((t) => Boolean(t.path))
      .map((t) => ({ path: t.path, title: t.title, openedAt: new Date().toISOString() }))
  );
}

function saveFallbackRecent(items: RecentFile[]): void {
  try {
    localStorage.setItem(RECENT_STORAGE_KEY, JSON.stringify(normalizeFallbackRecent(items)));
  } catch {
    // Ignore storage quota errors
  }
}

let fallbackRecent: RecentFile[] = loadFallbackRecent();

function addFallbackRecent(path: string, title?: string): RecentFile[] {
  const p = path.trim();
  if (!p) return fallbackRecent;
  const parts = p.split(/[\\/]/);
  const resolvedTitle = (title ?? '').trim() || parts[parts.length - 1] || p;
  fallbackRecent = normalizeFallbackRecent([
    { path: p, title: resolvedTitle, openedAt: new Date().toISOString() },
    ...fallbackRecent
  ]);
  saveFallbackRecent(fallbackRecent);
  return [...fallbackRecent];
}

function normalizeTheme(raw: Record<string, unknown>): ThemeInfo {
  const id = String(raw.id ?? 'alabaster');
  const name = String(raw.name ?? id);
  const shortName = String(raw.shortName ?? raw.short ?? name);
  const tokens = (raw.tokens as Record<string, string> | undefined) ?? undefined;
  const source = String(raw.source ?? '');
  const builtin = typeof raw.builtin === 'boolean' ? raw.builtin : source === 'builtin';
  const isDark = typeof raw.isDark === 'boolean' ? raw.isDark : Boolean(raw.dark);
  const badge =
    typeof raw.badge === 'string'
      ? raw.badge
      : id === 'high-contrast'
        ? 'AAA'
        : builtin
          ? 'AA'
          : 'User';
  const bg = String(raw.bg ?? tokens?.['--dr-bg'] ?? (isDark ? '#18181B' : '#FAF8F4'));
  const accent = String(raw.accent ?? tokens?.['--dr-accent'] ?? (isDark ? '#E07A5F' : '#8C3B2B'));
  const customCss = typeof raw.customCss === 'string' ? raw.customCss : undefined;
  return { id, name, shortName, badge, isDark, bg, accent, builtin, tokens, customCss };
}

function normalizeAssoc(raw: Record<string, unknown>): FileAssocStatus {
  const nested = (raw.status as Record<string, unknown> | undefined) ?? raw;
  const registered = Boolean(raw.isDefault ?? nested.isDefault ?? raw.registered ?? nested.registered);
  const extensions = Array.isArray(nested.extensions)
    ? nested.extensions.map(String)
    : ['.md', '.markdown', '.mdown', '.mkd'];
  return {
    registered,
    supported: nested.supported === undefined ? true : Boolean(nested.supported),
    platform: String(nested.platform ?? ''),
    extensions,
    message: String(raw.message ?? nested.message ?? fallbackAssoc.message)
  };
}

function normalizeUpdateStatus(raw: Record<string, unknown>): UpdateStatus {
  return {
    available: Boolean(raw.available),
    currentVersion: String(raw.currentVersion ?? ''),
    latestVersion: raw.latestVersion ? String(raw.latestVersion) : undefined,
    releaseNotes: raw.releaseNotes ? String(raw.releaseNotes) : undefined,
    managedInstall: Boolean(raw.managedInstall),
    managedBy: raw.managedBy ? String(raw.managedBy) : undefined,
    verified: Boolean(raw.verified),
    message: raw.message ? String(raw.message) : undefined,
    checkedAt: raw.checkedAt ? String(raw.checkedAt) : new Date().toLocaleTimeString(),
    error: raw.error ? String(raw.error) : undefined,
    installing: Boolean(raw.installing),
    simulated: Boolean(raw.simulated)
  };
}

async function callGo<T>(method: string, ...args: unknown[]): Promise<T> {
  return (await Call.ByName(`${SERVICE}.${method}`, ...args)) as T;
}

function backendError(action: string, err: unknown): Error {
  const detail = err instanceof Error ? err.message : String(err ?? 'Unknown backend error');
  return new Error(`${action}: ${detail}`);
}

export interface EventHandlers {
  onOpenFile?: (doc: TabDocument) => void;
  onOpenFolder?: (tree: FolderTree) => void;
  onExternalChange?: (payload: { id: string; path: string; content?: string }) => void;
  onUpdateAvailable?: (status: UpdateStatus) => void;
  onMenuAction?: (action: MenuActionType) => void;
  onConfirmClose?: (req: CloseConfirmRequest) => void;
  onRecentFiles?: (files: RecentFile[]) => void;
  onDropNotice?: (notice: DropNotice) => void;
}

function hasDisallowedControlChars(s: string, allowBodyWhitespace: boolean): boolean {
  for (let i = 0; i < s.length; i++) {
    const code = s.charCodeAt(i);
    if (allowBodyWhitespace && (code === 0x0a || code === 0x0d || code === 0x09)) {
      continue;
    }
    if (code < 0x20 || code === 0x7f) {
      return true;
    }
  }
  return false;
}

function isSafeBrowserExternalUrl(trimmed: string): boolean {
  if (!trimmed) return false;
  for (let i = 0; i < trimmed.length; i++) {
    const code = trimmed.charCodeAt(i);
    if (code <= 0x20 || code === 0x7f) return false;
  }
  try {
    const parsed = new URL(trimmed);
    const scheme = parsed.protocol.toLowerCase();
    if (scheme === 'http:' || scheme === 'https:') {
      return Boolean(parsed.hostname);
    }
    if (scheme !== 'mailto:' || parsed.username || parsed.password) {
      return false;
    }
    if (trimmed.slice(7).startsWith('//')) {
      return false;
    }
    const rawFrag = parsed.hash ? parsed.hash.slice(1) : '';
    const frag = rawFrag ? decodeURIComponent(rawFrag) : '';
    if (hasDisallowedControlChars(rawFrag, false) || hasDisallowedControlChars(frag, false)) {
      return false;
    }
    if (!parsed.pathname && !parsed.search) {
      return false;
    }
    if (parsed.pathname) {
      const recipients = decodeURIComponent(parsed.pathname);
      for (let i = 0; i < recipients.length; i++) {
        const ch = recipients[i];
        const code = recipients.charCodeAt(i);
        if (code <= 0x20 || code === 0x7f || ch === '<' || ch === '>') {
          return false;
        }
      }
      for (const rcpt of recipients.split(',')) {
        const at = rcpt.indexOf('@');
        if (!rcpt || at <= 0 || at === rcpt.length - 1 || rcpt.indexOf('@', at + 1) !== -1) {
          return false;
        }
      }
    }
    if (parsed.search) {
      const query = parsed.search.slice(1);
      for (const part of query.split('&')) {
        if (!part) continue;
        const eq = part.indexOf('=');
        const rawKey = eq === -1 ? part : part.slice(0, eq);
        const rawVal = eq === -1 ? '' : part.slice(eq + 1);
        const key = decodeURIComponent(rawKey.replace(/\+/g, ' '));
        const keyTrim = key.trim().toLowerCase();
        if (!keyTrim || hasDisallowedControlChars(key, false)) return false;
        if (keyTrim === 'attach' || keyTrim === 'attachment') return false;
        const val = decodeURIComponent(rawVal.replace(/\+/g, ' '));
        if (hasDisallowedControlChars(val, keyTrim === 'body')) return false;
      }
    }
    return true;
  } catch {
    return false;
  }
}

export const bridge = {
  isWails(): boolean {
    return wailsActive;
  },

  getWindowName(): string {
    return currentWindowName;
  },

  async bootstrap(): Promise<BootstrapState> {
    if (wailsActive) {
      try {
        currentWindowName = await Window.Name();
      } catch {
        currentWindowName = '';
      }
      let raw: Record<string, unknown>;
      try {
        raw = await callGo<Record<string, unknown>>('GetInitialState');
      } catch (err) {
        throw backendError('Unable to initialize Downright backend', err);
      }
      const rawTabs = (raw.tabs ?? raw.documents ?? []) as TabDocument[];
      const rawThemes = Array.isArray(raw.themes)
        ? raw.themes.map((t) => normalizeTheme(t as Record<string, unknown>))
        : BUILTIN_THEMES;
      const rawAssoc = (raw.fileAssoc ?? raw.assoc ?? {}) as Record<string, unknown>;
      const rawRecent = Array.isArray(raw.recentFiles) ? (raw.recentFiles as RecentFile[]) : [];
      const rawFolder = (raw.folder as FolderTree | undefined) ?? null;
      return {
        tabs: rawTabs,
        activeTabId: raw.activeTabId ? String(raw.activeTabId) : rawTabs[0]?.id,
        folder: rawFolder,
        config: { ...DEFAULT_SETTINGS, ...((raw.config as Partial<MarkdownSettings>) ?? {}) },
        recentFiles: rawRecent,
        themes: rawThemes.length ? rawThemes : BUILTIN_THEMES,
        fileAssoc: normalizeAssoc(rawAssoc),
        appVersion: String(raw.appVersion ?? raw.version ?? '1.0.0'),
        isWails: true,
        startupNotice: raw.startupNotice ? String(raw.startupNotice) : undefined
      };
    }

    // Browser preview mode is strictly dev/browser-only and never touches the filesystem.
    return {
      tabs: createInitialFallbackTabs(),
      folder: fallbackActiveFolder,
      config: { ...fallbackConfig },
      recentFiles: [...fallbackRecent],
      themes: BUILTIN_THEMES,
      fileAssoc: { ...fallbackAssoc },
      appVersion: '1.0.0-preview',
      isWails: false
    };
  },

  async renderDocument(
    id: string,
    content: string,
    settings: MarkdownSettings,
    forceFull = false,
    kind: DocumentKind = 'markdown'
  ): Promise<RenderResult> {
    if (wailsActive) {
      try {
        return await callGo<RenderResult>('RenderDocument', id, content, settings, forceFull);
      } catch (err) {
        throw backendError('Render failed', err);
      }
    }
    if (kind === 'plaintext') {
      return buildPlainTextRenderResult(content);
    }
    if (forceFull) {
      resetPreviewCache(id);
    }
    return renderMarkdownFallback(id, content, settings);
  },

  async searchDocument(id: string, content: string, query: string): Promise<SearchResult> {
    if (wailsActive) {
      try {
        const raw = await callGo<SearchResult | SearchResult['matches']>('SearchDocument', id, content, query);
        if (Array.isArray(raw)) {
          return { count: raw.length, matches: raw };
        }
        return raw;
      } catch (err) {
        throw backendError('Search failed', err);
      }
    }
    return searchMatchesFallback(content, query);
  },

  async openFileDialog(): Promise<TabDocument | null> {
    if (wailsActive) {
      return await callGo<TabDocument | null>('OpenFileDialog');
    }
    return await new Promise<TabDocument | null>((resolve) => {
      const input = document.createElement('input');
      input.type = 'file';
      input.accept = '.md,.markdown,.mdown,.mkd,.mkdn,.mdwn,.txt,.text,.log,text/markdown,text/plain';
      input.style.display = 'none';
      input.addEventListener('change', async () => {
        const file = input.files?.[0];
        document.body.removeChild(input);
        if (!file) {
          resolve(null);
          return;
        }
        const buf = new Uint8Array(await file.arrayBuffer());
        const kind = classifyFileNameAndBytes(file.name, buf);
        if (!kind) {
          resolve(null);
          return;
        }
        const content = new TextDecoder('utf-8').decode(buf);
        addFallbackRecent(file.name, file.name);
        resolve({
          id: `tab-local-${Date.now()}`,
          title: file.name,
          path: file.name,
          kind,
          dirty: false,
          content
        });
      });
      input.addEventListener('cancel', () => {
        if (input.parentNode) document.body.removeChild(input);
        resolve(null);
      });
      document.body.appendChild(input);
      input.click();
    });
  },

  async pickFolderDialog(): Promise<string> {
    if (wailsActive) {
      return (await callGo<string>('PickFolderDialog')) || '';
    }
    return PREVIEW_FOLDER_ROOT;
  },

  async openFolderDialog(): Promise<FolderTree | null> {
    if (wailsActive) {
      return await callGo<FolderTree | null>('OpenFolderDialog');
    }
    fallbackActiveFolder = buildPreviewFolderTree();
    return fallbackActiveFolder;
  },

  async openFolder(path: string): Promise<FolderTree | null> {
    if (wailsActive) {
      return await callGo<FolderTree | null>('OpenFolder', path);
    }
    fallbackActiveFolder = buildPreviewFolderTree();
    return fallbackActiveFolder;
  },

  async refreshFolder(): Promise<FolderTree | null> {
    if (wailsActive) {
      return await callGo<FolderTree | null>('RefreshFolder');
    }
    if (!fallbackActiveFolder) return null;
    fallbackActiveFolder = buildPreviewFolderTree();
    return fallbackActiveFolder;
  },

  async closeFolder(): Promise<void> {
    if (wailsActive) {
      await callGo<void>('CloseFolder');
      return;
    }
    fallbackActiveFolder = null;
  },

  async openFolderFile(path: string): Promise<TabDocument | null> {
    if (wailsActive) {
      return await callGo<TabDocument | null>('OpenFolderFile', path);
    }
    const entry = fallbackFolderStore[path];
    if (!entry) {
      throw new Error(`File not found in preview folder: ${path}`);
    }
    let hash = 2166136261;
    for (let i = 0; i < path.length; i++) {
      hash ^= path.charCodeAt(i);
      hash = Math.imul(hash, 16777619);
    }
    const id = `tab-folder-${(hash >>> 0).toString(16)}-${Date.now()}`;
    fallbackOpenDocs.set(id, { path, title: entry.title, kind: entry.kind, content: entry.content });
    return {
      id,
      title: entry.title,
      path,
      kind: entry.kind,
      dirty: false,
      content: entry.content
    };
  },

  async getRecentFiles(): Promise<RecentFile[]> {
    if (wailsActive) {
      try {
        const list = await callGo<RecentFile[] | null>('GetRecentFiles');
        return Array.isArray(list) ? list : [];
      } catch (err) {
        throw backendError('Unable to load recent files', err);
      }
    }
    return [...fallbackRecent];
  },

  async openRecentFile(path: string): Promise<TabDocument | null> {
    if (wailsActive) {
      return await callGo<TabDocument | null>('OpenRecentFile', path);
    }
    const existingFallback = createInitialFallbackTabs().find((t) => t.path === path);
    addFallbackRecent(path, existingFallback?.title);
    if (existingFallback) {
      return { ...existingFallback, dirty: false };
    }
    const parts = path.split(/[\\/]/);
    const title = parts[parts.length - 1] || path;
    return {
      id: `tab-recent-${Date.now()}`,
      title,
      path,
      dirty: false,
      content: `# ${title}\n\nReopened from Recent Files (\`${path}\`).\n`
    };
  },

  async removeRecentFile(path: string): Promise<RecentFile[]> {
    if (wailsActive) {
      const list = await callGo<RecentFile[] | null>('RemoveRecentFile', path);
      return Array.isArray(list) ? list : [];
    }
    fallbackRecent = fallbackRecent.filter((it) => it.path !== path);
    saveFallbackRecent(fallbackRecent);
    return [...fallbackRecent];
  },

  async clearRecentFiles(): Promise<void> {
    if (wailsActive) {
      await callGo<void>('ClearRecentFiles');
      return;
    }
    fallbackRecent = [];
    saveFallbackRecent([]);
  },

  async newDocument(): Promise<TabDocument> {
    if (wailsActive) {
      try {
        return await callGo<TabDocument>('NewDocument');
      } catch (err) {
        throw backendError('Unable to create a new document', err);
      }
    }
    const n = untitledCounter++;
    const title = `untitled-${n}.md`;
    return {
      id: `tab-untitled-${Date.now()}-${n}`,
      title,
      path: '',
      dirty: false,
      content: [
        '---',
        `title: "Untitled Draft ${n}"`,
        'updated: "2026-12-16"',
        '---',
        '',
        `# Untitled Draft ${n}`,
        '',
        'Begin writing in serene, distraction-free Markdown.'
      ].join('\n')
    };
  },

  async getStressDocument(): Promise<TabDocument> {
    if (wailsActive) {
      try {
        return await callGo<TabDocument>('GetStressDocument');
      } catch (err) {
        throw backendError('Unable to open stress document', err);
      }
    }
    return {
      id: 'tab-stress-400kb',
      title: 'stress-400kb.md',
      path: '~/benchmarks/stress-400kb.md',
      dirty: false,
      content: generateStressDoc()
    };
  },

  async saveDocument(id: string, content: string): Promise<SaveResult | null> {
    if (wailsActive) {
      try {
        return await callGo<SaveResult | null>('SaveDocument', id, content);
      } catch (err) {
        throw backendError('Save failed', err);
      }
    }
    throw new Error('Saving is unavailable in browser preview mode. Run the desktop app to write files.');
  },

  async saveExistingDocument(id: string): Promise<SaveResult | null> {
    if (wailsActive) {
      try {
        return await callGo<SaveResult | null>('SaveExistingDocument', id);
      } catch (err) {
        throw backendError('Save failed', err);
      }
    }
    throw new Error('Saving is unavailable in browser preview mode. Run the desktop app to write files.');
  },

  async saveDocumentAs(id: string, content: string): Promise<SaveResult | null> {
    if (wailsActive) {
      try {
        return await callGo<SaveResult | null>('SaveDocumentAs', id, content);
      } catch (err) {
        throw backendError('Save failed', err);
      }
    }
    throw new Error('Saving is unavailable in browser preview mode. Run the desktop app to write files.');
  },

  async discardDirtyDocuments(): Promise<void> {
    if (wailsActive) {
      await callGo<void>('DiscardDirtyDocuments');
    }
  },

  async closeCurrentWindow(windowName = currentWindowName): Promise<void> {
    if (wailsActive) {
      await callGo<void>('CloseCurrentWindow', windowName);
    }
  },

  async confirmCloseWindow(windowName = currentWindowName): Promise<void> {
    if (wailsActive) {
      await callGo<void>('ConfirmCloseWindow', windowName);
    }
  },

  async confirmQuit(): Promise<void> {
    if (wailsActive) {
      await callGo<void>('ConfirmQuit');
    }
  },

  async closeDocument(id: string): Promise<void> {
    resetPreviewCache(id);
    fallbackOpenDocs.delete(id);
    if (wailsActive) {
      try {
        await callGo<void>('CloseDocument', id);
      } catch {
        // Ignore
      }
    }
  },

  async reloadDocument(id: string): Promise<TabDocument | null> {
    if (wailsActive) {
      return await callGo<TabDocument | null>('ReloadDocument', id);
    }
    return null;
  },

  async updateConfig(partial: Partial<MarkdownSettings>): Promise<MarkdownSettings> {
    if (wailsActive) {
      try {
        return await callGo<MarkdownSettings>('UpdateConfig', partial);
      } catch (err) {
        throw backendError('Unable to save settings', err);
      }
    }
    fallbackConfig = { ...fallbackConfig, ...partial };
    saveFallbackConfig(fallbackConfig);
    return { ...fallbackConfig };
  },

  async getTheme(themeId: string): Promise<ThemeInfo | undefined> {
    if (wailsActive) {
      try {
        const raw = await callGo<Record<string, unknown>>('GetTheme', themeId);
        if (raw) return normalizeTheme(raw);
      } catch (err) {
        throw backendError('Unable to load theme', err);
      }
    }
    return BUILTIN_THEMES.find((t) => t.id === themeId);
  },

  async exportHtml(tab: TabDocument, renderedHtml: string, settings: MarkdownSettings): Promise<void> {
    if (wailsActive) {
      try {
        await callGo<string>('ExportHTML', tab.id, tab.content, settings);
        return;
      } catch (err) {
        throw backendError('Export failed', err);
      }
    }
    exportStandaloneHtmlFallback(tab.title, renderedHtml, settings);
  },

  async printDocument(): Promise<void> {
    if (wailsActive) {
      await Window.Print();
      return;
    }
    window.print();
  },

  async registerFileAssociations(): Promise<FileAssocStatus> {
    if (wailsActive) {
      const raw = await callGo<Record<string, unknown>>('RegisterFileAssociations');
      return normalizeAssoc(raw);
    }
    fallbackAssoc = {
      ...fallbackAssoc,
      registered: !fallbackAssoc.registered,
      message: !fallbackAssoc.registered
        ? 'Registered .md, .markdown, .mdown, .mkd to open in Downright (simulated in browser preview).'
        : 'Double-clicking Markdown files opens them directly in Downright (macOS Launch Services / Linux xdg-mime / Windows Default Apps).'
    };
    return { ...fallbackAssoc };
  },

  async resetFileAssociationsPreview(): Promise<FileAssocStatus> {
    fallbackAssoc = {
      ...fallbackAssoc,
      registered: false,
      message:
        'Double-clicking Markdown files opens them directly in Downright (macOS Launch Services / Linux xdg-mime / Windows Default Apps).'
    };
    return { ...fallbackAssoc };
  },

  async checkForUpdates(): Promise<UpdateStatus> {
    if (wailsActive) {
      const raw = await callGo<Record<string, unknown>>('CheckForUpdates');
      return normalizeUpdateStatus(raw);
    }
    return {
      available: false,
      currentVersion: '1.0.0-preview',
      checkedAt: new Date().toLocaleTimeString(),
      simulated: true
    };
  },

  async installUpdate(): Promise<void> {
    if (wailsActive) {
      await callGo<void>('InstallUpdate');
    }
  },

  async openExternalUrl(url: string): Promise<void> {
    if (wailsActive) {
      try {
        await callGo<void>('OpenExternalURL', url);
        return;
      } catch (err) {
        throw backendError('Unable to open link', err);
      }
    }
    const trimmed = url.trim();
    if (isSafeBrowserExternalUrl(trimmed)) {
      window.open(trimmed, '_blank', 'noopener,noreferrer');
    }
  },

  subscribeEvents(handlers: EventHandlers): () => void {
    const unsubs: Array<() => void> = [];
    if (wailsActive) {
      if (handlers.onOpenFile) {
        unsubs.push(
          Events.On('downright:open-file', (ev) => {
            if (ev?.data) handlers.onOpenFile?.(ev.data as TabDocument);
          })
        );
      }
      if (handlers.onOpenFolder) {
        unsubs.push(
          Events.On('downright:open-folder', (ev) => {
            if (ev?.data) handlers.onOpenFolder?.(ev.data as FolderTree);
          })
        );
      }
      if (handlers.onExternalChange) {
        unsubs.push(
          Events.On('downright:external-change', (ev) => {
            if (ev?.data) {
              handlers.onExternalChange?.(ev.data as { id: string; path: string; content?: string });
            }
          })
        );
      }
      if (handlers.onUpdateAvailable) {
        unsubs.push(
          Events.On('downright:update-available', (ev) => {
            if (ev?.data) {
              handlers.onUpdateAvailable?.(normalizeUpdateStatus(ev.data as Record<string, unknown>));
            }
          })
        );
      }
      if (handlers.onMenuAction) {
        unsubs.push(
          Events.On('downright:menu-action', (ev) => {
            if (ev?.data) handlers.onMenuAction?.(ev.data as MenuActionType);
          })
        );
      }
      if (handlers.onConfirmClose) {
        unsubs.push(
          Events.On('downright:confirm-close', (ev) => {
            const req = ev?.data as CloseConfirmRequest | undefined;
            if (!req) return;
            if (req.windowName && currentWindowName && req.windowName !== currentWindowName) {
              return;
            }
            handlers.onConfirmClose?.(req);
          })
        );
      }
      if (handlers.onRecentFiles) {
        unsubs.push(
          Events.On('downright:recent-files', (ev) => {
            if (Array.isArray(ev?.data)) {
              handlers.onRecentFiles?.(ev.data as RecentFile[]);
            }
          })
        );
      }
      if (handlers.onDropNotice) {
        unsubs.push(
          Events.On('downright:drop-notice', (ev) => {
            const notice = ev?.data as DropNotice | undefined;
            if (!notice) return;
            if (notice.windowName && currentWindowName && notice.windowName !== currentWindowName) {
              return;
            }
            handlers.onDropNotice?.(notice);
          })
        );
      }
    }
    return () => {
      for (const unsub of unsubs) unsub();
    };
  }
};
