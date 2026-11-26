import { ChangeKind, ConflictKind } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { file, HEAD, requestInfo, runningOperation, stash, status, worktree } from '../../testing/fake-backend';
import { notInBase, openRequest, stashOverlap, unpushed, workCounts, workEvidence, workSteps } from './work-evidence';

const MODIFIED = file('src/a.ts', { unstaged: ChangeKind.ChangeModified });
const STAGED = file('src/b.ts', { staged: ChangeKind.ChangeAdded });
const NEW = file('src/c.ts', { unstaged: ChangeKind.ChangeUntracked });

describe('work-evidence', () => {

  it('telt gewijzigde, gestagede en nieuwe bestanden, zonder conflicten', () => {
    const conflicted = file('x.ts', { conflict: ConflictKind.ConflictBothModified });

    expect(workCounts(status([MODIFIED, STAGED, NEW, conflicted]))).toEqual({ changed: 3, staged: 1, untracked: 1, kept: 0 });
    expect(workCounts(null)).toEqual({ changed: 0, staged: 0, untracked: 0, kept: 0 });
  });

  it('telt wat de gebruiker buiten de commit houdt niet als vergeten, tenzij het toch gestaged is', () => {
    expect(workCounts(status([MODIFIED, NEW]), ['src/c.ts'])).toEqual({ changed: 1, staged: 0, untracked: 0, kept: 1 });
    expect(workCounts(status([STAGED]), ['src/b.ts'])).toEqual({ changed: 1, staged: 1, untracked: 0, kept: 0 });
    expect(stepSummary(workSteps(status([NEW]), undefined, ['src/c.ts']))).toBe('Done');
  });

  it('zegt dat bestanden buiten de commit blijven, en waarschuwt voor een stash met dezelfde bestanden', () => {
    const parked = stash({ message: 'half done' });
    const overlapping = stashOverlap(status([MODIFIED, NEW]), [{ stash: parked, files: ['src/a.ts', 'src/other.ts'] }, { stash: stash({ index: 1, hash: 'd'.repeat(40) }), files: ['elsewhere.ts'] }]);

    expect(overlapping).toEqual([{ stash: parked, paths: ['src/a.ts'] }]);

    const evidence = workEvidence({ status: status([MODIFIED, NEW]), current: worktree(), stashes: [parked], keptOut: ['src/c.ts'], overlapping });

    expect(evidence.map((card) => [card.id, card.tone])).toEqual(expect.arrayContaining([[`stash:${parked.hash}`, 'warning'], ['kept', 'muted']]));
    expect(evidence.find((card) => card.id === 'kept')?.heading).toBe('1 file kept out of the commit');
    expect(evidence.find((card) => card.id === 'untracked')).toBeUndefined();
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

  describe('op een eigen branch naast main', () => {
    const FEATURE = { ...status([]), head: { ...HEAD, branch: 'ontwerp/x' } };
    const OPEN = requestInfo({ found: true, supported: true, number: 12, title: 'Commit panel', state: 'open', base: 'main', url: 'https://codeberg.org/x/pulls/12' });

    it('telt commits zonder upstream als niet op een remote, en zet Pushed aan de beurt', () => {
      const landing = { base: 'main', ahead: 1, request: null };

      expect(unpushed(FEATURE, landing)).toBe(1);
      expect(notInBase(FEATURE, landing)).toBe(1);
      expect(stepSummary(workSteps(FEATURE, landing))).toBe('Pushed · 4 of 5');
      expect(workEvidence({ status: FEATURE, current: null, stashes: [], landing }).map((item) => item.heading)).toEqual([
        '1 commit not on a remote yet',
        '1 commit not in main yet',
      ]);
    });

    it('zet In main aan de beurt als alles gepusht is maar nog niet in main zit', () => {
      const pushed = { ...FEATURE, upstream: 'origin/ontwerp/x', ahead: 0 };

      expect(unpushed(pushed, { base: 'main', ahead: 1, request: null })).toBe(0);
      expect(stepSummary(workSteps(pushed, { base: 'main', ahead: 1, request: null }))).toBe('In main · 5 of 5');
      expect(stepSummary(workSteps(pushed, { base: 'main', ahead: 0, request: null }))).toBe('Done');
    });

    it('noemt een open pull request, met conflicten als tegenhouder', () => {
      const pushed = { ...FEATURE, upstream: 'origin/ontwerp/x' };

      expect(openRequest({ base: 'main', ahead: 1, request: OPEN })?.number).toBe(12);
      expect(workEvidence({ status: pushed, current: null, stashes: [], landing: { base: 'main', ahead: 1, request: OPEN } })[0]).toMatchObject({
        tone: 'accent',
        heading: 'Pull request #12 is open',
      });
      expect(workEvidence({ status: pushed, current: null, stashes: [], landing: { base: 'main', ahead: 1, request: { ...OPEN, mergeable: 'conflicts' } } })[0]).toMatchObject({
        tone: 'danger',
      });
    });

    it('telt een gemergede pull request als af, ook als de commits zelf niet in main zitten (squash)', () => {
      const pushed = { ...FEATURE, upstream: 'origin/ontwerp/x' };
      const landing = { base: 'main', ahead: 2, request: { ...OPEN, state: 'merged' } };

      expect(notInBase(pushed, landing)).toBe(0);
      expect(stepSummary(workSteps(pushed, landing))).toBe('Done');
      expect(workEvidence({ status: pushed, current: null, stashes: [], landing }).map((item) => item.heading)).toContain('Pull request #12 is merged');
    });

    it('telt op main zelf niets extra, ook zonder upstream', () => {
      const landing = { base: 'main', ahead: 3, request: null };

      expect(notInBase(status([]), landing)).toBe(0);
      expect(unpushed(status([]), landing)).toBe(0);
      expect(workSteps(status([]), landing)).toHaveLength(4);
    });
  });
});
