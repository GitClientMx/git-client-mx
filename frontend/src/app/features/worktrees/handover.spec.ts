import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AppError } from '../../core/wails/app-error';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { createFakeBackend, FakeBackend, handover, handoverSummary, provideFakeBackend, REPOSITORY, worktree, worktreeList, agentWorktree } from '../../testing/fake-backend';
import { withSummary } from './handover-dialog';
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

  it('maakt een snapshot van het ongecommitte werk voordat de nieuwe agent start', async () => {
    const dialog = await openDialog();

    expect(backend.handoverSnapshot).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(button(dialog, 'Start new agent')?.disabled).toBe(false));
    (dialog.querySelectorAll('input[type="radio"]')[1] as HTMLInputElement).click();
    button(dialog, 'Start new agent')?.click();

    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalled());
    expect(backend.handoverSnapshot).toHaveBeenCalledWith(REPOSITORY.root, one.path);
    expect(backend.handoverSnapshot.mock.invocationCallOrder[0]).toBeLessThan(backend.startTaskInApp.mock.invocationCallOrder[0]);
  });

  it('start de nieuwe agent ook als de snapshot mislukt', async () => {
    backend.handoverSnapshot.mockRejectedValue(new Error('geen schijfruimte'));
    const dialog = await openDialog();

    await vi.waitFor(() => expect(button(dialog, 'Start new agent')?.disabled).toBe(false));
    (dialog.querySelectorAll('input[type="radio"]')[1] as HTMLInputElement).click();
    button(dialog, 'Start new agent')?.click();

    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalled());
  });

  it('start niet zonder bruikbare notitie', async () => {
    const dialog = await openDialog();
    const note = dialog.querySelector('.handover__note') as HTMLTextAreaElement;

    note.value = 'oneword';
    note.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(dialog.textContent).toContain('more than one word'));
    expect(button(dialog, 'Start new agent')?.disabled).toBe(true);
  });

  it('zet de samenvatting van Claude in de notitie, vóór het eerste deel', async () => {
    const dialog = await openDialog();

    button(dialog, 'Summarize with Claude')?.click();

    await vi.waitFor(() => expect((dialog.querySelector('.handover__note') as HTMLTextAreaElement).value).toContain('## Summary by Claude'));
    expect(backend.summarizeHandover).toHaveBeenCalledWith(REPOSITORY.root, one.path);
    expect(backend.previewHandoverSummary).not.toHaveBeenCalled();

    const note = (dialog.querySelector('.handover__note') as HTMLTextAreaElement).value;

    expect(note.indexOf('## Summary by Claude')).toBeLessThan(note.indexOf('## The task'));
    expect(note).toContain('Already tried:\n- A global lock.');
  });

  it('toont eerst wat naar Claude gaat als de repository om bevestiging vraagt', async () => {
    backend.confirmBeforeSending.mockResolvedValue(true);
    const dialog = await openDialog();

    button(dialog, 'Summarize with Claude')?.click();

    await vi.waitFor(() => expect(backend.previewHandoverSummary).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    // Het venster Show what is sent staat open; Cancel verstuurt niets.
    await vi.waitFor(() => expect(document.body.textContent).toContain('Cancel'));
    expect(backend.summarizeHandover).not.toHaveBeenCalled();
    expect(backend.sendHandoverSummary).not.toHaveBeenCalled();
  });

  it('laat de notitie staan en toont de fout als de samenvatting mislukt', async () => {
    backend.summarizeHandover.mockRejectedValue(new AppError('assistant_no_handover_summary', ''));
    const dialog = await openDialog();
    const before = (dialog.querySelector('.handover__note') as HTMLTextAreaElement).value;

    button(dialog, 'Summarize with Claude')?.click();

    await vi.waitFor(() => expect(dialog.querySelector('[role="alert"]')?.textContent).toContain('nothing to summarize'));
    expect((dialog.querySelector('.handover__note') as HTMLTextAreaElement).value).toBe(before);
  });
});

describe('withSummary', () => {
  const summary = handoverSummary().text;
  const note = '# Handover from a previous agent\n\nIntro.\n\nBranch: agent/one\n\n## The task\n- x\n\n## Commits so far\n- y\n\nStart by reading.';

  it('zet de samenvatting vóór het eerste deel', () => {
    const result = withSummary(note, summary);

    expect(result.indexOf(summary)).toBeGreaterThan(result.indexOf('Branch: agent/one'));
    expect(result.indexOf(summary)).toBeLessThan(result.indexOf('## The task'));
  });

  it('vervangt een eerdere samenvatting in plaats van er een bij te zetten', () => {
    const once = withSummary(note, summary);
    const twice = withSummary(once, '## Summary by Claude (check it against the code)\nDone:\n- Something else.');

    expect(twice.match(/## Summary by Claude/g)).toHaveLength(1);
    expect(twice).toContain('Something else.');
    expect(twice).not.toContain('Added the bucket.');
  });

  it('zet de samenvatting erachter als de notitie geen delen heeft', () => {
    expect(withSummary('Mijn eigen tekst', summary)).toBe(`Mijn eigen tekst\n\n${summary}`);
    expect(withSummary('', summary)).toBe(summary);
  });
});
