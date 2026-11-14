import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { AutoFetchStore } from './auto-fetch-store';
import { RepositoryStore } from './repository-store';
import { SyncStore } from './sync-store';

describe('AutoFetchStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    vi.useFakeTimers();
    localStorage.removeItem('auto-fetch-minutes');
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.useRealTimers();
    localStorage.removeItem('auto-fetch-minutes');
  });

  async function open(): Promise<AutoFetchStore> {

    const store = TestBed.inject(AutoFetchStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return store;
  }

  it('haalt even na het openen op, en daarna elke tien minuten', async () => {
    const store = await open();

    expect(store.minutes()).toBe(10);
    expect(backend.fetchInBackground).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(15_000);
    expect(backend.fetchInBackground).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.status()).toMatch(/^Opgehaald om \d\d:\d\d$/);

    await vi.advanceTimersByTimeAsync(10 * 60_000);
    expect(backend.fetchInBackground).toHaveBeenCalledTimes(2);
  });

  it('doet niets als het uit staat', async () => {
    const store = await open();

    store.minutes.set(0);
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(60 * 60_000);

    expect(backend.fetchInBackground).not.toHaveBeenCalled();
    expect(store.status()).toBe('');
  });

  it('meldt een mislukking, maar niet als er al iets liep', async () => {
    backend.fetchInBackground.mockRejectedValueOnce(new AppError('busy', ''));
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);
    expect(store.error()).toBeNull();

    backend.fetchInBackground.mockRejectedValueOnce(new AppError('git_failed', 'Authentication failed'));
    await store.fetchNow();
    expect(store.status()).toBe('Vanzelf ophalen mislukt');
    expect(store.error()?.detail).toBe('Authentication failed');
  });

  it('meldt niets in een repository zonder remotes', async () => {
    backend.fetchInBackground.mockResolvedValue(false);
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);

    expect(backend.fetchInBackground).toHaveBeenCalled();
    expect(store.status()).toBe('');
  });

  it('telt ophalen met de hand ook mee', async () => {
    const store = await open();

    await TestBed.inject(SyncStore).fetch();
    TestBed.tick();

    expect(store.lastFetch()).not.toBeNull();
  });
});
