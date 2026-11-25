import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { Operation, PullOutcome, PullStrategy, SyncOperation } from '../wails/backend';
import { RepositoryActivityStore } from './repository-activity-store';
import { RepositoryStore } from './repository-store';
import { SyncStore } from './sync-store';

const ROOT = REPOSITORY.root;

describe('SyncStore', () => {
  let backend: FakeBackend;
  let store: SyncStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(SyncStore);
    await TestBed.inject(RepositoryStore).open(ROOT);
  });

  it('haalt op en meldt de uitkomst', async () => {
    expect(await store.fetch()).toBe(true);

    expect(backend.fetch).toHaveBeenCalledWith(ROOT);
    expect(store.result()).toEqual({ operation: SyncOperation.SyncFetch, outcome: 'done' });
    expect(store.running()).toBeNull();
    expect(backend.status).toHaveBeenCalled();
  });

  it('volgt na een geslaagde push de run van de commit, maar niet na een mislukte of een fetch', async () => {
    const follow = vi.spyOn(TestBed.inject(RepositoryActivityStore), 'follow');
    const commit = TestBed.inject(RepositoryStore).repository()?.head.commit ?? '';

    await store.fetch();
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', '')));
    await store.push();
    expect(follow).not.toHaveBeenCalled();

    await store.push();
    expect(follow).toHaveBeenCalledWith(ROOT, commit);
  });

  it('meldt bij een divergente pull dat er een keuze nodig is, zonder fout', async () => {
    backend.pull.mockReturnValueOnce(operation(PullOutcome.$zero, new AppError('needs_strategy', '')));

    expect(await store.pull()).toBe('needs_strategy');
    expect(store.error()).toBeNull();

    expect(await store.pull(PullStrategy.PullRebase, true)).toBe('ok');
    expect(backend.pull).toHaveBeenLastCalledWith(ROOT, PullStrategy.PullRebase, true);
    expect(store.result()?.outcome).toBe(PullOutcome.PullFastForward);
  });

  it('doet de laatste synchronisatie opnieuw, met dezelfde keuze', async () => {
    await store.retry();
    expect(backend.fetch).not.toHaveBeenCalled();

    backend.pull.mockReturnValueOnce(operation(PullOutcome.$zero, new AppError('auth_failed', '', { remote: 'https://example.invalid' })));
    expect(await store.pull(PullStrategy.PullRebase, false)).toBe('failed');

    await store.retry();
    expect(backend.pull).toHaveBeenCalledTimes(2);
    expect(backend.pull).toHaveBeenLastCalledWith(ROOT, PullStrategy.PullRebase, false);
    expect(store.error()).toBeNull();
  });

  it('herhaalt niets als de gebruiker na de fout naar een andere tab wisselde', async () => {
    const repositories = TestBed.inject(RepositoryStore);
    const other = { ...REPOSITORY, root: 'C:\\projects\\other', name: 'other' };

    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', '')));
    expect(await store.push()).toBe(false);

    backend.openRepository.mockResolvedValueOnce(other);
    await repositories.open(other.root);

    await store.retry();

    expect(backend.push).toHaveBeenCalledTimes(1);
    expect(store.error()).toBeNull();
  });

  it('volgt na een push de commit van de repository waarin gepusht werd', async () => {
    const repositories = TestBed.inject(RepositoryStore);
    const follow = vi.spyOn(TestBed.inject(RepositoryActivityStore), 'follow');
    const other = { ...REPOSITORY, root: 'C:\\projects\\other', name: 'other', head: { ...REPOSITORY.head, commit: 'other-commit' } };
    let finish: () => void = () => undefined;

    backend.push.mockReturnValueOnce({ ...operation(undefined), result: new Promise<void>((resolve) => (finish = resolve)) });
    const pushing = store.push();

    backend.openRepository.mockResolvedValueOnce(other);
    await repositories.open(other.root);
    finish();
    await pushing;

    expect(follow).toHaveBeenCalledWith(ROOT, REPOSITORY.head.commit);
  });

  it('bewaart een fout, maar niet bij zelf annuleren', async () => {
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', '')));
    expect(await store.push()).toBe(false);
    expect(store.error()?.code).toBe('push_rejected');

    backend.fetch.mockReturnValueOnce(operation(undefined, new AppError('cancelled', '')));
    expect(await store.fetch()).toBe(false);
    expect(store.error()).toBeNull();
  });

  it('annuleert de lopende operatie en toont alleen haar voortgang', async () => {
    let reject: (error: unknown) => void = () => undefined;
    const cancel = vi.fn(() => reject(new AppError('cancelled', '')));
    const pending: Operation<void> = { result: new Promise<void>((_resolve, r) => (reject = r)), cancel };

    backend.fetch.mockReturnValueOnce(pending);

    const running = store.fetch();

    expect(store.running()).toBe(SyncOperation.SyncFetch);
    // Een tweede tegelijk start niet.
    expect(await store.push()).toBe(false);
    expect(backend.push).not.toHaveBeenCalled();

    backend.emitSyncProgress({ root: ROOT, operation: SyncOperation.SyncFetch, phase: 'Receiving objects', percent: 40, text: '' });
    backend.emitSyncProgress({ root: 'C:\\anders', operation: SyncOperation.SyncFetch, phase: 'Anders', percent: 90, text: '' });
    expect(store.progress()?.percent).toBe(40);

    store.cancel();

    expect(await running).toBe(false);
    expect(cancel).toHaveBeenCalled();
    expect(store.running()).toBeNull();
    expect(store.progress()).toBeNull();
  });
});
