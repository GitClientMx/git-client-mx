import { TestBed } from '@angular/core/testing';

import { SnapshotReason } from '../wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { snapshot } from '../../testing/fake-snapshot';
import { RepositoryStore } from './repository-store';
import { SnapshotStore, snapshotReason, snapshotWorktree } from './snapshot-store';

describe('SnapshotStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('noemt de worktree van een snapshot bij de naam van zijn map, op Windows en elders', () => {
    expect(snapshotWorktree(snapshot('a'))).toBe('this worktree');
    expect(snapshotWorktree(snapshot('a', { current: false, worktree: 'C:\\projects\\demo\\.claude\\worktrees\\agent-one\\' }))).toBe('agent-one');
    expect(snapshotWorktree(snapshot('a', { current: false, worktree: '/home/dev/demo-agent' }))).toBe('demo-agent');
    expect(snapshotWorktree(snapshot('a', { current: false, worktree: '' }))).toBe('another worktree');
  });

  it('legt elke reden uit, ook een onbekende', () => {
    expect(snapshotReason(snapshot('a', { reason: SnapshotReason.SnapshotDiscard }))).toBe('Before discarding changes');
    expect(snapshotReason(snapshot('a', { reason: 'nieuw' as SnapshotReason }))).toBe('Snapshot');
  });

  it('laadt pas bij activate, ververst bij repository:changed en begint opnieuw bij een andere repository', async () => {
    backend.snapshots.mockResolvedValue([snapshot('a'), snapshot('b', { current: false, worktree: 'C:\\elders' })]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    const store = TestBed.inject(SnapshotStore);

    expect(backend.snapshots).not.toHaveBeenCalled();
    store.activate();

    await vi.waitFor(() => expect(store.snapshots()).toHaveLength(2));
    expect(store.severalWorktrees()).toBe(true);

    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(backend.snapshots).toHaveBeenCalledTimes(2));

    store.setOnlyCurrent(true);
    expect(store.shown().map((s) => s.hash)).toEqual([snapshot('a').hash]);

    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\projects\\ander', name: 'ander' });
    await TestBed.inject(RepositoryStore).open('C:\\projects\\ander');

    await vi.waitFor(() => expect(store.loaded()).toBe(false));
    expect(store.onlyCurrent()).toBe(false);
  });
});
