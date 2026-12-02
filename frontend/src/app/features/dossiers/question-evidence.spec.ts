import { AgentState, PromptState } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { agentWorktree, terminal } from '../../testing/fake-backend';
import { agentQuestion, agentTerminal, chosenAnswer, questionEvidence, questionSteps } from './question-evidence';

const AT = new Date('2026-11-22T10:00:00Z');

describe('question-evidence', () => {

  it('haalt de vraag en de opties uit de melding, alleen zolang de agent wacht of vastzit', () => {
    const waiting = agentWorktree('api-docs', { status: {
      state: AgentState.AgentWaiting, message: ' RFC 9457 or { error }? ', options: ['RFC 9457', 'Keep { error }'], plan: [], step: 0, checks: [], at: AT,
    } });

    expect(agentQuestion(waiting)).toEqual({ text: 'RFC 9457 or { error }?', options: ['RFC 9457', 'Keep { error }'], blocked: false, at: AT });
    expect(agentQuestion(agentWorktree('x', { status: {
      state: AgentState.AgentBlocked, message: '', options: [], plan: [], step: 0, checks: [], at: AT,
    } }))?.text).toBe('I cannot continue without your help.');
    expect(agentQuestion(agentWorktree('x', { status: { state: AgentState.AgentWorking, message: 'busy', options: [], plan: [], step: 0, checks: [], at: AT } }))).toBeNull();
    expect(agentQuestion(agentWorktree('x'))).toBeNull();
    expect(agentQuestion(null)).toBeNull();
  });

  it('zet Asks you aan de beurt', () => {
    expect(stepSummary(questionSteps())).toBe('Asks you · 2 of 4');
  });

  it('zegt waar het antwoord heen gaat: de terminal in de app, of het klembord', () => {
    const worktree = agentWorktree('api-docs', { ahead: 2, subject: 'Write OpenAPI for stations', changed: 3 });
    const running = terminal({ path: worktree.path.toUpperCase(), running: true, prompt: PromptState.$zero });

    expect(agentTerminal({ worktree, terminals: [running] })).toBe(running);
    expect(questionEvidence({ worktree, terminals: [running] }).map((item) => item.heading)).toEqual([
      'Runs in this app',
      '2 commits so far',
      '3 files changed, not committed',
    ]);
    expect(questionEvidence({ worktree, terminals: [{ ...running, running: false }] })[0].heading).toBe('Not running in this app');
  });

  it('zet een agent die vastzit en een botsing bovenaan', () => {
    const worktree = agentWorktree('api-docs', {
      ahead: 0,
      status: { state: AgentState.AgentBlocked, message: '', options: [], plan: [], step: 0, checks: [], at: AT },
      editing: [{ name: 'rate-limit', path: 'C:\\x', files: ['src/api/server.ts'] }],
    });

    expect(questionEvidence({ worktree, terminals: [] }).map((item) => item.heading)).toEqual([
      'The agent is stuck',
      'rate-limit edits the same files',
      'Not running in this app',
    ]);
  });

  it('verstuurt de gekozen optie, of anders de eigen tekst', () => {
    expect(chosenAnswer(['A', 'B'], 1, 'eigen')).toBe('B');
    expect(chosenAnswer(['A', 'B'], -1, '  eigen  ')).toBe('eigen');
    expect(chosenAnswer([], 0, 'eigen')).toBe('eigen');
  });
});
