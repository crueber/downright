import type { MarkdownSettings, ThemeInfo } from './types';

export const BUILTIN_THEMES: ThemeInfo[] = [
  {
    id: 'alabaster',
    name: 'Alabaster Paper',
    shortName: 'Alabaster',
    badge: 'AA',
    isDark: false,
    bg: '#FAF8F4',
    accent: '#8C3B2B',
    builtin: true
  },
  {
    id: 'charcoal',
    name: 'Charcoal Ink',
    shortName: 'Charcoal',
    badge: 'AA',
    isDark: true,
    bg: '#18181B',
    accent: '#E07A5F',
    builtin: true
  },
  {
    id: 'sepia',
    name: 'Sepia Folio',
    shortName: 'Sepia',
    badge: 'AA',
    isDark: false,
    bg: '#F4ECD8',
    accent: '#8B4513',
    builtin: true
  },
  {
    id: 'high-contrast',
    name: 'High-Contrast Print',
    shortName: 'Print',
    badge: 'AAA',
    isDark: false,
    bg: '#FFFFFF',
    accent: '#1D4ED8',
    builtin: true
  }
];

export const DEFAULT_SETTINGS: MarkdownSettings = {
  frontmatter: true,
  callouts: true,
  math: true,
  mermaid: true,
  rawHtml: 'escaped',
  remoteImages: false,
  proseFont: 'serif',
  viewerWidth: 'static',
  viewerMaxWidth: 700,
  editorWidth: 'static',
  editorMaxWidth: 780,
  scrollSync: true,
  lineNumbers: true,
  lineWrap: true,
  fontScale: 100,
  autoCheckUpdates: false,
  autoSave: false,
  theme: 'alabaster'
};

const CUSTOM_CSS_STYLE_ID = 'dr-custom-theme-css';
let appliedCustomVarKeys: string[] = [];

function sanitizeCssValue(value: string): string {
  const trimmed = String(value || '').trim();
  if (/url\s*\(|@import|expression\s*\(|javascript:/i.test(trimmed)) {
    return '';
  }
  return trimmed;
}

function sanitizeCustomCssBlock(css: string): string {
  return String(css || '')
    .replace(/@import[^;]*;/gi, '')
    .replace(/url\s*\(\s*(['"]?)(?:https?:|javascript:|vbscript:|data:text\/html)[^)]*\)/gi, 'none')
    .replace(/expression\s*\([^)]*\)/gi, 'none');
}

/**
 * Applies either a built-in theme (via data-theme attribute) or a user custom
 * theme loaded from Go internal/theme (setting all --dr-* / --tok-* tokens
 * and optional sanitized custom CSS). Returns true if the active theme is dark.
 */
export function applyTheme(themeId: string, themeDef?: ThemeInfo): boolean {
  const root = document.documentElement;

  for (const key of appliedCustomVarKeys) {
    root.style.removeProperty(key);
  }
  appliedCustomVarKeys = [];

  let styleEl = document.getElementById(CUSTOM_CSS_STYLE_ID) as HTMLStyleElement | null;

  const builtin = BUILTIN_THEMES.find((t) => t.id === themeId);
  const resolved = themeDef ?? builtin ?? BUILTIN_THEMES[0];
  const isDark = resolved.isDark;

  root.setAttribute('data-theme', resolved.id);
  root.setAttribute('data-theme-mode', isDark ? 'dark' : 'light');
  root.style.colorScheme = isDark ? 'dark' : 'light';
  document.getElementById('dr-boot-theme')?.remove();

  if (!resolved.builtin && resolved.tokens) {
    for (const [key, rawVal] of Object.entries(resolved.tokens)) {
      if (!key.startsWith('--dr-') && !key.startsWith('--tok-')) continue;
      const safe = sanitizeCssValue(rawVal);
      if (!safe) continue;
      root.style.setProperty(key, safe);
      appliedCustomVarKeys.push(key);
    }
  }

  if (!resolved.builtin && resolved.customCss) {
    if (!styleEl) {
      styleEl = document.createElement('style');
      styleEl.id = CUSTOM_CSS_STYLE_ID;
      document.head.appendChild(styleEl);
    }
    styleEl.textContent = sanitizeCustomCssBlock(resolved.customCss);
  } else if (styleEl) {
    styleEl.textContent = '';
  }

  return isDark;
}

export function applyTypographyAndWidth(settings: MarkdownSettings): void {
  const root = document.documentElement;
  root.setAttribute('data-prose', settings.proseFont === 'sans' ? 'sans' : 'serif');
  root.setAttribute('data-viewer-width', settings.viewerWidth === 'fluid' ? 'fluid' : 'static');
  root.setAttribute('data-editor-width', settings.editorWidth === 'fluid' ? 'fluid' : 'static');
  root.style.setProperty('--dr-viewer-max-width', `${Math.max(540, Math.min(1060, settings.viewerMaxWidth))}px`);
  root.style.setProperty('--dr-editor-max-width', `${Math.max(560, Math.min(1200, settings.editorMaxWidth))}px`);
  root.style.setProperty('--dr-font-scale', String(Math.max(85, Math.min(130, settings.fontScale)) / 100));
}
