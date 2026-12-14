import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { ScheduleRecord } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, scheduleOverview } from '../../testing/fake-backend';
import { momentText, recordsOf, resultText, resultTone, sourceText } from './scheduled-text';
import { Scheduled } from './scheduled';

function record(overrides: Partial<ScheduleRecord> = {}): ScheduleRecord {

  return { at: new Date('2026-12-14T03:00:00'), root: REPOSITORY.root, source: 'routines', id: 'tests', title: 'Fix newly failing tests', result: 'started', detail: '', ...overrides };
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
    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  it('zegt dat er niets gepland is en niets draaide', async () => {
    const root = await render();

    expect(root.querySelector('.scheduled__status')?.textContent).toContain('0 of 2 scheduled agents running');
    expect(root.querySelector('.scheduled__next')?.textContent).toContain('Nothing is scheduled');
    expect(root.querySelector('.scheduled__empty')).not.toBeNull();
  });

  it('toont wat er gepland is en wat er gebeurde, alleen voor deze repository', async () => {
    backend.scheduleOverview.mockResolvedValue(
      scheduleOverview({
        running: 1,
        nextAt: new Date(new Date().setHours(23, 0, 0, 0)),
        nextTitle: 'Test round on main',
        history: [
          record({ title: 'Test round on main', source: 'test-round', result: 'red', detail: '"task test" failed with exit code 3' }),
          record({ root: '/elsewhere', title: 'Other repository' }),
          record({ id: 'b', result: 'failed', detail: 'claude was not found' }),
        ],
      }),
    );
    const root = await render();

    expect(root.querySelector('.scheduled__status')?.textContent).toContain('1 of 2 scheduled agents running');
    expect(root.querySelector('.scheduled__next')?.textContent).toContain('Next: Test round on main, 23:00');
    expect(Array.from(root.querySelectorAll('.run__title')).map((element) => element.textContent?.trim())).toEqual(['Test round on main', 'Fix newly failing tests']);
    expect(Array.from(root.querySelectorAll('.run__result')).map((element) => element.textContent?.trim())).toEqual(['Tests red', 'Could not start']);
    expect(root.querySelector('.run__detail')?.textContent).toContain('exit code 3');
  });

  it('waarschuwt voor een ritme dat niet vanzelf start, en laat het toestaan na een bevestiging', async () => {
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ blocked: ['Publish to GitHub and Codeberg'] }));
    const root = await render();

    expect(root.querySelector('.scheduled__blocked')?.textContent).toContain('Publish to GitHub and Codeberg has a schedule, but does not start by itself');

    root.querySelector<HTMLButtonElement>('.scheduled__allow')?.click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Publish by itself'));
    await vi.waitFor(() => expect(document.querySelector('.dialog__actions .button--primary')?.textContent?.trim()).toBe('Let it publish'));
    document.querySelector<HTMLButtonElement>('.dialog__actions .button--primary')?.click();

    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith(expect.objectContaining({ publishByItself: true })));
  });

  it('zwijgt over wat niet geblokkeerd is', async () => {
    const root = await render();

    expect(root.querySelector('.scheduled__blocked')).toBeNull();
  });

  it('zegt dat de tray-pauze de scheduler stilzet', async () => {
    backend.scheduleOverview.mockResolvedValue(scheduleOverview({ paused: true }));
    const root = await render();

    expect(root.querySelector('.scheduled__status')?.textContent).toContain('Paused from the tray');
  });

  it('ververst zichzelf als de scheduler iets meldt', async () => {
    let report: () => void = () => undefined;

    backend.onScheduleStarted.mockImplementation((handler) => {
      report = () => handler(record());

      return () => undefined;
    });
    await render();
    const loads = backend.scheduleOverview.mock.calls.length;

    report();

    await vi.waitFor(() => expect(backend.scheduleOverview.mock.calls.length).toBeGreaterThan(loads));
  });
});

describe('scheduled-text', () => {
  it('noemt uitkomsten, bronnen en tonen', () => {
    expect(resultText('suspended')).toBe('Paused after failures');
    expect(resultText('onbekend')).toBe('onbekend');
    expect(resultTone('red')).toBe('danger');
    expect(resultTone('passed')).toBe('success');
    expect(sourceText('tasks')).toBe('Task queue');
    expect(resultText('not-run')).toBe('Tests not run');
    expect(resultTone('not-run')).toBe('muted');
  });

  it('noemt een moment vandaag met het uur en een ander moment met de dag, en de nulwaarde als niets', () => {
    const now = new Date('2026-12-14T10:00:00');

    expect(momentText(new Date('2026-12-14T23:00:00'), now)).toBe('23:00');
    expect(momentText(new Date('2026-12-15T03:00:00'), now)).toContain('03:00');
    expect(momentText(new Date('2026-12-15T03:00:00'), now)).toContain('15');
    expect(momentText(new Date('0001-01-01T00:00:00Z'), now)).toBeNull();
  });

  it('houdt alleen de uitkomsten van deze repository', () => {
    expect(recordsOf([record(), record({ root: 'x' })], REPOSITORY.root)).toHaveLength(1);
  });
});
