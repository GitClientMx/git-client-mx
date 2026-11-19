import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { SubmoduleState } from '../wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { submodule } from '../../testing/fake-submodules';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { SubmoduleStore } from './submodule-store';

describe('SubmoduleStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.submodules.mockResolvedValue([submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '' })]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function open(): Promise<SubmoduleStore> {

    const store = TestBed.inject(SubmoduleStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return store;
  }

  it('haalt de submodules en de LFS-toestand op bij het openen', async () => {
    const store = await open();

    await vi.waitFor(() => expect(store.list()).toHaveLength(1));
    expect(backend.submodules).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.lfsStatus).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.lfsMissing()).toBe(false);
  });

  it('ververst na een nieuwe status, zoals na een commit in de submodule', async () => {
    const store = await open();

    await vi.waitFor(() => expect(store.list()).toHaveLength(1));
    const calls = backend.submodules.mock.calls.length;

    backend.submodules.mockResolvedValue([submodule()]);
    await TestBed.inject(ChangesStore).refresh();
    TestBed.tick();

    await vi.waitFor(() => expect(store.list()[0].state).toBe(SubmoduleState.SubmoduleClean));
    expect(backend.submodules.mock.calls.length).toBeGreaterThan(calls);
  });

  it('meldt LFS zonder git-lfs, en kijkt opnieuw na installeren', async () => {
    backend.lfsStatus.mockResolvedValue({ used: true, installed: false, version: '' });

    const store = await open();

    await vi.waitFor(() => expect(store.lfsMissing()).toBe(true));

    backend.lfsStatus.mockResolvedValue({ used: true, installed: true, version: 'git-lfs/3.7.1' });
    await store.checkLfs();

    expect(store.lfsMissing()).toBe(false);
  });

  it('werkt bij als synchronisatie', async () => {
    const store = await open();

    expect(await store.update(['sub/lib'])).toBe(true);
    expect(backend.updateSubmodules).toHaveBeenCalledWith(REPOSITORY.root, ['sub/lib']);
  });

  it('houdt een mislukte lijst als fout bij', async () => {
    backend.submodules.mockRejectedValue(new AppError('git_failed', 'kapot'));

    const store = await open();

    await vi.waitFor(() => expect(store.error()?.code).toBe('git_failed'));
    expect(store.list()).toEqual([]);
  });
});
