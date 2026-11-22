import { RecentRepository } from '../../core/wails/backend';
import { menuRecent } from './repository-menu';

function recent(path: string, exists = true): RecentRepository {

  return { name: path.split('/').pop() ?? path, path, exists, openedAt: new Date('2026-11-20T10:00:00Z') };
}

describe('menuRecent', () => {
  it('laat mappen weg die er niet meer zijn en de repository die al open is', () => {
    const list = [recent('/p/open'), recent('/p/weg', false), recent('/p/een'), recent('/p/twee')];

    expect(menuRecent(list, '/p/open').map((r) => r.path)).toEqual(['/p/een', '/p/twee']);
  });

  it('toont hooguit acht repositories', () => {
    const list = Array.from({ length: 12 }, (_, index) => recent(`/p/r${index}`));

    expect(menuRecent(list, undefined)).toHaveLength(8);
  });

  it('laat de volgorde zoals de store hem geeft', () => {
    expect(menuRecent([recent('/p/b'), recent('/p/a')], undefined).map((r) => r.path)).toEqual(['/p/b', '/p/a']);
  });
});
