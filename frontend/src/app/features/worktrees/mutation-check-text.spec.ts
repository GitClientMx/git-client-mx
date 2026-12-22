import { MutationRun } from '../../core/wails/backend';
import { mutationLabel, mutationNotes, mutationSummary, outcomeText } from './mutation-check-text';

function run(patch: Partial<MutationRun> = {}): MutationRun {

  return {
    phase: 'done',
    running: false,
    safetyNet: false,
    noReport: false,
    worktree: '/w/one',
    branch: 'agent/one',
    max: 10,
    candidates: 0,
    skipped: 0,
    planned: 0,
    results: [],
    killed: 0,
    survived: 0,
    notCompiling: 0,
    timedOut: 0,
    untested: 0,
    failing: 0,
    testFiles: 1,
    otherFiles: 0,
    problem: '',
    durationMs: 0,
    ...patch,
  };
}

describe('mutation-check-text', () => {

  it('telt alleen mutaties met een oordeel: gedood en overleefd', () => {
    expect(mutationSummary(run({ killed: 2, survived: 3, notCompiling: 4 }))).toBe('3 of 5 mutations survived');
    expect(mutationSummary(run({ killed: 1 }))).toBe('0 of 1 mutation survived');
    expect(mutationSummary(run({ candidates: 2, notCompiling: 2 }))).toBe('No mutation gave a verdict');
  });

  it('zegt dat er niets te proberen was als de gewijzigde regels geen vergelijking hebben', () => {
    expect(mutationSummary(run({ candidates: 0 }))).toBe('Nothing to try: the changed lines have no comparison, && or ||, number, true/false or return to change');
    expect(mutationSummary(run({ candidates: 0, safetyNet: true }))).toContain('the app lines the tests run');
  });

  it('beschrijft een mutatie met bestand, regel en operator', () => {
    const result = { file: 'pkg/p.go', line: 7, original: '==', replacement: '!=', snippet: '', outcome: 'survived', durationMs: 1, detail: '' };

    expect(mutationLabel(result)).toBe('pkg/p.go:7  == becomes !=');
    expect(outcomeText('not-compiling')).toBe('does not compile');
  });

  it('is eerlijk over wat niet meetelde en wat de check niet kan', () => {
    const notes = mutationNotes(run({ notCompiling: 1, skipped: 2, otherFiles: 3, testFiles: 0 }));

    expect(notes).toEqual([
      '1 mutation did not compile and are not counted.',
      'Not tried because of the limit of 10: 2 more places in the changed lines.',
      '3 changed files in a language the check cannot mutate.',
      'This branch adds or changes no tests; the check shows whether the existing tests cover the changed lines.',
    ]);
  });

  it('zegt bij een testvangnet waar de mutaties vandaan komen', () => {
    expect(mutationNotes(run({ safetyNet: true, skipped: 4, testFiles: 0 }))).toEqual([
      'Safety net: the mutations are on app lines that the tests run, so a survivor is a line that runs but is not checked.',
      'Not tried because of the limit of 10: 4 more places in the app code.',
    ]);
    expect(mutationNotes(run({ safetyNet: true, noReport: true }))[0]).toContain('no coverage report');
  });
});
