import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { CIState } from '../wails/backend';
import { CI_ASK_DELAY, CI_POLL_INTERVAL, CiStore } from './ci-store';
import { RepositoryStore } from './repository-store';

describe('CiStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    vi.useFakeTimers();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  async function open(): Promise<CiStore> {

    const store = TestBed.inject(CiStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return store;
  }

  it('vraagt pas als de commits in beeld even stilstaan, en alleen naar die', async () => {
    backend.ciStatuses.mockResolvedValue({ c2: CIState.CIPassed, c3: CIState.CIFailed });
    const store = await open();

    store.show(['c1', 'c2']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY / 2);
    store.show(['c2', 'c3']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY / 2);
    expect(backend.ciStatuses).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(backend.ciStatuses).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, ['c2', 'c3']);
    expect(store.statuses()).toEqual({ c2: CIState.CIPassed, c3: CIState.CIFailed });
  });

  it('houdt wat het weet bij scrollen, en haalt een status weg die er niet meer is', async () => {
    const store = await open();

    backend.ciStatuses.mockResolvedValueOnce({ c1: CIState.CIPassed, c2: CIState.CIFailed });
    store.show(['c1', 'c2']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);

    backend.ciStatuses.mockResolvedValueOnce({ c3: CIState.CIPassed });
    store.show(['c2', 'c3']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);

    // c1 is uit beeld en blijft staan; c2 had geen status meer in het antwoord.
    expect(store.statuses()).toEqual({ c1: CIState.CIPassed, c3: CIState.CIPassed });
  });

  it('vraagt opnieuw zolang er in beeld CI loopt', async () => {
    const store = await open();

    backend.ciStatuses.mockResolvedValueOnce({ c1: CIState.CIRunning });
    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(store.statuses()).toEqual({ c1: CIState.CIRunning });

    backend.ciStatuses.mockResolvedValueOnce({ c1: CIState.CIPassed });
    await vi.advanceTimersByTimeAsync(CI_POLL_INTERVAL);
    expect(backend.ciStatuses).toHaveBeenCalledTimes(2);
    expect(store.statuses()).toEqual({ c1: CIState.CIPassed });

    // Klaar: niet meer opnieuw.
    await vi.advanceTimersByTimeAsync(5 * CI_POLL_INTERVAL);
    expect(backend.ciStatuses).toHaveBeenCalledTimes(2);
  });

  it('vraagt na een lopende vraag naar wat er dan in beeld is', async () => {
    const store = await open();
    let answer!: (statuses: Record<string, CIState>) => void;

    backend.ciStatuses.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);

    store.show(['c9']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(backend.ciStatuses).toHaveBeenCalledTimes(1);

    backend.ciStatuses.mockResolvedValueOnce({ c9: CIState.CIPassed });
    answer({ c1: CIState.CIFailed });
    await vi.advanceTimersByTimeAsync(0);
    expect(backend.ciStatuses).toHaveBeenLastCalledWith(REPOSITORY.root, ['c9']);
    expect(store.statuses()).toEqual({ c1: CIState.CIFailed, c9: CIState.CIPassed });
  });

  it('zwijgt over fouten, en begint opnieuw bij een andere repository', async () => {
    const store = await open();

    backend.ciStatuses.mockRejectedValueOnce(new AppError('internal', 'geen verbinding'));
    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(store.statuses()).toEqual({});

    backend.ciStatuses.mockResolvedValueOnce({ c1: CIState.CIPassed });
    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(store.statuses()).toEqual({ c1: CIState.CIPassed });

    await TestBed.inject(RepositoryStore).close(REPOSITORY.root);
    TestBed.tick();
    expect(store.statuses()).toEqual({});

    // Zonder repository vraagt hij niets.
    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(CI_ASK_DELAY);
    expect(backend.ciStatuses).toHaveBeenCalledTimes(2);
  });

  it('opent de pagina met de CI van een commit in de browser, en doet niets zonder pagina', async () => {
    const store = await open();

    backend.ciCommitUrl.mockResolvedValueOnce('https://forge.example/o/r/commit/c1/checks');
    await store.open('c1');
    expect(backend.ciCommitUrl).toHaveBeenCalledWith(REPOSITORY.root, 'c1');
    expect(backend.openUrl).toHaveBeenCalledExactlyOnceWith('https://forge.example/o/r/commit/c1/checks');

    backend.ciCommitUrl.mockResolvedValueOnce('');
    await store.open('c2');
    backend.ciCommitUrl.mockRejectedValueOnce(new AppError('internal', 'stuk'));
    await store.open('c3');
    expect(backend.openUrl).toHaveBeenCalledTimes(1);
  });
});
