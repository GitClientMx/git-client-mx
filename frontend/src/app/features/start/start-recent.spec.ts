import { RecentRepository } from '../../core/wails/backend';
import { missingText, parentOf, recentList, whenText } from './start-recent';

function recent(path: string, exists = true): RecentRepository {

  return { name: path.split('\\').pop() ?? path, path, exists, openedAt: new Date('2026-11-27T19:25:00') };
}

const LIST = [
  recent('C:\\projects\\git-client-mx'),
  recent('C:\\projects\\git-client-mx\\.claude\\worktrees\\nov-27'),
  recent('C:\\projects\\summarize'),
  recent('C:\\projects\\git-client-mx\\.claude\\worktrees\\issue-12', false),
  recent('C:\\projects\\git-client-mx\\.task\\dossier-demo'),
  recent('C:\\projects\\other\\.claude\\worktrees\\loose'),
  recent('C:\\old\\gone', false),
];

describe('recentList', () => {
  it('zet worktrees onder hun repository, en de verdwenen mappen apart', () => {
    const list = recentList(LIST);

    expect(list.groups.map((group) => [group.repository.name, group.kind, group.worktrees.map((item) => `${item.relative} (${item.kind})`)])).toEqual([
      ['git-client-mx', '', ['.claude\\worktrees\\nov-27 (worktree)', '.task\\dossier-demo (in .task)']],
      ['summarize', '', []],
      ['loose', 'worktree', []],
    ]);
    expect(list.missing.map((item) => item.name)).toEqual(['issue-12', 'gone']);
  });

  it('filtert op naam en map, zonder de verdwenen mappen', () => {
    const list = recentList(LIST, 'NOV');

    expect(list.groups.map((group) => group.repository.name)).toEqual(['nov-27']);
    expect(list.missing).toEqual([]);
  });

  it('herkent de mappen van worktrees', () => {
    expect(parentOf('C:\\p\\x\\.claude\\worktrees\\a')).toEqual({ root: 'C:\\p\\x', kind: 'worktree', relative: '.claude\\worktrees\\a' });
    expect(parentOf('/home/m/x/.task/b')).toEqual({ root: '/home/m/x', kind: 'in .task', relative: '.task/b' });
    expect(parentOf('C:\\p\\x')).toBeNull();
  });
});

describe('whenText en missingText', () => {
  it('zegt de tijd zoals mensen hem zeggen', () => {
    const now = new Date('2026-11-27T21:00:00');

    expect(whenText(new Date('2026-11-27T20:25:00'), now)).toBe('today 20:25');
    expect(whenText(new Date('2026-11-26T09:10:00'), now)).toBe('yesterday 09:10');
    expect(whenText(new Date('2026-11-24T17:56:00'), now)).toBe('24 Nov');
    expect(whenText(new Date('2025-03-02T10:00:00'), now)).toBe('2 Mar 2025');
  });

  it('noemt hoeveel mappen er niet meer zijn, en of het vooral worktrees waren', () => {
    expect(missingText([recent('C:\\p\\x\\.claude\\worktrees\\a', false), recent('C:\\p\\x\\.claude\\worktrees\\b', false)])).toBe(
      '2 folders no longer exist · removed worktrees',
    );
    expect(missingText(LIST.filter((item) => !item.exists))).toBe('2 folders no longer exist');
    expect(missingText([recent('C:\\old\\gone', false)])).toBe('1 folder no longer exists');
  });
});
