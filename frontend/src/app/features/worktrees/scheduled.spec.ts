import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { RoutineInfo, ScheduleForecast, ScheduleRecord } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, scheduleOverview } from '../../testing/fake-backend';
import { dayText, groupRuns, momentText, recordsOf, resultText, resultTone, runStatus, sourceIcon, sourceText, untilText } from './scheduled-text';
import { Scheduled } from './scheduled';

/** Vandaag om h:m, in lokale tijd; `days` schuift een dag op. */
function on(hour: number, minute: number, days = 0): Date {

  const moment = new Date();

  moment.setDate(moment.getDate() + days);
  moment.setHours(hour, minute, 0, 0);

  return moment;
}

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

function forecast(overrides: Partial<ScheduleForecast> = {}): ScheduleForecast {

  return { at: on(14, 25, 1), root: REPOSITORY.root, source: 'routines', id: 'publish', title: 'Publish to GitHub and Codeberg', ...overrides };
}

function routine(overrides: Partial<RoutineInfo> = {}): RoutineInfo {

  return {
    id: 'publish',
    title: 'Publish to GitHub and Codeberg',
    task: 'Push main and tags',
    builtin: true,
    paused: false,
    pausedReason: '',
    openBranch: '',
    openState: '',
    lastRun: null,
    lastResult: '',
    schedule: 'daily@14:25',
    due: false,
    rejected: 0,
    canRun: true,
    whyNot: '',
    newDefault: '',
    ...overrides,
  };
}

describe('Scheduled', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(Scheduled);

    await vi.waitFor(() => expect(backend.scheduleOverview).toHaveBeenCalled());
    await vi.waitFor(() => expect(backend.routines).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function texts(root: HTMLElement, selector: string): string[] {

    return Array.from(root.querySelectorAll(selector)).map((element) => element.textContent?.trim() ?? '');
  }

  it('zegt kort dat er niets loopt, niets gepland is en niets draaide', async () => {
    const root = await render();

    expect(root.querySelector('.scheduled__state')?.textContent).toContain('Idle · up to 2 at once');
    expect(root.querySelector('.next__none')?.textContent).toContain('Nothing is scheduled');
    expect(root.querySelector('.scheduled__later')).toBeNull();
    expect(root.querySelector('.scheduled__empty')?.textContent).toContain('Nothing has run on a schedule in this repository yet');
  });

  it('noemt hoeveel er loopt', async () => {
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ running: 1 }));
    const root = await render();

    expect(root.querySelector('.scheduled__state')?.textContent).toContain('1 running · up to 2 at once');
  });

  it('toont wat er straks start in deze repository, met wat daarna komt', async () => {
    backend.scheduleOverview.mockResolvedValue(
      scheduleOverview({
        upcoming: [
          forecast({ at: on(23, 0), root: '/elsewhere', title: 'Other repository' }),
          forecast(),
          forecast({ at: on(23, 0, 1), source: 'test-round', id: 'round', title: 'Test round on main' }),
        ],
      }),
    );
    const root = await render();

    expect(root.querySelector('.next__moment')?.textContent?.trim()).toBe('Tomorrow 14:25');
    expect(root.querySelector('.next__until')?.textContent).toMatch(/· in \d+ h/);
    expect(root.querySelector('.next__title')?.textContent?.trim()).toBe('Publish to GitHub and Codeberg');
    expect(root.querySelector('.scheduled__later')?.textContent?.replace(/\s+/g, ' ')).toContain('Then: Test round on main, tomorrow 23:00');
    expect(root.textContent).not.toContain('Other repository');
  });

  it('start of bewerkt de routine die straks start', async () => {
    backend.routines.mockResolvedValue({ routines: [routine()], maxOpen: 3, open: 0, removed: [] });
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ upcoming: [forecast()] }));
    const root = await render();
    const buttons = Array.from(root.querySelectorAll<HTMLButtonElement>('.next button'));

    expect(buttons.map((button) => button.textContent?.trim())).toEqual(['Run now', 'Edit schedule']);

    buttons[0].click();

    await vi.waitFor(() => expect(backend.runRoutine).toHaveBeenCalledWith(REPOSITORY.root, 'publish'));
  });

  it('zet wat vaker draaide op één regel per dag, met de tijden en hoe het afliep', async () => {
    backend.scheduleOverview.mockResolvedValue(
      scheduleOverview({
        history: [
          record({ at: on(14, 25), id: 'publish', title: 'Publish to GitHub and Codeberg', outcome: 'merged' }),
          record({ at: on(14, 20), id: 'publish', title: 'Publish to GitHub and Codeberg', outcome: 'done' }),
          record({ root: '/elsewhere', at: on(14, 10), title: 'Other repository' }),
          record({ at: on(14, 0), id: 'publish', title: 'Publish to GitHub and Codeberg', outcome: 'blocked' }),
          record({ at: on(13, 20), id: 'publish', title: 'Publish to GitHub and Codeberg' }),
          record({ at: on(3, 10, -1), source: 'test-round', id: 'round', title: 'Test round on main', result: 'red', detail: '"task test" failed with exit code 3' }),
        ],
      }),
    );
    const root = await render();

    expect(texts(root, '.day')).toEqual(['Today', 'Yesterday']);
    expect(texts(root, '.run__title')).toEqual(['Publish to GitHub and Codeberg', 'Test round on main']);
    expect(texts(root, '.run__count')).toEqual(['4 runs']);

    const today = root.querySelector('.run');

    expect(texts(today as HTMLElement, '.run__time')).toEqual(['13:20', '14:00', '14:20', '14:25']);
    expect(today?.querySelector('.run__time--danger')?.getAttribute('title')).toBe('14:00: Blocked');
    expect(texts(root, '.run__status')).toEqual(['Merged', 'Tests red']);
    expect(root.querySelector('.run__status--danger')?.textContent).toContain('Tests red');
    expect(root.querySelector('.run__detail')?.textContent).toContain('exit code 3');
    expect(root.textContent).not.toContain('Other repository');
  });

  it('zegt bij de laatste run van een routine wat de routine ervan weet', async () => {
    const at = on(14, 25);

    backend.routines.mockResolvedValue({ routines: [routine({ lastRun: new Date(at.getTime() + 5_000), lastResult: 'nothing' })], maxOpen: 3, open: 0, removed: [] });
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ history: [record({ at, id: 'publish', title: 'Publish to GitHub and Codeberg', outcome: 'done' })] }));
    const root = await render();

    expect(texts(root, '.run__status')).toEqual(['Nothing to do']);
  });

  it('waarschuwt voor een ritme dat niet vanzelf start, en laat het toestaan na een bevestiging', async () => {
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ blocked: ['Publish to GitHub and Codeberg'] }));
    const root = await render();

    expect(root.querySelector('.scheduled__blocked')?.textContent).toContain('Publish to GitHub and Codeberg has a schedule, but does not start by itself');
    // Alleen van de open repository: de backend plant voor alle recente repositories.
    expect(backend.scheduleOverview).toHaveBeenCalledWith(REPOSITORY.root);
    backend.scheduleOverview.mockResolvedValue(scheduleOverview());

    root.querySelector<HTMLButtonElement>('.scheduled__allow')?.click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Publish by itself'));
    await vi.waitFor(() => expect(document.querySelector('.dialog__actions .button--primary')?.textContent?.trim()).toBe('Let it publish'));
    document.querySelector<HTMLButtonElement>('.dialog__actions .button--primary')?.click();

    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith(expect.objectContaining({ publishByItself: true })));
    // Meteen weg, zonder op de tik van de scheduler te wachten.
    await vi.waitFor(() => expect(root.querySelector('.scheduled__blocked')).toBeNull());
  });

  it('zwijgt over wat niet geblokkeerd is', async () => {
    const root = await render();

    expect(root.querySelector('.scheduled__blocked')).toBeNull();
  });

  it('zegt dat de tray-pauze de scheduler stilzet', async () => {
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ paused: true }));
    const root = await render();

    expect(root.querySelector('.scheduled__state--paused')?.textContent).toContain('Paused from the tray');
  });

  it('ververst zichzelf als de scheduler iets meldt of een agent zijn status doorgeeft', async () => {
    const report = (): void => backend.emitScheduleStarted(record());

    await render();
    let loads = backend.scheduleOverview.mock.calls.length;

    report();

    await vi.waitFor(() => expect(backend.scheduleOverview.mock.calls.length).toBeGreaterThan(loads));

    loads = backend.scheduleOverview.mock.calls.length;
    backend.emitWorktreeStatus(`${REPOSITORY.root}/.claude/worktrees/routine-publish-1`);

    await vi.waitFor(() => expect(backend.scheduleOverview.mock.calls.length).toBeGreaterThan(loads));
  });
});

describe('scheduled-text', () => {
  const now = new Date('2026-12-14T10:00:00');

  it('noemt uitkomsten, bronnen en tonen; een start is nog geen uitslag', () => {
    expect(resultText('suspended')).toBe('Paused after failures');
    expect(resultText('onbekend')).toBe('onbekend');
    expect(resultTone('red')).toBe('danger');
    expect(resultTone('passed')).toBe('success');
    expect(resultTone('started')).toBe('muted');
    expect(sourceText('tasks')).toBe('Task queue');
    expect(sourceIcon('test-round')).toBe('activity');
    expect(resultText('not-run')).toBe('Tests not run');
    expect(resultTone('not-run')).toBe('muted');
  });

  it('noemt een moment vandaag met het uur, morgen als tomorrow, anders met de dag, en de nulwaarde als niets', () => {
    expect(momentText(new Date('2026-12-14T23:00:00'), now)).toBe('23:00');
    expect(momentText(new Date('2026-12-15T03:00:00'), now)).toBe('tomorrow 03:00');
    expect(momentText(new Date('2026-12-17T03:00:00'), now)).toBe('Thu 17 Dec 03:00');
    expect(momentText(new Date('0001-01-01T00:00:00Z'), now)).toBeNull();
  });

  it('noemt de dag van de geschiedenis en hoe lang het nog duurt', () => {
    expect(dayText(new Date('2026-12-14T03:00:00'), now)).toBe('Today');
    expect(dayText(new Date('2026-12-13T23:59:00'), now)).toBe('Yesterday');
    expect(dayText(new Date('2026-12-12T03:00:00'), now)).toBe('Sat 12 Dec');
    expect(dayText(new Date('2025-12-12T03:00:00'), now)).toBe('Fri, 12 Dec 2025');
    expect(untilText(new Date('2026-12-14T09:59:00'), now)).toBe('due now');
    expect(untilText(new Date('2026-12-14T10:05:00'), now)).toBe('in 5 min');
    expect(untilText(new Date('2026-12-15T09:30:00'), now)).toBe('in 23 h');
    expect(untilText(new Date('2026-12-18T10:00:00'), now)).toBe('in 4 days');
  });

  it('zet de runs per dag en per item, de tijden van oud naar nieuw', () => {
    const days = groupRuns([
      record({ at: new Date('2026-12-14T14:25:00'), id: 'a', title: 'A renamed' }),
      record({ at: new Date('2026-12-14T14:00:00'), id: 'b', title: 'B' }),
      record({ at: new Date('2026-12-14T13:20:00'), id: 'a', title: 'A' }),
      record({ at: new Date('2026-12-13T13:20:00'), id: 'a', title: 'A' }),
    ]);

    expect(days.map((day) => day.groups.map((group) => `${group.title}:${group.runs.length}`))).toEqual([['A renamed:2', 'B:1'], ['A:1']]);
    expect(days[0].groups[0].runs.map((run) => run.at.getHours() * 60 + run.at.getMinutes())).toEqual([13 * 60 + 20, 14 * 60 + 25]);
    expect(days[0].groups[0].latest.at.getMinutes()).toBe(25);
  });

  it('kiest wat er van een run werd: eerst wat vastligt of om de gebruiker vraagt, dan de routine, dan de agent', () => {
    const at = new Date('2026-12-14T14:25:00');
    const last = routine({ lastRun: at, lastResult: 'proposed' });

    expect(runStatus(record({ result: 'failed' }), undefined)).toEqual({ text: 'Could not start', tone: 'danger' });
    expect(runStatus(record({ at }), undefined)).toEqual({ text: 'Started', tone: 'muted' });
    expect(runStatus(record({ at, outcome: 'done' }), last)).toEqual({ text: 'Proposal waiting', tone: 'success' });
    expect(runStatus(record({ at, outcome: 'blocked' }), last)).toEqual({ text: 'Blocked', tone: 'danger' });
    expect(runStatus(record({ at: new Date('2026-12-14T13:20:00'), outcome: 'done' }), last)).toEqual({ text: 'Done', tone: 'success' });
    expect(runStatus(record({ at, outcome: 'waiting' }), undefined)).toEqual({ text: 'Waiting for you', tone: 'warning' });
  });

  it('houdt alleen de uitkomsten van deze repository', () => {
    expect(recordsOf([record(), record({ root: 'x' })], REPOSITORY.root)).toHaveLength(1);
  });
});
