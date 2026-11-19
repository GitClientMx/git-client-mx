import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
import { AppError } from '../wails/app-error';
import { SignatureState } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { SIGNATURE_ASK_DELAY, SignatureStore } from './signature-store';

describe('SignatureStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    vi.useFakeTimers();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  async function open(): Promise<SignatureStore> {

    const store = TestBed.inject(SignatureStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return store;
  }

  it('vraagt pas als de commits in beeld stilstaan, en onthoudt ook wie niet ondertekend is', async () => {
    backend.signatures.mockResolvedValue({ c2: signature() });
    const store = await open();

    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY / 2);
    store.show(['c1', 'c2']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);

    expect(backend.signatures).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, ['c1', 'c2']);
    expect(store.signatures()).toEqual({ c1: null, c2: signature() });

    // Terugscrollen vraagt niet opnieuw naar wat de store al weet.
    backend.signatures.mockResolvedValue({});
    store.show(['c2', 'c3']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);
    expect(backend.signatures).toHaveBeenLastCalledWith(REPOSITORY.root, ['c3']);
    expect(store.signatures()).toEqual({ c1: null, c2: signature(), c3: null });
  });

  it('vraagt een commit voor de details meteen, ook buiten beeld, en maar één keer', async () => {
    backend.signatures.mockResolvedValue({ c9: signature({ state: SignatureState.SignatureBad }) });
    const store = await open();

    store.ensure('c9');
    store.ensure('c9');
    await vi.advanceTimersByTimeAsync(0);

    expect(backend.signatures).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, ['c9']);
    expect(store.signatures()['c9']?.state).toBe(SignatureState.SignatureBad);

    store.ensure('c9');
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);
    expect(backend.signatures).toHaveBeenCalledTimes(1);
  });

  it('vraagt na andere instellingen alles in beeld opnieuw', async () => {
    backend.signatures.mockResolvedValue({ c1: signature({ state: SignatureState.SignatureUnverified }) });
    const store = await open();

    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);

    backend.signatures.mockResolvedValue({ c1: signature() });
    store.refresh();
    await vi.advanceTimersByTimeAsync(0);

    expect(backend.signatures).toHaveBeenCalledTimes(2);
    expect(store.signatures()['c1']?.state).toBe(SignatureState.SignatureVerified);
  });

  it('blijft stil bij een fout, en vergeet alles bij een andere repository', async () => {
    backend.signatures.mockResolvedValueOnce({ c1: signature() });
    const store = await open();

    store.show(['c1']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);
    expect(store.signatures()).toEqual({ c1: signature() });

    backend.signatures.mockRejectedValueOnce(new AppError('git_failed', 'kapot'));
    store.show(['c2']);
    await vi.advanceTimersByTimeAsync(SIGNATURE_ASK_DELAY);
    expect(store.signatures()).toEqual({ c1: signature() });

    await TestBed.inject(RepositoryStore).close(REPOSITORY.root);
    TestBed.tick();
    expect(store.signatures()).toEqual({});
  });
});
