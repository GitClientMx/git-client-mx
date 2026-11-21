import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { CleanupBranch, CleanupPlan } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BranchesPage } from './branches-page';
import { cleanupReason } from './cleanup-dialog';

const ROOT = REPOSITORY.root;

function candidate(name: string, overrides: Partial<CleanupBranch> = {}): CleanupBranch {

  return {
    name,
    commit: 'c'.repeat(40),
    subject: `Work on ${name}`,
    commitTime: new Date('2026-10-01T10:00:00Z'),
    upstream: '',
    reasons: ['merged'],
    unique: 0,
    safe: true,
    sameFiles: false,
    ...overrides,
  };
}

const PLAN: CleanupPlan = {
  base: 'main',
  inWorktrees: 1,
  branches: [
    candidate('old-feature'),
    candidate('gone-but-safe', { reasons: ['merged', 'gone'], upstream: 'origin/gone-but-safe' }),
    candidate('lost-work', { reasons: ['gone'], upstream: 'origin/lost-work', unique: 3, safe: false }),
  ],
};

describe('Branches opruimen', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.branches.mockResolvedValue(branchList());
    backend.cleanupPlan.mockResolvedValue(PLAN);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(BranchesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.row')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));
  }

  function dialog(): HTMLElement {

    return document.querySelector<HTMLElement>('.cdk-dialog-container') as HTMLElement;
  }

  async function open(root: HTMLElement): Promise<void> {

    button(root, 'Clean up')?.click();
    await vi.waitFor(() => expect(dialog()?.querySelectorAll('.cleanup__row').length).toBe(3));
  }

  it('zegt in gewone woorden waarom een branch erin staat', () => {
    expect(cleanupReason(candidate('a'))).toBe('merged');
    expect(cleanupReason(candidate('b', { reasons: ['gone'] }))).toBe('its remote branch is gone');
    expect(cleanupReason(candidate('c', { reasons: ['merged', 'gone'] }))).toBe('merged, and its remote branch is gone');
  });

  it('noemt een branch met dezelfde wijziging onder een andere hash, en zegt bij een squash dat er geen exacte gelijke is', async () => {
    expect(cleanupReason(candidate('d', { reasons: ['same-change'], unique: 2 }), 'main')).toBe('already in main (same change)');
    expect(cleanupReason(candidate('e', { reasons: ['same-change', 'gone'] }), 'main')).toBe('already in main (same change), and its remote branch is gone');

    backend.cleanupPlan.mockResolvedValue({
      base: 'main',
      inWorktrees: 0,
      branches: [
        candidate('rebased', { reasons: ['same-change'], unique: 2 }),
        candidate('squashed', { reasons: ['gone'], unique: 2, safe: false, sameFiles: true }),
        candidate('plain', { reasons: ['gone'], unique: 1, safe: false }),
      ],
    });

    const root = await render();

    await open(root);

    const rows = Array.from(dialog().querySelectorAll('.cleanup__row'));
    const boxes = Array.from(dialog().querySelectorAll<HTMLInputElement>('.cleanup__row input'));

    expect(boxes.map((box) => box.checked)).toEqual([true, false, false]);
    expect(rows[0].textContent).toContain('already in main (same change)');
    expect(rows[0].querySelector('.cleanup__check')).not.toBeNull();
    expect(rows[1].textContent).toContain('No exact match; same files changed in main');
    expect(rows[1].querySelector('.cleanup__check')).toBeNull();
    expect(rows[2].textContent).not.toContain('No exact match');
  });

  it('vinkt vooraf alleen aan wat veilig is, en waarschuwt bij commits die nergens anders staan', async () => {
    const root = await render();

    await open(root);

    const boxes = Array.from(dialog().querySelectorAll<HTMLInputElement>('.cleanup__row input'));

    expect(boxes.map((box) => box.checked)).toEqual([true, true, false]);
    expect(dialog().querySelectorAll('.cleanup__row')[2].textContent).toContain('3 commits only on this branch');
    expect(dialog().textContent).toContain('1 more branch could go, but they are checked out in a worktree');
    expect(button(dialog(), 'Delete 2 branches')).toBeDefined();
  });

  it('haalt de gekozen branches weg en zegt wat er gebeurde', async () => {
    backend.deleteBranches.mockResolvedValue({ deleted: ['old-feature', 'lost-work'], failed: [{ name: 'gone-but-safe', error: 'checked out' }] });
    const root = await render();

    await open(root);
    // Ook de onveilige kiezen, en de tweede laten staan.
    const boxes = Array.from(dialog().querySelectorAll<HTMLInputElement>('.cleanup__row input'));

    boxes[1].click();
    boxes[2].click();
    await vi.waitFor(() => expect(button(dialog(), 'Delete 2 branches')).toBeDefined());
    button(dialog(), 'Delete 2 branches')?.click();

    await vi.waitFor(() => expect(backend.deleteBranches).toHaveBeenCalledWith(ROOT, ['old-feature', 'lost-work']));
    await vi.waitFor(() => expect(root.querySelector('.release-status')?.textContent).toContain('Deleted 2 branches'));
    expect(root.querySelector('.release-status')?.textContent).toContain('Could not delete gone-but-safe');
  });

  it('doet niets bij annuleren', async () => {
    const root = await render();

    await open(root);
    button(dialog(), 'Cancel')?.click();

    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')).toBeNull());
    expect(backend.deleteBranches).not.toHaveBeenCalled();
  });

  it('toont waarom het plan niet kwam', async () => {
    backend.cleanupPlan.mockRejectedValue(new AppError('git_failed', 'boom'));
    const root = await render();

    button(root, 'Clean up')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    expect(document.querySelector('.cdk-dialog-container')).toBeNull();
  });
});
