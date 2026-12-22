export const SCROLL_ACCEL_CONFIG = {
  lineHeightPx: 32,
  graceMs: 100,
  gapGraceMs: 260,
  gapDecayTauMs: 300,
  idleResetMs: 580,
  highFreqMaxDtMs: 34,
  discreteMinCreditMs: 65,
  discreteMaxCreditMs: 140,
  swipeChainCreditMaxMs: 160,
  peakRateDecayTauMs: 550,
  slowCrawlMaxDeltaPx: 5,
  slowCrawlMaxRatePxPerSec: 320,
  momentumTailMaxDeltaPx: 18,
  momentumTailPeakRatio: 0.78,
  momentumTailReaccelRatio: 1.12,
  energyThresholdPx: 200,
  energyPerEventCapPx: 120,
  energyBonusScale: 0.4,
  energyBonusCapMs: 1400,
  rampGain: 11.5,
  rampExponent: 1.75,
  maxMultiplier: 32,
  maxSingleStepViewportMultiple: 4.5,
  minSingleStepCapPx: 3600,
  discreteGlideMinStepPx: 160,
  discreteGlideMinTicks: 2,
  discreteGlideTauMs: 28,
  discreteGlideEpsilonPx: 0.5
} as const;

export interface ScrollStepResult {
  rawDeltaPx: number;
  scaledDeltaPx: number;
  multiplier: number;
  shouldGlide: boolean;
  isMomentumTail: boolean;
}

function normalizeWheelDelta(delta: number, deltaMode: number, viewportSize: number): number {
  if (!Number.isFinite(delta) || delta === 0) return 0;
  if (deltaMode === 1) return delta * SCROLL_ACCEL_CONFIG.lineHeightPx;
  if (deltaMode === 2) return delta * Math.max(100, viewportSize * 0.85);
  return delta;
}

export function normalizeWheelDeltaY(
  deltaY: number,
  deltaMode: number,
  viewportHeight: number
): number {
  return normalizeWheelDelta(deltaY, deltaMode, viewportHeight);
}

export function normalizeWheelDeltaX(
  deltaX: number,
  deltaMode: number,
  viewportWidth: number
): number {
  return normalizeWheelDelta(deltaX, deltaMode, viewportWidth);
}

export class ScrollAccelerator {
  private direction: -1 | 0 | 1 = 0;
  private lastEventAt = 0;
  private activeMs = 0;
  private energy = 0;
  private recentRate = 0;
  private peakRate = 0;
  private prevInstRate = 0;
  private coastMs = 0;
  private coastSource: 'none' | 'tail' | 'crawl' = 'none';
  private consecutiveDiscreteTicks = 0;

  reset(): void {
    this.direction = 0;
    this.lastEventAt = 0;
    this.activeMs = 0;
    this.energy = 0;
    this.recentRate = 0;
    this.peakRate = 0;
    this.prevInstRate = 0;
    this.coastMs = 0;
    this.coastSource = 'none';
    this.consecutiveDiscreteTicks = 0;
  }

  step(
    rawDeltaY: number,
    deltaMode: number,
    nowMs: number,
    viewportHeight: number
  ): ScrollStepResult {
    const rawDeltaPx = normalizeWheelDeltaY(rawDeltaY, deltaMode, viewportHeight);
    if (rawDeltaPx === 0) {
      return {
        rawDeltaPx: 0,
        scaledDeltaPx: 0,
        multiplier: 1,
        shouldGlide: false,
        isMomentumTail: false
      };
    }

    const cfg = SCROLL_ACCEL_CONFIG;
    const sign: -1 | 1 = rawDeltaPx > 0 ? 1 : -1;
    const absDelta = Math.abs(rawDeltaPx);
    const dt = this.direction === 0 ? 0 : Math.max(0, nowMs - this.lastEventAt);

    if (
      this.direction === 0 ||
      sign !== this.direction ||
      dt >= cfg.idleResetMs ||
      this.coastMs + dt >= cfg.idleResetMs
    ) {
      this.reset();
      this.direction = sign;
      this.lastEventAt = nowMs;
      this.energy = Math.min(absDelta, cfg.energyPerEventCapPx);
      return {
        rawDeltaPx,
        scaledDeltaPx: rawDeltaPx,
        multiplier: 1,
        shouldGlide: false,
        isMomentumTail: false
      };
    }

    this.lastEventAt = nowMs;
    const instRate = absDelta / (Math.max(dt, 8) / 1000);
    const prevInst = this.prevInstRate;
    this.prevInstRate = instRate;
    const prevRecentRate = this.recentRate;
    this.recentRate =
      prevRecentRate === 0 ? instRate : prevRecentRate * 0.65 + instRate * 0.35;
    this.peakRate = Math.max(
      this.peakRate * Math.exp(-dt / cfg.peakRateDecayTauMs),
      instRate
    );

    let isMomentumTail = false;

    if (dt <= cfg.highFreqMaxDtMs) {
      this.consecutiveDiscreteTicks = 0;
      const isDecaying =
        prevInst === 0
          ? instRate < this.peakRate * cfg.momentumTailPeakRatio
          : instRate <= prevInst * cfg.momentumTailReaccelRatio;
      isMomentumTail =
        absDelta < cfg.momentumTailMaxDeltaPx &&
        instRate < this.peakRate * cfg.momentumTailPeakRatio &&
        isDecaying;
      const isSlowCrawl =
        !isMomentumTail &&
        absDelta < cfg.slowCrawlMaxDeltaPx &&
        this.recentRate < cfg.slowCrawlMaxRatePxPerSec;

      if (isMomentumTail) {
        this.coastMs += dt;
        this.coastSource = 'tail';
        if (this.coastMs > cfg.gapGraceMs) {
          const decayMs = Math.min(dt, this.coastMs - cfg.gapGraceMs);
          const decay = Math.exp(-decayMs / cfg.gapDecayTauMs);
          this.activeMs *= decay;
          this.energy *= decay;
        }
      } else if (isSlowCrawl) {
        this.coastMs += dt;
        this.coastSource = 'crawl';
        const decay = Math.exp(-dt / 260);
        this.activeMs *= decay;
        this.energy *= decay;
      } else {
        if (this.coastSource === 'tail' && this.coastMs > 0 && this.activeMs > 0) {
          this.activeMs += Math.min(this.coastMs, cfg.swipeChainCreditMaxMs);
        }
        this.coastMs = 0;
        this.coastSource = 'none';
        this.activeMs += dt;
        this.energy += Math.min(absDelta, cfg.energyPerEventCapPx);
      }
    } else {
      const prevCoastMs = this.coastMs;
      const totalGap = prevCoastMs + dt;
      if (totalGap > cfg.gapGraceMs) {
        const extraDecayMs = totalGap - Math.max(cfg.gapGraceMs, prevCoastMs);
        if (extraDecayMs > 0) {
          const decay = Math.exp(-extraDecayMs / cfg.gapDecayTauMs);
          this.activeMs *= decay;
          this.energy *= decay;
        }
      }
      this.coastMs = 0;
      this.coastSource = 'none';
      this.consecutiveDiscreteTicks += 1;
      this.activeMs += Math.max(
        cfg.discreteMinCreditMs,
        Math.min(dt, cfg.discreteMaxCreditMs)
      );
      this.energy += Math.min(absDelta, cfg.energyPerEventCapPx);
    }

    const energyBonusMs = Math.min(
      cfg.energyBonusCapMs,
      Math.max(0, this.energy - cfg.energyThresholdPx) * cfg.energyBonusScale
    );
    const effectiveMs = this.activeMs + energyBonusMs;
    const u = Math.max(0, (effectiveMs - cfg.graceMs) / 1000);
    const multiplier = Math.min(
      cfg.maxMultiplier,
      1 + cfg.rampGain * Math.pow(u, cfg.rampExponent)
    );

    const maxStep = Math.max(
      viewportHeight * cfg.maxSingleStepViewportMultiple,
      cfg.minSingleStepCapPx
    );
    const mag = Math.min(maxStep, absDelta * multiplier);
    const scaledDeltaPx = sign * mag;
    const shouldGlide =
      this.consecutiveDiscreteTicks >= cfg.discreteGlideMinTicks &&
      mag > cfg.discreteGlideMinStepPx;

    return {
      rawDeltaPx,
      scaledDeltaPx,
      multiplier,
      shouldGlide,
      isMomentumTail
    };
  }
}

export interface WheelEventLike {
  deltaX: number;
  deltaY: number;
  deltaMode: number;
  defaultPrevented: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
  preventDefault(): void;
}

export interface ScrollContainerLike {
  scrollTop: number;
  scrollLeft: number;
  readonly scrollHeight: number;
  readonly clientHeight: number;
  readonly scrollWidth: number;
  readonly clientWidth: number;
  addEventListener(
    type: 'wheel',
    listener: (ev: WheelEventLike) => void,
    options?: AddEventListenerOptions
  ): void;
  removeEventListener(
    type: 'wheel',
    listener: (ev: WheelEventLike) => void,
    options?: EventListenerOptions
  ): void;
}

export interface AcceleratedWheelOptions {
  isEnabled: () => boolean;
  isPointerInteracting?: () => boolean;
  now?: () => number;
  requestFrame?: (cb: FrameRequestCallback) => number;
  cancelFrame?: (id: number) => void;
  prefersReducedMotion?: () => boolean;
}

export interface AcceleratedWheelHandle {
  reset(): void;
  cancelGlide(): void;
  destroy(): void;
}

function defaultNow(): number {
  return typeof performance !== 'undefined' && typeof performance.now === 'function'
    ? performance.now()
    : Date.now();
}

function defaultPrefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

export function attachAcceleratedWheel(
  el: ScrollContainerLike,
  options: AcceleratedWheelOptions
): AcceleratedWheelHandle {
  const accel = new ScrollAccelerator();
  const now = options.now ?? defaultNow;
  const reqFrame =
    options.requestFrame ?? ((cb: FrameRequestCallback) => requestAnimationFrame(cb));
  const cxlFrame = options.cancelFrame ?? ((id: number) => cancelAnimationFrame(id));
  const prefersReducedMotion =
    options.prefersReducedMotion ?? defaultPrefersReducedMotion;

  let remainderPx = 0;
  let glideRafId: number | null = null;
  let glidePendingPx = 0;
  let glideDirection: -1 | 0 | 1 = 0;
  let lastGlideFrameAt = 0;
  let expectedScrollTop = 0;

  function cancelGlide(): void {
    if (glideRafId !== null) {
      cxlFrame(glideRafId);
      glideRafId = null;
    }
    glidePendingPx = 0;
    glideDirection = 0;
    lastGlideFrameAt = 0;
  }

  function reset(): void {
    cancelGlide();
    remainderPx = 0;
    accel.reset();
  }

  function applyVerticalDelta(deltaPx: number): boolean {
    const maxScroll = Math.max(0, el.scrollHeight - el.clientHeight);
    const totalDelta = deltaPx + remainderPx;
    const prevTop = el.scrollTop;
    const nextTop = Math.max(0, Math.min(maxScroll, prevTop + totalDelta));
    el.scrollTop = nextTop;
    const actualMoved = el.scrollTop - prevTop;
    const hitBoundary =
      (totalDelta < 0 && el.scrollTop <= 0.5) ||
      (totalDelta > 0 && el.scrollTop >= maxScroll - 0.5);
    if (hitBoundary) {
      remainderPx = 0;
    } else {
      const residual = totalDelta - actualMoved;
      remainderPx = Math.abs(residual) < 2 ? residual : 0;
    }
    expectedScrollTop = el.scrollTop;
    return hitBoundary;
  }

  function scheduleGlideFrame(): void {
    if (glideRafId !== null) return;
    lastGlideFrameAt = now();
    glideRafId = reqFrame(() => {
      glideRafId = null;
      if (Math.abs(glidePendingPx) < SCROLL_ACCEL_CONFIG.discreteGlideEpsilonPx) {
        cancelGlide();
        return;
      }
      if (!options.isEnabled() || options.isPointerInteracting?.()) {
        cancelGlide();
        return;
      }
      if (Math.abs(el.scrollTop - expectedScrollTop) > 2) {
        cancelGlide();
        return;
      }
      const frameNow = now();
      const frameDt = Math.max(1, Math.min(64, frameNow - lastGlideFrameAt));
      lastGlideFrameAt = frameNow;
      const frac = 1 - Math.exp(-frameDt / SCROLL_ACCEL_CONFIG.discreteGlideTauMs);
      const stepPx =
        Math.abs(glidePendingPx) < 1 ? glidePendingPx : glidePendingPx * frac;
      glidePendingPx -= stepPx;
      const hitBoundary = applyVerticalDelta(stepPx);
      if (
        hitBoundary ||
        Math.abs(glidePendingPx) < SCROLL_ACCEL_CONFIG.discreteGlideEpsilonPx
      ) {
        cancelGlide();
        return;
      }
      scheduleGlideFrame();
    });
  }

  function handleWheel(ev: WheelEventLike): void {
    if (!options.isEnabled() || ev.defaultPrevented || options.isPointerInteracting?.()) {
      return;
    }
    if (ev.ctrlKey || ev.metaKey || ev.altKey || ev.shiftKey) {
      return;
    }
    if (!Number.isFinite(ev.deltaY) || ev.deltaY === 0) {
      return;
    }
    if (Math.abs(ev.deltaX) > Math.abs(ev.deltaY)) {
      return;
    }

    const maxScroll = Math.max(0, el.scrollHeight - el.clientHeight);
    if (
      maxScroll <= 0 ||
      (ev.deltaY < 0 && el.scrollTop <= 0.5) ||
      (ev.deltaY > 0 && el.scrollTop >= maxScroll - 0.5)
    ) {
      reset();
      return;
    }

    const viewportHeight = el.clientHeight || 800;
    const res = accel.step(ev.deltaY, ev.deltaMode, now(), viewportHeight);
    if (res.scaledDeltaPx === 0) {
      return;
    }

    ev.preventDefault();

    if (ev.deltaX !== 0 && el.scrollWidth > el.clientWidth) {
      el.scrollLeft += normalizeWheelDeltaX(
        ev.deltaX,
        ev.deltaMode,
        el.clientWidth || 800
      );
    }

    const dir: -1 | 1 = res.scaledDeltaPx > 0 ? 1 : -1;
    if (glideDirection !== 0 && glideDirection !== dir) {
      cancelGlide();
    }

    if (res.shouldGlide && !prefersReducedMotion()) {
      if (glideRafId !== null && Math.abs(el.scrollTop - expectedScrollTop) > 2) {
        cancelGlide();
      }
      glideDirection = dir;
      glidePendingPx += res.scaledDeltaPx;
      expectedScrollTop = el.scrollTop;
      const immediate = Math.min(
        Math.abs(res.scaledDeltaPx),
        Math.abs(res.rawDeltaPx)
      ) * dir;
      glidePendingPx -= immediate;
      const hitBoundary = applyVerticalDelta(immediate);
      if (hitBoundary) {
        cancelGlide();
      } else {
        scheduleGlideFrame();
      }
      return;
    }

    cancelGlide();
    applyVerticalDelta(res.scaledDeltaPx);
  }

  el.addEventListener('wheel', handleWheel, { passive: false });

  return {
    reset,
    cancelGlide,
    destroy(): void {
      cancelGlide();
      remainderPx = 0;
      accel.reset();
      el.removeEventListener('wheel', handleWheel);
    }
  };
}
