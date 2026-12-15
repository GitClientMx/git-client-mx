import { TestBed } from '@angular/core/testing';

import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { signature } from '../../testing/fake-signing';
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

  it('ververst na een actie en bij repository:changed', async () => {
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

  it('vraagt de handtekening alleen van ondertekende tags, pas als de lijst er is', async () => {
    const release = { commit: 'b'.repeat(40), subject: 'Release', commitTime: new Date('2026-11-13T12:00:00Z'), annotated: true };

    backend.branches.mockResolvedValue({
      ...branchList(),
      tags: [
        { ...release, name: 'licht', annotated: false, signed: '' },
        { ...release, name: 'v1.0', signed: '' },
        { ...release, name: 'v1.1', signed: 'ssh' },
      ],
    });
    backend.tagSignatures.mockResolvedValue({ 'v1.1': signature() });

    store.activate();
    await vi.waitFor(() => expect(store.tagSignatures()).toEqual({ 'v1.1': signature() }));

    expect(backend.tagSignatures).toHaveBeenCalledTimes(1);
    expect(backend.tagSignatures).toHaveBeenCalledWith(ROOT, ['v1.1']);
  });

  it('vraagt niets als geen tag ondertekend is, en een fout geeft gewoon geen uitslag', async () => {
    store.activate();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));

    expect(backend.tagSignatures).not.toHaveBeenCalled();
    expect(store.tagSignatures()).toEqual({});

    backend.branches.mockResolvedValue({
      ...branchList(),
      tags: [{ name: 'v1.1', commit: 'b'.repeat(40), subject: 'Release', commitTime: new Date(), annotated: true, signed: 'ssh' }],
    });
    backend.tagSignatures.mockRejectedValue(new AppError('internal', 'kapot'));
    await store.load();
    await vi.waitFor(() => expect(backend.tagSignatures).toHaveBeenCalledTimes(1));

    expect(store.tagSignatures()).toEqual({});
    expect(store.error()).toBeNull();
  });

  it('maakt een tag met bericht en handtekening', async () => {
    const request = { name: 'v2.0', hash: 'c'.repeat(40), message: 'Release 2', sign: true };

    expect(await store.createTag(request)).toBe(true);
    expect(backend.createTag).toHaveBeenCalledWith(ROOT, request);
  });
});
