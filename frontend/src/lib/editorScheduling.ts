export interface EditorCoalescePolicy {
  debounceMs: number;
  maxWaitMs: number;
}

export interface EditorFlushDecision {
  flushImmediately: boolean;
  delayMs: number;
}

const LARGE_DOCUMENT_THRESHOLD = 100_000;

export function editorCoalescePolicy(textLength: number): EditorCoalescePolicy {
  return textLength > LARGE_DOCUMENT_THRESHOLD
    ? { debounceMs: 45, maxWaitMs: 110 }
    : { debounceMs: 16, maxWaitMs: 48 };
}

/**
 * Decides whether a batched editor change should flush immediately or be
 * debounced, preserving the maxWait bound so continuous typing still updates
 * the preview promptly.
 */
export function decideEditorFlush(
  now: number,
  firstPendingAt: number,
  textLength: number
): EditorFlushDecision {
  const { debounceMs, maxWaitMs } = editorCoalescePolicy(textLength);
  const elapsed = now - firstPendingAt;
  if (elapsed >= maxWaitMs) {
    return { flushImmediately: true, delayMs: 0 };
  }
  const remaining = Math.min(debounceMs, Math.max(0, maxWaitMs - elapsed));
  return { flushImmediately: false, delayMs: remaining };
}
