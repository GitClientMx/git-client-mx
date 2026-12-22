import { RoundState } from '../../core/wails/backend';
import { agentRound } from '../../testing/fake-round';
import { brokenAt, numbered, roundAfter, roundResult, roundWork } from './build-strip-text';

describe('build strip text', () => {
  const passed = agentRound('1', { point: 'p1' });
  const failed = agentRound('2', { state: RoundState.RoundFailed, exitCode: 1, point: 'p2' });
  const running = agentRound('3', { state: RoundState.RoundRunning, point: 'p3' });

  it('nummert van oud naar nieuw', () => {
    expect(numbered([failed, passed]).map(({ num, round }) => `${num}:${round.id}`)).toEqual(['1:1', '2:2']);
  });

  it('meldt een rode laatste ronde met de groene ervoor, ook als er al een nieuwe loopt', () => {
    const broken = brokenAt([running, failed, passed]);

    expect(broken?.failed.num).toBe(2);
    expect(broken?.green?.num).toBe(1);
  });

  it('meldt niets als de laatste uitslag groen is', () => {
    expect(brokenAt([passed, failed])).toBeNull();
    expect(brokenAt([])).toBeNull();
  });

  it('kent een rode ronde zonder groene ervoor', () => {
    expect(brokenAt([failed])?.green).toBeNull();
  });

  it('zegt wat de ronde opleverde', () => {
    expect(roundResult(passed)).toBe('touched tests passed');
    expect(roundResult(failed)).toBe('tests failed (exit code 1)');
    expect(roundResult(agentRound('4', { state: RoundState.RoundRunning, waiting: true }))).toBe('waiting for the merge queue');
    expect(roundResult(agentRound('5', { state: RoundState.RoundFailed, timedOut: true }))).toBe('tests timed out');
    expect(roundResult(agentRound('6', { state: RoundState.RoundNoTests }))).toBe('no tests to run');
  });

  it('zegt wat de agent deed', () => {
    expect(roundWork(agentRound('7', { commits: [{ hash: 'a', subject: 'x' }, { hash: 'b', subject: 'y' }] }))).toBe('2 commits');
    expect(roundWork(agentRound('8', { changed: false }))).toBe('no changes');
    expect(roundWork(passed)).toBe('uncommitted changes');
  });

  it('vindt de ronde na een opdracht', () => {
    expect(roundAfter([failed, passed], 'p1')).toBe(passed);
    expect(roundAfter([failed, passed], 'p9')).toBeNull();
  });
});
