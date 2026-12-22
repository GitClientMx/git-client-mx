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
    expect(store.status()).toMatch(/^Fetched at \d\d:\d\d$/);

    await vi.advanceTimersByTimeAsync(10 * 60_000);
    expect(backend.fetchInBackground).toHaveBeenCalledTimes(2);
  });

  it('begint na een commit niet opnieuw te tellen', async () => {
    await open();
    await vi.advanceTimersByTimeAsync(15_000);
    expect(backend.fetchInBackground).toHaveBeenCalledTimes(1);

    TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(15_000);

    expect(backend.fetchInBackground).toHaveBeenCalledTimes(1);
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
    expect(store.status()).toBe('Automatic fetch failed');
    expect(store.error()?.detail).toBe('Authentication failed');
  });

  it('meldt niets in een repository zonder remotes', async () => {
    backend.fetchInBackground.mockResolvedValue({ fetched: false, offline: [], untrusted: false });
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);

    expect(backend.fetchInBackground).toHaveBeenCalled();
    expect(store.status()).toBe('');
  });

  it('zegt rustig dat een server uit staat, zonder mislukking, en haalt de rest gewoon op', async () => {
    backend.fetchInBackground.mockResolvedValue({ fetched: true, offline: ['origin'], untrusted: false });
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);

    expect(store.error()).toBeNull();
    expect(store.lastFetch()).not.toBeNull();
    expect(store.status()).toMatch(/^Fetched at \d\d:\d\d · origin offline$/);
    expect(store.detail()).toContain('No answer from origin');

    // Antwoordt hij weer, dan verdwijnt de melding.
    backend.fetchInBackground.mockResolvedValue({ fetched: true, offline: [], untrusted: false });
    await store.fetchNow();
    expect(store.status()).toMatch(/^Fetched at \d\d:\d\d$/);
    expect(store.detail()).toBe('');
  });

  it('meldt alleen offline als de enige remote niet antwoordt', async () => {
    backend.fetchInBackground.mockResolvedValue({ fetched: false, offline: ['origin'], untrusted: false });
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);

    expect(store.lastFetch()).toBeNull();
    expect(store.status()).toBe('origin offline');
    expect(store.error()).toBeNull();
  });

  it('telt ophalen met de hand ook mee', async () => {
    backend.fetchInBackground.mockResolvedValue({ fetched: true, offline: ['origin'], untrusted: false });
    const store = await open();

    await vi.advanceTimersByTimeAsync(15_000);
    expect(store.offline()).toEqual(['origin']);

    await TestBed.inject(SyncStore).fetch();
    TestBed.tick();

    expect(store.lastFetch()).not.toBeNull();
    expect(store.offline()).toEqual([]);
  });

  describe('niet vertrouwde config', () => {
    const risk = { key: 'core.sshcommand', value: 'evil' };

    it('meldt het bij het openen en zegt wat er staat', async () => {
      backend.openRepository.mockResolvedValueOnce({ ...REPOSITORY, untrustedConfig: [risk] });
      const store = await open();

      expect(store.untrusted()).toEqual([risk]);
      expect(store.status()).toBe('Automatic fetch is off: untrusted repository settings');
      expect(store.detail()).toContain('core.sshcommand = evil');
    });

    it('vertrouwen haalt meteen op en haalt de melding weg', async () => {
      backend.openRepository.mockResolvedValueOnce({ ...REPOSITORY, untrustedConfig: [risk] });
      const store = await open();

      await store.trust();

      expect(backend.trustConfig).toHaveBeenCalledWith(REPOSITORY.root);
      expect(backend.fetchInBackground).toHaveBeenCalledWith(REPOSITORY.root);
      expect(store.untrusted()).toEqual([]);
      expect(store.status()).toMatch(/^Fetched at \d\d:\d\d$/);
    });

    it('een commit na vertrouwen brengt de melding niet terug', async () => {
      backend.openRepository.mockResolvedValueOnce({ ...REPOSITORY, untrustedConfig: [risk] });
      const store = await open();

      await store.trust();
      TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
      TestBed.tick();

      expect(store.untrusted()).toEqual([]);
    });

    it('een fetch die de backend weigert, haalt de lijst op', async () => {
      backend.fetchInBackground.mockResolvedValueOnce({ fetched: false, offline: [], untrusted: true });
      backend.configRisks.mockResolvedValueOnce([risk]);
      const store = await open();

      await store.fetchNow();

      expect(store.untrusted()).toEqual([risk]);
      expect(store.lastFetch()).toBeNull();
    });
  });
});
