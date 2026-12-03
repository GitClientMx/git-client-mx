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

  it('laat bij twee vragen na elkaar alleen het antwoord op de laatste tellen', async () => {

    const loader = new DiffLoader();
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
    const loader = new DiffLoader((next) => seen.push(next));

    await loader.load(() => Promise.resolve(loaded(NEW)));
    await loader.load(() => Promise.reject(new AppError('unknown', 'nee')));

    expect(loader.diff()).toBeNull();
    expect(loader.error()?.code).toBe('unknown');
    expect(seen).toEqual([NEW, null]);

    loader.clear();
    expect(loader.error()).toBeNull();
  });
});
