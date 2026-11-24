import { RunInfo } from '../../core/wails/backend';
import { fixedBy, greenSince, groupRuns, lanesOf, shortTime } from './repository-runs';

function run(sha: string, name: string, state: string, started: string, extra: Partial<RunInfo> = {}): RunInfo {

  return { name, title: `Commit ${sha}`, branch: 'main', sha, event: 'push', state, url: `https://forge/${sha}/${name}`, started, ...extra };
}

describe('repository-runs', () => {
  const RUNS: RunInfo[] = [
    run('ccc', 'Site', 'passed', '2026-11-24T13:21:00Z', { title: 'Site' }),
    run('ccc', 'Release', 'passed', '2026-11-24T13:15:00Z', { branch: 'v0.25.0' }),
    run('ccc', 'CI', 'passed', '2026-11-24T13:00:00Z'),
    run('bbb', 'CI', 'failed', '2026-11-24T12:40:00Z'),
    run('bbb', 'Site', 'passed', '2026-11-24T12:38:00Z'),
    run('aaa', 'CI', 'failed', '2026-11-24T12:29:00Z'),
    run('aaa', 'CI', 'passed', '2026-11-24T12:20:00Z'),
    run('zzz', 'CI', 'passed', '2026-11-24T09:00:00Z', { branch: 'feature' }),
  ];

  it('zet de runs per commit, met elke workflow één keer (de nieuwste run telt)', () => {
    const groups = groupRuns(RUNS);

    expect(groups.map((group) => group.sha)).toEqual(['ccc', 'bbb', 'aaa', 'zzz']);
    expect(groups[0]).toMatchObject({ subject: 'Commit ccc', refs: ['main', 'v0.25.0'], count: 3, state: 'passed', started: '2026-11-24T13:21:00Z' });
    expect(groups[0].workflows.map((workflow) => `${workflow.name}:${workflow.state}`)).toEqual(['CI:passed', 'Release:passed', 'Site:passed']);
    expect(groups[1].state).toBe('failed');
    // Twee runs van CI op aaa: de nieuwste (failed) telt.
    expect(groups[2].workflows).toEqual([{ name: 'CI', state: 'failed', started: '2026-11-24T12:29:00Z', url: 'https://forge/aaa/CI' }]);
  });

  it('geeft per branch en tag de nieuwste commit, en sinds wanneer main groen is', () => {
    const groups = groupRuns(RUNS);

    expect(lanesOf(groups).map((lane) => `${lane.ref}:${lane.commit.sha}:${lane.state}`)).toEqual(['main:ccc:passed', 'v0.25.0:ccc:passed', 'feature:zzz:passed']);
    expect(greenSince(groups, 'main')).toBe('2026-11-24T13:00:00Z');
    expect(greenSince(groups, 'nergens')).toBe('');
  });

  it('vindt de latere commit op dezelfde branch die een mislukte weer groen maakte', () => {
    const groups = groupRuns(RUNS);

    expect(fixedBy(groups, groups[1])?.sha).toBe('ccc');
    expect(fixedBy(groups, groups[2])?.sha).toBe('ccc');
    // Een geslaagde commit, of een mislukte zonder latere geslaagde, heeft er geen.
    expect(fixedBy(groups, groups[0])).toBeNull();
    expect(fixedBy(groupRuns(RUNS.slice(3)), groupRuns(RUNS.slice(3))[0])).toBeNull();
  });

  it('noemt een tijd van vandaag kort, en anders met de datum', () => {
    const now = new Date('2026-11-24T15:00:00');

    expect(shortTime(new Date('2026-11-24T13:21:00').toISOString(), now)).toBe('13:21');
    expect(shortTime(new Date('2026-11-23T09:05:00').toISOString(), now)).toBe('23 Nov 09:05');
    expect(shortTime('', now)).toBe('');
  });
});
