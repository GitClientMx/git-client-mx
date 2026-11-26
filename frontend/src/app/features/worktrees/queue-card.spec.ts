import { QueueState, QueueTest, SmellKind } from '../../core/wails/backend';
import { queueItem } from '../../testing/fake-backend';
import { checksOf, failureLines, lookText, testSteps, verdictOf } from './queue-card';

const COMMAND = 'CGO_ENABLED=0 go test -tags purego ./internal/... && cd frontend && npm ci --no-audit --no-fund && npm run lint '
  + '&& npx ng test --watch=false && npx ng build && cd .. && CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...';

function test(overrides: Partial<QueueTest> = {}): QueueTest {

  return { command: COMMAND, passed: true, exitCode: 0, timedOut: false, output: 'ok', durationMs: 187_000, wsl: true, distro: 'Ubuntu-24.04', ...overrides };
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
      review: { summary: 'Hardens .gitignore handling.', findings: [] },
      smells: [
        { kind: SmellKind.SmellSkippedTest, file: 'internal/services/gitignore_test.go', line: 130, pattern: 't.Skip', text: 't.Skipf()' },
        { kind: SmellKind.SmellSkippedTest, file: 'internal/services/gitignore_test.go', line: 156, pattern: 't.Skip', text: 't.Skipf()' },
      ],
    });

    expect(verdictOf(item, 'main', [item])).toEqual({
      tone: 'ok',
      title: 'Ready to merge',
      look: 1,
      sentence: 'Merges cleanly into main, tests pass and Claude found nothing. Look at the 2 skipped tests.',
    });
    expect(checksOf(item, 'main').map((check) => [check.mark, check.name, check.outcome, check.aside])).toEqual([
      ['ok', 'Trial merge', 'Merges cleanly into main', ''],
      ['ok', 'Tests', 'Passed in 3 min 7 s', 'go test, lint, ng test, ng build, golangci-lint · WSL (Ubuntu-24.04)'],
      ['warn', 'Lowered the bar?', '2 skipped tests in internal/services/gitignore_test.go', ''],
      ['claude', "Claude's review", 'Hardens .gitignore handling.', 'no findings'],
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

  it('zegt dat er geen testcommando is, en wat Claude zwaar vond', () => {
    const item = queueItem('one', { review: { summary: 'Adds a retry.', findings: [{ severity: 'warning', file: 'sync.go', line: 12, message: 'Leftover debug print.' }] } });

    expect(verdictOf(item, 'main', [item])).toEqual(
      expect.objectContaining({ look: 1, sentence: 'Merges cleanly into main and Claude found 1 warning.' }),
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
