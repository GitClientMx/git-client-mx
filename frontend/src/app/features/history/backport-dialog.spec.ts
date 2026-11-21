import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { BackportStatus } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askBackport, backportSlug, describeBackport } from './backport-dialog';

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

  const base = { target: 'release/1.4', branch: '', picked: [], skipped: [], failedCommit: HASH, files: ['a.txt', 'b.txt'] };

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
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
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
});
