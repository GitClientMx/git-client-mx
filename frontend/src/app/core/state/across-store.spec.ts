import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { acrossRepository, createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { folderName } from '../../shared/paths';
import { AcrossStore } from './across-store';
import { allowHeavySpec } from '../../testing/heavy-spec';

const ONE = 'C:\\projects\\one';
const TWO = 'C:\\projects\\two';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('AcrossStore', () => {
  let backend: FakeBackend;
  let store: AcrossStore;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.acrossMembers.mockResolvedValue([ONE, TWO]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(AcrossStore);
  });

  it('vraagt niets voordat de pagina opent', () => {
    expect(backend.acrossMembers).not.toHaveBeenCalled();
    expect(backend.acrossRepository).not.toHaveBeenCalled();
    expect(store.loaded()).toBe(false);
  });

  it('zet elke repository meteen als rij neer en vult hem als het antwoord komt', async () => {
    let answer: (value: ReturnType<typeof acrossRepository>) => void = () => undefined;

    backend.acrossRepository.mockImplementation((_group, path) => (path === ONE ? new Promise((resolve) => (answer = resolve)) : Promise.resolve(acrossRepository(path))));

    const loading = store.show('Work');

    await vi.waitFor(() => expect(store.rows().map((row) => row.name)).toEqual(['one', 'two']));
    await vi.waitFor(() => expect(store.rows()[1].loading).toBe(false));

    expect(store.loading()).toBe(true);
    expect(store.rows()[0].loading).toBe(true);

    answer(acrossRepository(ONE));
    await loading;

    expect(store.loading()).toBe(false);
    expect(store.rows()[0].repository?.path).toBe(ONE);
    expect(backend.acrossMembers).toHaveBeenCalledWith('Work');
    expect(backend.acrossRepository).toHaveBeenCalledWith('Work', ONE, false);
  });

  it('slaat bij Refresh de cache van de backend over', async () => {
    await store.show('');
    await store.refresh();

    expect(backend.acrossRepository).toHaveBeenCalledTimes(4);
    expect(backend.acrossRepository).toHaveBeenLastCalledWith('', TWO, true);
  });

  it('laat de ene repository mislukken zonder de andere te raken', async () => {
    backend.acrossRepository.mockImplementation((_group, path) => (path === ONE ? Promise.reject(new AppError('git_failed', 'boom')) : Promise.resolve(acrossRepository(path))));

    await store.show('Work');

    expect(store.rows()[0].error?.detail).toBe('boom');
    expect(store.rows()[0].repository).toBeNull();
    expect(store.rows()[1].repository?.path).toBe(TWO);
  });

  it('bewaart de fout als de groep niet bestaat', async () => {
    backend.acrossMembers.mockRejectedValue(new AppError('not_found', 'no such group'));

    await store.show('Gone');

    expect(store.loaded()).toBe(true);
    expect(store.rows()).toEqual([]);
    expect(store.error()?.detail).toBe('no such group');
  });

  it('negeert het antwoord van een vorige ronde', async () => {
    let late: (value: ReturnType<typeof acrossRepository>) => void = () => undefined;

    backend.acrossMembers.mockResolvedValueOnce([ONE]);
    backend.acrossRepository.mockImplementationOnce(() => new Promise((resolve) => (late = resolve)));

    const first = store.show('Work');

    await vi.waitFor(() => expect(store.rows()).toHaveLength(1));

    backend.acrossMembers.mockResolvedValueOnce([TWO]);
    await store.show('Home');

    late(acrossRepository(ONE));
    await first;

    expect(store.rows().map((row) => row.path)).toEqual([TWO]);
  });

  it('geeft de naam van de laatste map', () => {
    expect(folderName('C:\\projects\\demo\\')).toBe('demo');
    expect(folderName('/home/sam/demo')).toBe('demo');
  });
});
