import { Snapshot, SnapshotReason } from '../core/wails/backend';
import { HEAD, REPOSITORY } from './fake-backend';

/**
 * Een snapshot van de geopende worktree, gemaakt op de vaste tijd op HEAD, met één bestand. `hash`
 * wordt aangevuld tot 40 tekens; `overrides` vult de rest in. Los van fake-backend.ts, dat alle
 * weergaven delen.
 */
export function snapshot(hash: string, overrides: Partial<Snapshot> = {}): Snapshot {

  return {
    hash: hash.padEnd(40, '0'),
    time: new Date('2026-11-19T10:00:00Z'),
    reason: SnapshotReason.SnapshotInterval,
    worktree: REPOSITORY.root,
    current: true,
    branch: 'main',
    base: HEAD.commit,
    files: ['a.txt'],
    fileCount: 1,
    skipped: [],
    prompt: '',
    ...overrides,
  };
}
