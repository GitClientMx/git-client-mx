import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { Group } from '../wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast } from '../../testing/toasts';
import { GroupStore } from './group-store';
import { RepositoryStore } from './repository-store';

const WORK: Group = {
  name: 'Work',
  folders: [
    { path: REPOSITORY.root, name: 'demo', status: 'ok' },
    { path: 'C:\\projects\\gone', name: 'gone', status: 'missing' },
    { path: 'C:\\projects\\plain', name: 'plain', status: 'not-repository' },
  ],
};

describe('GroupStore', () => {
  let backend: FakeBackend;
  let store: GroupStore;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.groups.mockResolvedValue([WORK]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(GroupStore);
  });

  it('laadt de groepen met de stand van elke map', async () => {
    await store.load();

    expect(store.loaded()).toBe(true);
    expect(store.groups()).toEqual([WORK]);
  });

  it('maakt, hernoemt en verwijdert een groep en laadt daarna opnieuw', async () => {
    await store.load();

    expect(await store.create('Home')).toBe(true);
    expect(await store.rename('Work', 'Office')).toBe(true);
    expect(await store.remove('Office')).toBe(true);

    expect(backend.createGroup).toHaveBeenCalledWith('Home');
    expect(backend.renameGroup).toHaveBeenCalledWith('Work', 'Office');
    expect(backend.deleteGroup).toHaveBeenCalledWith('Office');
    expect(backend.groups).toHaveBeenCalledTimes(4);
  });

  it('meldt de fout van de backend en zegt dat het niet gelukt is', async () => {
    backend.createGroup.mockRejectedValue(new AppError('invalid_argument', 'a group with this name exists'));

    expect(await store.create('Work')).toBe(false);
    expect(lastErrorToast()?.detail).toBe('a group with this name exists');
    expect(store.error()).toBeNull();
  });

  it('voegt een gekozen map toe, en doet niets als de gebruiker annuleert', async () => {
    backend.chooseDirectory.mockResolvedValueOnce(null);

    expect(await store.addFolder('Work')).toBe(false);
    expect(backend.addGroupFolder).not.toHaveBeenCalled();

    backend.chooseDirectory.mockResolvedValueOnce('C:\\projects\\other');

    expect(await store.addFolder('Work')).toBe(true);
    expect(backend.addGroupFolder).toHaveBeenCalledWith('Work', 'C:\\projects\\other');
  });

  it('haalt een map die niet meer bestaat alleen weg als de gebruiker dat vraagt', async () => {
    await store.load();

    expect(store.groups()[0].folders).toHaveLength(3);
    expect(backend.removeGroupFolder).not.toHaveBeenCalled();

    await store.removeFolder('Work', 'C:\\projects\\gone');

    expect(backend.removeGroupFolder).toHaveBeenCalledWith('Work', 'C:\\projects\\gone');
  });

  it('opent de mappen die een repository zijn als tabs en meldt de rest', async () => {
    await store.load();

    const result = await store.openAll('Work');

    expect(backend.openRepository).toHaveBeenCalledTimes(1);
    expect(backend.openRepository).toHaveBeenCalledWith(REPOSITORY.root);
    expect(TestBed.inject(RepositoryStore).tabs().map((tab) => tab.root)).toEqual([REPOSITORY.root]);
    expect(result.opened).toBe(1);
    expect(result.skipped.map((folder) => folder.name)).toEqual(['gone', 'plain']);
  });

  it('telt een map die niet opent bij de overgeslagen mappen', async () => {
    await store.load();
    backend.openRepository.mockRejectedValue(new AppError('not_repository', ''));

    const result = await store.openAll('Work');

    expect(result.opened).toBe(0);
    expect(result.skipped).toHaveLength(3);
  });

  it('volgt het ophalen van een groep en bewaart de samenvatting', async () => {
    await store.load();

    let finish: (value: unknown) => void = () => undefined;
    const done = new Promise((resolve) => (finish = resolve));

    backend.fetchGroup.mockReturnValue({
      result: done.then(() => ({
        group: 'Work',
        results: [{ path: REPOSITORY.root, name: 'demo', state: 'done', detail: '', offline: [] }],
        fetched: 1,
        failed: 1,
        skipped: 1,
      })),
      cancel: () => undefined,
    });

    const fetching = store.fetchGroup('Work');

    expect(store.fetching()).toBe(true);

    backend.emitGroupFetch({ group: 'Work', path: REPOSITORY.root, name: 'demo', state: 'fetching', detail: '', done: 0, total: 3 });
    backend.emitGroupFetch({ group: 'Work', path: 'C:\\projects\\gone', name: 'gone', state: 'failed', detail: 'the server did not answer', done: 1, total: 3 });

    expect(store.fetch()?.done).toBe(1);
    expect(store.fetch()?.rows['C:\\projects\\gone'].state).toBe('failed');

    finish(undefined);
    await fetching;

    expect(store.fetching()).toBe(false);
    expect(store.fetch()?.summary).toMatchObject({ fetched: 1, failed: 1, skipped: 1 });

    store.dismissFetch();

    expect(store.fetch()).toBeNull();
  });

  it('begint geen tweede ophaalronde zolang er een loopt, en negeert de voortgang van een andere groep', async () => {
    await store.load();
    backend.fetchGroup.mockReturnValue({ result: new Promise(() => undefined), cancel: () => undefined });

    void store.fetchGroup('Work');
    void store.fetchGroup('Work');
    backend.emitGroupFetch({ group: 'Home', path: 'C:\\x', name: 'x', state: 'done', detail: '', done: 1, total: 1 });

    expect(backend.fetchGroup).toHaveBeenCalledTimes(1);
    expect(store.fetch()?.rows).toEqual({});
  });

  it('breekt het ophalen af via de operatie', async () => {
    await store.load();

    const cancel = vi.fn();

    backend.fetchGroup.mockReturnValue({ ...operation({ group: 'Work', results: [], fetched: 0, failed: 0, skipped: 0 }), cancel });
    void store.fetchGroup('Work');
    store.cancelFetch();

    expect(cancel).toHaveBeenCalled();
  });
});
