import { tick } from 'svelte';

export interface FocusTrapOptions {
  active: boolean;
  onEscape?: () => void;
  initialFocus?: () => HTMLElement | null | undefined;
  restoreFocus?: boolean;
}

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'area[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'iframe',
  'object',
  'embed',
  '[contenteditable="true"]',
  '[tabindex]:not([tabindex="-1"])'
].join(',');

function isElementVisible(el: HTMLElement): boolean {
  if (el.hasAttribute('hidden') || el.getAttribute('aria-hidden') === 'true') return false;
  if (el.closest('[hidden], [inert]')) return false;
  const style = window.getComputedStyle(el);
  if (style.display === 'none' || style.visibility === 'hidden') return false;
  return el.offsetParent !== null || el.getClientRects().length > 0;
}

export function getFocusableElements(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (el) => el.tabIndex >= 0 && !el.matches(':disabled') && isElementVisible(el)
  );
}

const activeTrapStack: HTMLElement[] = [];
const trapTriggers = new Map<HTMLElement, HTMLElement | null>();
let pendingRestoreTarget: HTMLElement | null = null;
let redirectingFocus = false;

function isTopActiveTrap(node: HTMLElement): boolean {
  return activeTrapStack.length > 0 && activeTrapStack[activeTrapStack.length - 1] === node;
}

function captureTrigger(node: HTMLElement): HTMLElement | null {
  const active = document.activeElement;
  if (
    active instanceof HTMLElement &&
    active !== document.body &&
    active !== document.documentElement &&
    active !== node &&
    !node.contains(active) &&
    isElementVisible(active)
  ) {
    return active;
  }
  if (
    pendingRestoreTarget &&
    pendingRestoreTarget !== node &&
    isElementVisible(pendingRestoreTarget)
  ) {
    return pendingRestoreTarget;
  }
  for (let i = activeTrapStack.length - 1; i >= 0; i--) {
    const trapNode = activeTrapStack[i];
    const trigger = trapTriggers.get(trapNode);
    if (trapNode !== node && trigger && trigger !== node && isElementVisible(trigger)) {
      return trigger;
    }
  }
  return null;
}

export function focusTrap(node: HTMLElement, initialOptions: FocusTrapOptions) {
  let options = initialOptions;
  let active = false;
  let activationSeq = 0;
  let trigger: HTMLElement | null = null;

  function handleKeydown(ev: KeyboardEvent): void {
    if (!active || !isTopActiveTrap(node)) return;
    if (ev.key === 'Escape' && options.onEscape) {
      ev.preventDefault();
      ev.stopPropagation();
      options.onEscape();
      return;
    }
    if (ev.key !== 'Tab' || ev.altKey || ev.ctrlKey || ev.metaKey) return;

    const focusables = getFocusableElements(node);
    if (focusables.length === 0) {
      ev.preventDefault();
      node.focus({ preventScroll: true });
      return;
    }

    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    const activeEl = document.activeElement;
    const focusIsOutside =
      !(activeEl instanceof Node) || !node.contains(activeEl) || activeEl === node;

    if (ev.shiftKey) {
      if (focusIsOutside || activeEl === first) {
        ev.preventDefault();
        last.focus({ preventScroll: true });
      }
    } else if (focusIsOutside || activeEl === last) {
      ev.preventDefault();
      first.focus({ preventScroll: true });
    }
  }

  function handleFocusIn(ev: FocusEvent): void {
    if (!active || redirectingFocus || !isTopActiveTrap(node)) return;
    const target = ev.target;
    if (target instanceof Node && node.contains(target)) return;
    redirectingFocus = true;
    try {
      const focusables = getFocusableElements(node);
      (focusables[0] ?? node).focus({ preventScroll: true });
    } finally {
      redirectingFocus = false;
    }
  }

  function focusInitial(): void {
    const preferred = options.initialFocus?.();
    if (preferred && node.contains(preferred) && isElementVisible(preferred)) {
      preferred.focus({ preventScroll: true });
      return;
    }
    const focusables = getFocusableElements(node);
    (focusables[0] ?? node).focus({ preventScroll: true });
  }

  function activate(): void {
    if (active) return;
    active = true;
    const seq = ++activationSeq;
    trigger = captureTrigger(node);
    const staleIdx = activeTrapStack.lastIndexOf(node);
    if (staleIdx !== -1) activeTrapStack.splice(staleIdx, 1);
    activeTrapStack.push(node);
    trapTriggers.set(node, trigger);
    document.addEventListener('focusin', handleFocusIn);
    void tick().then(() => {
      if (!active || seq !== activationSeq) return;
      focusInitial();
    });
  }

  function deactivate(): void {
    if (!active) return;
    active = false;
    ++activationSeq;
    document.removeEventListener('focusin', handleFocusIn);
    const idx = activeTrapStack.lastIndexOf(node);
    if (idx !== -1) activeTrapStack.splice(idx, 1);
    trapTriggers.delete(node);

    const restore = trigger;
    trigger = null;
    if (options.restoreFocus === false || !restore) return;
    pendingRestoreTarget = restore;
    void tick().then(() => {
      if (active) return;
      if (activeTrapStack.length > 0) {
        const topTrap = activeTrapStack[activeTrapStack.length - 1];
        if (pendingRestoreTarget === restore) pendingRestoreTarget = null;
        if (restore.isConnected && topTrap.contains(restore) && isElementVisible(restore)) {
          restore.focus({ preventScroll: true });
        } else {
          const fallback = getFocusableElements(topTrap)[0] ?? topTrap;
          fallback.focus({ preventScroll: true });
        }
        return;
      }
      if (pendingRestoreTarget === restore) pendingRestoreTarget = null;
      if (restore.isConnected && isElementVisible(restore)) {
        restore.focus({ preventScroll: true });
      }
    });
  }

  node.addEventListener('keydown', handleKeydown);
  if (options.active) activate();

  return {
    update(nextOptions: FocusTrapOptions): void {
      options = nextOptions;
      if (options.active) {
        if (!active) activate();
      } else if (active) {
        deactivate();
      }
    },
    destroy(): void {
      node.removeEventListener('keydown', handleKeydown);
      if (active) deactivate();
    }
  };
}

export function focusElementById(id: string): void {
  const el = document.getElementById(id);
  if (el instanceof HTMLElement && isElementVisible(el)) {
    el.focus({ preventScroll: true });
  }
}

export function focusAdjacentFrom(origin: HTMLElement, backwards = false): void {
  if (!isElementVisible(origin)) return;
  const focusables = getFocusableElements(document.body);
  const idx = focusables.indexOf(origin);
  if (idx === -1) {
    origin.focus({ preventScroll: true });
    return;
  }
  const next = focusables[idx + (backwards ? -1 : 1)] ?? origin;
  next.focus({ preventScroll: true });
}
