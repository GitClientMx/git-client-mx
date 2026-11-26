import { BranchInfo } from '../../core/wails/backend';
import { branchRows } from '../branches/branch-rows';
import { branchChoices, switchOutlook } from './branch-choices';

const NOW = new Date('2026-11-24T12:00:00Z');

function branch(name: string, overrides: Partial<BranchInfo> = {}): BranchInfo {

  return {
    name,
    remote: false,
    current: false,
    commit: 'a'.repeat(40),
    upstream: '',
    upstreamGone: false,
    ahead: 0,
    behind: 0,
    subject: `Laatste van ${name}`,
    commitTime: new Date('2026-11-24T10:00:00Z'),
    baseAhead: 0,
    baseBehind: 0,
    sameChange: false,
    ...overrides,
  };
}

const ROWS = branchRows(
  [
    branch('main', { current: true }),
    branch('origin/main', { remote: true }),
    branch('ontwerp/compare', { baseAhead: 3, commitTime: new Date('2026-11-24T11:00:00Z') }),
    branch('origin/ontwerp/compare', { remote: true, baseAhead: 3, commitTime: new Date('2026-11-24T11:00:00Z') }),
    branch('origin/ontwerp/search', { remote: true, baseAhead: 1 }),
    branch('agent/rate-limit', { baseAhead: 2, commitTime: new Date('2026-11-24T09:00:00Z') }),
    branch('ontwerp/oud'),
  ],
  ['origin'],
);

const WORKTREES = [{ branch: 'agent/rate-limit', path: 'C:\\wt\\rate-limit', current: false }];

describe('branchChoices', () => {
  it('toont één regel per branch, zonder de huidige, met waar hij staat; de gemergede pas op verzoek', () => {
    const model = branchChoices(ROWS, '', false, WORKTREES, 'main', NOW);

    expect(model.groups.map((group) => group.id)).toEqual(['progress']);
    expect(model.groups[0].choices.map((choice) => [choice.name, choice.kind, choice.places.map((place) => place.text)])).toEqual([
      ['ontwerp/compare', 'switch', ['here', 'origin']],
      ['ontwerp/search', 'checkout', ['origin']],
      ['agent/rate-limit', 'worktree', ['here', 'Agent']],
    ]);
    expect(model.merged).toBe(1);
    expect(model.create).toBeNull();
  });

  it('zegt per regel hoeveel commits, de laatste commit en hoe lang geleden', () => {
    const [compare, search, agent] = branchChoices(ROWS, '', false, WORKTREES, 'main', NOW).groups[0].choices;

    expect(compare.sub).toBe('3 commits · Laatste van ontwerp/compare · 1 h ago');
    expect(search.sub).toBe('1 commit · only on origin · 2 h ago');
    expect(search.ref).toBe('origin/ontwerp/search');
    expect(agent.sub).toBe('In a worktree · Laatste van agent/rate-limit · 3 h ago');
    expect(agent.worktree).toBe('C:\\wt\\rate-limit');
  });

  it('toont de gemergede branches als erom gevraagd is, of zodra er getypt wordt', () => {
    expect(branchChoices(ROWS, '', true, [], 'main', NOW).groups.map((group) => group.title)).toEqual(['In progress', 'Merged into main']);

    const typed = branchChoices(ROWS, 'oud', false, [], 'main', NOW);

    expect(typed.groups.map((group) => group.choices.map((choice) => choice.name))).toEqual([['ontwerp/oud']]);
    expect(typed.groups[0].id).toBe('merged');
  });

  it('zoekt ook op de remote ervoor, en maakt daar geen nieuwe branch van', () => {
    const model = branchChoices(ROWS, 'origin/ontwerp', false, [], 'main', NOW);

    expect(model.groups[0].choices.map((choice) => choice.name)).toEqual(['ontwerp/compare', 'ontwerp/search']);
    expect(model.create).toBeNull();
  });

  it('biedt een nieuwe branch aan met een naam die nog niet bestaat', () => {
    expect(branchChoices(ROWS, 'feature/login', false, [], 'main', NOW).create).toEqual(
      expect.objectContaining({ kind: 'create', name: 'feature/login', sub: 'From main, where you are now' }),
    );
    expect(branchChoices(ROWS, 'ontwerp/compare', false, [], 'main', NOW).create).toBeNull();
    expect(branchChoices(ROWS, 'twee woorden', false, [], 'main', NOW).create).toBeNull();
    expect(branchChoices(ROWS, 'ontwerp/', false, [], 'main', NOW).create).toBeNull();
  });
});

describe('switchOutlook', () => {
  it('noemt de gewijzigde bestanden die de andere branch ook anders heeft', () => {
    expect(switchOutlook(['a.ts', 'b.ts'], ['b.ts', 'c.ts'], true)).toEqual({ changed: 2, clashes: ['b.ts'], complete: true });
    expect(switchOutlook(['a.ts'], [], false)).toEqual({ changed: 1, clashes: [], complete: false });
  });
});
