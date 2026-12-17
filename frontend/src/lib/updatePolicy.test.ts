import { describe, expect, it } from 'vitest';
import {
  canInstallUpdate,
  classifyUpdateStatus,
  isVerifiedUpdateAvailable,
  updateBannerKind
} from './updatePolicy';
import type { UpdateStatus } from './types';

function status(overrides: Partial<UpdateStatus> = {}): UpdateStatus {
  return {
    available: true,
    currentVersion: '0.3.0',
    latestVersion: '0.3.1',
    verified: true,
    checkedAt: '12:00:00',
    ...overrides
  };
}

describe('update policy', () => {
  it('classifies verified and unverified update copy separately', () => {
    expect(classifyUpdateStatus(null)).toBe('idle');
    expect(classifyUpdateStatus(status({ available: false, verified: false, checkedAt: undefined }))).toBe('idle');
    expect(classifyUpdateStatus(status({ available: false, verified: false }))).toBe('up-to-date');
    expect(classifyUpdateStatus(status({ error: 'network offline' }))).toBe('error');
    expect(classifyUpdateStatus(status({ verified: true }))).toBe('verified');
    expect(classifyUpdateStatus(status({ verified: false }))).toBe('unverified');
    expect(classifyUpdateStatus(status({ verified: undefined }))).toBe('unverified');
  });

  it('requires both availability and verification before offering install', () => {
    expect(isVerifiedUpdateAvailable(status())).toBe(true);
    expect(isVerifiedUpdateAvailable(status({ verified: false }))).toBe(false);
    expect(isVerifiedUpdateAvailable(status({ available: false }))).toBe(false);
    expect(isVerifiedUpdateAvailable(null)).toBe(false);
  });

  it('blocks install for unverified updates, dirty tabs, or an in-flight install', () => {
    expect(canInstallUpdate(status())).toBe(true);
    expect(canInstallUpdate(status({ verified: false }))).toBe(false);
    expect(canInstallUpdate(status(), true)).toBe(false);
    expect(canInstallUpdate(status({ installing: true }))).toBe(false);
    expect(canInstallUpdate(null)).toBe(false);
  });

  it('hides the banner unless a verified or unverified update is available', () => {
    expect(updateBannerKind(null)).toBe('hidden');
    expect(updateBannerKind(status({ available: false }))).toBe('hidden');
    expect(updateBannerKind(status({ verified: true }))).toBe('verified');
    expect(updateBannerKind(status({ verified: false }))).toBe('unverified');
  });
});
