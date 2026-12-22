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
  scrollAcceleration: true,
  lineNumbers: true,
  lineWrap: true,
  fontScale: 100,
  autoCheckUpdates: true,
  autoSave: false,
  theme: 'alabaster'
};

const CUSTOM_CSS_STYLE_ID = 'dr-custom-theme-css';
let appliedCustomVarKeys: string[] = [];

// Must match theme.SemanticTokenKeys in internal/theme/theme.go.
const ALLOWED_THEME_TOKEN_KEYS = new Set<string>([
  '--dr-bg',
  '--dr-surface',
  '--dr-surface-2',
  '--dr-surface-elevated',
  '--dr-text',
  '--dr-muted',
  '--dr-subtle',
  '--dr-border',
  '--dr-border-subtle',
  '--dr-accent',
  '--dr-accent-ink',
  '--dr-accent-soft',
  '--dr-code-bg',
  '--dr-shadow',
  '--dr-backdrop',
  '--dr-lightbox-bg',
  '--dr-note',
  '--dr-note-bg',
  '--dr-tip',
  '--dr-tip-bg',
  '--dr-important',
  '--dr-important-bg',
  '--dr-warning',
  '--dr-warning-bg',
  '--dr-caution',
  '--dr-caution-bg',
  '--dr-find-bg',
  '--dr-find-ink',
  '--dr-find-active-bg',
  '--dr-find-active-ink',
  '--tok-kw',
  '--tok-str',
  '--tok-num',
  '--tok-cm',
  '--tok-type',
  '--tok-add',
  '--tok-del'
]);

const SAFE_CSS_VALUE_RE = /^[A-Za-z0-9#%.,() +\-/]+$/;

export function sanitizeThemeTokenValue(value: unknown): string {
  const trimmed = String(value ?? '').trim();
  if (!trimmed || trimmed.length > 256) return '';
  if (!SAFE_CSS_VALUE_RE.test(trimmed)) return '';
  const lower = trimmed.toLowerCase();
  if (
    lower.includes('url(') ||
    lower.includes('expression(') ||
    lower.includes('javascript') ||
    lower.includes('vbscript') ||
    lower.includes('data:') ||
    lower.includes('@import') ||
    lower.includes('var(') ||
    lower.includes('calc(')
  ) {
    return '';
  }
  return trimmed;
}

export function sanitizeThemeTokens(tokens: Record<string, string> | undefined): Record<string, string> {
  const safeTokens: Record<string, string> = {};
  if (!tokens) return safeTokens;
  for (const [key, rawVal] of Object.entries(tokens)) {
    if (!ALLOWED_THEME_TOKEN_KEYS.has(key)) continue;
    const safe = sanitizeThemeTokenValue(rawVal);
    if (!safe) continue;
    safeTokens[key] = safe;
  }
  return safeTokens;
}

function decodeCssSimpleEscapes(css: string): string {
  return css
    .replace(/\\(?:\r\n|\r|\n)/g, '')
    .replace(/\\([0-9a-fA-F]{1,6})\s?/g, (_m, hex: string) => {
      const cp = parseInt(hex, 16);
      if (!Number.isFinite(cp) || cp <= 0 || cp > 0x10ffff) return '';
      return String.fromCodePoint(cp);
    })
    .replace(/\\([^\n\r0-9a-fA-F])/g, '$1');
}

function isSafeCssRasterDataUrl(lower: string): boolean {
  return (
    lower.startsWith('data:image/png;') ||
    lower.startsWith('data:image/jpeg;') ||
    lower.startsWith('data:image/jpg;') ||
    lower.startsWith('data:image/gif;') ||
    lower.startsWith('data:image/webp;') ||
    lower.startsWith('data:image/avif;')
  );
}

function isUnsafeCssResourceUrl(raw: string): boolean {
  const target = raw.trim().replace(/^['"]|['"]$/g, '').trim().toLowerCase();
  if (
    target.startsWith('http://') ||
    target.startsWith('https://') ||
    target.startsWith('//') ||
    target.startsWith('ftp://') ||
    target.startsWith('ws://') ||
    target.startsWith('wss://') ||
    target.startsWith('javascript:') ||
    target.startsWith('vbscript:')
  ) {
    return true;
  }
  return target.startsWith('data:') && !isSafeCssRasterDataUrl(target);
}

function findBalancedParenEnd(s: string, openIdx: number): number {
  let depth = 0;
  let quote = '';
  for (let i = openIdx; i < s.length; i++) {
    const ch = s[i];
    if (quote) {
      if (ch === '\\' && i + 1 < s.length) {
        i++;
        continue;
      }
      if (ch === quote) quote = '';
      continue;
    }
    if (ch === '"' || ch === "'") {
      quote = ch;
    } else if (ch === '(') {
      depth++;
    } else if (ch === ')') {
      depth--;
      if (depth === 0) return i;
    }
  }
  return -1;
}

function imageSetHasUnsafeSource(inner: string, hadUrlBlocked: boolean): boolean {
  if (hadUrlBlocked) return true;
  const quoted = /"([^"\\]*(?:\\.[^"\\]*)*)"|'([^'\\]*(?:\\.[^'\\]*)*)'/g;
  let match: RegExpExecArray | null;
  while ((match = quoted.exec(inner)) !== null) {
    const val = match[1] ?? match[2] ?? '';
    if (isUnsafeCssResourceUrl(val)) return true;
  }
  return false;
}

function sanitizeCssImageSets(css: string): string {
  const re = /\b(?:-webkit-)?image-set\s*\(/gi;
  let out = '';
  let pos = 0;
  while (pos < css.length) {
    re.lastIndex = pos;
    const m = re.exec(css);
    if (!m) {
      out += css.slice(pos);
      break;
    }
    const start = m.index;
    const openIdx = start + m[0].length - 1;
    const endIdx = findBalancedParenEnd(css, openIdx);
    out += css.slice(pos, start);
    if (endIdx < 0) {
      out += 'none';
      break;
    }
    const rawInner = css.slice(openIdx + 1, endIdx);
    let urlBlocked = false;
    const cleanedInner = rawInner.replace(/\burl\s*\(\s*([^)]*?)\s*\)/gi, (um, rawTarget: string) => {
      if (isUnsafeCssResourceUrl(rawTarget)) {
        urlBlocked = true;
        return 'none';
      }
      return um;
    });
    if (imageSetHasUnsafeSource(cleanedInner, urlBlocked)) {
      out += 'none';
    } else {
      out += css.slice(start, endIdx + 1);
    }
    pos = endIdx + 1;
  }
  return out;
}

export function sanitizeCustomCssBlock(css: string): string {
  let out = String(css || '').replace(/\/\*[\s\S]*?\*\//g, '');
  out = decodeCssSimpleEscapes(out)
    .replace(/<\/\s*style\b/gi, '')
    .replace(/@import\b[^;]*(?:;|$)/gim, '')
    .replace(/\bexpression\s*\(/gi, '')
    .replace(/(?:-moz-binding|behavior)\s*:[^;]*(?:;|$)/gim, '');
  out = sanitizeCssImageSets(out);
  out = out.replace(/\burl\s*\(\s*([^)]*?)\s*\)/gi, (match, rawTarget: string) => {
    return isUnsafeCssResourceUrl(rawTarget) ? 'none' : match;
  });
  return out.trim();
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
    for (const [key, safe] of Object.entries(sanitizeThemeTokens(resolved.tokens))) {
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
