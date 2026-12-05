import { TestBed } from '@angular/core/testing';

import { createFakeBackend, details, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { ChangeKind, LogPage } from '../wails/backend';
import { HistoryStore, PAGE_SIZE, PROGRESS_INTERVAL } from './history-store';
import { RepositoryStore } from './repository-store';

const ROOT = REPOSITORY.root;

/** Zoeken in de wijzigingen zelf (git log -S en -G): de keuze, afbreken en de treffers per bestand. */
describe('HistoryStore, zoeken in de wijzigingen', () => {
  let backend: FakeBackend;
  let store: HistoryStore;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(HistoryStore);
    await TestBed.inject(RepositoryStore).open(ROOT);
    TestBed.tick();
    store.activate();
    await vi.waitFor(() => expect(store.loading()).toBe(false));
  });

  /**
   * Laat elke volgende log hangen tot hij afgebroken wordt, zoals een trage zoekopdracht. Geeft de
   * signalen van de aanroepen, en een manier om de laatste toch te laten slagen.
   */
  function slowLog(): { signals: AbortSignal[]; finish: (result: LogPage) => void } {

    const signals: AbortSignal[] = [];
    let finish: (result: LogPage) => void = () => undefined;

    backend.log.mockImplementation(
      (_root, _query, _offset, _limit, signal) =>
        new Promise<LogPage>((resolve, reject) => {
          if (signal !== undefined) {
            signals.push(signal);
            signal.addEventListener('abort', () => reject(new AppError('cancelled', '')));
          }

          finish = resolve;
        }),
    );

    return { signals, finish: (result) => finish(result) };
  }

  it('zoekt met tekst (-S) als standaard, zonder graph', async () => {
    backend.log.mockResolvedValue({ ...page([entry('a')]), graph: false });

    store.setQuery({ content: 'alpha' });

    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ content: 'alpha', contentRegex: false }), 0, PAGE_SIZE, expect.any(AbortSignal)),
    );
    await vi.waitFor(() => expect(store.loading()).toBe(false));
    expect(store.filtered()).toBe(true);
    expect(store.graph()).toBe(false);
  });

  it('zoekt opnieuw als regex (-G), maar alleen als er een zoekterm is', async () => {
    const calls = backend.log.mock.calls.length;

    // Zonder zoekterm verandert de keuze de lijst niet.
    store.setQuery({ contentRegex: true });
    expect(store.query().contentRegex).toBe(true);
    expect(backend.log.mock.calls.length).toBe(calls);

    store.setQuery({ content: 'alpha := [0-9]' });
    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ content: 'alpha := [0-9]', contentRegex: true }), 0, PAGE_SIZE, expect.any(AbortSignal)));

    store.setQuery({ contentRegex: false });
    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ contentRegex: false }), 0, PAGE_SIZE, expect.any(AbortSignal)));
  });

  it('breekt de vorige zoekopdracht af als er een nieuwe komt', async () => {
    const log = slowLog();

    store.setQuery({ content: 'alp' });
    await vi.waitFor(() => expect(log.signals).toHaveLength(1));
    expect(store.searching()).toBe(true);
    expect(store.loadingSince()).not.toBeNull();

    store.setQuery({ content: 'alpha' });
    await vi.waitFor(() => expect(log.signals).toHaveLength(2));

    expect(log.signals[0].aborted).toBe(true);
    expect(log.signals[1].aborted).toBe(false);

    log.finish(page([entry('a')]));
    await vi.waitFor(() => expect(store.loading()).toBe(false));
    // De afgebroken zoekopdracht geeft geen foutmelding.
    expect(store.error()).toBeNull();
    expect(store.entries().map((e) => e.hash)).toEqual(['a']);
    expect(store.loadingSince()).toBeNull();
  });

  it('breekt af met cancel, en laat staan wat er al gevonden was', async () => {
    backend.log.mockResolvedValueOnce(page([entry('a'), entry('b')], true));
    store.setQuery({ content: 'alpha' });
    await vi.waitFor(() => expect(store.entries()).toHaveLength(2));
    await vi.waitFor(() => expect(store.loading()).toBe(false));

    const log = slowLog();

    void store.loadMore();
    await vi.waitFor(() => expect(log.signals).toHaveLength(1));
    expect(store.searching()).toBe(true);

    store.cancel();

    expect(log.signals[0].aborted).toBe(true);
    expect(store.loading()).toBe(false);
    expect(store.searching()).toBe(false);
    expect(store.cancelled()).toBe(true);
    // Geen volgende pagina meer: scrollen naar het einde zoekt niet vanzelf verder.
    expect(store.hasMore()).toBe(false);
    await store.loadMore();
    expect(log.signals).toHaveLength(1);

    await vi.waitFor(() => expect(store.entries().map((e) => e.hash)).toEqual(['a', 'b']));
    expect(store.error()).toBeNull();

    // Een nieuwe zoekopdracht begint weer gewoon.
    log.finish(page([]));
    store.setQuery({ content: 'beta' });
    await vi.waitFor(() => expect(store.cancelled()).toBe(false));
  });

  it('zoekt niet vanzelf opnieuw als de repository verandert, ook niet na Cancel', async () => {
    backend.log.mockResolvedValue(page([entry('a')]));
    store.setQuery({ content: 'alpha' });
    await vi.waitFor(() => expect(store.entries()).toHaveLength(1));
    await vi.waitFor(() => expect(store.loading()).toBe(false));

    const calls = backend.log.mock.calls.length;

    backend.emitRepositoryChanged(ROOT);
    await Promise.resolve();
    expect(backend.log.mock.calls.length).toBe(calls);

    // Zonder zoekopdracht in de wijzigingen ververst hij weer wel.
    store.setQuery({ content: '' });
    await vi.waitFor(() => expect(store.loading()).toBe(false));
    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.log.mock.calls.length).toBe(calls + 2));
  });

  it('toont een ongeldige regex als fout', async () => {
    backend.log.mockRejectedValue(new AppError('invalid_regex', 'Unmatched ( or \\('));

    store.setQuery({ content: 'alpha(', contentRegex: true });

    await vi.waitFor(() => expect(store.error()?.code).toBe('invalid_regex'));
    expect(store.error()?.detail).toBe('Unmatched ( or \\(');
  });

  it('kiest in een gevonden commit meteen het bestand met de treffer', async () => {
    backend.commitDetails.mockResolvedValue(
      details('a', [
        { path: 'a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null },
        { path: 'src/b.ts', origPath: '', change: ChangeKind.ChangeModified, lines: null },
      ]),
    );
    backend.contentMatches.mockResolvedValue(['src/b.ts']);
    store.setQuery({ content: 'alpha' });

    await store.select('a');

    expect(backend.contentMatches).toHaveBeenCalledWith(ROOT, 'a', 'alpha', false);
    expect(store.matches()).toEqual(['src/b.ts']);
    expect(store.selectedFile()?.path).toBe('src/b.ts');

    // Een andere zoekopdracht: de treffers van dezelfde commit opnieuw.
    backend.contentMatches.mockResolvedValue(['a.txt']);
    store.setQuery({ contentRegex: true });
    await vi.waitFor(() => expect(store.matches()).toEqual(['a.txt']));
    expect(backend.contentMatches).toHaveBeenLastCalledWith(ROOT, 'a', 'alpha', true);

    // Zonder zoekopdracht geen treffers, en geen extra aanroep.
    backend.contentMatches.mockClear();
    store.setQuery({ content: '' });
    await vi.waitFor(() => expect(store.matches()).toEqual([]));
    await store.select('a');
    expect(backend.contentMatches).not.toHaveBeenCalled();
    expect(store.selectedFile()?.path).toBe('a.txt');
  });

  it('kiest het eerste bestand als het zoeken naar treffers mislukt', async () => {
    backend.commitDetails.mockResolvedValue(details('a'));
    backend.contentMatches.mockRejectedValue(new AppError('git_failed', 'kapot'));
    store.setQuery({ content: 'alpha' });

    await store.select('a');

    expect(store.matches()).toEqual([]);
    expect(store.selectedFile()?.path).toBe('a.txt');
    expect(store.detailsError()).toBeNull();
  });

  it('vraagt tijdens het zoeken hoe ver de backend is, en stopt daarmee bij Cancel', async () => {
    slowLog();
    backend.searchProgress.mockResolvedValue({ checked: 1500, total: 20000 });

    store.setQuery({ content: 'alpha' });

    expect(store.progress()).toBeNull();
    await vi.waitFor(() => expect(store.progress()).toEqual({ checked: 1500, total: 20000 }), { timeout: 3000 });
    expect(backend.searchProgress).toHaveBeenCalledWith(ROOT);

    store.cancel();

    expect(store.progress()).toBeNull();

    const calls = backend.searchProgress.mock.calls.length;

    await new Promise((resolve) => setTimeout(resolve, PROGRESS_INTERVAL * 2));
    expect(backend.searchProgress.mock.calls.length).toBe(calls);
  });

  it('stopt met de voortgang vragen als de store wordt opgeruimd', async () => {
    slowLog();
    backend.searchProgress.mockResolvedValue({ checked: 1, total: 2 });

    store.setQuery({ content: 'alpha' });
    await vi.waitFor(() => expect(backend.searchProgress).toHaveBeenCalled());

    TestBed.resetTestingModule();

    const calls = backend.searchProgress.mock.calls.length;

    await new Promise((resolve) => setTimeout(resolve, PROGRESS_INTERVAL * 2));
    expect(backend.searchProgress.mock.calls.length).toBe(calls);
  });

  it('toont geen voortgang zolang de backend het totaal nog niet weet, en ook niet zonder zoekterm', async () => {
    backend.searchProgress.mockResolvedValue({ checked: 0, total: 0 });
    slowLog();

    store.setQuery({ content: 'alpha' });
    await new Promise((resolve) => setTimeout(resolve, PROGRESS_INTERVAL + 200));
    expect(store.progress()).toBeNull();

    backend.searchProgress.mockClear();
    backend.log.mockResolvedValue(page([entry('a')]));
    store.setQuery({ content: '', text: 'x' });
    await vi.waitFor(() => expect(store.loading()).toBe(false));
    await new Promise((resolve) => setTimeout(resolve, PROGRESS_INTERVAL + 200));
    expect(backend.searchProgress).not.toHaveBeenCalled();
  });

  it('vraagt de volgende pagina vanaf het aantal commits dat er al is', async () => {
    backend.log.mockResolvedValueOnce({ ...page([entry('a'), entry('b')], true), graph: false });
    store.setQuery({ content: 'alpha' });
    await vi.waitFor(() => expect(store.entries().length).toBe(2));

    await store.loadMore();

    expect(backend.log).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ content: 'alpha' }), 2, PAGE_SIZE, expect.any(AbortSignal));
  });
});
