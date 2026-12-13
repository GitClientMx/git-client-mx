import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { fromMenu } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

describe('Een branch waarvan de inhoud al in de basis staat', () => {
  let backend: FakeBackend;

  const done = agentWorktree('a', { ahead: 2, contained: true });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), done]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await vi.waitFor(() => {
      TestBed.inject(WorktreeStore).select(done.path);
      expect(root.querySelector('app-worktree-details .head__title')?.textContent).toContain(done.name);
    });
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));
  }

  it('staat als samengevoegd in de lijst, zonder Merge en wachtrij', async () => {
    const root = await render();

    expect(root.textContent).toContain('Already in main: nothing to merge');
    expect(button(root, 'Merge into')).toBeUndefined();
    expect((await fromMenu(root, 'More actions', 'Add to merge queue')).disabled).toBe(true);
  });

  it('biedt opruimen aan, met de branch erbij', async () => {
    const root = await render();

    button(root, 'Remove worktree')?.click();

    await vi.waitFor(() => expect(document.querySelector('.remove')?.textContent).toContain('is already in main, so no files are lost'));
    expect(document.querySelector<HTMLInputElement>('.remove input[type="checkbox"]')?.checked).toBe(true);
  });
});
