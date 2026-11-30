import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { AppError } from '../../core/wails/app-error';
import { StackOutcome, StackPlan } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { fromMenu } from '../../testing/worktrees-page';
import { lastErrorToast, lastSuccessText } from '../../testing/toasts';
import { stackButtonText } from './stack-text';
import { WorktreesPage } from './worktrees-page';

function plan(overrides: Partial<StackPlan> = {}): StackPlan {

  return {
    supported: true,
    hasToken: true,
    name: 'pull request',
    where: 'codeberg.org/team/app',
    main: 'main',
    mode: 'Ordinary pull requests, each with its parent branch as its base.',
    steps: [
      { branch: 'agent/a', base: 'main', currentBase: '', action: 'create', title: 'Add the form', number: 0, url: '', note: '' },
      { branch: 'agent/b', base: 'agent/a', currentBase: '', action: 'create', title: 'Test the form', number: 0, url: '', note: '' },
    ],
    blockers: [],
    key: 'key-1',
    ...overrides,
  };
}

function outcome(overrides: Partial<StackOutcome> = {}): StackOutcome {

  return {
    name: 'pull request',
    where: 'codeberg.org/team/app',
    steps: [
      { branch: 'agent/a', action: 'create', status: 'done', number: 1, url: 'u1', base: 'main', detail: '' },
      { branch: 'agent/b', action: 'create', status: 'done', number: 2, url: 'u2', base: 'agent/a', detail: '' },
    ],
    failed: false,
    message: '',
    warnings: [],
    ...overrides,
  };
}

describe('Open stacked pull requests', () => {
  let backend: FakeBackend;

  const a = agentWorktree('a');
  const b = agentWorktree('b', { parent: 'agent/a', parentName: 'a', parentPending: true });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), a, b]));
    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'codeberg.org', hasToken: true });
    backend.stackPlan.mockResolvedValue(plan());
    backend.applyStack.mockResolvedValue(outcome());
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(chosen = b): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    await vi.waitFor(() => {
      TestBed.inject(WorktreeStore).select(chosen.path);
      expect(root.querySelector('app-worktree-details .head__title')?.textContent).toContain(chosen.name);
    });

    return root;
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  function dialogButton(label: string): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('.dialog__actions button') ?? [])].find((button) => button.textContent?.trim().startsWith(label));
  }

  async function opened(): Promise<void> {

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(dialog()).not.toBeNull();
    });
  }

  it('biedt de knop alleen aan een agent die op een andere voortbouwt', async () => {
    const root = await render(a);

    await vi.waitFor(() => expect(root.querySelector('button[aria-label="More actions"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('button[aria-label="More actions"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .menu__item')).not.toBeNull());

    expect(document.querySelector('.cdk-overlay-container')?.textContent).not.toContain('Open stacked');
  });

  it('toont welke requests waar en met welke basis worden gemaakt, en maakt ze pas na de bevestiging', async () => {
    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();

    const text = dialog()?.textContent ?? '';

    expect(backend.stackPlan).toHaveBeenCalledWith(REPOSITORY.root, b.path);
    expect(text).toContain('Open stacked pull requests?');
    expect(text).toContain('codeberg.org/team/app');
    expect(text).toContain('Push agent/a and create a pull request into main');
    expect(text).toContain('Push agent/b and create a pull request into agent/a');
    expect(text).toContain('the app removes nothing');
    expect(text).toContain('Ordinary pull requests');
    expect(backend.applyStack).not.toHaveBeenCalled();
    expect(dialogButton('Create 2 pull requests')?.disabled).toBe(false);

    dialogButton('Create 2 pull requests')?.click();
    await vi.waitFor(() => expect(backend.applyStack).toHaveBeenCalledWith(REPOSITORY.root, b.path, 'key-1'));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('The stack is open on codeberg.org/team/app.'));

    expect(dialog()?.textContent).toContain('agent/a: created #1 into main');
    expect(dialog()?.textContent).toContain('agent/b: created #2 into agent/a');

    dialogButton('Close')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Opened the stack of agent/b on codeberg.org/team/app.'));
  });

  it('toont de voortgang terwijl de stapel wordt gemaakt', async () => {
    let finish: (value: StackOutcome) => void = () => undefined;

    backend.applyStack.mockReturnValue(new Promise<StackOutcome>((resolve) => (finish = resolve)));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();
    dialogButton('Create 2 pull requests')?.click();

    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Working from the bottom up'));
    expect(dialogButton('Create 2 pull requests')?.disabled).toBe(true);
    expect(dialogButton('Cancel')?.disabled).toBe(true);

    finish(outcome());
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('The stack is open'));
  });

  it('zegt na een mislukking midden in de stapel wat er blijft staan en waarom het faalde', async () => {
    backend.applyStack.mockResolvedValue(outcome({
      steps: [
        { branch: 'agent/a', action: 'create', status: 'done', number: 1, url: 'u1', base: 'main', detail: '' },
        { branch: 'agent/b', action: 'create', status: 'failed', number: 0, url: '', base: 'agent/a', detail: 'Base does not exist' },
        { branch: 'agent/c', action: 'create', status: 'skipped', number: 0, url: '', base: 'agent/b', detail: '' },
      ],
      failed: true,
      message: 'Already on codeberg.org/team/app and still open: agent/a (#1). Stopped at agent/b. Not started: agent/c. The app removes nothing.',
    }));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();
    dialogButton('Create 2 pull requests')?.click();

    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Stopped at agent/b'));

    const text = dialog()?.textContent ?? '';

    expect(text).toContain('Already on codeberg.org/team/app and still open: agent/a (#1)');
    expect(text).toContain('agent/b: failed. Base does not exist');
    expect(text).toContain('agent/c: not started');
    expect(dialog()?.querySelector('.stack__step--failed')).not.toBeNull();
  });

  it('zet de knop uit en zegt waarom als het niet kan', async () => {
    backend.stackPlan.mockResolvedValue(plan({ hasToken: false }));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();

    expect(dialog()?.textContent).toContain('The app has no token for codeberg.org/team/app');
    expect(dialogButton('Create')?.disabled).toBe(true);
  });

  it('zegt dat er niets te doen is als elk request al goed staat', async () => {
    backend.stackPlan.mockResolvedValue(plan({
      steps: [
        { branch: 'agent/a', base: 'main', currentBase: 'main', action: 'keep', title: 'A', number: 1, url: 'u1', note: '' },
        { branch: 'agent/b', base: 'agent/a', currentBase: 'agent/a', action: 'keep', title: 'B', number: 2, url: 'u2', note: '' },
      ],
    }));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();

    expect(dialog()?.textContent).toContain('Nothing to do');
    expect(dialogButton('Change')?.disabled).toBe(true);
  });

  it('zet na het landen van de ouder de basis om en zegt dat in de bevestiging', async () => {
    backend.stackPlan.mockResolvedValue(plan({
      steps: [
        { branch: 'agent/a', base: 'main', currentBase: 'main', action: 'landed', title: 'A', number: 1, url: 'u1', note: 'Already merged.' },
        { branch: 'agent/b', base: 'main', currentBase: 'agent/a', action: 'retarget', title: 'B', number: 2, url: 'u2', note: '' },
      ],
    }));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();
    await opened();

    expect(dialog()?.textContent).toContain('#1 is already merged');
    expect(dialog()?.textContent).toContain('Change the base of #2 from agent/a to main: its parent has landed');

    dialogButton('Change 1 base')?.click();
    await vi.waitFor(() => expect(backend.applyStack).toHaveBeenCalledWith(REPOSITORY.root, b.path, 'key-1'));
  });

  it('toont de reden als het plan niet te lezen is, zonder dialoog', async () => {
    backend.stackPlan.mockRejectedValue(new AppError('forge_no_access', ''));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open stacked pull requests…')).click();

    await vi.waitFor(() => expect(lastErrorToast()).toBeDefined());
    expect(dialog()).toBeNull();
  });
});

describe('stackButtonText', () => {
  it('telt wat er gemaakt en wat er omgezet wordt', () => {
    const steps = plan().steps;

    expect(stackButtonText(plan({ steps: [steps[0]] }))).toBe('Create 1 pull request');
    expect(stackButtonText(plan({ steps: [steps[0], { ...steps[1], action: 'retarget' }] }))).toBe('Create 1 and change 1');
    expect(stackButtonText(plan({ steps: [{ ...steps[1], action: 'retarget' }] }))).toBe('Change 1 base');
  });
});
