import { TestBed } from '@angular/core/testing';

import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { lastErrorToast, lastSuccessText, messageOf, successToasts } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { ChangeKind, CommitFile, WorktreeInfo } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { WORKTREE_POLL_MS, WorktreeStore } from './worktree-store';

const FILES: CommitFile[] = [
  { path: 'a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null },
  { path: 'b.txt', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
];

describe('WorktreeStore', () => {
  let backend: FakeBackend;
  let store: WorktreeStore;

  async function open(): Promise<void> {

    store = TestBed.inject(WorktreeStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));
  }

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), worktree({ path: 'C:\\elders', name: 'elders', main: false, current: false }), agentWorktree('one')]));
    backend.worktreeFiles.mockResolvedValue(FILES);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => vi.useRealTimers());

  it('start een agent pas na het setupcommando, in de repository van toen, en blijft intussen bruikbaar', async () => {
    let finish: () => void = () => undefined;

    backend.waitForSetup.mockImplementation(() => new Promise((resolve) => {
      finish = resolve;
    }));
    await open();

    const one = agentWorktree('one');
    const started = store.startAgents([one], 'Fix the parser', true);

    await vi.waitFor(() => expect(backend.waitForSetup).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    expect(store.busy()).toBe(false);
    expect(backend.startTaskInApp).not.toHaveBeenCalled();

    // Intussen opent de gebruiker een andere repository.
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\other' });
    await TestBed.inject(RepositoryStore).open('C:\\other');
    finish();

    expect(await started).toHaveLength(1);
    expect(backend.startTaskInApp).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, one.path, 'Fix the parser');
  });

  it('laadt de worktrees en kiest de eerste agent, met zijn eerste bestand', async () => {
    await open();

    expect(store.worktrees()).toHaveLength(3);
    expect(store.others()).toHaveLength(2);
    expect(store.base()).toBe('main');
    expect(store.selected()?.name).toBe('one');

    const one = agentWorktree('one');

    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[0]));
    expect(backend.worktreeFiles).toHaveBeenCalledWith(REPOSITORY.root, one.path);
    expect(backend.worktreeDiff).toHaveBeenCalledWith(REPOSITORY.root, one.path, 'a.txt', '', false);
  });

  it('vergelijkt de worktree van de tab niet met zichzelf', async () => {
    await open();

    store.select(REPOSITORY.root);

    expect(store.files()).toEqual([]);
    expect(backend.worktreeFiles).toHaveBeenCalledTimes(1);
  });

  it('laadt opnieuw als een agent zijn status meldt of de repository verandert', async () => {
    await open();
    backend.worktrees.mockClear();

    backend.emitWorktreeStatus(agentWorktree('one').path);
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(1));

    backend.emitRepositoryChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(2));

    // Een andere repository: niet.
    backend.emitRepositoryChanged('C:\\anders');
    await Promise.resolve();
    expect(backend.worktrees).toHaveBeenCalledTimes(2);
  });

  it('kijkt op een vaste tijd opnieuw zolang iemand meekijkt', async () => {
    await open();
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    backend.worktrees.mockClear();

    const stop = store.watch();
    const again = store.watch();

    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalled());
    backend.worktrees.mockClear();

    vi.advanceTimersByTime(WORKTREE_POLL_MS);
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(1));

    // Pas als de laatste stopt, stopt het kijken.
    stop();
    stop();
    vi.advanceTimersByTime(WORKTREE_POLL_MS);
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(2));

    again();
    vi.advanceTimersByTime(WORKTREE_POLL_MS * 3);
    await Promise.resolve();
    expect(backend.worktrees).toHaveBeenCalledTimes(2);
  });

  it('laadt de bestanden opnieuw als de branch van de gekozen agent verschuift, en houdt het bestand', async () => {
    await open();
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[0]));
    store.selectFile(FILES[1]);
    backend.worktreeFiles.mockClear();

    // Dezelfde commit: niets opnieuw.
    await store.load();
    expect(backend.worktreeFiles).not.toHaveBeenCalled();

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { head: 'd'.repeat(40), ahead: 2 })]));
    await store.load();

    await vi.waitFor(() => expect(backend.worktreeFiles).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[1]));
  });

  it('laadt de bestanden opnieuw als de basis verschuift, zoals na een merge van de agent', async () => {
    await open();
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[0]));
    backend.worktreeFiles.mockClear();

    // De agent staat nog op dezelfde commit, maar main kreeg hem binnen: er blijft niets over.
    backend.worktreeFiles.mockResolvedValue([]);
    backend.worktrees.mockResolvedValue({ ...worktreeList([worktree(), agentWorktree('one')]), baseCommit: 'e'.repeat(40) });
    await store.load();

    await vi.waitFor(() => expect(backend.worktreeFiles).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(store.files()).toEqual([]));
    expect(store.selectedFile()).toBeNull();
  });

  it('opent eerst een ongecommit bestand, en volgt het als de agent verder schrijft of commit', async () => {
    const path = agentWorktree('one').path;
    const at = (changed: number, minute: number, head = 'c'): WorktreeInfo =>
      agentWorktree('one', { changed, head: head.repeat(40), lastActivity: new Date(`2026-11-18T09:0${minute}:00Z`) });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), at(1, 1)]));
    backend.worktreeUncommitted.mockResolvedValue([FILES[1]]);
    await open();
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[1]));
    expect(store.selectedScope()).toBe('uncommitted');
    expect(backend.worktreeUncommittedDiff).toHaveBeenCalledExactlyOnceWith(REPOSITORY.root, path, FILES[1].path, FILES[1].origPath, false);

    // De agent schrijft verder: alleen het ongecommitte werk komt opnieuw, met de diff.
    backend.worktreeFiles.mockClear();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), at(1, 2)]));
    await store.load();
    await vi.waitFor(() => expect(backend.worktreeUncommittedDiff).toHaveBeenCalledTimes(2));
    expect(backend.worktreeFiles).not.toHaveBeenCalled();

    // Hij commit: hetzelfde bestand staat nu open uit de commits.
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), at(0, 3, 'd')]));
    await store.load();
    await vi.waitFor(() => expect(store.selectedScope()).toBe('committed'));
    expect(store.selectedFile()).toEqual(FILES[1]);
  });

  it('laat een gesloten bestand dicht, en opent voor een review alleen gecommit werk', async () => {
    const one = agentWorktree('one', { changed: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.worktreeUncommitted.mockResolvedValue([FILES[1]]);
    await open();
    await vi.waitFor(() => expect(store.selectedFile()).not.toBeNull());

    store.closeFile();
    backend.worktreeUncommitted.mockClear();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), { ...one, changed: 2 }]));
    await store.load();
    await vi.waitFor(() => expect(backend.worktreeUncommitted).toHaveBeenCalled());
    await Promise.resolve();
    expect(store.selectedFile()).toBeNull();

    store.select(one.path, null, true);
    await vi.waitFor(() => expect(store.selectedFile()).toEqual(FILES[0]));
    expect(store.selectedScope()).toBe('committed');
  });

  it('meldt not_merged als de worktree weg is maar de branch nog commits heeft', async () => {
    await open();
    backend.removeWorktree.mockRejectedValueOnce(new AppError('not_merged', ''));

    expect(await store.remove(agentWorktree('one'), true, false)).toBe('not_merged');
    expect(lastErrorToast()).toBeUndefined();

    expect(await store.deleteBranch('agent/one')).toBe(true);
    expect(backend.deleteBranch).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', true);
    // Het undo-aanbod meldt de verwijderde branch, met Undo; geen tweede melding.
    expect(successToasts()).toEqual([]);
  });

  it('meldt het weghalen alleen zelf als de branch blijft; anders doet het undo-aanbod dat', async () => {
    await open();

    expect(await store.remove(agentWorktree('one'), false, false)).toBe('ok');
    expect(lastSuccessText()).toContain('Removed one.');

    expect(await store.remove(agentWorktree('two'), true, false)).toBe('ok');
    expect(successToasts()).toHaveLength(1);
  });

  it('toont een fout van een actie, en laadt daarna opnieuw', async () => {
    await open();
    backend.worktrees.mockClear();
    backend.createWorktree.mockRejectedValueOnce(new AppError('invalid_worktree_name', ''));

    expect(await store.create('a b')).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('invalid_worktree_name'));
    expect(backend.worktrees).toHaveBeenCalledTimes(1);
  });

  it('kiest een andere worktree als de gekozen weg is', async () => {
    await open();

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), worktree({ path: 'C:\\elders', name: 'elders', main: false, current: false })]));
    await store.load();

    expect(store.selected()?.name).toBe('elders');
  });
});
