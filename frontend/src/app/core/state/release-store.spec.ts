import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { CIState, ReleasePageInfo } from '../wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RELEASE_POLL_MS, ReleaseStore } from './release-store';
import { RepositoryStore } from './repository-store';
import { allowHeavySpec } from '../../testing/heavy-spec';
import { lastErrorToast, messageOf } from '../../testing/toasts';

const COMMIT = 'a'.repeat(40);

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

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

  it('meldt de fout als er geen plan is, zoals bij een detached HEAD', async () => {
    backend.releasePlan.mockRejectedValue(new AppError('detached', ''));

    const store = await open();

    expect(await store.plan()).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('detached'));
  });

  it('maakt de release en volgt CI tot die klaar is', async () => {
    const store = await open();
    const request = { tag: 'v1.1.0', message: 'Release v1.1.0', sign: false, shareNotes: false };

    backend.ciStatuses.mockResolvedValueOnce({}).mockResolvedValueOnce({ [COMMIT]: CIState.CIRunning }).mockResolvedValue({ [COMMIT]: CIState.CIPassed });

    expect(await store.create(request)).toEqual({ tag: 'v1.1.0', commit: COMMIT, remote: 'origin', warnings: [] });
    expect(backend.createRelease).toHaveBeenCalledWith(REPOSITORY.root, request);
    expect(store.watch()).toEqual({ tag: 'v1.1.0', commit: COMMIT, ci: 'waiting', warnings: [], page: null });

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

  it('volgt de release op de forge tot het aantal bestanden niet meer verandert', async () => {
    const store = await open();
    const page = (
      assets: number,
    ): ReleasePageInfo => ({ found: true, url: 'https://forge.example/r/v1.1.0', name: 'v1.1.0', assets, draft: false, prerelease: false });

    backend.ciStatuses.mockResolvedValue({ [COMMIT]: CIState.CIPassed });
    backend.releasePage
      .mockResolvedValueOnce({ found: false, url: '', name: '', assets: 0, draft: false, prerelease: false })
      .mockResolvedValueOnce(page(1))
      .mockResolvedValueOnce(page(3))
      .mockResolvedValue(page(3));

    await store.create({ tag: 'v1.1.0', message: 'Release v1.1.0', sign: false, shareNotes: false });

    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
    expect(store.watch()?.page).toBeNull();
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS * 3);
    expect(store.watch()?.page?.assets).toBe(1);
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
    expect(store.watch()?.page?.assets).toBe(3);
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);

    // Zonder release na afloop van CI vraagt de store zeldzamer; twee keer hetzelfde antwoord: klaar, en daarna vraagt de store niets meer.
    const asked = backend.releasePage.mock.calls.length;

    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS * 5);
    expect(backend.releasePage).toHaveBeenCalledTimes(asked);
    expect(backend.releasePage).toHaveBeenCalledWith(REPOSITORY.root, 'v1.1.0');
    expect(store.watch()?.page).toEqual(page(3));
  });

  it('volgt niets als de release mislukte, en houdt op met Dismiss', async () => {
    const store = await open();

    backend.createRelease.mockRejectedValue(new AppError('push_rejected', ''));

    expect(await store.create({ tag: 'v1.1.0', message: 'x', sign: false, shareNotes: false })).toBeNull();
    expect(store.watch()).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('push_rejected'));

    backend.createRelease.mockResolvedValue({ tag: 'v1.1.0', commit: COMMIT, remote: 'origin', warnings: [] });
    await store.create({ tag: 'v1.1.0', message: 'x', sign: false, shareNotes: false });
    expect(store.watch()).not.toBeNull();

    store.stop();
    await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS * 2);

    expect(store.watch()).toBeNull();
    expect(backend.ciStatuses).not.toHaveBeenCalled();
  });
});
