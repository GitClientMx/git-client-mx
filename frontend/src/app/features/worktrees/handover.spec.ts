import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { createFakeBackend, FakeBackend, handover, provideFakeBackend, REPOSITORY, worktree, worktreeList, agentWorktree } from '../../testing/fake-backend';
import { WorktreesPage } from './worktrees-page';

describe('Een overdracht tussen agents', () => {
  const one = agentWorktree('one');
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.createAgents.mockResolvedValue([`${REPOSITORY.root}\\.claude\\worktrees\\one-next`]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  async function openDialog(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(TestBed.inject(WorktreeStore).worktrees()).toHaveLength(2));
    TestBed.inject(WorktreeStore).select(one.path);
    await fixture.whenStable();
    // Hand over… staat onder ⋯ in de beslissing van het dossier.
    await vi.waitFor(() => expect(root.querySelector('button[aria-label="More actions"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('button[aria-label="More actions"]')?.click();

    const item = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((b) => b.querySelector('span')?.textContent?.trim() === 'Hand over…');

      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });

    item.click();

    await vi.waitFor(() => expect(document.querySelector('.handover__note')).not.toBeNull());
    await vi.waitFor(() => expect((document.querySelector('.handover__note') as HTMLTextAreaElement).value).not.toBe(''));

    return document.querySelector('.handover') as HTMLElement;
  }

  it('toont de notitie uit de backend als tekst om aan te passen', async () => {
    const dialog = await openDialog();

    expect(backend.handoverNote).toHaveBeenCalledWith(REPOSITORY.root, one.path);
    expect((dialog.querySelector('.handover__note') as HTMLTextAreaElement).value).toBe(handover(one.path).note);
    expect(dialog.textContent).toContain('Hand over one');
  });

  it('start een nieuwe agent in een nieuwe worktree met de notitie als eerste opdracht', async () => {
    const dialog = await openDialog();
    const note = dialog.querySelector('.handover__note') as HTMLTextAreaElement;

    note.value = `${note.value}\n\nAlso mind the tests`;
    note.dispatchEvent(new Event('input'));
    (dialog.querySelectorAll('input[type="radio"]')[0] as HTMLInputElement).click();
    await vi.waitFor(() => expect(button(dialog, 'Start new agent')?.disabled).toBe(false));
    button(dialog, 'Start new agent')?.click();

    await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({
      name: 'one-next',
      base: 'agent/one',
      attempts: 1,
      task: expect.stringContaining('Also mind the tests') as string,
    })));
  });

  it('start in dezelfde worktree zonder er een te maken', async () => {
    const dialog = await openDialog();

    await vi.waitFor(() => expect(button(dialog, 'Start new agent')?.disabled).toBe(false));
    (dialog.querySelectorAll('input[type="radio"]')[1] as HTMLInputElement).click();
    button(dialog, 'Start new agent')?.click();

    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledWith(REPOSITORY.root, one.path, expect.stringContaining('# Handover from a previous agent')));
    expect(backend.createAgents).not.toHaveBeenCalled();
  });

  it('start niet zonder bruikbare notitie', async () => {
    const dialog = await openDialog();
    const note = dialog.querySelector('.handover__note') as HTMLTextAreaElement;

    note.value = 'oneword';
    note.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(dialog.textContent).toContain('more than one word'));
    expect(button(dialog, 'Start new agent')?.disabled).toBe(true);
  });
});
