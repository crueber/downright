import type { RenderResult } from './types';

export interface LineAnchor {
  line: number;
  endLine?: number;
}

type AnchorShiftMeta = Pick<RenderResult, 'incremental' | 'lineShiftAfter' | 'lineShiftDelta'>;

/**
 * Shifts cached preview anchors after an incremental render reports a line
 * delta on a suffix of blocks. An omitted lineShiftAfter means the suffix
 * starts at anchor 0 (every anchor shifts).
 */
export function applyAnchorLineShift<T extends LineAnchor>(
  anchors: T[],
  meta: AnchorShiftMeta,
  onChange?: (anchor: T, index: number) => void
): number {
  if (!meta.incremental || !meta.lineShiftDelta) {
    return 0;
  }
  const delta = meta.lineShiftDelta;
  const suffixStart = Math.max(0, meta.lineShiftAfter ?? 0);
  let shifted = 0;
  for (let i = suffixStart; i < anchors.length; i++) {
    const item = anchors[i];
    if (!item) continue;
    const nextLine = Math.max(1, item.line + delta);
    item.line = nextLine;
    if (item.endLine !== undefined) {
      item.endLine = Math.max(nextLine, item.endLine + delta);
    }
    onChange?.(item, i);
    shifted++;
  }
  return shifted;
}
