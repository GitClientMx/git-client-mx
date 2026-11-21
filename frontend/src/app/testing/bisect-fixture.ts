import { BisectPhase, BisectRepro, BisectRun, BisectRunStep, BisectState, BisectVerdict, ReproPhase } from '../core/wails/backend';

/** Geen bisect bezig. */
export function noBisect(): BisectState {

  return {
    phase: BisectPhase.BisectNone,
    start: '',
    termBad: '',
    termGood: '',
    current: { hash: '', subject: '' },
    bad: '',
    good: [],
    skipped: [],
    left: 0,
    stepsLeft: 0,
    firstBad: { hash: '', subject: '' },
    candidates: [],
    testCommand: '',
    noCheckout: false,
    run: null,
    savedLog: false,
  };
}

/**
 * Een bisect op main die commit 5 test: 9 is fout, 1 goed en 3 overgeslagen. De hashes zijn het
 * cijfer 40 keer herhaald.
 */
export function bisectState(overrides: Partial<BisectState> = {}): BisectState {

  return {
    ...noBisect(),
    phase: BisectPhase.BisectTesting,
    start: 'main',
    termBad: 'bad',
    termGood: 'good',
    current: { hash: '5'.repeat(40), subject: 'commit 5' },
    bad: '9'.repeat(40),
    good: ['1'.repeat(40)],
    skipped: ['3'.repeat(40)],
    left: 7,
    stepsLeft: 3,
    ...overrides,
  };
}

/** Een stap van de automatische bisect; standaard commit 5, goed. */
export function bisectStep(overrides: Partial<BisectRunStep> = {}): BisectRunStep {

  return {
    commit: '5'.repeat(40),
    subject: 'commit 5',
    verdict: BisectVerdict.BisectGood,
    exitCode: 0,
    output: 'ok\n',
    durationMs: 1200,
    ...overrides,
  };
}

/** Een automatische bisect; standaard bezig, met één stap die nog loopt. */
export function bisectRun(overrides: Partial<BisectRun> = {}): BisectRun {

  return {
    command: 'npm test',
    running: true,
    steps: [bisectStep({ verdict: BisectVerdict.$zero, exitCode: -1, output: 'running…\n' })],
    problem: '',
    cancelled: false,
    ...overrides,
  };
}

/** Een zoektocht met een script; standaard bezig met zoeken, na twee commits. */
export function reproState(overrides: Partial<BisectRepro> = {}): BisectRepro {

  return {
    phase: ReproPhase.ReproSearching,
    running: true,
    bad: '9'.repeat(40),
    good: '1'.repeat(40),
    script: 'test ! -f bug.txt',
    tested: 2,
    stepsLeft: 1,
    output: '== git bisect run ==\n',
    problem: '',
    culprit: null,
    snapshot: '',
    keptScript: '',
    ...overrides,
  };
}
