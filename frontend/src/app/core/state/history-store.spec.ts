import { TestBed } from '@angular/core/testing';

import { createFakeBackend, details, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { ChangeKind, RefKind } from '../wails/backend';
import { HistoryStore, PAGE_SIZE } from './history-store';
import { RepositoryStore } from './repository-store';
import { allowHeavySpec } from '../../testing/heavy-spec';
import { DiffPreferences } from '../../shared/diff/diff-preferences';

const ROOT = REPOSITORY.root;
/** De zoekopdracht van een repository zonder filters, met alle branches. */
const QUERY = { all: true, text: '', author: '', path: '', content: '', contentRegex: false, hiddenRefs: [], pinnedRefs: [], onlyRefs: [] };

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('HistoryStore', () => {
  let backend: FakeBackend;
  let store: HistoryStore;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(HistoryStore);
    await TestBed.inject(RepositoryStore).open(ROOT);
    TestBed.tick();
  });

  async function activate(): Promise<void> {

    store.activate();
    await vi.waitFor(() => expect(store.loading()).toBe(false));
  }

  // Regressie: het root-effect draaide na activate() en brak het eerste laden af.
  it('breekt het eerste laden niet af als de store pas na het openen ontstaat', async () => {
    TestBed.resetTestingModule();
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry('a')]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(ROOT);
    store = TestBed.inject(HistoryStore);

    store.activate();
    TestBed.tick();

    await vi.waitFor(() => expect(store.entries().map((e) => e.hash)).toEqual(['a']));
  });

  it('laadt pas als de weergave geactiveerd wordt', async () => {
    expect(backend.log).not.toHaveBeenCalled();

    backend.log.mockResolvedValue(page([entry('a'), entry('b')]));
    await activate();

    expect(backend.log).toHaveBeenCalledWith(ROOT, QUERY, 0, PAGE_SIZE, expect.any(AbortSignal));
    expect(store.entries().map((e) => e.hash)).toEqual(['a', 'b']);
  });

  it('laadt de volgende pagina achter de eerste', async () => {
    backend.log.mockResolvedValueOnce(page([entry('a'), entry('b')], true)).mockResolvedValueOnce(page([entry('c')]));
    await activate();

    await store.loadMore();

    expect(backend.log).toHaveBeenLastCalledWith(ROOT, expect.anything(), 2, PAGE_SIZE, expect.any(AbortSignal));
    expect(store.entries().map((e) => e.hash)).toEqual(['a', 'b', 'c']);
    expect(store.hasMore()).toBe(false);

    await store.loadMore();
    expect(backend.log).toHaveBeenCalledTimes(2);
  });

  it('begint opnieuw bij een andere zoekopdracht, en onthoudt alle branches', async () => {
    await activate();

    store.setQuery({ text: 'fix' });
    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(ROOT, { ...QUERY, text: 'fix' }, 0, PAGE_SIZE, expect.any(AbortSignal)),
    );
    expect(store.filtered()).toBe(true);

    store.setQuery({ all: false });
    expect(localStorage.getItem('history-all')).toBe('false');

    const calls = backend.log.mock.calls.length;

    store.setQuery({ all: false });
    expect(backend.log.mock.calls.length).toBe(calls);
  });

  it('laat alles staan als het begin van de log niet veranderd is', async () => {
    backend.log.mockResolvedValueOnce(page([entry('a'), entry('b')], true)).mockResolvedValueOnce(page([entry('c')]));
    await activate();
    await store.loadMore();
    const before = store.entries();

    backend.log.mockResolvedValue(page([entry('a'), entry('b')], true));
    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.log).toHaveBeenCalledTimes(3));
    await vi.waitFor(() => expect(store.loading()).toBe(false));

    expect(store.entries()).toBe(before);
  });

  it('vervangt de lijst als er nieuwe commits zijn of refs verschoven', async () => {
    backend.log.mockResolvedValue(page([entry('a')]));
    await activate();

    backend.log.mockResolvedValue(page([entry('n', { refs: [{ name: 'main', kind: RefKind.RefBranch, current: true }] }), entry('a')]));
    backend.emitRepositoryChanged(ROOT);

    await vi.waitFor(() => expect(store.entries().map((e) => e.hash)).toEqual(['n', 'a']));
  });

  it('kiest een commit, laadt de details en toont het eerste bestand', async () => {
    backend.commitDetails.mockResolvedValue(details('a', [{ path: 'src/x.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null }]));
    await activate();

    await store.select('a');

    expect(store.details()?.hash).toBe('a');
    expect(store.selectedFile()?.path).toBe('src/x.ts');
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledWith(ROOT, 'a', 'src/x.ts', '', false));
  });

  it('haalt de diff van het gekozen bestand opnieuw op als witruimte negeren aan gaat', async () => {
    backend.commitDetails.mockResolvedValue(details('a', [{ path: 'src/x.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null }]));
    await activate();
    await store.select('a');
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledTimes(1));

    TestBed.inject(DiffPreferences).toggleWhitespace();
    TestBed.tick();

    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenLastCalledWith(ROOT, 'a', 'src/x.ts', '', true));
    expect(backend.commitDiff).toHaveBeenCalledTimes(2);
  });

  it('bewaart de fout als de log niet geladen kan worden', async () => {
    backend.log.mockRejectedValue(new AppError('git_failed', 'kapot'));

    await activate();

    expect(store.error()?.code).toBe('git_failed');
  });
});
