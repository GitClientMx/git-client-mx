import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { fromMenu } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

describe('Agent-ketens in de cockpit', () => {
  let backend: FakeBackend;

  const a = agentWorktree('a');
  const pending = agentWorktree('b', { parent: 'agent/a', parentName: 'a', parentPending: true });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), a, pending]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));
  }

  async function select(root: HTMLElement, chosen: { path: string; name: string }): Promise<void> {

    // De pagina kiest zelf de eerste agent zodra de lijst er is; blijf kiezen tot de details de onze tonen.
    await vi.waitFor(() => {
      TestBed.inject(WorktreeStore).select(chosen.path);
      expect(root.querySelector('app-worktree-details .head__title')?.textContent).toContain(chosen.name);
    });
  }

  it('toont dat een agent voortbouwt op een ander, en houdt Merge tegen zolang die er niet in zit', async () => {
    const root = await render();

    await select(root, pending);

    expect(root.querySelector('app-worktree-details')?.textContent).toContain('On top of a');
    expect(root.querySelector('app-worktree-details')?.textContent).toContain('Merge that one first');
    expect(button(root, 'Merge into')?.disabled).toBe(true);
    expect(button(root, 'Merge into')?.title).toContain('Builds on a');
    expect((await fromMenu(root, 'More actions', 'Add to merge queue')).disabled).toBe(true);
  });

  it('laat Merge toe als de ouder erin zit', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), a, { ...pending, parentPending: false }]));
    const root = await render();

    await select(root, pending);

    expect(root.querySelector('app-worktree-details')?.textContent).toContain('already merged');
    expect(button(root, 'Merge into')?.disabled).toBe(false);
  });

  it('begint een nieuwe agent op de branch van de gekozen agent', async () => {
    backend.createAgents.mockResolvedValue([]);
    const root = await render();

    await select(root, a);
    (await fromMenu(root, 'More actions', 'New agent on top…')).click();

    await vi.waitFor(() => expect(document.querySelector('.new-agent')?.textContent).toContain('from agent/a'));

    const name = document.querySelector<HTMLInputElement>('.new-agent input.field__input') as HTMLInputElement;

    name.value = 'followup';
    name.dispatchEvent(new Event('input'));
    const start = document.querySelector<HTMLSelectElement>('.new-agent select') as HTMLSelectElement;

    start.value = 'none';
    start.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('.new-agent button[type="submit"]')?.disabled).toBe(false));
    document.querySelector<HTMLButtonElement>('.new-agent button[type="submit"]')?.click();

    await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'followup', base: 'agent/a', attempts: 1, task: '', label: '' }));
  });
});
