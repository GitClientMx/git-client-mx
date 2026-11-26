import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { BackportPendingState, BackportStatus } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askBackport, backportRange, backportSlug, describeBackport } from './backport-dialog';

const HASH = 'abcdef1234567890abcdef1234567890abcdef12';

describe('backportSlug', () => {

  it('makes a short branch-safe name from the subject', () => {

    expect(backportSlug('Fix: crash on empty input!', HASH)).toBe('fix-crash-on-empty-input');
  });

  it('falls back to the short hash when nothing is left', () => {

    expect(backportSlug('???', HASH)).toBe('abcdef1');
  });

  it('keeps it short and without a trailing dash', () => {

    const slug = backportSlug('a'.repeat(29) + ' bbbbbbbb', HASH);

    expect(slug.length).toBeLessThanOrEqual(30);
    expect(slug.endsWith('-')).toBe(false);
  });
});

describe('describeBackport', () => {

  const base = { target: 'release/1.4', branch: '', picked: [], skipped: [], failedCommit: HASH, files: ['a.txt', 'b.txt'], worktree: '' };

  it('names the branch and says nothing was touched when clean', () => {

    const text = describeBackport({ ...base, status: BackportStatus.BackportClean, branch: 'backport/release/1.4/fix' });

    expect(text).toContain('backport/release/1.4/fix');
    expect(text).toContain('not touched');
  });

  it('lists the files on a conflict', () => {

    expect(describeBackport({ ...base, status: BackportStatus.BackportConflict })).toContain('a.txt, b.txt');
  });

  it('says there is nothing to do when the change is already there', () => {

    expect(describeBackport({ ...base, status: BackportStatus.BackportAlready })).toContain('already has this change');
  });
});

describe('BackportDialog', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.backportTargets.mockResolvedValue([{ name: 'release/1.4', remote: false, release: true }]);
    backend.backportCheck.mockResolvedValue({
      target: 'release/1.4',
      commits: [{ hash: HASH, subject: 'Fix crash', alreadyThere: false, refs: ['main'] }],
    });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([{ path: 'changes', children: [] }])] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function open(): Promise<void> {

    void askBackport(TestBed.inject(Dialog), { commits: [{ hash: HASH, subject: 'Fix crash' }] });

    await vi.waitFor(() => expect(document.querySelector('.dialog')).not.toBeNull());
    await TestBed.inject(ApplicationRef).whenStable();
  }

  function select(): HTMLSelectElement {

    return document.querySelector<HTMLSelectElement>('#backport-target')!;
  }

  function runButton(): HTMLButtonElement {

    return document.querySelector<HTMLButtonElement>('.button--primary')!;
  }

  async function chooseTarget(): Promise<void> {

    await vi.waitFor(() => expect(select().options.length).toBe(2));

    select().value = 'release/1.4';
    select().dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(document.querySelector('.backport__commits')).not.toBeNull());
    await TestBed.inject(ApplicationRef).whenStable();
  }

  it('cannot start before a target is chosen, and shows the new branch name', async () => {

    await open();

    expect(runButton().disabled).toBe(true);

    await chooseTarget();

    expect(runButton().disabled).toBe(false);
    expect(document.querySelector('.dialog')?.textContent).toContain('backport/release/1.4/fix-crash');
    expect(backend.backportCheck).toHaveBeenCalledWith(REPOSITORY.root, 'release/1.4', [HASH]);
  });

  it('runs the backport and reports the branch', async () => {

    backend.backportRun.mockResolvedValue({
      status: BackportStatus.BackportClean,
      target: 'release/1.4',
      branch: 'backport/release/1.4/fix-crash',
      picked: [HASH],
      skipped: [],
      failedCommit: '',
      files: [],
      worktree: '',
    });
    await open();
    await chooseTarget();

    runButton().click();

    await vi.waitFor(() => expect(document.querySelector('[role="status"]')?.textContent).toContain('backport/release/1.4/fix-crash'));
    expect(backend.backportRun).toHaveBeenCalledWith(REPOSITORY.root, { target: 'release/1.4', commits: [HASH], name: 'fix-crash' });
  });

  it('does not offer to start when the target already has every change', async () => {

    backend.backportCheck.mockResolvedValue({
      target: 'release/1.4',
      commits: [{ hash: HASH, subject: 'Fix crash', alreadyThere: true, refs: [] }],
    });
    await open();
    await chooseTarget();

    expect(runButton().disabled).toBe(true);
    expect(document.querySelector('.backport__there')?.textContent).toContain('already in release/1.4');
  });

  const WORKTREE = '/tmp/git-client-mx-trials/backport-abc123';
  const conflictItem = {
    worktree: WORKTREE,
    branch: 'backport/release/1.4/fix-crash',
    target: 'release/1.4',
    state: BackportPendingState.BackportPendingConflict,
    files: ['a.txt'],
  };

  it('passes a selected series of commits, oldest first, and says which merges were left out', async () => {

    const other = 'b'.repeat(40);

    backend.backportCheck.mockResolvedValue({ target: 'release/1.4', commits: [] });
    void askBackport(TestBed.inject(Dialog), { commits: [{ hash: HASH, subject: 'Fix crash' }, { hash: other, subject: 'Second' }], skippedMerges: 2 });
    await vi.waitFor(() => expect(document.querySelector('.dialog')).not.toBeNull());
    await TestBed.inject(ApplicationRef).whenStable();

    expect(document.querySelector('.dialog__title')?.textContent).toContain('2 commits');
    expect(document.querySelector('.backport__merges')?.textContent).toContain('2 merge commits were left out');

    await chooseTarget();

    expect(backend.backportCheck).toHaveBeenCalledWith(REPOSITORY.root, 'release/1.4', [HASH, other]);
  });

  it('keeps the worktree after a conflict and offers to resolve it in a new tab or to abort', async () => {

    backend.backportRun.mockResolvedValue({
      status: BackportStatus.BackportConflict,
      target: 'release/1.4',
      branch: conflictItem.branch,
      picked: [],
      skipped: [],
      failedCommit: HASH,
      files: ['a.txt'],
      worktree: WORKTREE,
    });
    backend.backportPending.mockResolvedValueOnce([]).mockResolvedValue([conflictItem]);
    await open();
    await chooseTarget();

    runButton().click();

    await vi.waitFor(() => expect(document.querySelector('.backport__item')).not.toBeNull());
    expect(document.querySelector('[role="status"]')?.textContent).toContain('Resolve it in a new tab');

    const labels = Array.from(document.querySelectorAll('.backport__buttons button')).map((button) => button.textContent?.trim());

    expect(labels).toEqual(['Resolve in a new tab', 'Abort this backport']);
  });

  it('opens the worktree as a repository tab when asked to resolve', async () => {

    backend.backportPending.mockResolvedValue([conflictItem]);
    backend.openRepository.mockResolvedValue({ root: WORKTREE, name: 'backport-abc123', head: REPOSITORY.head, untrustedConfig: [] });
    await open();
    await vi.waitFor(() => expect(document.querySelector('.backport__item')).not.toBeNull());

    document.querySelector<HTMLButtonElement>('.backport__buttons .button--primary')!.click();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(WORKTREE));
  });

  it('aborts a leftover backport after closing its tab, and only because the user chose it', async () => {

    backend.backportPending.mockResolvedValueOnce([conflictItem]).mockResolvedValue([]);
    backend.openRepository.mockResolvedValue({ root: WORKTREE, name: 'backport-abc123', head: REPOSITORY.head, untrustedConfig: [] });
    await TestBed.inject(RepositoryStore).open(WORKTREE);
    await TestBed.inject(RepositoryStore).activate(REPOSITORY.root);
    await open();
    await vi.waitFor(() => expect(document.querySelector('.backport__item')).not.toBeNull());

    expect(backend.backportAbort).not.toHaveBeenCalled();

    document.querySelectorAll<HTMLButtonElement>('.backport__buttons button')[1].click();

    await vi.waitFor(() => expect(backend.backportAbort).toHaveBeenCalledWith(REPOSITORY.root, WORKTREE));
    expect(backend.closeRepository).toHaveBeenCalledWith(WORKTREE);
    expect(TestBed.inject(RepositoryStore).tabs().map((tab) => tab.root)).toEqual([REPOSITORY.root]);
  });

  it('offers Finish for a leftover whose cherry-pick is done', async () => {

    backend.backportPending.mockResolvedValue([{ ...conflictItem, state: BackportPendingState.BackportPendingReady, files: [] }]);
    await open();
    await vi.waitFor(() => expect(document.querySelector('.backport__item')).not.toBeNull());

    document.querySelector<HTMLButtonElement>('.backport__buttons .button--primary')!.click();

    await vi.waitFor(() => expect(backend.backportFinish).toHaveBeenCalledWith(REPOSITORY.root, WORKTREE));
  });
});

describe('backportRange', () => {

  const entry = (hash: string, parents = 1) => ({ hash, parents: Array.from({ length: parents }, () => 'p'), subject: `s ${hash}` });
  // Nieuwste bovenaan, zoals Historie.
  const entries = [entry('e'), entry('d', 2), entry('c'), entry('b'), entry('a')];

  it('gives the commits between two selected ones, oldest first, either way round', () => {

    expect(backportRange(entries, 'b', 'e').commits.map((c) => c.hash)).toEqual(['b', 'c', 'e']);
    expect(backportRange(entries, 'e', 'b').commits.map((c) => c.hash)).toEqual(['b', 'c', 'e']);
  });

  it('leaves merges out and counts them', () => {

    expect(backportRange(entries, 'c', 'e').skippedMerges).toBe(1);
    expect(backportRange(entries, 'a', 'b').skippedMerges).toBe(0);
  });

  it('is empty for a commit that is not in the list', () => {

    expect(backportRange(entries, 'a', 'zzz').commits).toEqual([]);
  });
});
