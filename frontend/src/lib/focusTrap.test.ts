import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('svelte', () => ({
  tick: () => Promise.resolve()
}));

import { focusTrap } from './focusTrap';

class FakeNode {
  childNodes: FakeNode[] = [];
  isConnected = true;
  tabIndex = 0;
  private listeners = new Map<string, Set<(ev: any) => void>>();

  constructor(private readonly name: string, private readonly focusables: FakeElement[] = []) {}

  contains(target: unknown): boolean {
    if (target === this) return true;
    return this.focusables.includes(target as FakeElement);
  }

  hasAttribute(_name: string): boolean {
    return false;
  }

  getAttribute(_name: string): string | null {
    return null;
  }

  closest(_sel: string): null {
    return null;
  }

  matches(_sel: string): boolean {
    return false;
  }

  getClientRects(): DOMRect[] {
    return [{} as DOMRect];
  }

  get offsetParent(): FakeNode | null {
    return this;
  }

  querySelectorAll(): FakeElement[] {
    return this.focusables;
  }

  addEventListener(type: string, fn: (ev: any) => void): void {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(fn);
  }

  removeEventListener(type: string, fn: (ev: any) => void): void {
    this.listeners.get(type)?.delete(fn);
  }

  dispatch(type: string, ev: any): void {
    for (const fn of this.listeners.get(type) ?? []) {
      fn(ev);
    }
  }

  focus(): void {
    FakeEnv.activeElement = this;
  }

  toString(): string {
    return this.name;
  }
}

class FakeElement extends FakeNode {}

const FakeEnv = {
  activeElement: null as FakeNode | null
};

describe('focusTrap stacked modal behavior', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    FakeEnv.activeElement = null;
  });

  it('routes focusin and Escape only to the topmost active trap without recursion', async () => {
    const docListeners = new Map<string, Set<(ev: any) => void>>();
    const body = new FakeElement('body');
    const outsideBtn = new FakeElement('outside-btn');
    const doc = {
      body,
      documentElement: body,
      get activeElement() {
        return FakeEnv.activeElement;
      },
      addEventListener(type: string, fn: (ev: any) => void) {
        let set = docListeners.get(type);
        if (!set) {
          set = new Set();
          docListeners.set(type, set);
        }
        set.add(fn);
      },
      removeEventListener(type: string, fn: (ev: any) => void) {
        docListeners.get(type)?.delete(fn);
      },
      dispatchFocusIn(target: FakeNode) {
        FakeEnv.activeElement = target;
        for (const fn of docListeners.get('focusin') ?? []) {
          fn({ target });
        }
      }
    };

    vi.stubGlobal('Node', FakeNode);
    vi.stubGlobal('HTMLElement', FakeElement);
    vi.stubGlobal('document', doc);
    vi.stubGlobal('window', {
      getComputedStyle: () => ({ display: 'block', visibility: 'visible' })
    });

    const modal1Btn = new FakeElement('modal1-btn');
    const modal1 = new FakeElement('modal1', [modal1Btn]);
    const modal2Btn = new FakeElement('modal2-btn');
    const modal2 = new FakeElement('modal2', [modal2Btn]);

    // When modal2 focuses modal2Btn on redirect, ensure document focusin is re-emitted just like a real browser
    // to verify re-entrant focusin does not ping-pong between stacked traps.
    const origFocus2 = modal2Btn.focus.bind(modal2Btn);
    modal2Btn.focus = () => {
      origFocus2();
      doc.dispatchFocusIn(modal2Btn);
    };

    let focusinDispatches = 0;
    const origDispatch = doc.dispatchFocusIn;
    doc.dispatchFocusIn = (target: FakeNode) => {
      focusinDispatches++;
      if (focusinDispatches > 10) {
        throw new Error('recursive focusin loop between stacked traps');
      }
      origDispatch(target);
    };

    const onEscape1 = vi.fn();
    const onEscape2 = vi.fn();

    FakeEnv.activeElement = outsideBtn;
    const trap1 = focusTrap(modal1 as unknown as HTMLElement, { active: true, onEscape: onEscape1 });
    await Promise.resolve();
    expect(FakeEnv.activeElement).toBe(modal1Btn);

    const trap2 = focusTrap(modal2 as unknown as HTMLElement, { active: true, onEscape: onEscape2 });
    await Promise.resolve();
    expect(FakeEnv.activeElement).toBe(modal2Btn);

    // Focus escaping to outside triggers focusin -> only topmost trap (modal2) reclaims focus, without recursion.
    doc.dispatchFocusIn(outsideBtn);
    expect(FakeEnv.activeElement).toBe(modal2Btn);

    // Escape hits only topmost active trap.
    modal1.dispatch('keydown', { key: 'Escape', preventDefault: vi.fn(), stopPropagation: vi.fn() });
    modal2.dispatch('keydown', { key: 'Escape', preventDefault: vi.fn(), stopPropagation: vi.fn() });
    expect(onEscape1).not.toHaveBeenCalled();
    expect(onEscape2).toHaveBeenCalledTimes(1);

    // Closing modal2 restores modal1 as top trap (and focuses modal1's trigger button inside modal1).
    trap2.update({ active: false, onEscape: onEscape2 });
    await Promise.resolve();
    expect(FakeEnv.activeElement).toBe(modal1Btn);

    modal1.dispatch('keydown', { key: 'Escape', preventDefault: vi.fn(), stopPropagation: vi.fn() });
    expect(onEscape1).toHaveBeenCalledTimes(1);

    trap1.destroy();
    trap2.destroy();
  });
});
