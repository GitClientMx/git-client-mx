import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, stash, STASH_FILES } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { FileDiff } from '../wails/backend';
import { BranchStore } from './branch-store';
import { OperationStore } from './operation-store';
import { RepositoryStore } from './repository-store';
import { StashStore, stashTitle } from './stash-store';
import { allowHeavySpec } from '../../testing/heavy-spec';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { DiffPreferences } from '../../shared/diff/diff-preferences';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('StashStore', () => {
  let backend: FakeBackend;
  let store: StashStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.stashes.mockResolvedValue([stash(), stash({ index: 1, hash: 'd'.repeat(40), auto: true, message: '1a2b3c4 Eerste' })]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(StashStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));
  });

  it('laadt de lijst en kiest de nieuwste, met zijn eerste bestand', async () => {
    expect(store.stashes()).toHaveLength(2);
    expect(store.selected()?.hash).toBe('c'.repeat(40));

    await vi.waitFor(() => expect(store.selectedFile()).toEqual(STASH_FILES[0]));
    expect(backend.stashDiff).toHaveBeenCalledWith(REPOSITORY.root, 'c'.repeat(40), 'a.txt', '', false, false);

    store.selectFile(STASH_FILES[1]);
    expect(backend.stashDiff).toHaveBeenLastCalledWith(REPOSITORY.root, 'c'.repeat(40), 'nieuw.txt', '', true, false);
  });

  it('haalt de diff van het gekozen bestand opnieuw op als witruimte negeren aan gaat', async () => {
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(STASH_FILES[0]));
    backend.stashDiff.mockClear();

    TestBed.inject(DiffPreferences).toggleWhitespace();
    TestBed.tick();

    expect(backend.stashDiff).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, 'c'.repeat(40), 'a.txt', '', false, true);
  });

  it('laat bij twee vragen voor hetzelfde bestand het oudste antwoord niet winnen', async () => {
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(STASH_FILES[0]));

    const older = {} as FileDiff;
    const newer = {} as FileDiff;
    let answer: (diff: FileDiff) => void = () => undefined;

    backend.stashDiff.mockReturnValueOnce(new Promise((resolve) => (answer = resolve))).mockResolvedValueOnce(newer);
    store.selectFile(STASH_FILES[0]);
    store.selectFile(STASH_FILES[0]);
    await vi.waitFor(() => expect(store.diff()).toBe(newer));
    answer(older);
    await Promise.resolve();

    expect(store.diff()).toBe(newer);
  });

  it('noemt een stash naar zijn bericht, of anders naar de branch', () => {
    expect(stashTitle(stash())).toBe('Werk op main');
    expect(stashTitle(stash({ auto: true, branch: '' }))).toBe('Changes on a detached HEAD');
  });

  it('meldt conflicten bij terugzetten, en de stash blijft', async () => {
    backend.stashApply.mockRejectedValue(new AppError('conflict', ''));

    expect(await store.apply(store.stashes()[0], true)).toBe('conflict');
    expect(lastErrorText()).toContain('conflicts');
    expect(store.actionError()).toBeNull();
  });

  it('bergt op, wisselt opnieuw en zet terug als wisselen eerst niet kon', async () => {
    backend.switchBranch.mockRejectedValueOnce(new AppError('local_changes', 'would be overwritten by checkout'));
    const branches = TestBed.inject(BranchStore);

    expect(await branches.switchTo('feature')).toBe(false);
    expect(store.retry()?.label).toBe('switching to feature');

    expect(await store.retryWithStash()).toBe('done');
    expect(backend.stashPush).toHaveBeenCalledWith(REPOSITORY.root, 'Stashed before switching to feature', true);
    expect(backend.switchBranch).toHaveBeenCalledTimes(2);
    expect(backend.stashApply).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40), true);
    expect(lastSuccessText()).toContain('succeeded');
    expect(branches.actionError()).toBeNull();
    expect(store.retry()).toBeNull();
  });

  it('laat de stash klaarstaan als de merge na opbergen stopt voor conflicten', async () => {
    backend.merge.mockRejectedValueOnce(new AppError('local_changes', 'Please commit your changes or stash them'));
    backend.merge.mockRejectedValueOnce(new AppError('conflict', ''));
    const operations = TestBed.inject(OperationStore);

    expect(await operations.merge('feature', false)).toBe('failed');
    expect(await store.retryWithStash()).toBe('conflict');
    expect(backend.stashApply).not.toHaveBeenCalled();
    expect(store.pending()?.label).toBe('the merge of feature');

    expect(await store.restorePending()).toBe('done');
    expect(backend.stashApply).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40), true);
    expect(store.pending()).toBeNull();
  });

  it('zet de wijzigingen meteen terug als de actie ook na opbergen mislukt', async () => {
    backend.switchBranch.mockRejectedValueOnce(new AppError('local_changes', ''));
    backend.switchBranch.mockRejectedValueOnce(new AppError('git_failed', 'iets anders'));
    const branches = TestBed.inject(BranchStore);

    await branches.switchTo('feature');

    expect(await store.retryWithStash()).toBe('failed');
    expect(backend.stashApply).toHaveBeenCalledTimes(1);
    expect(branches.actionError()?.code).toBe('git_failed');
  });

  it('biedt niets aan bij een andere fout', async () => {
    backend.switchBranch.mockRejectedValueOnce(new AppError('git_failed', ''));

    await TestBed.inject(BranchStore).switchTo('feature');

    expect(store.retry()).toBeNull();
  });
});
