import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { RoutineInfo, RoutineList } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { WorktreeStore } from '../../core/state/worktree-store';
import { RoutinePlanner } from './routine-planner';
import { routineStatus } from './routines-text';
import { openBoard } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

function routine(overrides: Partial<RoutineInfo> = {}): RoutineInfo {

  return {
    id: 'tests',
    title: 'Fix newly failing tests',
    task: 'Run the tests and fix regressions',
    builtin: true,
    paused: false,
    pausedReason: '',
    openBranch: '',
    openState: '',
    lastRun: null,
    lastResult: '',
    schedule: '',
    due: false,
    rejected: 0,
    canRun: true,
    whyNot: '',
    ...overrides,
  };
}

function list(routines: RoutineInfo[], open = 0): RoutineList {

  return { routines, maxOpen: 3, open };
}

describe('Routines op de worktrees-pagina', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.routines.mockResolvedValue(list([routine()]));
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await openBoard(root, 'Routines');
    await vi.waitFor(() => expect(root.querySelector('.routine')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('toont de ingebouwde routine met Run now, en zegt dat er niets vanzelf landt', async () => {
    const root = await render();

    expect(root.querySelector('.routine__title')?.textContent).toContain('Fix newly failing tests');
    expect(root.querySelector('.routines__hint')?.textContent).toContain('0 of 3 open routine branches; nothing is merged without you');
    expect(button(root, 'Run now')?.disabled).toBe(false);
  });

  it('Run now maakt de worktree en start Claude Code erin met de opdracht', async () => {
    const created = agentWorktree('routine-tests-1', { branch: 'agent/routine-tests-1' });
    backend.runRoutine.mockResolvedValue({ paths: [created.path], name: 'routine-tests-1', task: 'Run the tests and fix regressions\n\nYou only propose.' });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), created]));
    const root = await render();

    button(root, 'Run now')?.click();

    await vi.waitFor(() => expect(backend.runRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledWith(REPOSITORY.root, created.path, expect.stringContaining('You only propose.')));
  });

  it('zet Run now uit en zegt waarom als de vorige branch nog open staat', async () => {
    const open = routine({ canRun: false, whyNot: 'its previous branch is still open: agent/routine-tests-1', openBranch: 'agent/routine-tests-1', openState: 'proposed' });

    backend.routines.mockResolvedValue(list([open], 1));
    const root = await render();

    expect(button(root, 'Run now')?.disabled).toBe(true);
    expect(root.querySelector('.routine__reason')?.textContent).toContain('previous branch is still open');
    expect(root.querySelector('.routine__status')?.textContent).toContain('proposal waiting: agent/routine-tests-1');
  });

  it('toont een gepauzeerde routine met de reden en hervat hem', async () => {
    backend.routines.mockResolvedValue(list([routine({ paused: true, pausedReason: 'Its last 3 branches were all rejected. Change the task, then resume it.', canRun: false })]));
    const root = await render();

    expect(root.querySelector('.routine__reason')?.textContent).toContain('Paused: Its last 3 branches were all rejected');
    expect(button(root, 'Run now')?.disabled).toBe(true);

    button(root, 'Resume')?.click();

    await vi.waitFor(() => expect(backend.resumeRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
  });

  it('toont de reden als Run now wordt geweigerd', async () => {
    backend.runRoutine.mockRejectedValue(new AppError('routine_blocked', 'paused: You paused it.'));
    const root = await render();

    button(root, 'Run now')?.click();

    await vi.waitFor(() => expect(root.textContent).toContain('This routine cannot start right now.'));
  });

  it('schrapt een eigen routine na een vraag, maar de ingebouwde niet', async () => {
    backend.routines.mockResolvedValue(list([routine(), routine({ id: 'r1', title: 'Update deps', builtin: false })]));
    const root = await render();
    const rows = root.querySelectorAll<HTMLElement>('.routine');

    expect(rows.length).toBe(2);
    expect(button(rows[0], 'Remove')).toBeUndefined();

    button(rows[1], 'Remove')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm')).not.toBeNull());
    const confirmButton = (): HTMLButtonElement | undefined => [...document.querySelectorAll<HTMLButtonElement>('.confirm button')].find((b) => b.textContent?.trim() === 'Remove');

    await vi.waitFor(() => expect(confirmButton() !== undefined).toBe(true));
    confirmButton()?.click();

    await vi.waitFor(() => expect(backend.removeRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'r1'));
  });

  it('voegt een routine toe met een ritme', async () => {
    const root = await render();

    button(root, 'Add routine…')?.click();
    await vi.waitFor(() => expect(document.querySelector('form.routine-dialog')).not.toBeNull());

    const dialog = document.querySelector<HTMLElement>('form.routine-dialog')!;
    const title = dialog.querySelector<HTMLInputElement>('input')!;
    const task = dialog.querySelector<HTMLTextAreaElement>('textarea')!;
    const when = dialog.querySelector<HTMLSelectElement>('select')!;

    title.value = 'Update deps';
    title.dispatchEvent(new Event('input'));
    task.value = 'Update one dependency';
    task.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(when.options.length).toBe(3));
    when.selectedIndex = 1;
    when.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(dialog.querySelector('input[type="time"]')).not.toBeNull());
    const time = dialog.querySelector<HTMLInputElement>('input[type="time"]')!;

    time.value = '06:30';
    time.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(dialog, 'Save')?.disabled).toBe(false));
    button(dialog, 'Save')?.click();

    await vi.waitFor(() => expect(backend.addRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'Update deps', 'Update one dependency', 'daily@06:30'));
  });

  it('stelt het maximum aan open branches in', async () => {
    const root = await render();
    const select = root.querySelector<HTMLSelectElement>('.routines__limit select');

    expect(select?.value).toBe('3');

    select!.value = '5';
    select!.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.setRoutineLimit).toHaveBeenCalledWith(REPOSITORY.root, 5));
  });
});

describe('RoutinePlanner', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  it('start een routine die aan de beurt is, één keer', async () => {
    const created = agentWorktree('routine-tests-1', { branch: 'agent/routine-tests-1' });

    backend.routines.mockResolvedValue(list([routine({ schedule: 'daily', due: true })]));
    backend.runRoutine.mockResolvedValue({ paths: [created.path], name: 'routine-tests-1', task: 'Do it' });
    TestBed.inject(RoutinePlanner);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    await vi.waitFor(() => expect(backend.runRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
    expect(backend.runRoutine).toHaveBeenCalledTimes(1);
    expect(TestBed.inject(WorktreeStore).notice()).toContain('Started the routine "Fix newly failing tests" (daily)');
  });

  it('start niets als geen routine aan de beurt is', async () => {
    backend.routines.mockResolvedValue(list([routine({ schedule: 'daily', due: false })]));
    TestBed.inject(RoutinePlanner);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.routines).toHaveBeenCalled());

    expect(backend.runRoutine).not.toHaveBeenCalled();
  });
});

describe('routineStatus', () => {
  it('noemt de laatste run, de open branch en de afwijzingen', () => {
    expect(routineStatus(routine())).toBe('never ran');
    expect(routineStatus(routine({ rejected: 2, openBranch: 'agent/x', openState: 'waiting', lastRun: new Date('2026-11-21T03:00:00Z') }))).toContain(
      'branch agent/x has no proposal yet · 2 rejections in a row',
    );
  });

  it('noemt het ritme', () => {
    expect(routineStatus(routine({ schedule: 'daily' }))).toBe('runs every day · never ran');
    expect(routineStatus(routine({ schedule: 'daily@06:30' }))).toBe('runs every day at 06:30 · never ran');
    expect(routineStatus(routine({ schedule: 'after_merge' }))).toBe('runs after every merge · never ran');
  });

  it('zegt dat de laatste run niets vond, en dat de routine weer kan', () => {
    const found = routine({ lastRun: new Date('2026-11-21T03:00:00Z'), lastResult: 'nothing' });

    expect(routineStatus(found)).toContain('last run: nothing found');
    expect(routineStatus(found)).not.toContain('branch');
    expect(routineStatus(routine({ lastRun: new Date('2026-11-21T03:00:00Z'), lastResult: 'proposed' }))).not.toContain('nothing found');
  });
});
