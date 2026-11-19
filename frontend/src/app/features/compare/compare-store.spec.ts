import { TestBed } from '@angular/core/testing';

import { CompareMode } from '../../core/wails/backend';
import { comparison, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { CompareRequest, CompareStore } from './compare-store';

const ROOT = REPOSITORY.root;
const A = 'a'.repeat(40);
const B = 'f'.repeat(40);
const MOVED = 'e'.repeat(40);
const REQUEST: CompareRequest = { root: ROOT, a: 'main', b: 'feature', mode: CompareMode.CompareMergeBase };

/** Een vergelijking opnieuw laten lopen als een branch of tag verschoof, en anders niet. */
describe('CompareStore.refreshIfMoved', () => {
  let backend: FakeBackend;
  let store: CompareStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), CompareStore] });
    store = TestBed.inject(CompareStore);

    await store.load(REQUEST);
  });

  /** De tips zoals de lijst van Branches ze geeft; een naam die er niet in staat, is `null`. */
  function tips(known: Record<string, string>): (rev: string) => string | null {

    return (rev) => known[rev] ?? null;
  }

  it('doet niets zolang beide tips die van de vergelijking zijn', () => {
    store.refreshIfMoved(tips({ main: A, feature: B }));

    expect(backend.compare).toHaveBeenCalledTimes(1);
  });

  it('ververst als de tip van A of van B verschoof, met hetzelfde verzoek', async () => {
    store.refreshIfMoved(tips({ main: A, feature: MOVED }));

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(2));
    expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'main', 'feature', CompareMode.CompareMergeBase, expect.any(AbortSignal));

    backend.compare.mockResolvedValueOnce(comparison({ a: { rev: 'main', hash: MOVED } }));
    store.refreshIfMoved(tips({ main: MOVED, feature: MOVED }));

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(3));
  });

  it('volgt geen hash en geen naam die niet te zeggen is', () => {
    // Een hash staat niet in de lijst, een dubbelzinnige naam staat er als null in: geen van beide verschuift.
    store.refreshIfMoved(tips({}));
    store.refreshIfMoved(() => null);

    expect(backend.compare).toHaveBeenCalledTimes(1);
  });

  it('ververst voor dezelfde tips maar één keer, ook al blijft de lijst achterlopen', async () => {
    const stale = tips({ main: A, feature: MOVED });

    store.refreshIfMoved(stale);
    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(store.loading()).toBe(false));

    // De vergelijking heeft nog B als tip van feature; de lijst zegt nog steeds MOVED.
    store.refreshIfMoved(stale);
    store.refreshIfMoved(stale);

    expect(backend.compare).toHaveBeenCalledTimes(2);

    // Een andere stand van de lijst telt weer.
    store.refreshIfMoved(tips({ main: MOVED, feature: MOVED }));

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(3));
  });

  it('laat een vergelijking met rust die nog loopt of die de gebruiker afbrak', async () => {
    let resolve: (value: ReturnType<typeof comparison>) => void = () => undefined;

    backend.compare.mockImplementationOnce(() => new Promise((done) => (resolve = done)));

    const running = store.load({ ...REQUEST, b: 'other' });

    store.refreshIfMoved(tips({ main: MOVED, other: MOVED }));

    expect(backend.compare).toHaveBeenCalledTimes(2);

    store.cancel();
    store.refreshIfMoved(tips({ main: MOVED, other: MOVED }));

    expect(backend.compare).toHaveBeenCalledTimes(2);

    resolve(comparison());
    await running;
  });

  it('begint opnieuw te tellen bij een andere vergelijking', async () => {
    const moved = tips({ main: A, feature: MOVED });

    store.refreshIfMoved(moved);
    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(2));

    await store.load({ ...REQUEST, mode: CompareMode.CompareDirect });
    store.refreshIfMoved(moved);

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(4));
  });
});
