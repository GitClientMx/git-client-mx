import { TestBed } from '@angular/core/testing';

import { FileSearch } from '../wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { FileSearchStore, folderOf, kindOf, splitPaths } from './file-search-store';
import { RepositoryStore } from './repository-store';

const ROOT = REPOSITORY.root;

function result(lines: { path: string; line: number }[], counts: Record<string, number> = {}): FileSearch {

  const paths = [...new Set(lines.map((line) => line.path))];

  return {
    searched: 1,
    skipped: [],
    truncated: false,
    matches: lines.map((line) => ({ repository: ROOT, name: 'demo', path: line.path, line: line.line, text: 'naald' })),
    files: paths.map((path) => ({ repository: ROOT, path, count: counts[path] ?? lines.filter((line) => line.path === path).length })),
  };
}

describe('FileSearchStore', () => {
  let backend: FakeBackend;
  let store: FileSearchStore;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(ROOT);
    store = TestBed.inject(FileSearchStore);
  });

  afterEach(() => localStorage.clear());

  it('leest In als lijst, en noemt de map bovenaan en de soort van een pad', () => {
    expect(splitPaths(' src/, , *.ts ,!*.spec.ts')).toEqual(['src/', '*.ts', '!*.spec.ts']);
    expect([folderOf('docs/a/b.md'), folderOf('README.md')]).toEqual(['docs/', 'README.md']);
    expect([kindOf('a/b.Spec.TS'), kindOf('Makefile'), kindOf('.gitignore')]).toEqual(['.ts', '', '']);
  });

  it('zoekt pas na een pauze in het typen, één keer', async () => {
    vi.useFakeTimers();

    try {
      backend.searchFiles.mockReturnValue(operation(result([{ path: 'a.ts', line: 1 }])));
      store.query.set('n');
      store.schedule();
      store.query.set('naald');
      store.schedule();
      expect(store.pending()).toBe(true);
      await vi.advanceTimersByTimeAsync(300);
      expect(backend.searchFiles).toHaveBeenCalledTimes(1);
      expect(backend.searchFiles).toHaveBeenCalledWith(ROOT, expect.objectContaining({ query: 'naald' }));
      expect(store.pending()).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('geeft geen knoppen voor één map of één soort', async () => {
    backend.searchFiles.mockReturnValue(operation(result([{ path: 'src/a.ts', line: 1 }, { path: 'src/b.ts', line: 2 }])));
    store.query.set('naald');
    await store.run();

    expect(store.folders()).toEqual([]);
    expect(store.kinds()).toEqual([]);
    expect(store.total()).toBe(2);
  });

  it('loopt met de pijltjes door de treffers, en opent een bestand waar de volgende nog verborgen is', async () => {
    backend.searchFiles.mockReturnValue(operation(result([1, 2, 3, 4].map((line) => ({ path: 'a.ts', line })).concat({ path: 'b.ts', line: 9 }))));
    store.query.set('naald');
    await store.run();

    expect(store.selected()).toEqual({ repository: ROOT, path: 'a.ts', line: 1 });
    expect(store.shownMatches().map((match) => match.line)).toEqual([1, 2, 3, 9]);

    store.step(1, true);
    store.step(1, true);
    store.step(1, true);
    expect(store.selected()?.line).toBe(4);
    expect(store.shownMatches().map((match) => match.line)).toEqual([1, 2, 3, 4, 9]);
    store.step(1);
    expect(store.selected()?.path).toBe('b.ts');
    store.step(1);
    expect(store.selected()?.path).toBe('b.ts');

    // Een nieuwe uitslag houdt dezelfde treffer gekozen als hij er nog is.
    await store.run();
    expect(store.selected()?.path).toBe('b.ts');

    // Een leeg veld wist de uitslag en de keuze.
    store.query.set('  ');
    await store.run();
    expect(store.result()).toBeNull();
    expect(store.selected()).toBeNull();
  });

  it('onthoudt zoekopdrachten zonder dubbele, de nieuwste eerst', async () => {
    backend.searchFiles.mockReturnValue(operation(result([{ path: 'a.ts', line: 1 }])));

    for (const query of ['een', 'twee', 'een']) {
      store.query.set(query);
      await store.run();
      store.remember();
    }

    store.paths.set('src/');
    store.remember();

    expect(store.recent()).toEqual([
      { query: 'een', paths: 'src/', all: false },
      { query: 'een', paths: '', all: false },
      { query: 'twee', paths: '', all: false },
    ]);
    expect(JSON.parse(localStorage.getItem('search-recent') ?? '[]')).toHaveLength(3);
  });

  it('laat een late context van een eerdere keuze liggen', async () => {
    let answer: (value: Awaited<ReturnType<FakeBackend['searchContext']>>) => void = () => undefined;

    backend.searchContext.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
    backend.searchContext.mockResolvedValueOnce({ lines: [{ line: 2, text: 'tweede' }], last: null, uncommitted: false });
    store.select({ repository: ROOT, path: 'a.ts', line: 1 });
    store.select({ repository: ROOT, path: 'a.ts', line: 2 });
    await vi.waitFor(() => expect(store.matchContext()?.lines[0].text).toBe('tweede'));

    answer({ lines: [{ line: 1, text: 'eerste' }], last: null, uncommitted: false });
    await Promise.resolve();
    expect(store.matchContext()?.lines[0].text).toBe('tweede');
  });
});
