import { describe, expect, it } from 'vitest';
import {
  SCROLL_ACCEL_CONFIG,
  ScrollAccelerator,
  attachAcceleratedWheel,
  normalizeWheelDeltaX,
  normalizeWheelDeltaY,
  type ScrollContainerLike,
  type WheelEventLike
} from './scrollAcceleration';

const VIEWPORT_H = 800;

function makeFakeScroller(initial: Partial<{
  scrollTop: number;
  scrollLeft: number;
  scrollHeight: number;
  clientHeight: number;
  scrollWidth: number;
  clientWidth: number;
  truncateScrollTop: boolean;
}> = {}) {
  let _scrollTop = initial.scrollTop ?? 0;
  let _scrollLeft = initial.scrollLeft ?? 0;
  const listeners = new Map<
    string,
    Array<{ fn: (ev: WheelEventLike) => void; options?: AddEventListenerOptions }>
  >();

  const el: ScrollContainerLike = {
    get scrollTop() {
      return _scrollTop;
    },
    set scrollTop(v: number) {
      _scrollTop = initial.truncateScrollTop ? Math.trunc(v) : v;
    },
    get scrollLeft() {
      return _scrollLeft;
    },
    set scrollLeft(v: number) {
      _scrollLeft = v;
    },
    scrollHeight: initial.scrollHeight ?? 50_000,
    clientHeight: initial.clientHeight ?? VIEWPORT_H,
    scrollWidth: initial.scrollWidth ?? 800,
    clientWidth: initial.clientWidth ?? 800,
    addEventListener(type, fn, options) {
      const list = listeners.get(type) ?? [];
      list.push({ fn, options });
      listeners.set(type, list);
    },
    removeEventListener(type, fn) {
      const list = listeners.get(type) ?? [];
      listeners.set(
        type,
        list.filter((entry) => entry.fn !== fn)
      );
    }
  };

  function dispatchWheel(overrides: Partial<WheelEventLike> = {}): WheelEventLike {
    const ev: WheelEventLike = {
      deltaX: 0,
      deltaY: 0,
      deltaMode: 0,
      defaultPrevented: false,
      ctrlKey: false,
      metaKey: false,
      altKey: false,
      shiftKey: false,
      preventDefault() {
        this.defaultPrevented = true;
      },
      ...overrides
    };
    for (const entry of listeners.get('wheel') ?? []) {
      entry.fn(ev);
    }
    return ev;
  }

  return {
    el,
    listeners,
    dispatchWheel,
    setRawScrollTop(v: number) {
      _scrollTop = v;
    }
  };
}

function makeFakeClock(startMs = 1000) {
  let nowMs = startMs;
  let nextId = 1;
  const frames = new Map<number, FrameRequestCallback>();

  return {
    now: () => nowMs,
    advance(ms: number) {
      nowMs += ms;
    },
    requestFrame(cb: FrameRequestCallback): number {
      const id = nextId++;
      frames.set(id, cb);
      return id;
    },
    cancelFrame(id: number): void {
      frames.delete(id);
    },
    pendingCount(): number {
      return frames.size;
    },
    flushFrame(dtMs = 16): boolean {
      if (frames.size === 0) return false;
      nowMs += dtMs;
      const entries = Array.from(frames.entries());
      frames.clear();
      for (const [, cb] of entries) {
        cb(nowMs);
      }
      return true;
    },
    flushAllFrames(dtMs = 16, maxFrames = 120): number {
      let count = 0;
      while (count < maxFrames && this.flushFrame(dtMs)) {
        count++;
      }
      return count;
    }
  };
}

describe('normalizeWheelDelta', () => {
  it('handles pixel, line, page, zero, and non-finite deltas', () => {
    expect(normalizeWheelDeltaY(45, 0, 800)).toBe(45);
    expect(normalizeWheelDeltaY(3, 1, 800)).toBe(3 * SCROLL_ACCEL_CONFIG.lineHeightPx);
    expect(normalizeWheelDeltaY(1, 2, 800)).toBe(680);
    expect(normalizeWheelDeltaY(-1, 2, 50)).toBe(-100);
    expect(normalizeWheelDeltaY(0, 0, 800)).toBe(0);
    expect(normalizeWheelDeltaY(Number.NaN, 0, 800)).toBe(0);
    expect(normalizeWheelDeltaY(Number.POSITIVE_INFINITY, 0, 800)).toBe(0);

    expect(normalizeWheelDeltaX(-20, 0, 600)).toBe(-20);
    expect(normalizeWheelDeltaX(2, 1, 600)).toBe(2 * SCROLL_ACCEL_CONFIG.lineHeightPx);
    expect(normalizeWheelDeltaX(1, 2, 600)).toBe(510);
    expect(normalizeWheelDeltaX(Number.NaN, 0, 600)).toBe(0);
  });
});

describe('ScrollAccelerator', () => {
  it('keeps single mouse notch and casual 2-notch scroll near 1x', () => {
    const accel = new ScrollAccelerator();
    const first = accel.step(100, 0, 0, VIEWPORT_H);
    expect(first.multiplier).toBe(1);
    expect(first.scaledDeltaPx).toBe(100);
    expect(first.shouldGlide).toBe(false);

    // Casual second notch after 220ms
    const second = accel.step(100, 0, 220, VIEWPORT_H);
    expect(second.multiplier).toBeCloseTo(1, 0);
    expect(second.multiplier).toBeLessThan(1.3);
  });

  it('ramps up quickly and monotonically for sustained 100px mouse wheel rolling', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    let total = 0;
    let prevMult = 1;
    let multAt1s = 1;

    for (let i = 0; i < 20; i++) {
      const res = accel.step(100, 0, t, VIEWPORT_H);
      expect(res.multiplier).toBeGreaterThanOrEqual(prevMult);
      prevMult = res.multiplier;
      total += res.scaledDeltaPx;
      if (t <= 1000) multAt1s = res.multiplier;
      t += 100;
    }

    expect(multAt1s).toBeGreaterThan(10);
    expect(prevMult).toBe(SCROLL_ACCEL_CONFIG.maxMultiplier);
    expect(total).toBeGreaterThan(15_000);
  });

  it('ramps up quickly for sustained 20px macOS mouse wheel ticks', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    let lastMult = 1;
    let total = 0;

    for (let i = 0; i < 25; i++) {
      const res = accel.step(20, 0, t, VIEWPORT_H);
      lastMult = res.multiplier;
      total += res.scaledDeltaPx;
      t += 80;
    }

    expect(lastMult).toBeGreaterThan(20);
    expect(total).toBeGreaterThan(6_000);
  });

  it('keeps gentle single macOS trackpad flick at ~1x across its momentum tail', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    let maxMult = 1;

    // Brief 4-frame gentle push
    for (const d of [6, 10, 12, 10]) {
      const res = accel.step(d, 0, t, VIEWPORT_H);
      maxMult = Math.max(maxMult, res.multiplier);
      t += 16;
    }

    // Long decaying OS inertial tail
    let tailSawIncrease = false;
    let prevTailMult = maxMult;
    for (const d of [8, 7, 6, 5, 4, 3, 2, 1.5, 1, 0.8, 0.5, 0.5]) {
      const res = accel.step(d, 0, t, VIEWPORT_H);
      maxMult = Math.max(maxMult, res.multiplier);
      if (res.multiplier > prevTailMult + 0.001) {
        tailSawIncrease = true;
      }
      prevTailMult = res.multiplier;
      t += 16;
    }

    expect(maxMult).toBe(1);
    expect(tailSawIncrease).toBe(false);
  });

  it('keeps slow careful two-finger reading drag at 1x', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    for (let i = 0; i < 125; i++) {
      const res = accel.step(3.5, 0, t, VIEWPORT_H);
      expect(res.multiplier).toBe(1);
      expect(res.shouldGlide).toBe(false);
      t += 16;
    }
  });

  it('starts cleanly near 1x when transitioning from a slow crawl into a brisk drag', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    for (let i = 0; i < 13; i++) {
      const res = accel.step(3.5, 0, t, VIEWPORT_H);
      expect(res.multiplier).toBe(1);
      t += 16;
    }
    const firstBrisk = accel.step(20, 0, t, VIEWPORT_H);
    expect(firstBrisk.multiplier).toBeCloseTo(1, 3);
  });

  it('ramps up quickly on sustained brisk trackpad drag', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    let multAt1s = 1;
    let finalMult = 1;

    for (let i = 0; i < 100; i++) {
      const res = accel.step(20, 0, t, VIEWPORT_H);
      if (t <= 1000) multAt1s = res.multiplier;
      finalMult = res.multiplier;
      expect(res.shouldGlide).toBe(false);
      t += 16;
    }

    expect(multAt1s).toBeGreaterThan(10);
    expect(finalMult).toBe(SCROLL_ACCEL_CONFIG.maxMultiplier);
  });

  it('chains repeated trackpad flicks across ~220ms decaying momentum tails', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    const peakPerFlick: number[] = [];

    for (let flick = 0; flick < 6; flick++) {
      let peak = 1;
      // Active flick frames
      for (const d of [28, 36, 40, 36, 30, 24]) {
        const res = accel.step(d, 0, t, VIEWPORT_H);
        peak = Math.max(peak, res.multiplier);
        t += 16;
      }
      // ~220ms decaying momentum tail while lifting/repositioning fingers
      for (const d of [15, 13, 11, 9, 7.5, 6, 5, 4, 3.5, 3, 2.5, 2, 1.5, 1]) {
        const res = accel.step(d, 0, t, VIEWPORT_H);
        peak = Math.max(peak, res.multiplier);
        t += 16;
      }
      peakPerFlick.push(peak);
    }

    expect(peakPerFlick[0]).toBeLessThan(2.5);
    expect(peakPerFlick[1]).toBeGreaterThan(2);
    expect(peakPerFlick[3]).toBeGreaterThan(8);
    expect(peakPerFlick[5]).toBeGreaterThan(18);
  });

  it('immediately resets to 1x on direction reversal', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    let peak = 1;
    for (let i = 0; i < 15; i++) {
      peak = Math.max(peak, accel.step(100, 0, t, VIEWPORT_H).multiplier);
      t += 90;
    }
    expect(peak).toBeGreaterThan(10);

    const reversed = accel.step(-100, 0, t, VIEWPORT_H);
    expect(reversed.multiplier).toBe(1);
    expect(reversed.scaledDeltaPx).toBe(-100);
  });

  it('resets to 1x after idle pause >= idleResetMs', () => {
    const accel = new ScrollAccelerator();
    let t = 0;
    for (let i = 0; i < 15; i++) {
      accel.step(100, 0, t, VIEWPORT_H);
      t += 90;
    }
    const afterIdle = accel.step(100, 0, t + SCROLL_ACCEL_CONFIG.idleResetMs, VIEWPORT_H);
    expect(afterIdle.multiplier).toBe(1);
    expect(afterIdle.scaledDeltaPx).toBe(100);
  });
});

describe('attachAcceleratedWheel', () => {
  it('registers wheel listener with passive: false and cleans up on destroy', () => {
    const scroller = makeFakeScroller();
    const handle = attachAcceleratedWheel(scroller.el, {
      isEnabled: () => true
    });

    const registered = scroller.listeners.get('wheel') ?? [];
    expect(registered).toHaveLength(1);
    expect(registered[0].options?.passive).toBe(false);

    handle.destroy();
    expect(scroller.listeners.get('wheel') ?? []).toHaveLength(0);
  });

  it('passes through modifier, horizontal, disabled, pointer-interacting, and boundary scrolls', () => {
    let enabled = true;
    let pointerInteracting = false;
    const scroller = makeFakeScroller({ scrollTop: 0, scrollHeight: 5000, clientHeight: 800 });
    const clock = makeFakeClock();
    const handle = attachAcceleratedWheel(scroller.el, {
      isEnabled: () => enabled,
      isPointerInteracting: () => pointerInteracting,
      now: clock.now,
      requestFrame: clock.requestFrame,
      cancelFrame: clock.cancelFrame
    });

    // At top boundary scrolling up
    expect(scroller.dispatchWheel({ deltaY: -100 }).defaultPrevented).toBe(false);
    // Modifiers
    expect(scroller.dispatchWheel({ deltaY: 100, ctrlKey: true }).defaultPrevented).toBe(false);
    expect(scroller.dispatchWheel({ deltaY: 100, metaKey: true }).defaultPrevented).toBe(false);
    expect(scroller.dispatchWheel({ deltaY: 100, altKey: true }).defaultPrevented).toBe(false);
    expect(scroller.dispatchWheel({ deltaY: 100, shiftKey: true }).defaultPrevented).toBe(false);
    // Horizontal-dominant
    expect(scroller.dispatchWheel({ deltaX: 80, deltaY: 20 }).defaultPrevented).toBe(false);
    // Disabled
    enabled = false;
    expect(scroller.dispatchWheel({ deltaY: 100 }).defaultPrevented).toBe(false);
    enabled = true;
    // Pointer dragging scrollbar
    pointerInteracting = true;
    expect(scroller.dispatchWheel({ deltaY: 100 }).defaultPrevented).toBe(false);
    pointerInteracting = false;

    // At bottom boundary scrolling down
    scroller.el.scrollTop = 5000 - 800;
    expect(scroller.dispatchWheel({ deltaY: 100 }).defaultPrevented).toBe(false);

    handle.destroy();
  });

  it('scales vertical scrolling, preserves sub-pixel remainders, and applies unaccelerated diagonal deltaX', () => {
    const scroller = makeFakeScroller({
      scrollTop: 0,
      scrollHeight: 20_000,
      clientHeight: 800,
      scrollWidth: 1600,
      clientWidth: 800,
      truncateScrollTop: true
    });
    const clock = makeFakeClock();
    const handle = attachAcceleratedWheel(scroller.el, {
      isEnabled: () => true,
      now: clock.now,
      requestFrame: clock.requestFrame,
      cancelFrame: clock.cancelFrame,
      prefersReducedMotion: () => true
    });

    // Sub-pixel preservation at 1x on slow drags
    for (let i = 0; i < 4; i++) {
      const ev = scroller.dispatchWheel({ deltaY: 1.5 });
      expect(ev.defaultPrevented).toBe(true);
      clock.advance(16);
    }
    expect(scroller.el.scrollTop).toBe(6);

    // Diagonal vertical-dominant scroll preserves unaccelerated horizontal component
    const diag = scroller.dispatchWheel({ deltaX: 12, deltaY: 24 });
    expect(diag.defaultPrevented).toBe(true);
    expect(scroller.el.scrollLeft).toBe(12);

    // Sustained brisk trackpad scroll accelerates far beyond linear delta sum
    const startTop = scroller.el.scrollTop;
    let rawSum = 0;
    for (let i = 0; i < 60; i++) {
      clock.advance(16);
      scroller.dispatchWheel({ deltaY: 20 });
      rawSum += 20;
    }
    expect(scroller.el.scrollTop - startTop).toBeGreaterThan(rawSum * 5);

    handle.destroy();
  });

  it('uses short rAF glide for discrete mouse ticks, respects reduced motion, and cancels on external scroll', () => {
    let reducedMotion = false;
    const scroller = makeFakeScroller({ scrollTop: 0, scrollHeight: 50_000, clientHeight: 800 });
    const clock = makeFakeClock();
    const handle = attachAcceleratedWheel(scroller.el, {
      isEnabled: () => true,
      now: clock.now,
      requestFrame: clock.requestFrame,
      cancelFrame: clock.cancelFrame,
      prefersReducedMotion: () => reducedMotion
    });

    // First discrete tick: no glide
    scroller.dispatchWheel({ deltaY: 100 });
    expect(clock.pendingCount()).toBe(0);

    // Build up heat with discrete ticks (>= 2 ticks and step > 160px)
    for (let i = 0; i < 6; i++) {
      clock.advance(90);
      scroller.dispatchWheel({ deltaY: 100 });
    }
    expect(clock.pendingCount()).toBeGreaterThan(0);

    // External scroll change cancels glide immediately instead of fighting
    const beforeExternal = scroller.el.scrollTop;
    scroller.setRawScrollTop(beforeExternal + 200);
    clock.flushFrame(16);
    expect(scroller.el.scrollTop).toBe(beforeExternal + 200);
    expect(clock.pendingCount()).toBe(0);

    // Reduced motion applies full step immediately with no glide scheduled
    reducedMotion = true;
    const beforeReduced = scroller.el.scrollTop;
    clock.advance(90);
    scroller.dispatchWheel({ deltaY: 100 });
    expect(clock.pendingCount()).toBe(0);
    expect(scroller.el.scrollTop - beforeReduced).toBeGreaterThan(100);

    handle.destroy();
  });
});
