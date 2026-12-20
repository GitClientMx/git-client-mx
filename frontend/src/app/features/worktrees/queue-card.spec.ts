import { QueueState, QueueTest, ReviewState, SmellKind } from '../../core/wails/backend';
import { queueItem } from '../../testing/fake-backend';
import { checksOf, failureLines, lookText, testSteps, verdictOf } from './queue-card';
import { queueState, reviewRunning, testText, timingsText } from './merge-queue-text';

const COMMAND = 'CGO_ENABLED=0 go test -tags purego ./internal/... && cd frontend && npm ci --no-audit --no-fund && npm run lint '
  + '&& npx ng test --watch=false && npx ng build && cd .. && CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...';

function test(overrides: Partial<QueueTest> = {}): QueueTest {

  return { command: COMMAND, passed: true, exitCode: 0, timedOut: false, output: 'ok', checkoutMs: 3_000, durationMs: 187_000, wsl: true, distro: 'Ubuntu-24.04', quick: false, ...overrides };
}

describe('testSteps', () => {
  it('noemt de stappen van een lang commando, zonder omgeving, cd en installeren', () => {
    expect(testSteps(COMMAND)).toEqual(['go test', 'lint', 'ng test', 'ng build', 'golangci-lint']);
    expect(testSteps('task test')).toEqual(['task test']);
    expect(testSteps('./scripts/check.sh --fast')).toEqual(['check.sh']);
  });
});

describe('verdictOf en checksOf', () => {
  it('zegt bij een branch die klaar is wat er goed ging, en wat er te bekijken is', () => {
    const item = queueItem('issue-27', {
      test: test(),
      review: { summary: 'Hardens .gitignore handling.', findings: [], smells: [] },
      smells: [
        { kind: SmellKind.SmellSkippedTest, file: 'internal/services/gitignore_test.go', line: 130, pattern: 't.Skip', text: 't.Skipf()' },
        { kind: SmellKind.SmellSkippedTest, file: 'internal/services/gitignore_test.go', line: 156, pattern: 't.Skip', text: 't.Skipf()' },
      ],
    });

    expect(verdictOf(item, 'main', [item])).toEqual({
      tone: 'ok',
      title: 'Ready to merge',
      look: 1,
      sentence: 'Merges cleanly into main, tests pass and the AI review found nothing. Look at the 2 skipped tests.',
    });
    expect(checksOf(item, 'main').map((check) => [check.mark, check.name, check.outcome, check.aside])).toEqual([
      ['ok', 'Trial merge', 'Merges cleanly into main', ''],
      ['ok', 'Tests', 'Passed in 3 min 7 s', 'go test, lint, ng test, ng build, golangci-lint · WSL (Ubuntu-24.04)'],
      ['warn', 'Lowered the bar?', '2 skipped tests in internal/services/gitignore_test.go', ''],
      ['claude', 'AI review', 'Hardens .gitignore handling.', 'no findings'],
    ]);
    expect(lookText(1)).toBe('1 thing to look at');
  });

  it('zegt bij mislukte tests waarom, en dat de merge zelf schoon is', () => {
    const item = queueItem('issue-28', { state: QueueState.QueueFailed, test: test({ passed: false, exitCode: 1, durationMs: 41_000 }) });

    expect(verdictOf(item, 'main', [item])).toEqual(
      expect.objectContaining({ tone: 'bad', title: 'Tests failed', sentence: 'They failed after 41 s (exit code 1). The merge itself is clean; the agent can fix this.' }),
    );
    expect(checksOf(item, 'main').map((check) => check.mark)).toEqual(['ok', 'bad', 'idle', 'idle']);
  });

  it('noemt bij een conflict de bestanden, en zegt waar een wachtende op wacht', () => {
    const conflict = queueItem('rate', { state: QueueState.QueueConflict, conflicts: ['a.ts', 'b.go', 'c.go'] });
    const testing = queueItem('issue-29', { state: QueueState.QueueTesting });
    const waiting = queueItem('docs', { state: QueueState.QueueWaiting });

    expect(verdictOf(conflict, 'main', [])).toEqual(
      expect.objectContaining({ tone: 'bad', title: 'Conflicts with main', sentence: 'In a.ts, b.go and 1 more file: main changed them too since the agent started.' }),
    );
    expect(checksOf(conflict, 'main')).toEqual([]);
    expect(verdictOf(waiting, 'main', [testing, waiting]).sentence).toBe('Starts when issue-29 is done');
    expect(verdictOf(testing, 'main', [testing]).tone).toBe('run');
  });

  it('schrijft een conflict achter een voorganger niet aan de basis toe', () => {
    const item = queueItem('two', { state: QueueState.QueueConflict, conflicts: ['b.txt'], behind: ['agent/one'] });
    const verdict = verdictOf(item, 'main', [item]);

    expect(verdict).toEqual(expect.objectContaining({ tone: 'bad', title: 'Conflicts on top of agent/one' }));
    expect(verdict.sentence).toBe(
      'In b.txt. Tested on top of agent/one, which has not landed yet, so the conflict may be with agent/one. '
      + 'It becomes final when agent/one lands, and the branch is tested again on the base if agent/one fails.',
    );
    expect(queueState(item)).toEqual(expect.objectContaining({ label: 'Conflicts on top of agent/one', tone: 'warning' }));
  });

  it('zegt dat er geen testcommando is, en wat Claude zwaar vond', () => {
    const item = queueItem('one', { review: { summary: 'Adds a retry.', findings: [{ severity: 'warning', file: 'sync.go', line: 12, message: 'Leftover debug print.' }], smells: [] } });

    expect(verdictOf(item, 'main', [item])).toEqual(
      expect.objectContaining({ look: 1, sentence: 'Merges cleanly into main and the AI review found 1 warning.' }),
    );
    expect(checksOf(item, 'main')[1].outcome).toBe('No test command; only the trial merge is checked');
    expect(checksOf(item, 'main')[3]).toEqual(expect.objectContaining({ mark: 'warn', aside: '1 warning' }));
  });
});

describe('failureLines', () => {
  it('haalt de foutregels uit de uitvoer, met de uitleg eronder', () => {
    const output = [
      '=== RUN   TestIgnore',
      '--- FAIL: TestIgnoreWritesAtomically (0.01s)',
      '    gitignore_test.go:88: want "x", got ""',
      'ok   other 0.2s',
      'FAIL\tgit-client-mx/internal/services\t0.412s',
    ].join('\n');

    expect(failureLines(output)).toEqual([
      '--- FAIL: TestIgnoreWritesAtomically (0.01s)',
      '    gitignore_test.go:88: want "x", got ""',
      'FAIL\tgit-client-mx/internal/services\t0.412s',
    ]);
  });

  it('valt terug op de laatste regels als er geen foutregel is', () => {
    const output = Array.from({ length: 12 }, (_, index) => `line ${index}`).join('\n');

    expect(failureLines(output)).toEqual(Array.from({ length: 8 }, (_, index) => `line ${index + 4}`));
  });
});

describe('de review die na ready loopt', () => {
  it('is ready terwijl de review loopt, en zegt dat de gebruiker niet hoeft te wachten', () => {
    const item = queueItem('one', { test: test(), reviewState: ReviewState.ReviewRunning });

    expect(reviewRunning(item)).toBe(true);
    expect(verdictOf(item, 'main', [item])).toEqual(
      expect.objectContaining({ title: 'Ready to merge', sentence: "Merges cleanly into main, tests pass and the AI review is still running." }),
    );
    expect(checksOf(item, 'main')[3]).toEqual(
      expect.objectContaining({ mark: 'claude', outcome: 'Still running; the tests are done, so you can merge without waiting' }),
    );
  });

  it('toont een bevinding die na ready kwam, met de duur van de review', () => {
    const review = { summary: 'Mostly fine.', findings: [{ severity: 'warning', file: 'a.go', line: 3, message: 'Risky' }], smells: [] };
    const item = queueItem('one', { test: test(), review, reviewState: ReviewState.ReviewDone, reviewMs: 72_000 });

    expect(reviewRunning(item)).toBe(false);
    expect(verdictOf(item, 'main', [item])).toEqual(expect.objectContaining({ look: 1, sentence: 'Merges cleanly into main, tests pass and the AI review found 1 warning.' }));
    expect(checksOf(item, 'main')[3]).toEqual(expect.objectContaining({ mark: 'warn', aside: '1 warning · 1 min 12 s' }));
  });

  it('zegt dat een mislukte review niet liep', () => {
    const item = queueItem('one', { test: test(), reviewState: ReviewState.ReviewFailed });

    expect(checksOf(item, 'main')[3]).toEqual(expect.objectContaining({ mark: 'idle', outcome: 'Could not run, for example without an API key' }));
  });
});

describe('timingsText', () => {
  it('noemt checkout, tests en review in die volgorde', () => {
    const item = queueItem('one', { test: test({ checkoutMs: 3_000, durationMs: 44_000 }), reviewState: ReviewState.ReviewDone, reviewMs: 72_000 });

    expect(timingsText(item)).toBe('checkout 3 s · tests 44 s · review 1 min 12 s');
  });

  it('zegt dat de review nog loopt en laat weg wat niet liep', () => {
    expect(timingsText(queueItem('one', { test: test({ checkoutMs: 800, durationMs: 44_000 }), reviewState: ReviewState.ReviewRunning }))).toBe(
      'checkout 800 ms · tests 44 s · review running',
    );
    expect(timingsText(queueItem('one'))).toBe('');
  });
});

describe('niet opnieuw getest na Land', () => {
  const item = queueItem('two', { test: test(), skippedRetestAfter: 'agent/one' });

  it('heet ready, not retested, en zegt eerlijk wat het risico is', () => {
    const verdict = verdictOf(item, 'main', [item]);

    expect(verdict.title).toBe('Ready, not retested');
    expect(verdict.tone).toBe('ok');
    expect(verdict.sentence).toContain('Not tested again after agent/one landed');
    expect(verdict.sentence).toContain('A clash between the two is still possible');
    expect(queueState(item).label).toBe('Ready, not retested');
  });

  it('is gewoon ready zonder de markering', () => {
    const normal = queueItem('two', { test: test() });

    expect(verdictOf(normal, 'main', [normal]).title).toBe('Ready to merge');
    expect(queueState(normal).label).toBe('Ready to merge');
  });
});

describe('getest op een voorganger (de merge-trein)', () => {
  const ready = queueItem('two', { test: test(), behind: ['agent/one'] });

  it('heet ready na de voorganger en zegt dat Land daarop wacht', () => {
    const verdict = verdictOf(ready, 'main', [ready]);

    expect(queueState(ready).label).toBe('Ready after agent/one');
    expect(queueState(ready).tone).toBe('success');
    expect(verdict.title).toBe('Ready after agent/one');
    expect(verdict.sentence).toContain('Tested on top of agent/one');
    expect(verdict.sentence).toContain('can land after agent/one has landed');
  });

  it('noemt een rood op een voorganger voorlopig', () => {
    const failed = queueItem('two', { state: QueueState.QueueFailed, test: test({ passed: false, exitCode: 1 }), behind: ['agent/one'] });

    expect(queueState(failed).label).toBe('Failed, maybe not its own');
    expect(queueState(failed).tone).toBe('warning');
    expect(verdictOf(failed, 'main', [failed]).sentence).toContain('the failure may be theirs');
    expect(verdictOf(failed, 'main', [failed]).sentence).not.toContain('the agent can fix this');
  });

  it('is gewoon ready en failed zonder voorganger', () => {
    expect(queueState(queueItem('two', { test: test() })).label).toBe('Ready to merge');
    expect(queueState(queueItem('two', { state: QueueState.QueueFailed, test: test({ passed: false }) })).label).toBe('Failed');
  });
});

describe('de snelle ronde op de kaart', () => {
  const quick = (
    overrides: Partial<QueueTest> = {},
  ): QueueTest => test({ command: 'go test ./pkg', quick: true, wsl: false, distro: '', checkoutMs: 1_000, durationMs: 4_000, ...overrides });

  it('noemt een gelukte snelle ronde naast de volledige tests', () => {
    const item = queueItem('one', { test: test({ command: 'task test', wsl: false, distro: '' }), quickTest: quick() });
    const tests = checksOf(item, 'main').find((check) => check.id === 'tests');

    expect(tests).toEqual(expect.objectContaining({ mark: 'ok', name: 'Tests', aside: 'task test · quick round 4 s' }));
  });

  it('zegt bij een gefaalde snelle ronde dat de volledige tests niet liepen', () => {
    const failed = quick({ passed: false, exitCode: 1 });
    const item = queueItem('one', { state: QueueState.QueueFailed, test: failed, quickTest: failed });
    const tests = checksOf(item, 'main').find((check) => check.id === 'tests');

    expect(tests).toEqual(expect.objectContaining({ mark: 'bad', name: 'Quick round', outcome: 'Failed after 4 s (exit code 1); the full tests did not run' }));
  });

  it('laat de gewone tests zoals ze waren als de snelle ronde niet draaide', () => {
    const tests = checksOf(queueItem('one', { test: test({ command: 'task test', wsl: false, distro: '' }) }), 'main').find((check) => check.id === 'tests');

    expect(tests).toEqual(expect.objectContaining({ name: 'Tests', aside: 'task test' }));
  });

  it('zegt het ook in de korte tekst', () => {
    expect(testText(quick({ passed: false, exitCode: 1 }))).toBe('Quick round failed; the full tests did not run');
    expect(testText(quick({ passed: false, timedOut: true }))).toBe('Quick round stopped; the full tests did not run');
    expect(testText(quick())).toBe('Tests passed in 4 s');
  });
});
