import { describe, expect, it } from 'vitest';

import { ChangeKind, FileStatus } from '../../core/wails/backend';
import { file as statusFile } from '../../testing/fake-backend';
import { isTestPath, proposeGroups } from './work-groups';

function file(path: string): FileStatus {

  return statusFile(path, { unstaged: ChangeKind.ChangeModified });
}

describe('proposeGroups', () => {
  it('zet een test in de groep van de code in dezelfde map, met de code eerst', () => {
    const groups = proposeGroups([file('internal/services/a_test.go'), file('internal/services/a.go'), file('internal/git/b.go')]);

    expect(groups.map((group) => group.id)).toEqual(['internal/services', 'internal/git']);
    expect(groups[0].paths).toEqual(['internal/services/a.go', 'internal/services/a_test.go']);
  });

  it('maakt van pakketbestanden en documentatie een eigen commit', () => {
    const groups = proposeGroups([file('package.json'), file('frontend/package-lock.json'), file('docs/a.md'), file('README.md')]);

    expect(groups.map((group) => [group.label, group.paths])).toEqual([
      ['Dependencies', ['package.json', 'frontend/package-lock.json']],
      ['Documentation', ['docs/a.md', 'README.md']],
    ]);
  });

  it('ziet een feature van de frontend als één groep', () => {
    const groups = proposeGroups([file('frontend/src/app/features/dossiers/a.ts'), file('frontend/src/app/features/dossiers/sub/b.ts'), file('frontend/src/app/features/review/c.ts')]);

    expect(groups.map((group) => group.label)).toEqual(['features/dossiers', 'features/review']);
    expect(groups[0].paths).toHaveLength(2);
  });

  it('laat bestanden weg die buiten de commit blijven', () => {
    const groups = proposeGroups([file('a/x.go'), file('local.env')], ['local.env']);

    expect(groups.flatMap((group) => group.paths)).toEqual(['a/x.go']);
  });

  it('kent tests aan hun achtervoegsel', () => {
    expect(isTestPath('a/b.spec.ts')).toBe(true);
    expect(isTestPath('a/b.ts')).toBe(false);
  });
});
