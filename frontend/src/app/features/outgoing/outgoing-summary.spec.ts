import { Outgoing, OutgoingCommit, RiskLevel } from '../../core/wails/backend';
import { hotspot } from '../../testing/fake-hotspots';
import { areas, checks, days, hotFiles, worst } from './outgoing-summary';

function commit(hash: string, when: string, extra: Partial<OutgoingCommit> = {}): OutgoingCommit {

  return { hash: hash.repeat(40), parents: ['0'.repeat(40)], subject: hash, authorName: 'Ann', when: new Date(when), added: 1, deleted: 0, files: 1, signed: false, agent: false, ...extra };
}

function outgoing(extra: Partial<Outgoing> = {}): Outgoing {

  return {
    branch: 'main',
    upstream: 'origin/main',
    remote: 'origin',
    base: '0'.repeat(40),
    behind: 0,
    commits: [commit('a', '2026-11-24T00:05:00'), commit('b', '2026-11-23T21:00:00', { parents: ['0'.repeat(40), '1'.repeat(40)], agent: true })],
    truncated: false,
    files: [
      { path: 'frontend/src/app/features/blame/blame-page.ts', added: 200, deleted: 30, binary: false },
      { path: 'frontend/src/app/features/blame/blame-aside.ts', added: 180, deleted: 0, binary: false },
      { path: 'internal/git/outgoing.go', added: 120, deleted: 0, binary: false },
      { path: 'README.md', added: 2, deleted: 1, binary: false },
      { path: 'docs/logo.png', added: 0, deleted: 0, binary: true },
    ],
    added: 502,
    deleted: 31,
    secrets: [],
    secretsPartial: false,
    ...extra,
  };
}

describe('outgoing-summary', () => {
  it('groepeert de bestanden per map, de meest veranderde eerst', () => {
    expect(areas(outgoing().files).map((area) => `${area.path} ${area.files.length} +${area.added}`)).toEqual([
      'frontend/src/app/features/blame 2 +380',
      'internal/git 1 +120',
      'README.md 1 +2',
      'docs 1 +0',
    ]);
  });

  it('zegt per controle wat er speelt', () => {
    const hot = hotFiles(outgoing(), [hotspot({ path: 'internal/git/outgoing.go', risk: RiskLevel.RiskHigh }), hotspot({ path: 'elders.go', risk: RiskLevel.RiskHigh })]);
    const list = checks(outgoing(), hot);

    expect(list.map((check) => `${check.kind} ${check.title}`)).toEqual([
      'ok Fast-forward',
      'ok No secrets',
      'info 1 binary file',
      'warn 1 hotspot touched',
      'info 1 merge and 1 commit by an agent',
      'info Not signed',
    ]);
    expect(list[3].detail).toContain('outgoing.go (high)');
    expect(worst(list)).toBe('warn');
  });

  it('waarschuwt als de remote verder is, of als er een geheim meegaat', () => {
    const list = checks(
      outgoing({
        behind: 2,
        secrets: [{ path: 'config.go', line: 4, kind: 'GitHub token', masked: 'ghp_••••', low: false, key: 'k', searchable: true, commit: '' }],
      }),
      [],
    );

    expect(list[0]).toMatchObject({ kind: 'danger', title: "origin/main has 2 commits you don't have" });
    expect(list[1]).toMatchObject({ kind: 'danger', title: '1 possible secret' });
    expect(list[1].detail).toContain('GitHub token in config.go:4');
    expect(worst(list)).toBe('danger');
  });

  it('geeft geen vinkje als niet elke commit op geheimen is nagelopen', () => {
    const check = checks(outgoing({ secretsPartial: true }), [])[1];

    expect(check).toMatchObject({ kind: 'warn', title: 'Not all commits checked for secrets' });
  });

  it('zet de commits per dag', () => {
    const grouped = days(outgoing().commits, new Date('2026-11-24T10:00:00'));

    expect(grouped.map((day) => `${day.label} ${day.commits.length}`)).toEqual(['Today 1', 'Yesterday 1']);
  });
});
