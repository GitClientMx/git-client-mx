import { LFSLockInfo, LFSLocks } from '../core/wails/backend';

/** Een slot van Git LFS; standaard een eigen slot op art/logo.psd. */
export function lfsLock(overrides: Partial<LFSLockInfo> = {}): LFSLockInfo {

  return { id: '1', path: 'art/logo.psd', owner: 'Jan', lockedAt: new Date('2026-11-19T12:00:00Z'), mine: true, ...overrides };
}

/** De sloten op de server; standaard weet de server van wie ze zijn. */
export function lfsLocks(locks: LFSLockInfo[], ownershipKnown = true): LFSLocks {

  return { locks, ownershipKnown };
}
