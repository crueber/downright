import { describe, expect, it } from 'vitest';
import {
  DEFAULT_SETTINGS,
  sanitizeCustomCssBlock,
  sanitizeThemeTokenValue,
  sanitizeThemeTokens
} from './theme';

describe('theme defaults and sanitizers', () => {
  it('keeps privacy and automatic update defaults safe', () => {
    expect(DEFAULT_SETTINGS.autoCheckUpdates).toBe(true);
    expect(DEFAULT_SETTINGS.remoteImages).toBe(false);
    expect(DEFAULT_SETTINGS.rawHtml).toBe('escaped');
    expect(DEFAULT_SETTINGS.theme).toBe('alabaster');
    expect(DEFAULT_SETTINGS.scrollAcceleration).toBe(true);
  });

  it('accepts safe CSS token values and rejects scriptable constructs', () => {
    expect(sanitizeThemeTokenValue('#FAF8F4')).toBe('#FAF8F4');
    expect(sanitizeThemeTokenValue('rgb(140, 59, 43)')).toBe('rgb(140, 59, 43)');
    for (const unsafe of [
      '',
      'url(https://evil.example/x.png)',
      'expression(alert(1))',
      'javascript:alert(1)',
      'vbscript:msgbox(1)',
      'data:text/html,<script>',
      'var(--dr-other)',
      'calc(100% - 1px)',
      '@import "evil.css"',
      `1px;${'a'.repeat(300)}`
    ]) {
      expect(sanitizeThemeTokenValue(unsafe), unsafe).toBe('');
    }
  });

  it('filters custom theme tokens to safe allowlisted keys only', () => {
    expect(
      sanitizeThemeTokens({
        '--dr-bg': '#111111',
        '--dr-accent': 'url(https://evil.example/x)',
        '--dr-evil': '#ff0000',
        '--tok-kw': 'rgb(1, 2, 3)'
      })
    ).toEqual({
      '--dr-bg': '#111111',
      '--tok-kw': 'rgb(1, 2, 3)'
    });
    expect(sanitizeThemeTokens(undefined)).toEqual({});
  });

  it('strips dangerous custom CSS imports, expressions, and remote urls', () => {
    const css = [
      '/* comment */',
      '@import url("https://evil.example/a.css");',
      '.dr-prose { color: #111; background: url(https://evil.example/x.png); }',
      '.evil { width: expression(alert(1)); }',
      '.escaped { width: \\65 xpression(alert(1)); }',
      '.data { background: url("data:text/html,<script>alert(1)</script>"); }',
      '.svgdata { background: url("data:image/svg+xml;base64,PHN2Zz4="); }',
      '.escapedStyle { content: "\\3c/style><script>alert(1)</script>"; }',
      '.lineCont { background: u\\\nrl("https://evil.example/cont.png"); }',
      '.imgsetBad { background-image: image-set("https://evil.example/a.png" 1x, url(https://evil.example/b.png) 2x); }',
      '.imgsetOk { background-image: image-set(url("data:image/png;base64,AAAA") 1x); }',
      '.ok { background: url(#hash); }',
      '.img { background: url("data:image/png;base64,AAAA"); }',
      '</style><script>alert(1)</script>   '
    ].join('\n');
    const sanitized = sanitizeCustomCssBlock(css);
    expect(sanitized).not.toMatch(/@import/i);
    expect(sanitized).not.toContain('https://evil.example');
    expect(sanitized).not.toMatch(/\bexpression\s*\(/i);
    expect(sanitized).not.toContain('data:text/html');
    expect(sanitized).not.toContain('data:image/svg+xml');
    expect(sanitized).not.toMatch(/<\/\s*style/i);
    expect(sanitized).toBe(sanitized.trim());
    expect(sanitized).toContain('background: none');
    expect(sanitized).toContain('image-set(url("data:image/png;base64,AAAA") 1x)');
    expect(sanitized).toContain('url(#hash)');
    expect(sanitized).toContain('url("data:image/png;base64,AAAA")');
  });
});
