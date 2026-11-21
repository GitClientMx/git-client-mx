import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { AppError } from '../../core/wails/app-error';
import { ChainRebasePlan } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { WorktreesPage } from './worktrees-page';

const HEAD = 'f'.repeat(40);

function plan(overrides: Partial<ChainRebasePlan> = {}): ChainRebasePlan {

  return {
    branch: 'agent/b',
    parent: 'agent/a',
    base: 'main',
    head: HEAD,
    commits: [
      { hash: 'a1'.repeat(20), subject: 'Add the form', pushed: false },
      { hash: 'b2'.repeat(20), subject: 'Test the form', pushed: false },
    ],
    blockers: [],
    ...overrides,
  };
}

describe('Rebase onto…', () => {
  let backend: FakeBackend;

  const pending = agentWorktree('b', { parent: 'agent/a', parentName: 'a', parentPending: true });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('a'), pending]));
    backend.chainRebasePlan.mockResolvedValue(plan());
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    await vi.waitFor(() => {
      TestBed.inject(WorktreeStore).select(pending.path);
      expect(root.querySelector('app-worktree-details .header__title')?.textContent).toContain('b');
    });

    return root;
  }

  function rebaseButton(root: HTMLElement): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('app-worktree-details button')].find((b) => b.textContent?.trim().startsWith('Rebase onto'));
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  function confirmButton(): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('.dialog__actions button') ?? [])].find((b) => b.textContent?.trim() === 'Rebase');
  }

  async function opened(): Promise<void> {

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(confirmButton()).toBeDefined();
    });
  }

  it('heeft de knop alleen als de ouder nog niet gemerged is', async () => {
    const root = await render();

    expect(rebaseButton(root)?.textContent).toContain('Rebase onto main…');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('a'), { ...pending, parentPending: false }]));
    await TestBed.inject(WorktreeStore).load(true);
    TestBed.inject(ApplicationRef).tick();

    await vi.waitFor(() => expect(rebaseButton(root)).toBeUndefined());
  });

  it('toont de commits die worden afgespeeld en speelt ze af', async () => {
    const root = await render();

    rebaseButton(root)?.click();
    await opened();

    const text = dialog()?.textContent ?? '';

    expect(text).toContain('Rebase onto main?');
    expect(text).toContain('agent/b was built on agent/a, which has landed in main');
    expect(text).toContain('Add the form');
    expect(text).toContain('Test the form');
    expect(text).not.toContain('force push');
    expect(confirmButton()?.disabled).toBe(false);

    confirmButton()?.click();
    await vi.waitFor(() => expect(backend.chainRebase).toHaveBeenCalledWith(REPOSITORY.root, pending.path, HEAD, false));
    await vi.waitFor(() => expect(TestBed.inject(WorktreeStore).notice()).toBe('Rebased agent/b onto main; it no longer depends on agent/a.'));
  });

  it('zet de knop uit en toont de reden bij een blocker', async () => {
    backend.chainRebasePlan.mockResolvedValue(plan({ blockers: ['The worktree has uncommitted changes.'] }));
    const root = await render();

    rebaseButton(root)?.click();
    await opened();

    expect(dialog()?.textContent).toContain('The worktree has uncommitted changes.');
    expect(confirmButton()?.disabled).toBe(true);
  });

  it('vraagt om een vinkje als een commit al gepusht is', async () => {
    backend.chainRebasePlan.mockResolvedValue(plan({ commits: [{ hash: 'a1'.repeat(20), subject: 'Add the form', pushed: true }] }));
    const root = await render();

    rebaseButton(root)?.click();
    await opened();

    expect(dialog()?.textContent).toContain('force push');
    expect(confirmButton()?.disabled).toBe(true);

    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(confirmButton()?.disabled).toBe(false));
    confirmButton()?.click();

    await vi.waitFor(() => expect(backend.chainRebase).toHaveBeenCalledWith(REPOSITORY.root, pending.path, HEAD, true));
  });

  it('meldt dat de rebase in de worktree van de agent staat bij een conflict', async () => {
    backend.chainRebase.mockRejectedValue(new AppError('conflict', ''));
    const root = await render();

    rebaseButton(root)?.click();
    await opened();
    confirmButton()?.click();

    await vi.waitFor(() => expect(TestBed.inject(WorktreeStore).notice()).toContain('still running in the worktree of b'));
    expect(TestBed.inject(WorktreeStore).notice()).toContain('open that worktree as a tab');
  });

  it('meldt een andere fout met de tekst van de foutcode', async () => {
    backend.chainRebase.mockRejectedValue(new AppError('rebase_stale', ''));
    const root = await render();

    rebaseButton(root)?.click();
    await opened();
    confirmButton()?.click();

    await vi.waitFor(() => expect(TestBed.inject(WorktreeStore).notice()).toContain('The branch has changed'));
  });

  it('opent de dialoog niet als het plan niet lukte', async () => {
    backend.chainRebasePlan.mockRejectedValue(new AppError('unsupported', 'rebase onto is not implemented yet'));
    const root = await render();

    rebaseButton(root)?.click();
    await vi.waitFor(() => expect(backend.chainRebasePlan).toHaveBeenCalled());
    await vi.waitFor(() => expect(TestBed.inject(WorktreeStore).notice()).not.toBeNull());

    expect(dialog()).toBeNull();
    expect(backend.chainRebase).not.toHaveBeenCalled();
  });
});
