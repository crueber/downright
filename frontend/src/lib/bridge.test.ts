import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_SETTINGS } from './theme';
import type { UpdateStatus } from './types';

const wailsMock = vi.hoisted(() => ({
  callByName: vi.fn(),
  windowName: vi.fn(async () => 'test-window')
}));

vi.mock('@wailsio/runtime', () => ({
  Call: { ByName: wailsMock.callByName },
  Events: { On: vi.fn(() => () => {}) },
  Window: { Name: wailsMock.windowName, Print: vi.fn(async () => {}) }
}));

async function loadBridge() {
  vi.resetModules();
  return (await import('./bridge')).bridge;
}

describe('bridge backend and preview failure behavior', () => {
  beforeEach(() => {
    wailsMock.callByName.mockReset();
    wailsMock.windowName.mockClear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('surfaces action-prefixed backend errors in Wails mode', async () => {
    vi.stubGlobal('window', {
      location: { protocol: 'wails:', hostname: 'wails.localhost' }
    });
    const bridge = await loadBridge();
    expect(bridge.isWails()).toBe(true);

    wailsMock.callByName.mockRejectedValueOnce(new Error('backend exploded'));
    await expect(bridge.bootstrap()).rejects.toThrow(
      'Unable to initialize Downright backend: backend exploded'
    );

    wailsMock.callByName.mockRejectedValueOnce(new Error('parse broke'));
    await expect(
      bridge.renderDocument('tab-1', '# Heading', DEFAULT_SETTINGS, false, 'markdown')
    ).rejects.toThrow('Render failed: parse broke');

    wailsMock.callByName.mockRejectedValueOnce(new Error('disk full'));
    await expect(bridge.saveDocument('tab-1', '# Heading')).rejects.toThrow('Save failed: disk full');
  });

  it('never reports success for saves in browser preview fallback mode', async () => {
    vi.unstubAllGlobals();
    const bridge = await loadBridge();
    expect(bridge.isWails()).toBe(false);

    await expect(bridge.saveDocument('tab-1', 'content')).rejects.toThrow(
      'Saving is unavailable in browser preview mode'
    );
    await expect(bridge.saveExistingDocument('tab-1')).rejects.toThrow(
      'Saving is unavailable in browser preview mode'
    );
    await expect(bridge.saveDocumentAs('tab-1', 'content')).rejects.toThrow(
      'Saving is unavailable in browser preview mode'
    );
  });

  it('normalizes Wails update status so verification defaults closed', async () => {
    vi.stubGlobal('window', {
      location: { protocol: 'wails:', hostname: 'wails.localhost' }
    });
    const bridge = await loadBridge();

    wailsMock.callByName.mockResolvedValueOnce({
      available: true,
      currentVersion: '0.3.0',
      latestVersion: '0.3.1'
    } satisfies Partial<UpdateStatus>);
    const unverified = await bridge.checkForUpdates();
    expect(unverified).toMatchObject({
      available: true,
      latestVersion: '0.3.1',
      verified: false
    });

    wailsMock.callByName.mockResolvedValueOnce({
      available: true,
      currentVersion: '0.3.0',
      latestVersion: '0.3.1',
      verified: true,
      managedInstall: true
    });
    const verified = await bridge.checkForUpdates();
    expect(verified).toMatchObject({
      available: true,
      verified: true,
      managedInstall: true
    });
  });

  it('classifies dropped files and formats rejection notices', async () => {
    vi.unstubAllGlobals();
    vi.resetModules();
    const { classifyFileNameAndBytes, formatUnsupportedDropNotice, buildPlainTextRenderResult } =
      await import('./bridge');

    const encoder = new TextEncoder();
    expect(classifyFileNameAndBytes('notes.md', encoder.encode('# hi'))).toBe('markdown');
    expect(classifyFileNameAndBytes('notes.txt', encoder.encode('plain text\n'))).toBe('plaintext');
    expect(classifyFileNameAndBytes('notes.txt', new Uint8Array([0x00, 0x01, 0x02]))).toBeNull();
    expect(classifyFileNameAndBytes('archive.zip', encoder.encode('zip'))).toBeNull();
    expect(classifyFileNameAndBytes('.hidden', encoder.encode('x'))).toBeNull();

    expect(formatUnsupportedDropNotice([])).toBe('');
    expect(formatUnsupportedDropNotice(['a.zip'])).toContain('“a.zip” cannot be opened');
    expect(formatUnsupportedDropNotice(['a.zip', 'b.bin', 'c.exe', 'd.doc'])).toContain(
      'skipped 4 unsupported files'
    );

    const plain = buildPlainTextRenderResult('hello world\nsecond line\n');
    expect(plain.stats.lines).toBe(2);
    expect(plain.stats.words).toBe(4);
    expect(plain.stats.blocks).toBe(0);
  });
});
