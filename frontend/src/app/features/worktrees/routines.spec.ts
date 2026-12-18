import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { RoutineStore } from '../../core/state/routine-store';
import { AppError } from '../../core/wails/app-error';
import { RemovedRoutine, RoutineInfo, RoutineList, ScheduleRecord } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { RoutinePlanner } from './routine-planner';
import { removedText, routineLastRun, routineRhythm, routineStand, routineStatus, standText, whyNotRemove } from './routines-text';
import { openBoard } from '../../testing/worktrees-page';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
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
    newDefault: '',
    ...overrides,
  };
}

function list(routines: RoutineInfo[], open = 0, removed: RemovedRoutine[] = []): RoutineList {

  return { routines, maxOpen: 3, open, removed };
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

  it('zegt dat een routine draait en zet Run now uit zolang zijn branch nog geen voorstel heeft', async () => {
    const running = routine({ canRun: false, whyNot: 'its previous branch is still open: agent/routine-tests-1', openBranch: 'agent/routine-tests-1', openState: 'waiting' });

    backend.routines.mockResolvedValue(list([running], 1));
    const root = await render();

    expect(button(root, 'Run now')?.disabled).toBe(true);
    expect(root.querySelector('.routine__stand-text')?.textContent).toBe('running');
    expect(root.querySelector('.routine__branch')?.textContent).toBe('agent/routine-tests-1');
  });

  it('toont een voorstel met de branch en Review in the queue in plaats van Run now', async () => {
    const proposed = routine({ canRun: false, whyNot: 'its previous branch is still open: agent/routine-tests-1', openBranch: 'agent/routine-tests-1', openState: 'proposed' });

    backend.routines.mockResolvedValue(list([proposed], 1));
    const root = await render();

    expect(root.querySelector('.routine__stand-text')?.textContent).toBe('proposal waiting');
    expect(root.querySelector('.routine__branch')?.textContent).toBe('agent/routine-tests-1');
    expect(button(root, 'Run now')).toBeUndefined();
    expect(root.querySelector('.routine__reason')).toBeNull();

    button(root, 'Review in the queue')?.click();

    await vi.waitFor(() => expect(root.querySelector('.routine')).toBeNull());
  });

  it('zegt waarom een routine niet kan starten als het maximum bereikt is', async () => {
    backend.routines.mockResolvedValue(list([routine({ canRun: false, whyNot: 'the repository already has 3 open routine branches (the limit is 3)' })], 3));
    const root = await render();

    expect(button(root, 'Run now')?.disabled).toBe(true);
    expect(root.querySelector('.routine__reason')?.textContent).toContain('already has 3 open routine branches');
    expect(root.querySelector('.routine__stand-text')?.textContent).toBe('idle');
  });

  it('toont een gepauzeerde routine met de reden en hervat hem', async () => {
    backend.routines.mockResolvedValue(list([routine({ paused: true, pausedReason: 'Its last 3 branches were all rejected. Change the task, then resume it.', canRun: false })]));
    const root = await render();

    expect(root.querySelector('.routine__reason')?.textContent).toContain('Paused: Its last 3 branches were all rejected');
    expect(root.querySelector('.routine__stand-text')?.textContent).toBe('paused');
    expect(root.querySelector('.routine--paused')).not.toBeNull();
    expect(button(root, 'Run now')?.disabled).toBe(true);
    const active = root.querySelector<HTMLInputElement>('.routine__active input[role="switch"]');

    expect(active?.checked).toBe(false);
    expect(root.querySelector('.routine__active-text')?.textContent).toBe('Paused');
    expect(active?.disabled).toBe(false);

    active?.click();

    await vi.waitFor(() => expect(backend.resumeRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
  });

  it('pauzeert een routine met de schakelaar Active, en zet Run now, Edit en de prullenbak in één groep', async () => {
    const root = await render();
    const group = root.querySelector<HTMLElement>('.routine__group') as HTMLElement;

    expect([...group.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? b.textContent?.trim())).toEqual([
      'Run now',
      'Edit routine',
      'Remove routine',
    ]);
    expect(root.querySelector('.routine__active-text')?.textContent).toBe('Active');

    root.querySelector<HTMLInputElement>('.routine__active input[role="switch"]')?.click();

    await vi.waitFor(() => expect(backend.pauseRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
  });

  it('zet de schakelaar Active terug als pauzeren mislukt', async () => {
    backend.pauseRoutine.mockRejectedValue(new Error('settings are read-only'));
    const root = await render();
    const active = root.querySelector<HTMLInputElement>('.routine__active input[role="switch"]') as HTMLInputElement;

    active.click();
    expect(active.checked).toBe(false);

    await vi.waitFor(() => expect(backend.pauseRoutine).toHaveBeenCalled());
    await vi.waitFor(() => expect(active.checked).toBe(true));
    expect(root.querySelector('.routine__active-text')?.textContent).toBe('Active');
  });

  it('toont de reden als Run now wordt geweigerd', async () => {
    backend.runRoutine.mockRejectedValue(new AppError('routine_blocked', 'paused: You paused it.'));
    const root = await render();

    button(root, 'Run now')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('This routine cannot start right now.'));
  });

  function trash(row: ParentNode): HTMLButtonElement {

    return row.querySelector<HTMLButtonElement>('button[aria-label="Remove routine"]')!;
  }

  async function confirmRemoval(): Promise<string> {

    await vi.waitFor(() => expect(document.querySelector('.confirm')).not.toBeNull());
    const confirmButton = (): HTMLButtonElement | undefined => [...document.querySelectorAll<HTMLButtonElement>('.confirm button')].find((b) => b.textContent?.trim() === 'Remove');

    await vi.waitFor(() => expect(confirmButton() !== undefined).toBe(true));
    const message = document.querySelector('.confirm')?.textContent ?? '';

    confirmButton()?.click();

    return message;
  }

  it('schrapt een eigen routine na een vraag', async () => {
    backend.routines.mockResolvedValue(list([routine(), routine({ id: 'r1', title: 'Update deps', builtin: false })]));
    const root = await render();
    const rows = root.querySelectorAll<HTMLElement>('.routine');

    expect(rows.length).toBe(2);

    trash(rows[1]).click();
    const message = await confirmRemoval();

    expect(message).not.toContain('add it back');
    await vi.waitFor(() => expect(backend.removeRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'r1'));
  });

  it('schrapt een ingebouwde routine na een vraag die zegt dat hij terug te zetten is', async () => {
    const root = await render();

    trash(root).click();
    const message = await confirmRemoval();

    expect(message).toContain('You can add it back later.');
    await vi.waitFor(() => expect(backend.removeRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'tests'));
  });

  async function chooseDaily(root: HTMLElement): Promise<string> {

    root.querySelector<HTMLButtonElement>('button[aria-label="Edit routine"]')?.click();
    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(document.querySelector('.routine-dialog select')).not.toBeNull();
    });

    const dialog = document.querySelector<HTMLElement>('.routine-dialog')!;
    const message = dialog.querySelector('#routine-message')?.textContent ?? '';
    const select = dialog.querySelector('select')!;

    select.value = 'daily';
    select.dispatchEvent(new Event('change'));
    await TestBed.inject(ApplicationRef).whenStable();
    button(dialog, 'Save')?.click();

    return message;
  }

  async function answerSchedule(label: string): Promise<void> {

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(button(document.querySelector('.confirm') ?? document.createElement('div'), label)).toBeDefined();
    });

    button(document.querySelector('.confirm')!, label)?.click();
  }

  const publish = routine({ id: 'publish', title: 'Publish to GitHub and Codeberg' });

  it('geeft de publiceerroutine pas een ritme na een bevestiging', async () => {
    backend.routines.mockResolvedValue(list([publish]));
    const root = await render();

    const message = await chooseDaily(root);

    expect(message).toContain('It pushes the main branch and the tags');
    await answerSchedule('Publish on a schedule');
    await vi.waitFor(() => expect(backend.setRoutineSchedule).toHaveBeenCalledWith(REPOSITORY.root, 'publish', 'daily'));
  });

  it('zet bij die bevestiging ook "Publish by itself" aan, anders start de scheduler hem niet', async () => {
    backend.routines.mockResolvedValue(list([publish]));
    const root = await render();

    const message = await chooseDaily(root);

    expect(message).toContain('It pushes the main branch and the tags');
    await vi.waitFor(() => expect(document.querySelector('.confirm')?.textContent ?? '').toContain('Publish by itself'));
    await answerSchedule('Publish on a schedule');
    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith(expect.objectContaining({ publishByItself: true })));
  });

  it('waarschuwt op de kaart als het ritme van de publiceerroutine niet vanzelf start', async () => {
    backend.routines.mockResolvedValue(list([routine({ id: 'publish', title: 'Publish to GitHub and Codeberg', schedule: 'daily@13:00' })]));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.routine__warning')?.textContent).toContain('does not start by itself'));
    expect(button(root.querySelector('.routine__warning') as HTMLElement, 'Allow it')).toBeDefined();
  });

  it('waarschuwt niet als de publiceerroutine vanzelf mag, geen ritme heeft of gepauzeerd is', async () => {
    backend.scheduleLimits.mockResolvedValue({ maxAgents: 2, dailyCap: 12, window: { start: 23, end: 6 }, nightStarts: 2, publishByItself: true });
    backend.routines.mockResolvedValue(list([routine({ id: 'publish', schedule: 'daily@13:00' })]));
    const allowed = await render();

    expect(allowed.querySelector('.routine__warning')).toBeNull();
  });

  it('laat de publiceerroutine op verzoek als je de bevestiging afbreekt', async () => {
    backend.routines.mockResolvedValue(list([publish]));
    const root = await render();

    await chooseDaily(root);
    await answerSchedule('Cancel');
    await TestBed.inject(ApplicationRef).whenStable();

    expect(backend.editRoutine).toHaveBeenCalled();
    expect(backend.setRoutineSchedule).not.toHaveBeenCalled();
  });

  it('vraagt bij een andere routine niets over een ritme', async () => {
    const root = await render();

    const message = await chooseDaily(root);

    expect(message).toContain('It can only leave a branch');
    await vi.waitFor(() => expect(backend.setRoutineSchedule).toHaveBeenCalledWith(REPOSITORY.root, 'tests', 'daily'));
    expect(document.querySelector('.confirm')).toBeNull();
  });

  it('biedt een nieuwere standaardtekst aan en bewaart die uit de dialoog', async () => {
    backend.routines.mockResolvedValue(list([routine({ id: 'release', title: 'Prepare a release', task: 'Old steps', newDefault: 'New steps' })]));
    const root = await render();

    expect(root.querySelector('.routine__update')?.textContent).toContain('newer standard text');
    button(root, 'Review the new text')?.click();
    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(document.querySelector('.routine-dialog textarea')).not.toBeNull();
    });

    const dialog = document.querySelector<HTMLElement>('.routine-dialog')!;

    expect(dialog.querySelector('textarea')?.value).toBe('New steps');
    button(dialog, 'Save')?.click();

    await vi.waitFor(() => expect(backend.markRoutineDefaultSeen).toHaveBeenCalledWith(REPOSITORY.root, 'release'));
    expect(backend.editRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'release', 'Prepare a release', 'New steps');
  });

  it('houdt de eigen tekst met Keep mine', async () => {
    backend.routines.mockResolvedValue(list([routine({ id: 'release', task: 'Old steps', newDefault: 'New steps' })]));
    const root = await render();

    button(root, 'Keep mine')?.click();

    await vi.waitFor(() => expect(backend.markRoutineDefaultSeen).toHaveBeenCalledWith(REPOSITORY.root, 'release'));
    expect(backend.editRoutine).not.toHaveBeenCalled();
  });

  it('toont geen aanbod zonder nieuwere standaardtekst', async () => {
    const root = await render();

    expect(root.querySelector('.routine__update')).toBeNull();
  });

  it('zet de prullenbak uit bij een open branch en zegt waarom', async () => {
    backend.routines.mockResolvedValue(list([routine({ canRun: false, openBranch: 'agent/routine-tests-1', openState: 'proposed' })], 1));
    const root = await render();

    expect(trash(root).disabled).toBe(true);
    expect(root.querySelector('.routine__remove')?.getAttribute('title')).toBe('Its branch agent/routine-tests-1 is still open: merge or reject it first.');
  });

  it('zegt onderaan hoeveel ingebouwde routines weg zijn en zet ze terug', async () => {
    backend.routines.mockResolvedValue(list([routine()], 0, [{ id: 'release', title: 'Prepare a release' }]));
    const root = await render();

    expect(root.querySelector('.routines__removed')?.textContent).toContain('1 built-in routine removed');

    button(root, 'Add it back')?.click();

    await vi.waitFor(() => expect(backend.restoreRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'release'));
  });

  it('noemt de routines bij naam als er meer dan één weg is', async () => {
    backend.routines.mockResolvedValue(list([routine()], 0, [{ id: 'tests', title: 'Fix newly failing tests' }, { id: 'release', title: 'Prepare a release' }]));
    const root = await render();

    expect(root.querySelector('.routines__removed')?.textContent).toContain('2 built-in routines removed');
    expect(button(root, 'Add back "Prepare a release"')).toBeDefined();
  });

  it('toont geen regel over geschrapte routines als er geen zijn', async () => {
    const root = await render();

    expect(root.querySelector('.routines__removed')).toBeNull();
  });

  it('voegt een routine toe met een ritme', async () => {
    const root = await render();

    button(root, '+ Add routine')?.click();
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

  it('stelt het maximum aan open branches in met − en +', async () => {
    const root = await render();

    expect(root.querySelector('.routines__count')?.textContent).toBe('3');

    root.querySelector<HTMLButtonElement>('button[aria-label="One more"]')?.click();
    await vi.waitFor(() => expect(backend.setRoutineLimit).toHaveBeenCalledWith(REPOSITORY.root, 4));

    root.querySelector<HTMLButtonElement>('button[aria-label="One fewer"]')?.click();
    await vi.waitFor(() => expect(backend.setRoutineLimit).toHaveBeenCalledWith(REPOSITORY.root, 2));
  });

  it('laat het maximum niet onder 1 komen', async () => {
    backend.routines.mockResolvedValue({ routines: [routine()], maxOpen: 1, open: 0, removed: [] });
    const root = await render();

    expect(root.querySelector<HTMLButtonElement>('button[aria-label="One fewer"]')?.disabled).toBe(true);
  });
});

describe('RoutinePlanner', () => {
  let backend: FakeBackend;
  let report: (record: ScheduleRecord) => void;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    report = (record) => backend.emitScheduleStarted(record);
    backend.routines.mockResolvedValue(list([routine({ schedule: 'daily' })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    TestBed.inject(RoutinePlanner);
  });

  function record(overrides: Partial<ScheduleRecord> = {}): ScheduleRecord {

    return {
      at: new Date('2026-12-14T03:00:00'),
      root: REPOSITORY.root,
      source: 'routines',
      id: 'tests',
      title: 'Fix newly failing tests',
      result: 'started',
      detail: '',
      paths: [],
      outcome: '',
      ...overrides,
    };
  }

  it('start zelf niets: de backend doet dat', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.routines).toHaveBeenCalled());

    expect(backend.runRoutine).not.toHaveBeenCalled();
  });

  it('meldt een start van de scheduler en ververst de routines', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.routines).toHaveBeenCalled());
    const loads = backend.routines.mock.calls.length;

    report(record());

    await vi.waitFor(() => expect(lastSuccessText()).toContain('Started "Fix newly failing tests" on its schedule'));
    await vi.waitFor(() => expect(backend.routines.mock.calls.length).toBeGreaterThan(loads));
  });

  it('ververst de routines als een agent zijn status meldt: een routine die niets vond staat dan niet meer op running', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.routines).toHaveBeenCalled());
    TestBed.inject(RoutineStore);
    const loads = backend.routines.mock.calls.length;

    backend.emitWorktreeStatus('C:/repo/.claude/worktrees/routine-tests-1');

    await vi.waitFor(() => expect(backend.routines.mock.calls.length).toBeGreaterThan(loads));
  });

  it('meldt een mislukte start met de reden', async () => {
    report(record({ result: 'failed', detail: 'claude was not found' }));

    await vi.waitFor(() => expect(lastErrorText()).toContain('could not start on its schedule: claude was not found'));
  });

  it('meldt de uitslag van een geplande testronde op main', async () => {
    report(record({ source: 'test-round', title: 'Test round on main', result: 'red', detail: '"task test" failed with exit code 3' }));
    await vi.waitFor(() => expect(lastErrorText()).toContain('The tests on main are red'));

    report(record({ source: 'test-round', title: 'Test round on main', result: 'not-run', detail: 'the home server cannot be reached' }));
    await vi.waitFor(() => expect(lastErrorText()).toContain('did not run: the home server cannot be reached'));

    report(record({ source: 'test-round', title: 'Test round on main', result: 'passed' }));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('test round on main passed'));
  });

  it('zegt dat een routine na te veel mislukkingen gepauzeerd is', async () => {
    report(record({ result: 'suspended', detail: 'claude was not found' }));

    await vi.waitFor(() => expect(lastErrorText()).toContain('was paused after failing to start'));
  });
});

describe('routines-text', () => {
  const now = new Date('2026-11-28T20:00:00');

  it('zegt het ritme als label', () => {
    expect(routineRhythm(routine())).toBe('only when you run it');
    expect(routineRhythm(routine({ schedule: 'daily' }))).toBe('every day');
    expect(routineRhythm(routine({ schedule: 'daily@07:00' }))).toBe('every day at 07:00');
    expect(routineRhythm(routine({ schedule: 'after_merge' }))).toBe('after every merge');
  });

  it('zegt de laatste run zoals het startscherm', () => {
    expect(routineLastRun(routine(), now)).toBe('never ran');
    expect(routineLastRun(routine({ lastRun: new Date('2026-11-28T18:58:00') }), now)).toBe('last run today 18:58');
    expect(routineLastRun(routine({ lastRun: new Date('2026-11-22T03:00:00') }), now)).toBe('last run 22 Nov');
  });

  it('noemt de afwijzingen en dat de laatste run niets vond', () => {
    expect(routineStatus(routine(), now)).toBe('never ran');
    expect(routineStatus(routine({ rejected: 2, lastRun: new Date('2026-11-28T18:58:00') }), now)).toBe('last run today 18:58 · 2 rejections in a row');
    expect(routineStatus(routine({ lastRun: new Date('2026-11-28T18:58:00'), lastResult: 'nothing' }), now)).toBe('last run today 18:58 · nothing found');
    expect(routineStatus(routine({ id: 'publish', lastRun: new Date('2026-11-28T18:58:00'), lastResult: 'nothing' }), now)).toBe('last run today 18:58');
  });

  it('kiest de stand: paused gaat voor, dan een voorstel, dan running, anders idle', () => {
    expect(routineStand(routine())).toBe('idle');
    expect(routineStand(routine({ openBranch: 'agent/x', openState: 'waiting' }))).toBe('running');
    expect(routineStand(routine({ openBranch: 'agent/x', openState: 'proposed' }))).toBe('proposal');
    expect(routineStand(routine({ paused: true, openBranch: 'agent/x', openState: 'proposed' }))).toBe('paused');
    expect(standText('proposal')).toBe('proposal waiting');
    expect(standText('idle')).toBe('idle');
  });

  it('zegt waarom schrappen niet kan, en telt de geschrapte routines', () => {
    expect(whyNotRemove(routine())).toBe('');
    expect(whyNotRemove(routine({ openBranch: 'agent/x' }))).toContain('agent/x is still open');
    expect(removedText(1)).toBe('1 built-in routine removed');
    expect(removedText(2)).toBe('2 built-in routines removed');
  });
});
