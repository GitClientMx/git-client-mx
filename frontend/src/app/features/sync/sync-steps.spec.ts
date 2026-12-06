import { RunInfo, SyncOperation } from '../../core/wails/backend';
import { ciSummary, elapsedText, failedText, runningText, stepOf, stepSegments } from './sync-steps';

function run(name: string, state: string, started = '2026-12-06T12:00:00Z'): RunInfo {

  return { name, title: name, branch: 'main', sha: 'abc', event: 'push', state, url: `https://forge/${name}`, started };
}

describe('sync-steps', () => {
  it('zet een fase van git op zijn stap', () => {
    expect(stepOf('Enumerating objects')).toBe(0);
    expect(stepOf('remote: Counting objects')).toBe(0);
    expect(stepOf('Compressing objects')).toBe(1);
    expect(stepOf('Writing objects')).toBe(2);
    expect(stepOf('Receiving objects')).toBe(2);
    expect(stepOf('Resolving deltas')).toBe(3);
    expect(stepOf('')).toBe(-1);
  });

  it('vult de stappen ervoor, de huidige tot zijn percentage, en laat de rest leeg', () => {
    expect(stepSegments(2, 62)).toEqual([
      { tone: 'done', fill: 1 },
      { tone: 'done', fill: 1 },
      { tone: 'busy', fill: 0.62 },
      { tone: 'empty', fill: null },
    ]);
    expect(stepSegments(-1, null)[0]).toEqual({ tone: 'busy', fill: null });
  });

  it('zegt wat er gebeurt: de fase van git, of anders de bewerking', () => {
    expect(runningText(SyncOperation.SyncPush, 'remote: Resolving deltas', 4)).toBe('Resolving deltas');
    expect(runningText(SyncOperation.SyncPush, '', 4)).toBe('Pushing 4 commits');
    expect(runningText(SyncOperation.SyncFetch, '', 0)).toBe('Fetching');
    expect(failedText(SyncOperation.SyncPush)).toBe('Push failed');
    expect(elapsedText(42_000)).toBe('42 s');
    expect(elapsedText(72_000)).toBe('1:12');
  });

  it('vat CI samen met één streepje per workflow', () => {
    const now = Date.parse('2026-12-06T12:01:12Z');

    expect(ciSummary([], now)).toMatchObject({ text: 'CI starting…', tone: 'waiting' });

    const running = ciSummary([run('ci', 'passed'), run('site', 'running')], now);

    expect(running.text).toBe('CI 1/2 · site running 1:12');
    expect(running.segments.map((segment) => segment.tone)).toEqual(['passed', 'busy']);

    const failed = ciSummary([run('ci', 'passed'), run('site', 'failed')], now);

    expect(failed).toMatchObject({ text: 'site failed', tone: 'failed' });
    expect(failed.failed?.url).toBe('https://forge/site');

    expect(ciSummary([run('ci', 'passed'), run('site', 'passed')], now).text).toBe('CI passed · ci, site');
  });
});
