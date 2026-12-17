import { describe, expect, it, vi } from 'vitest';
import { applyAnchorLineShift, type LineAnchor } from './anchorShift';

describe('applyAnchorLineShift', () => {
  it('shifts every anchor when lineShiftAfter is omitted or zero', () => {
    for (const lineShiftAfter of [undefined, 0]) {
      const anchors: LineAnchor[] = [
        { line: 1, endLine: 2 },
        { line: 10, endLine: 12 },
        { line: 20 }
      ];
      const changed = vi.fn();
      const shifted = applyAnchorLineShift(
        anchors,
        { incremental: true, lineShiftAfter, lineShiftDelta: 3 },
        changed
      );
      expect(shifted).toBe(3);
      expect(anchors).toEqual([
        { line: 4, endLine: 5 },
        { line: 13, endLine: 15 },
        { line: 23, endLine: undefined }
      ]);
      expect(changed).toHaveBeenCalledTimes(3);
    }
  });

  it('only shifts anchors at or after lineShiftAfter', () => {
    const anchors: LineAnchor[] = [
      { line: 1, endLine: 1 },
      { line: 5, endLine: 6 },
      { line: 9, endLine: 10 }
    ];
    const shifted = applyAnchorLineShift(anchors, {
      incremental: true,
      lineShiftAfter: 1,
      lineShiftDelta: -2
    });
    expect(shifted).toBe(2);
    expect(anchors).toEqual([
      { line: 1, endLine: 1 },
      { line: 3, endLine: 4 },
      { line: 7, endLine: 8 }
    ]);
  });

  it('clamps line numbers to 1 and never inverts end lines', () => {
    const anchors: LineAnchor[] = [
      { line: 1, endLine: 4 },
      { line: 2 }
    ];
    applyAnchorLineShift(anchors, { incremental: true, lineShiftDelta: -5 });
    expect(anchors).toEqual([
      { line: 1, endLine: 1 },
      { line: 1, endLine: undefined }
    ]);
  });

  it('ignores non-incremental renders and zero deltas', () => {
    const anchors: LineAnchor[] = [{ line: 4, endLine: 5 }];
    expect(applyAnchorLineShift(anchors, { incremental: false, lineShiftAfter: 0, lineShiftDelta: 2 })).toBe(0);
    expect(applyAnchorLineShift(anchors, { incremental: true, lineShiftAfter: 0, lineShiftDelta: 0 })).toBe(0);
    expect(applyAnchorLineShift(anchors, { incremental: true, lineShiftAfter: 0 })).toBe(0);
    expect(anchors).toEqual([{ line: 4, endLine: 5 }]);
  });
});
