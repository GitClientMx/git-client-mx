import { QueueState, ScopeReason } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { agentWorktree, mergeDossier, queueItem } from '../../testing/fake-backend';
import { askedText, reviewEvidence, reviewSteps, ReviewSources } from './review-evidence';

const PASSED = { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 4000, wsl: false, distro: '', quick: false };

function sources(overrides: Partial<ReviewSources> = {}): ReviewSources {

  return { worktree: agentWorktree('rate-limit'), dossier: mergeDossier('rate-limit'), queue: null, base: 'main', ...overrides };
}

describe('review-evidence', () => {

  it('slaat Tested over buiten de wachtrij, en zet je dan aan zet', () => {
    const steps = reviewSteps(sources());

    expect(steps.map((s) => s.state)).toEqual(['done', 'done', 'skipped', 'current', 'todo']);
    expect(stepSummary(steps)).toBe('You review · 4 of 5');
  });

  it('wacht met reviewen zolang de wachtrij test of de tests faalden', () => {
    expect(stepSummary(reviewSteps(sources({ queue: queueItem('rate-limit', { state: QueueState.QueueTesting }) })))).toBe('Tested · 3 of 5');
    expect(stepSummary(reviewSteps(sources({ queue: queueItem('rate-limit', { state: QueueState.QueueFailed, test: { ...PASSED, passed: false } }) })))).toBe('Tested · 3 of 5');
    expect(stepSummary(reviewSteps(sources({ queue: queueItem('rate-limit', { test: PASSED }) })))).toBe('You review · 4 of 5');
  });

  it('slaat Asked over als de agent geen vraag vastlegde', () => {
    expect(reviewSteps(sources({ dossier: mergeDossier('rate-limit', { requests: [] }) }))[0].state).toBe('skipped');
  });

  it('zet wat tegenhoudt bovenaan, dan wat geruststelt, dan wat de agent meldde', () => {
    const worktree = agentWorktree('rate-limit', { conflicts: ['src/api/server.ts'], overlaps: [{ name: 'api-docs', path: 'C:\\x', files: ['src/api/server.ts'] }] });
    const queue = queueItem('rate-limit', {
      test: PASSED,
      review: { summary: '', findings: [{ severity: 'warning', file: 'src/api/server.ts', line: 24, message: 'Leaks the error text' }], smells: [] },
    });
    const dossier = mergeDossier('rate-limit', { scope: { named: ['src/api/rate-limit.ts'], outside: [{ path: 'test/cache.test.ts', reason: ScopeReason.$zero }] } });
    const evidence = reviewEvidence(sources({ worktree, queue, dossier }));

    expect(evidence.map((item) => item.heading)).toEqual([
      'Conflicts with main',
      'AI review: 1 remark',
      'Outside the request',
      'Overlaps with api-docs',
      'Tests passed',
      'What the agent reported',
    ]);
    expect(evidence[0].detail).toBe('server.ts');
    expect(evidence[2].detail).toBe('1 file outside the files the request names: cache.test.ts');
    expect(evidence.at(-1)?.detail).toBe('Rate limiting works, tests pass');
  });

  it('noemt de werkmap van de tab "your working copy", niet bij de naam van de map', () => {
    const worktree = agentWorktree('rate-limit', { editing: [{ name: 'demo', path: 'C:\\projects\\demo', files: ['src/api/server.ts'] }] });
    const headings = reviewEvidence(sources({ worktree, own: 'C:\\projects\\demo' })).map((item) => item.heading);

    expect(headings[0]).toBe('Your working copy edits the same files');
  });

  it('zegt dat er nog niet getest is, en dat de merge schoon gaat', () => {
    const headings = reviewEvidence(sources()).map((item) => item.heading);

    expect(headings).toEqual(['Merges cleanly into main', 'Not tested yet', 'What the agent reported']);
  });

  it('geeft de vraag uit de notities, met hoeveel er later bij kwamen', () => {
    expect(askedText(mergeDossier('a'))).toBe('Add rate limiting to the login');
    expect(askedText(mergeDossier('a', { requests: [] }))).toBe('');

    const two = mergeDossier('a', { requests: [{ request: 'One', approaches: [], commits: [], inherited: false }, { request: 'Two', approaches: [], commits: [], inherited: false }] });

    expect(askedText(two)).toBe('One (and 1 later request)');
    expect(askedText(null)).toBe('');

    // Op een andere agent gebouwd: diens vraag is niet wat je deze vroeg.
    const below = { request: 'Lay a safety net', approaches: [], commits: ['a'], inherited: true };

    expect(askedText(mergeDossier('a', { requests: [below] }))).toBe('');
    expect(askedText(mergeDossier('a', { requests: [below, { request: 'Mine', approaches: [], commits: ['b'], inherited: false }] }))).toBe('Mine');
  });
});
