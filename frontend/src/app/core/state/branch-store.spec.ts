import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { BranchStore } from './branch-store';
import { RepositoryStore } from './repository-store';

const ROOT = REPOSITORY.root;

describe('BranchStore', () => {
  let backend: FakeBackend;
  let store: BranchStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(ROOT);
    store = TestBed.inject(BranchStore);
    TestBed.tick();
  });

  it('laadt pas na activeren, en verdeelt lokaal en remote', async () => {
    expect(backend.branches).not.toHaveBeenCalled();

    store.activate();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(store.local().map((b) => b.name)).toEqual(['main', 'feature']);
    expect(store.remote().map((b) => b.name)).toEqual(['origin/main']);
    expect(store.tags().map((t) => t.name)).toEqual(['v1.0']);
    expect(store.remotes()).toEqual(['origin']);
  });

  it('ververst na een actie en bij repo:changed', async () => {
    store.activate();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(await store.switchTo('feature')).toBe(true);
    expect(backend.switchBranch).toHaveBeenCalledWith(ROOT, 'feature');
    expect(backend.branches).toHaveBeenCalledTimes(2);

    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.branches).toHaveBeenCalledTimes(3));
  });

  it('meldt not_merged zonder het als fout te tonen', async () => {
    backend.deleteBranch.mockRejectedValueOnce(new AppError('not_merged', ''));

    expect(await store.delete('feature', false)).toBe('not_merged');
    expect(store.actionError()).toBeNull();

    expect(await store.delete('feature', true)).toBe('ok');
    expect(backend.deleteBranch).toHaveBeenLastCalledWith(ROOT, 'feature', true);
  });

  it('bewaart de fout van een mislukte actie', async () => {
    backend.createBranch.mockRejectedValueOnce(new AppError('invalid_branch_name', ''));

    expect(await store.create('a..b', '', true)).toBe(false);
    expect(store.actionError()?.code).toBe('invalid_branch_name');
  });
});
