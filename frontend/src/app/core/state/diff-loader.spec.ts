import { TestBed } from '@angular/core/testing';

import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { AppError } from '../wails/app-error';
import { FileDiff } from '../wails/backend';
import { DiffLoader, LoadedDiff } from './diff-loader';

/** Alleen welk object het is, telt hier. */
const OLD = {} as FileDiff;
const NEW = {} as FileDiff;

function loaded(diff: FileDiff): LoadedDiff {

  return { diff, images: null };
}

describe('DiffLoader', () => {

  beforeEach(() => {
    localStorage.clear();
  });

  function create(replacing?: (next: FileDiff | null) => void): DiffLoader {

    return TestBed.runInInjectionContext(() => new DiffLoader(replacing));
  }

  it('laat bij twee vragen na elkaar alleen het antwoord op de laatste tellen', async () => {

    const loader = create();
    let answer: (value: LoadedDiff) => void = () => undefined;
    const slow = loader.load(() => new Promise((resolve) => (answer = resolve)));

    await loader.load(() => Promise.resolve(loaded(NEW)));
    answer(loaded(OLD));
    await slow;

    expect(loader.diff()).toBe(NEW);
    expect(loader.loading()).toBe(false);
  });

  it('wist de diff bij een fout, en alles bij clear', async () => {

    const seen: (FileDiff | null)[] = [];
    const loader = create((next) => seen.push(next));

    await loader.load(() => Promise.resolve(loaded(NEW)));
    await loader.load(() => Promise.reject(new AppError('unknown', 'nee')));

    expect(loader.diff()).toBeNull();
    expect(loader.error()?.code).toBe('unknown');
    expect(seen).toEqual([NEW, null]);

    loader.clear();
    expect(loader.error()).toBeNull();
  });

  it('haalt de getoonde diff opnieuw op als witruimte negeren aan of uit gaat, en alleen dan', async () => {

    const preferences = TestBed.inject(DiffPreferences);
    const loader = create();
    const task = vi.fn((ignoreWhitespace: boolean) => Promise.resolve(loaded(ignoreWhitespace ? NEW : OLD)));

    await loader.load(task);
    TestBed.tick();

    // Het effect liep pas na load(): dat is geen andere keuze, dus niet nog eens.
    expect(task.mock.calls).toEqual([[false]]);

    preferences.toggleWhitespace();
    TestBed.tick();

    await vi.waitFor(() => expect(loader.diff()).toBe(NEW));
    expect(task.mock.calls).toEqual([[false], [true]]);
  });

  it('haalt na clear niets meer op als witruimte omgaat', async () => {

    const preferences = TestBed.inject(DiffPreferences);
    const loader = create();
    const task = vi.fn(() => Promise.resolve(loaded(NEW)));

    TestBed.tick();
    await loader.load(task);
    loader.clear();
    preferences.toggleWhitespace();
    TestBed.tick();

    expect(task).toHaveBeenCalledTimes(1);
    expect(loader.diff()).toBeNull();
  });
});
