import { ChangeKind, ConflictKind } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { file, HEAD, runningOperation, stash, status, worktree } from '../../testing/fake-backend';
import { workCounts, workEvidence, workSteps } from './work-evidence';

const MODIFIED = file('src/a.ts', { unstaged: ChangeKind.ChangeModified });
const STAGED = file('src/b.ts', { staged: ChangeKind.ChangeAdded });
const NEW = file('src/c.ts', { unstaged: ChangeKind.ChangeUntracked });

describe('work-evidence', () => {

  it('telt gewijzigde, gestagede en nieuwe bestanden, zonder conflicten', () => {
    const conflicted = file('x.ts', { conflict: ConflictKind.ConflictBothModified });

    expect(workCounts(status([MODIFIED, STAGED, NEW, conflicted]))).toEqual({ changed: 3, staged: 1, untracked: 1 });
    expect(workCounts(null)).toEqual({ changed: 0, staged: 0, untracked: 0 });
  });

  it('zet Staged aan de beurt tot er iets gestaged is, dan Committed, dan Pushed', () => {
    expect(stepSummary(workSteps(status([MODIFIED])))).toBe('Staged · 2 of 4');
    expect(stepSummary(workSteps(status([MODIFIED, STAGED])))).toBe('Committed · 3 of 4');
    expect(stepSummary(workSteps({ ...status([]), upstream: 'origin/main', ahead: 2 }))).toBe('Pushed · 4 of 4');
    expect(stepSummary(workSteps(status([])))).toBe('Done');
  });

  it('zet een botsing met een agent en achterstand bovenaan, en de stand van de remote eronder', () => {
    const current = worktree({ editing: [{ name: 'api-docs', path: 'C:\\x', files: ['src/api/server.ts'] }] });
    const evidence = workEvidence({
      status: { ...status([MODIFIED, NEW]), upstream: 'origin/main', ahead: 1, behind: 2 },
      current,
      stashes: [stash({ message: 'wip filters' })],
    });

    expect(evidence.map((item) => item.heading)).toEqual([
      'Clash ahead with api-docs',
      '2 commits to pull first',
      '1 new file not tracked yet',
      '1 commit not pushed yet',
      'Parked work: 1 stash',
    ]);
    expect(evidence[0].detail).toBe('It changes server.ts too; commit or tell the agent before one of you merges');
    expect(evidence.at(-1)?.detail).toBe('Newest: “wip filters”');
  });

  it('stelt gerust als de branch gelijk loopt met de remote, en zegt het als er geen remote is', () => {
    expect(workEvidence({ status: { ...status([MODIFIED]), upstream: 'origin/main' }, current: null, stashes: [] }).map((item) => item.heading)).toEqual([
      'Up to date with origin/main',
    ]);
    expect(workEvidence({ status: status([MODIFIED]), current: null, stashes: [] }).map((item) => item.heading)).toEqual(['Not on a remote yet']);
  });

  it('waarschuwt voor een lopende merge, maar niet voor bisect', () => {
    expect(workEvidence({ status: status([MODIFIED], HEAD, runningOperation()), current: null, stashes: [] })[0].heading).toBe('An operation is in progress');
    expect(workEvidence({ status: status([MODIFIED]), current: null, stashes: [] }).some((item) => item.id === 'operation')).toBe(false);
  });
});
