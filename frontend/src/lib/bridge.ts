import { Call, Events } from '@wailsio/runtime';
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
  FileAssocStatus,
  MarkdownSettings,
  MenuActionType,
  RenderResult,
  SaveResult,
  SearchResult,
  TabDocument,
  ThemeInfo,
  UpdateStatus
} from './types';

const SERVICE = 'github.com/crueber/downright/internal/ui.AppService';
const CONFIG_STORAGE_KEY = 'downright.preview.config.v1';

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

export interface EventHandlers {
  onOpenFile?: (doc: TabDocument) => void;
  onExternalChange?: (payload: { id: string; path: string; content?: string }) => void;
  onUpdateAvailable?: (status: UpdateStatus) => void;
  onMenuAction?: (action: MenuActionType) => void;
}

export const bridge = {
  isWails(): boolean {
    return wailsActive;
  },

  async bootstrap(): Promise<BootstrapState> {
    if (wailsActive) {
      try {
        const raw = await callGo<Record<string, unknown>>('GetInitialState');
        const rawTabs = (raw.tabs ?? raw.documents ?? []) as TabDocument[];
        const rawThemes = Array.isArray(raw.themes)
          ? raw.themes.map((t) => normalizeTheme(t as Record<string, unknown>))
          : BUILTIN_THEMES;
        const rawAssoc = (raw.fileAssoc ?? raw.assoc ?? {}) as Record<string, unknown>;
        return {
          tabs: rawTabs.length ? rawTabs : createInitialFallbackTabs(),
          activeTabId: raw.activeTabId ? String(raw.activeTabId) : rawTabs[0]?.id,
          config: { ...DEFAULT_SETTINGS, ...((raw.config as Partial<MarkdownSettings>) ?? {}) },
          themes: rawThemes.length ? rawThemes : BUILTIN_THEMES,
          fileAssoc: normalizeAssoc(rawAssoc),
          appVersion: String(raw.appVersion ?? raw.version ?? '1.0.0'),
          isWails: true
        };
      } catch {
        wailsActive = false;
      }
    }

    return {
      tabs: createInitialFallbackTabs(),
      config: { ...fallbackConfig },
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
    forceFull = false
  ): Promise<RenderResult> {
    if (wailsActive) {
      try {
        return await callGo<RenderResult>('RenderDocument', id, content, settings, forceFull);
      } catch {
        // Fallback if backend unavailable
      }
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
      } catch {
        // Fallback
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
      input.accept = '.md,.markdown,.mdown,.mkd,.txt,text/markdown,text/plain';
      input.style.display = 'none';
      input.addEventListener('change', async () => {
        const file = input.files?.[0];
        document.body.removeChild(input);
        if (!file) {
          resolve(null);
          return;
        }
        const content = await file.text();
        resolve({
          id: `tab-local-${Date.now()}`,
          title: file.name,
          path: file.name,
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

  async newDocument(): Promise<TabDocument> {
    if (wailsActive) {
      try {
        return await callGo<TabDocument>('NewDocument');
      } catch {
        // Fallback
      }
    }
    const n = untitledCounter++;
    const title = `untitled-${n}.md`;
    return {
      id: `tab-untitled-${Date.now()}-${n}`,
      title,
      path: `~/docs/downright/${title}`,
      dirty: true,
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
      } catch {
        // Fallback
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

  async saveDocument(id: string, content: string): Promise<SaveResult> {
    if (wailsActive) {
      return await callGo<SaveResult>('SaveDocument', id, content);
    }
    return {
      id,
      path: '',
      title: '',
      dirty: false,
      savedAt: new Date().toISOString()
    };
  },

  async saveDocumentAs(id: string, content: string): Promise<SaveResult | null> {
    if (wailsActive) {
      return await callGo<SaveResult | null>('SaveDocumentAs', id, content);
    }
    return {
      id,
      path: '',
      title: '',
      dirty: false,
      savedAt: new Date().toISOString()
    };
  },

  async closeDocument(id: string): Promise<void> {
    resetPreviewCache(id);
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
    fallbackConfig = { ...fallbackConfig, ...partial };
    saveFallbackConfig(fallbackConfig);
    if (wailsActive) {
      try {
        return await callGo<MarkdownSettings>('UpdateConfig', partial);
      } catch {
        // Fallback
      }
    }
    return { ...fallbackConfig };
  },

  async getTheme(themeId: string): Promise<ThemeInfo | undefined> {
    if (wailsActive) {
      try {
        const raw = await callGo<Record<string, unknown>>('GetTheme', themeId);
        if (raw) return normalizeTheme(raw);
      } catch {
        // Fallback
      }
    }
    return BUILTIN_THEMES.find((t) => t.id === themeId);
  },

  async exportHtml(tab: TabDocument, renderedHtml: string, settings: MarkdownSettings): Promise<void> {
    if (wailsActive) {
      try {
        await callGo<string>('ExportHTML', tab.id, tab.content, settings);
        return;
      } catch {
        // Fallback to browser download
      }
    }
    exportStandaloneHtmlFallback(tab.title, renderedHtml, settings);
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
      } catch {
        // Do not navigate WebView
      }
    }
    const lower = url.trim().toLowerCase();
    if (lower.startsWith('https://') || lower.startsWith('http://') || lower.startsWith('mailto:')) {
      window.open(url, '_blank', 'noopener,noreferrer');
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
    }
    return () => {
      for (const unsub of unsubs) unsub();
    };
  }
};
