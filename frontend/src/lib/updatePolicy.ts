import type { UpdateStatus } from './types';

export type UpdateStatusKind = 'idle' | 'error' | 'verified' | 'unverified' | 'up-to-date';
export type UpdateBannerKind = 'hidden' | 'verified' | 'unverified';

export function classifyUpdateStatus(status: UpdateStatus | null): UpdateStatusKind {
  if (!status) return 'idle';
  if (status.error) return 'error';
  if (status.available && status.verified) return 'verified';
  if (status.available) return 'unverified';
  if (status.checkedAt) return 'up-to-date';
  return 'idle';
}

export function updateBannerKind(status: UpdateStatus | null): UpdateBannerKind {
  if (!status?.available) return 'hidden';
  return status.verified ? 'verified' : 'unverified';
}

export function isVerifiedUpdateAvailable(status: UpdateStatus | null): boolean {
  return Boolean(status?.available && status.verified);
}

export function canInstallUpdate(status: UpdateStatus | null, hasDirtyTabs = false): boolean {
  return isVerifiedUpdateAvailable(status) && !status?.installing && !hasDirtyTabs;
}
