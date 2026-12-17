import { beforeEach, describe, expect, it } from 'vitest';
import { renderMarkdownFallback, resetPreviewCache } from './previewEngine';
import { DEFAULT_SETTINGS } from './theme';

function paragraphs(count: number, label = 'Block'): string {
  return Array.from({ length: count }, (_, i) => `${label} ${i + 1}.`).join('\n\n');
}

describe('preview fallback incremental chunks', () => {
  beforeEach(() => {
    resetPreviewCache();
  });

  it('emits a full first render, empty patches for identical content, and replace patches for edits', () => {
    const first = renderMarkdownFallback('doc-edit', paragraphs(3, 'Alpha'), DEFAULT_SETTINGS);
    expect(first.fullReplace).toBe(true);
    expect(first.patches).toBeUndefined();
    expect(first.chunks).toHaveLength(1);

    const unchanged = renderMarkdownFallback('doc-edit', paragraphs(3, 'Alpha'), DEFAULT_SETTINGS);
    expect(unchanged.fullReplace).toBe(false);
    expect(unchanged.patches).toEqual([]);

    const edited = renderMarkdownFallback('doc-edit', paragraphs(3, 'Beta'), DEFAULT_SETTINGS);
    expect(edited.fullReplace).toBe(false);
    expect(edited.patches).toHaveLength(1);
    expect(edited.patches?.[0]).toMatchObject({
      op: 'replace',
      index: 0,
      startLine: 1,
      html: edited.chunks[0]
    });
  });

  it('inserts and deletes trailing chunks without touching an unchanged prefix chunk', () => {
    const base = renderMarkdownFallback('doc-append', paragraphs(30, 'Prefix'), DEFAULT_SETTINGS);
    expect(base.chunks).toHaveLength(1);

    const appended = renderMarkdownFallback('doc-append', paragraphs(35, 'Prefix'), DEFAULT_SETTINGS);
    expect(appended.chunks).toHaveLength(2);
    expect(appended.patches).toHaveLength(1);
    expect(appended.patches?.[0]).toMatchObject({
      op: 'insert',
      index: 1,
      html: appended.chunks[1]
    });

    const trimmed = renderMarkdownFallback('doc-append', paragraphs(30, 'Prefix'), DEFAULT_SETTINGS);
    expect(trimmed.chunks).toHaveLength(1);
    expect(trimmed.patches).toHaveLength(1);
    expect(trimmed.patches?.[0]).toMatchObject({
      op: 'delete',
      index: 1,
      html: ''
    });
  });

  it('keeps remote images blocked and raw HTML escaped by default', () => {
    const result = renderMarkdownFallback(
      'doc-security',
      '![Diagram](https://assets.example.invalid/pipeline.png)\n\n<script>alert(1)</script>',
      DEFAULT_SETTINGS
    );
    expect(result.stats.remoteImagesBlocked).toBe(1);
    expect(result.html).toContain('Remote image blocked');
    expect(result.html).not.toContain('src="https://assets.example.invalid/pipeline.png"');
    expect(result.html).not.toContain('<script>');
    expect(result.html).toContain('&lt;script&gt;');
  });
});
