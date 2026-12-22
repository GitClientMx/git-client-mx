import { AgentState, QueueState } from '../../core/wails/backend';
import { agentWorktree, queueItem } from '../../testing/fake-backend';
import { AttemptSource, compareRows, decisionAdvice, decisionSteps } from './attempt-compare';

describe('attempt-compare', () => {
  const test = { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 1000, wsl: false, distro: '', quick: false };

  /** Een poging met nummer `attempt`, en zijn staat in de wachtrij of `null`. */
  function source(attempt: number, state: QueueState | null, overrides: Parameters<typeof agentWorktree>[1] = {}): AttemptSource {

    const worktree = agentWorktree(`fix-${attempt}`, { attempt, ...overrides });

    return { worktree, item: state === null ? null : queueItem(`fix-${attempt}`, { state, test: state === QueueState.QueueReady ? test : null }), ran: '5 min' };
  }

  it('raadt aan wat je nu het best doet', () => {
    expect(decisionAdvice([source(1, null, { ahead: 0 }), source(2, null, { ahead: 0 })]))
      .toBe('No attempt has commits yet. Wait until the agents have committed their work.');
    expect(decisionAdvice([source(1, null), source(2, null)]))
      .toBe('No attempt is tested yet. Test all in the merge queue runs the tests and a review on each, so you can compare them before you pick.');
    expect(decisionAdvice([source(1, QueueState.QueueFailed), source(2, QueueState.QueueTesting)]))
      .toBe('No attempt passed the merge queue yet. Compare what each changed, or wait for the tests that are still running.');
    expect(decisionAdvice([source(1, QueueState.QueueReady), source(2, QueueState.QueueFailed)])).toBe('Attempt 1 is tested and ready.');
    expect(decisionAdvice([source(1, QueueState.QueueReady), source(2, QueueState.QueueReady), source(3, null)]))
      .toBe('Attempt 1 and attempt 2 are tested and ready: compare their size and review. Attempt 3 is not tested yet: wait to compare them, or pick now.');
  });

  it('toont de agent alleen als de pogingen verschillende agents hebben', () => {
    const same = [{ ...source(1, null), agent: 'Claude Code' }, { ...source(2, null), agent: 'Claude Code' }];
    const mixed = [{ ...source(1, null), agent: 'Claude Code · Opus' }, { ...source(2, null), agent: 'Codex' }];

    expect(compareRows(same, 'main').map((row) => row.key)).not.toContain('agent');
    expect(compareRows(mixed, 'main')[0]).toEqual({
      key: 'agent',
      label: 'Agent',
      cells: [{ text: 'Claude Code · Opus', tone: 'plain', title: '' }, { text: 'Codex', tone: 'plain', title: '' }],
    });
  });

  it('zet de stappen van de opdracht op een rij', () => {
    const done = decisionSteps([source(1, QueueState.QueueReady), source(2, QueueState.QueueFailed)], 'main');

    expect(done).toEqual([
      { label: 'Agents worked', state: 'done' },
      { label: 'Tested', state: 'done' },
      { label: 'You pick', state: 'you' },
      { label: 'Merge into main', state: 'todo' },
    ]);
    expect(decisionSteps([source(1, null, { ahead: 0 }), source(2, null, { ahead: 0 })], 'main')[1]).toEqual({ label: 'Tested', state: 'todo' });
    expect(decisionSteps([source(1, null, { locked: true }), source(2, null)], 'main').slice(0, 2)).toEqual([
      { label: '1 of 2 agents working', state: 'busy' },
      { label: 'Tested 0 of 2', state: 'todo' },
    ]);
  });

  it('toont alleen een balkje bij een poging met eigen commits', () => {
    const changes = compareRows([source(1, null, { stat: { files: 2, added: 30, deleted: 10 } }), source(2, null, { ahead: 0, stat: null })], 'main')
      .find((row) => row.key === 'changes');

    expect(changes?.cells.map((cell) => [cell.text, cell.size])).toEqual([['2 files, +30 −10', 1], ['No commits yet', undefined]]);
  });

  it('toont Uncommitted, Conflicts en wat de agent zei alleen als een poging het heeft', () => {
    const plain = compareRows([source(1, null), source(2, null)], 'main').map((row) => row.key);

    expect(plain).toEqual(['approach', 'changes', 'commits', 'ran', 'queue', 'tests', 'rounds', 'review', 'smells']);

    const busy = compareRows([
      source(1, null, { changed: 2, conflicts: ['a.ts'], status: { state: AgentState.AgentWorking, message: 'Half way', options: [], plan: [], step: 0, checks: [], at: new Date() } }),
      source(2, null),
    ], 'main');

    expect(busy.map((row) => row.key)).toEqual(['approach', 'changes', 'commits', 'uncommitted', 'ran', 'queue', 'tests', 'rounds', 'review', 'smells', 'conflicts', 'agent']);
    expect(busy.find((row) => row.key === 'conflicts')?.cells.map((cell) => [cell.text, cell.tone])).toEqual([['1 file with main', 'bad'], ['None', 'muted']]);
    expect(busy.find((row) => row.key === 'agent')?.cells.map((cell) => cell.text)).toEqual(['Half way', '–']);
  });
});
