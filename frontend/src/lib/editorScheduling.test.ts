import { describe, expect, it } from 'vitest';
import { decideEditorFlush, editorCoalescePolicy } from './editorScheduling';

describe('editor coalescing policy', () => {
  it('uses shorter debounce and maxWait for standard documents', () => {
    expect(editorCoalescePolicy(100_000)).toEqual({ debounceMs: 16, maxWaitMs: 48 });
  });

  it('uses slower thresholds above 100 KB to avoid frame drops', () => {
    expect(editorCoalescePolicy(100_001)).toEqual({ debounceMs: 45, maxWaitMs: 110 });
  });

  it('debounces within the maxWait window and flushes immediately at maxWait', () => {
    expect(decideEditorFlush(1000, 1000, 20)).toEqual({ flushImmediately: false, delayMs: 16 });
    expect(decideEditorFlush(1040, 1000, 20)).toEqual({ flushImmediately: false, delayMs: 8 });
    expect(decideEditorFlush(1048, 1000, 20)).toEqual({ flushImmediately: true, delayMs: 0 });
    expect(decideEditorFlush(1100, 1000, 20)).toEqual({ flushImmediately: true, delayMs: 0 });
  });

  it('keeps continuous edits on large documents bounded by maxWait', () => {
    expect(decideEditorFlush(1000, 1000, 150_000)).toEqual({ flushImmediately: false, delayMs: 45 });
    expect(decideEditorFlush(1070, 1000, 150_000)).toEqual({ flushImmediately: false, delayMs: 40 });
    expect(decideEditorFlush(1110, 1000, 150_000)).toEqual({ flushImmediately: true, delayMs: 0 });
  });
});
