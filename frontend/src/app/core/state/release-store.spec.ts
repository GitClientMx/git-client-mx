import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { CIState } from '../wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RELEASE_POLL_MS, ReleaseStore } from './release-store';
import { RepositoryStore } from './repository-store';

const COMMIT = 'a'.repeat(40);

describe('ReleaseStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => vi.useRealTimers());

  async function open(): Promise<ReleaseStore> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    return TestBed.inject(ReleaseStore);
  }

  it('vraagt het plan van de repository', async () => {
    const store = await open();

    expect((await store.plan())?.options.map((option) => option.tag)).toEqual(['v1.0.1', 'v1.1.0', 'v2.0.0']);
    expect(backend.releasePlan).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('bewaart de fout als er geen plan is, zoals bij een detached HEAD', async () => {
    backend.releasePlan.mockRejectedValue(new AppError('detached', ''));

    const store = await open();

    expect(await store.plan()).toBeNull();
    expect(store.actionError()?.code).toBe('detached');
  });

  it('maakt de release en volgt CI tot die klaar is', async () => {
    const store = await open();
    const request = { tag: 'v1.1.0', message: 'Release v1.1.0', sign: false };

    backend.ciStatuses.mockResolvedValueOnce({}).mockResolvedValueOnce({ [COMMIT]: CIState.CIRunning }).mockResolvedValue({ [COMMIT]: CIState.CIPassed });

    expect(await store.create(request)).toEqual({ tag: 'v1.1.0', commit: COMMIT, remote: 'origin' });
    expect(backend.createRelease).toHaveBeenCalledWith(REPOSITORY.root, request);
    expect(store.watch()).toEqual({ tag: 'v1.1.0', commit: COMMIT, ci: 'waiting' });

    // CI is nog niet begonnen, dan bezig, dan geslaagd; daarna vraagt de store niets meer.
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
    expect(store.watch()?.ci).toBe('waiting');
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
    expect(store.watch()?.ci).toBe('running');
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
    expect(store.watch()?.ci).toBe('passed');

    const asked = backend.ciStatuses.mock.calls.length;

    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS * 3);
    expect(backend.ciStatuses).toHaveBeenCalledTimes(asked);
    expect(backend.ciStatuses).toHaveBeenCalledWith(REPOSITORY.root, [COMMIT]);
  });

  it('volgt niets als de release mislukte, en houdt op met Dismiss', async () => {
    const store = await open();

    backend.createRelease.mockRejectedValue(new AppError('push_rejected', ''));

    expect(await store.create({ tag: 'v1.1.0', message: 'x', sign: false })).toBeNull();
    expect(store.watch()).toBeNull();
    expect(store.actionError()?.code).toBe('push_rejected');

    backend.createRelease.mockResolvedValue({ tag: 'v1.1.0', commit: COMMIT, remote: 'origin' });
    await store.create({ tag: 'v1.1.0', message: 'x', sign: false });
    expect(store.watch()).not.toBeNull();

    store.stop();
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS * 2);

    expect(store.watch()).toBeNull();
    expect(backend.ciStatuses).not.toHaveBeenCalled();
  });
});
