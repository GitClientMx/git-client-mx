import { ReflogEntry } from '../core/wails/backend';

/**
 * Een regel uit de reflog van HEAD: een commit met onderwerp "Onderwerp". `hash` wordt aangevuld
 * tot 40 tekens; `overrides` vult de rest in. Los van fake-backend.ts, dat alle weergaven delen.
 */
export function reflogEntry(hash: string, overrides: Partial<ReflogEntry> = {}): ReflogEntry {

  return {
    ref: 'HEAD',
    hash: hash.padEnd(40, '0'),
    time: new Date('2026-11-19T10:00:00Z'),
    action: 'commit',
    message: 'Onderwerp',
    subject: 'Onderwerp',
    lost: false,
    ...overrides,
  };
}
