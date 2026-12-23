import { BranchInfo } from '../../core/wails/backend';
import { branchRows, chips, deleteWhere, groupOf, placeLines, rowState, summary } from './branch-rows';

function branch(name: string, extra: Partial<BranchInfo> = {}): BranchInfo {

  return {
    name,
    remote: name.includes('/') && !name.startsWith('ontwerp/'),
    current: false,
    commit: 'a'.repeat(40),
    upstream: '',
    upstreamGone: false,
    ahead: 0,
    behind: 0,
    subject: name,
    commitTime: new Date('2026-11-23T10:00:00Z'),
    baseAhead: 0,
    baseBehind: 0,
    sameChange: false,
    ...extra,
  };
}

describe('branch-rows', () => {
  const list = [
    branch('main', { current: true, upstream: 'origin/main', ahead: 11, commitTime: new Date('2026-11-24T00:00:00Z') }),
    branch('origin/main', { remote: true, commit: 'b'.repeat(40), baseBehind: 11 }),
    branch('codeberg/main', { remote: true, commit: 'c'.repeat(40), baseBehind: 15 }),
    branch('ontwerp/worktrees', { upstream: 'origin/ontwerp/worktrees' }),
    branch('origin/ontwerp/worktrees', { remote: true }),
    branch('origin/agent/fix', { remote: true, commit: 'd'.repeat(40), baseAhead: 3, commitTime: new Date('2026-11-23T12:00:00Z') }),
  ];

  it('markeert een branch waarvan al het eigen werk onder een andere hash in de huidige branch zit', () => {
    const rows = branchRows([
      ...list,
      branch('opnieuw-gepickt', { baseAhead: 2, sameChange: true }),
      branch('half', { baseAhead: 2, sameChange: true }),
      branch('origin/half', { remote: true, baseAhead: 3, sameChange: false }),
    ], ['origin', 'codeberg']);
    const same = (name: string): boolean | undefined => rows.find((row) => row.name === name)?.sameChange;

    expect(same('opnieuw-gepickt')).toBe(true);
    expect(same('half')).toBe(false);
    expect(same('agent/fix')).toBe(false);
    expect(same('main')).toBe(false);
  });

  it('voegt lokaal en remote samen tot één regel per naam, de nieuwste eerst', () => {
    const rows = branchRows(list, ['origin', 'codeberg']);

    expect(rows.map((row) => `${row.name} ${groupOf(row)} ${row.remotes.map((place) => place.where).join(',')}`)).toEqual([
      'main current origin,codeberg',
      'agent/fix progress origin',
      'ontwerp/worktrees merged origin',
    ]);
    expect(rows[1].agent).toBe(true);
    expect(rows[1].local).toBeNull();
  });

  it('zegt per plek hoe hij erbij staat', () => {
    const rows = branchRows(list, ['origin', 'codeberg']);

    expect(chips(rows[0]).map((chip) => chip.text)).toEqual(['● here', 'origin · 11 to push', 'codeberg · 15 to push']);
    expect(chips(rows[2]).map((chip) => `${chip.text} ${chip.tone}`)).toEqual(['here local', 'origin same']);
  });

  it('vat alles samen in één zin', () => {
    expect(summary(branchRows(list, ['origin', 'codeberg']), 'main')).toBe(
      '1 branch with work not in main · 1 merged into main and can go · origin is 11 commits behind main, codeberg 15',
    );
    expect(summary(branchRows(list.slice(0, 3), ['origin', 'codeberg']), 'main')).toBe('main is the only branch with work of its own · origin is 11 commits behind main, codeberg 15');
  });

  it('zegt waar de branch staat en welke knop er bij elke plek hoort', () => {
    const rows = branchRows(list, ['origin', 'codeberg']);
    const line = (place: ReturnType<typeof placeLines>[number]): string => `${place.where}: ${place.state} [${place.action}] ${place.act.kind}`;

    expect(placeLines(rows[0], ['origin', 'codeberg']).map(line)).toEqual([
      'here: checked out, aaaaaaa [] none',
      'origin: 11 commits behind (tracked) [Push] push',
      'codeberg: 15 commits behind [Push here too] push-to',
    ]);
    expect(placeLines(rows[1], ['origin', 'codeberg']).map(line)).toEqual([
      'here: not here [Check out] checkout',
      'origin: ddddddd [] none',
      'codeberg: not there [] push-to',
    ]);
  });

  it('zegt per rij hoe hij ervoor staat en waar Delete hem weghaalt', () => {
    const rows = branchRows(list, ['origin', 'codeberg']);

    expect(rows.map((row) => rowState(row, 'main'))).toEqual(['', '3 commits ahead', 'merged']);
    expect(deleteWhere(rows[1])).toBe('on origin');
    expect(deleteWhere(rows[2])).toBe('here and on origin');
  });
});
