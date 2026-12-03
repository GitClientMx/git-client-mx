import { RiskLevel } from '../../core/wails/backend';
import { file, HEAD, status, worktree } from '../../testing/fake-backend';
import { hotspot } from '../../testing/fake-hotspots';
import { allClearText, buildIdeas, cleanTemplates, hotspotTask, IdeaSources, nameFromTask, planProgress, todayItems } from './dossier-start-text';

function sources(overrides: Partial<IdeaSources> = {}): IdeaSources {

  return { issues: [], worktrees: [], routines: [], lessons: [], hotspots: [], ...overrides };
}

function routine(id: string, title: string, due: boolean): IdeaSources['routines'][number] {

  const quiet = { pausedReason: '', openBranch: '', openState: '', lastRun: null, lastResult: '', rejected: 0, whyNot: '' };

  return { id, title, task: '', builtin: true, paused: false, schedule: 'daily', due, canRun: true, ...quiet };
}

const ISSUE = { number: 142, url: 'https://example.test/142', title: 'Crash on an empty repository', author: 'martijn', comments: 2, updated: '' };

describe('dossier-start-text', () => {
  it('maakt ideeën uit issues zonder agent, routines die aan de beurt zijn, lessen en een riskante hotspot', () => {
    const ideas = buildIdeas(sources({
      issues: [ISSUE, { ...ISSUE, number: 7, title: 'Has an agent' }],
      worktrees: [worktree({ name: 'issue-7', branch: 'agent/issue-7' })],
      routines: [routine('r1', 'Prepare a release', true), routine('r2', 'Not due', false)],
      lessons: [{ key: 'smell:skipped-test', kind: 'smell', label: 'skipped-test', eventIds: ['1', '2', '3'], count: 3, enough: true }],
      hotspots: [hotspot({ path: 'internal/a.go', risk: RiskLevel.RiskMedium }), hotspot({ path: 'internal/settings.go', commits: 31, fixes: 9, risk: RiskLevel.RiskHigh })],
    }));

    expect(ideas.map((idea) => [idea.source, idea.title, idea.action])).toEqual([
      ['issue', 'Crash on an empty repository', 'Give to an agent'],
      ['routine', 'Prepare a release', 'Run now'],
      ['lessons', '1 pattern in your notes is ready for a rule', 'Open Lessons'],
      ['hotspot', 'settings.go changed in 31 commits with 9 fixes', 'Ask for a refactor'],
    ]);
    expect(ideas[0].tag).toBe('issue #142');
    expect(ideas[0].detail).toBe('by martijn · 2 comments · no agent yet');
    expect(ideas[2].detail).toBe('skips tests to get a branch through');
  });

  it('heeft geen ideeën zonder bronnen', () => {
    expect(buildIdeas(sources())).toEqual([]);
  });

  it('schrijft een refactor-opdracht voor een hotspot', () => {
    expect(hotspotTask(hotspot({ path: 'a/b.go', commits: 12, fixes: 1 }))).toContain('Refactor a/b.go: it changed in 12 commits, 1 fix among them.');
  });

  it('kiest de opdrachten die schoon landden, dezelfde tekst samen', () => {
    const record = (id: string, task: string, rounds: number, day: number, label = ''): Parameters<typeof cleanTemplates>[0][number] => ({
      id, branch: `agent/${id}`, path: '', task, label, model: '', created: new Date(2026, 11, day), outcome: 'merged', rounds, finished: new Date(0), base: '', outside: false,
    });

    expect(cleanTemplates([record('a', 'Write a test', 0, 1, 'test'), record('b', 'Write a test', 0, 2), record('c', 'Fix it', 2, 3), record('d', 'Docs', 0, 3)])).toEqual([
      { task: 'Write a test', label: 'test', clean: 2 },
      { task: 'Docs', label: '', clean: 1 },
    ]);
  });

  it('houdt alleen wat vandaag gebeurde', () => {
    const now = new Date(2026, 11, 3, 15);
    const item = (id: string, at: Date): Parameters<typeof todayItems>[0][number] => ({ id, kind: 'commit' as never, title: id, at, blocked: '' });

    expect(todayItems([item('today', new Date(2026, 11, 3, 9)), item('yesterday', new Date(2026, 11, 2, 9))], now).map((entry) => entry.id)).toEqual(['today']);
  });

  it('zegt in de groene regel hoe het ervoor staat', () => {
    const tracked = (ahead: number, behind: number): ReturnType<typeof status> => ({ ...status([]), upstream: 'origin/main', ahead, behind });

    expect(allClearText(1, tracked(0, 0))).toBe('1 agent is working; main is up to date with origin/main.');
    expect(allClearText(0, tracked(2, 0))).toBe('No agent is running; main has 2 commits to push.');
    expect(allClearText(2, tracked(0, 3))).toBe('2 agents are working; main is 3 commits behind origin/main.');
    expect(allClearText(0, { ...status([file('a')]), head: HEAD, upstream: '' })).toBe('No agent is running; main has no upstream.');
    expect(allClearText(0, null)).toBe('No agent is running.');
  });

  it('maakt een naam uit de opdracht, en een nummer als hij al bestaat', () => {
    expect(nameFromTask('Fix the crash when a new empty repository is opened')).toBe('fix-crash-when-new');
    expect(nameFromTask('Voeg één test toe aan de parser')).toBe('voeg-test-toe-aan');
    expect(nameFromTask('Fix the crash', ['fix-crash', 'fix-crash-2'])).toBe('fix-crash-3');
    expect(nameFromTask('   ')).toBe('');
  });

  it('leest de voortgang uit het plan van een agent', () => {
    expect(planProgress(['a', 'b', 'c'], 2)).toEqual({ step: 2, total: 3, now: 'b' });
    expect(planProgress(['a'], 5)).toEqual({ step: 1, total: 1, now: 'a' });
    expect(planProgress([], 1)).toBeNull();
  });
});
