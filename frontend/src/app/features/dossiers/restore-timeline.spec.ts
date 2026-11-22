import { SnapshotReason, UndoItem, UndoKind } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { reflogEntry } from '../../testing/fake-reflog';
import { snapshot } from '../../testing/fake-snapshot';
import { buildTimeline, dayLabel, groupByDay, restoreEvidence, restoreSteps } from './restore-timeline';

function undoItem(id: string, overrides: Partial<UndoItem> = {}): UndoItem {

  return { id, kind: UndoKind.UndoDiscard, title: 'Discard changes in ranking.ts', at: new Date('2026-11-22T13:02:00'), blocked: '', ...overrides };
}

describe('restore-timeline', () => {

  it('legt undo, snapshots en verloren commits op één tijdlijn, de nieuwste eerst, elke commit één keer', () => {
    const moments = buildTimeline(
      [undoItem('1')],
      [snapshot('s1', { time: new Date('2026-11-22T12:15:00'), reason: SnapshotReason.SnapshotReset, fileCount: 2, files: ['a.ts', 'b.ts'] })],
      [
        reflogEntry('c1', { lost: true, subject: 'Try a faster ranking', message: 'reset: moving to HEAD~1', time: new Date('2026-11-22T11:00:00') }),
        reflogEntry('c1', { lost: true, subject: 'Try a faster ranking', time: new Date('2026-11-22T10:00:00') }),
        reflogEntry('c2', { lost: false, time: new Date('2026-11-22T14:00:00') }),
      ],
    );

    expect(moments.map((moment) => [moment.kind, moment.title, moment.detail])).toEqual([
      ['undo', 'Discard changes in ranking.ts', 'The discarded content comes back.'],
      ['snapshot', 'Before a reset', '2 files · main'],
      ['lost', 'Lost commit: Try a faster ranking', 'c100000 · reset: moving to HEAD~1'],
    ]);
  });

  it('noemt de worktree van een snapshot die niet van deze tab is', () => {
    const [moment] = buildTimeline([], [snapshot('s1', { current: false, worktree: 'C:\\projects\\demo\\.claude\\worktrees\\api-docs' })], []);

    expect(moment.detail).toBe('1 file · main · api-docs');
    expect(restoreEvidence(moment)[0].heading).toBe('From api-docs');
  });

  it('groepeert per dag', () => {
    const now = new Date('2026-11-22T15:00:00');
    const moments = buildTimeline([undoItem('1'), undoItem('2', { at: new Date('2026-11-21T09:00:00') }), undoItem('3', { at: new Date('2026-11-16T09:00:00') })], [], []);

    expect(groupByDay(moments, now).map((day) => [day.label, day.moments.length])).toEqual([
      ['Today', 1],
      ['Yesterday', 1],
      [dayLabel(new Date('2026-11-16T09:00:00'), now), 1],
    ]);
  });

  it('zegt of een actie nog terug kan', () => {
    const [open] = buildTimeline([undoItem('1')], [], []);
    const [blocked] = buildTimeline([undoItem('1', { blocked: 'file_changed' })], [], []);

    expect(restoreEvidence(open).map((item) => item.heading)).toEqual(['Can be undone']);
    expect(restoreEvidence(blocked)[0]).toMatchObject({ tone: 'danger', heading: 'Can no longer be undone', detail: 'The file has changed again since then.' });
  });

  it('zegt bij een snapshot wat hij raakt en dat de huidige stand bewaard blijft', () => {
    const [moment] = buildTimeline([], [snapshot('s1', { files: ['src/a.ts', 'src/b.ts'], fileCount: 2, skipped: ['big.bin'], prompt: 'Add a line filter' })], []);

    expect(restoreEvidence(moment).map((item) => item.heading)).toEqual([
      '1 file not saved',
      'Today’s version is kept',
      'Changes 2 files',
      'What the agent was asked then',
    ]);
  });

  it('telt bij een lange snapshot alle bestanden, ook die niet in de lijst staan', () => {
    const [moment] = buildTimeline([], [snapshot('s1', { files: ['src/a.ts', 'src/b.ts', 'src/c.ts', 'src/d.ts'], fileCount: 26 })], []);

    expect(restoreEvidence(moment).find((item) => item.id === 'files')?.detail).toBe('a.ts, b.ts and 24 more');
  });

  it('zegt bij een verloren commit dat git hem opruimt', () => {
    const [moment] = buildTimeline([], [], [reflogEntry('c1', { lost: true, ref: 'refs/heads/main', message: 'reset: moving to HEAD~1' })]);

    expect(restoreEvidence(moment).map((item) => item.heading)).toEqual(['On no branch anymore', 'Left refs/heads/main']);
  });

  it('zet Compare aan de beurt zodra er iets gekozen is', () => {
    expect(stepSummary(restoreSteps(false))).toBe('Find · 1 of 3');
    expect(stepSummary(restoreSteps(true))).toBe('Compare · 2 of 3');
  });
});
