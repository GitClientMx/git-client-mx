import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lfsLock, lfsLocks } from '../../testing/fake-lfs';
import { lastErrorToast } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { LfsLockStore } from './lfs-lock-store';

const ROOT = REPOSITORY.root;
const OTHER = 'C:/projects/ander';

describe('LfsLockStore', () => {
  let backend: FakeBackend;
  let store: LfsLockStore;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.lfsLocks.mockResolvedValue(lfsLocks([lfsLock()]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(LfsLockStore);
  });

  it('vraagt de server niet voor hij geactiveerd is, en één keer per repository', async () => {
    expect(store.loaded()).toBe(false);
    expect(backend.lfsLocks).not.toHaveBeenCalled();

    store.activate(ROOT);
    store.activate(ROOT);
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(backend.lfsLocks).toHaveBeenCalledTimes(1);
    expect(store.locks().map((l) => l.path)).toEqual(['art/logo.psd']);
    expect(store.ownershipKnown()).toBe(true);
  });

  it('begint bij een andere repository met een lege lijst en laat een late antwoord van de vorige los', async () => {
    let answerFirst: (value: ReturnType<typeof lfsLocks>) => void = () => undefined;

    backend.lfsLocks.mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)));
    backend.lfsLocks.mockResolvedValueOnce(lfsLocks([lfsLock({ id: '9', path: 'other.psd' })]));

    store.activate(ROOT);
    store.activate(OTHER);
    await vi.waitFor(() => expect(store.locks().map((l) => l.path)).toEqual(['other.psd']));

    answerFirst(lfsLocks([lfsLock()]));
    await Promise.resolve();

    expect(store.locks().map((l) => l.path)).toEqual(['other.psd']);
    expect(backend.lfsLocks).toHaveBeenNthCalledWith(2, OTHER);

    store.activate(null);

    expect(store.loaded()).toBe(false);
    expect(store.locks()).toEqual([]);
  });

  it('bewaart een fout van de server en laat de lijst dan niet als leeg zien', async () => {
    backend.lfsLocks.mockRejectedValueOnce(new AppError('lfs_locks_failed', 'connection refused'));

    store.activate(ROOT);
    await vi.waitFor(() => expect(store.error()?.code).toBe('lfs_locks_failed'));

    expect(store.loaded()).toBe(false);
    expect(store.loading()).toBe(false);

    await store.refresh();

    expect(store.error()).toBeNull();
    expect(store.loaded()).toBe(true);
  });

  it('legt een slot en ververst daarna', async () => {
    store.activate(ROOT);
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(await store.lock('art/new.psd')).toBe(true);
    expect(backend.lfsLock).toHaveBeenCalledWith(ROOT, 'art/new.psd');
    expect(backend.lfsLocks).toHaveBeenCalledTimes(2);

    backend.lfsLock.mockRejectedValueOnce(new AppError('lfs_locks_failed', 'already created lock'));

    expect(await store.lock('art/new.psd')).toBe(false);
    expect(lastErrorToast()?.detail).toBe('already created lock');
  });

  it('toont lockable bestanden die alleen-lezen staan en nergens vastliggen', async () => {
    backend.lfsLockable.mockResolvedValue({ files: ['art/logo.psd', 'art/free.psd'], truncated: true });

    store.activate(ROOT);
    await vi.waitFor(() => expect(store.lockable()).toEqual(['art/free.psd']));

    // art/logo.psd heeft een slot (van de server), dus staat het niet in de lijst.
    expect(backend.lfsLockable).toHaveBeenCalledWith(ROOT);
    expect(store.lockableTruncated()).toBe(true);

    // Een fout bij het lezen van de bestanden is geen melding: de lijst is er dan niet.
    backend.lfsLockable.mockRejectedValueOnce(new AppError('lfs_missing', ''));
    await store.refresh();
    await vi.waitFor(() => expect(store.lockable()).toEqual([]));
    expect(store.error()).toBeNull();
  });

  it('pusht de LFS-objecten, en meldt een fout van de server', async () => {
    store.activate(ROOT);
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(await store.push()).toBe(true);
    expect(backend.lfsPush).toHaveBeenCalledWith(ROOT);

    backend.lfsPush.mockRejectedValueOnce(new AppError('lfs_push_failed', 'connection refused'));

    expect(await store.push()).toBe(false);
    expect(lastErrorToast()?.detail).toBe('connection refused');
  });

  it('meldt een weigering van de server als vraag, zonder foutmelding', async () => {
    store.activate(ROOT);
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    backend.lfsUnlock.mockRejectedValueOnce(new AppError('lfs_unlock_refused', 'not your lock'));

    expect(await store.unlock(lfsLock(), false)).toBe('refused');
    expect(lastErrorToast()).toBeUndefined();
  });

  it('meldt het ontgrendelen als klaar, als vraag of als mislukt', async () => {
    store.activate(ROOT);
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(await store.unlock(lfsLock(), false)).toBe('done');
    expect(backend.lfsUnlock).toHaveBeenLastCalledWith(ROOT, '1', false);

    // Ongecommitte wijzigingen: een vraag voor de gebruiker, geen foutmelding.
    backend.lfsUnlock.mockRejectedValueOnce(new AppError('lfs_unlock_uncommitted', ''));

    expect(await store.unlock(lfsLock(), false)).toBe('uncommitted');
    expect(lastErrorToast()).toBeUndefined();

    backend.lfsUnlock.mockRejectedValueOnce(new AppError('lfs_locks_failed', 'not your lock'));

    expect(await store.unlock(lfsLock(), true)).toBe('failed');
    expect(lastErrorToast()?.detail).toBe('not your lock');
  });
});
