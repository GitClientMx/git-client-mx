import { RoundState } from '../../core/wails/backend';
import { agentRound } from '../../testing/fake-round';
import { brokenAt, brokenText, numbered, roundAfter, roundResult, roundWork, shotBefore, testGroups } from './build-strip-text';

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

  it('zegt hoeveel tests er nieuw falen, of dat het dezelfde zijn', () => {
    const text = (overrides: Partial<typeof failed>): string => {
      const list = numbered([{ ...failed, ...overrides }, passed]);

      return brokenText(list[1], list);
    };

    expect(text({})).toBe('Round 2 broke the tests.');
    expect(text({ failed: ['a'] })).toBe('Round 2 broke the tests.');
    expect(text({ failed: ['a', 'b'], newFailed: ['a', 'b'], against: '1' })).toBe('Round 2 broke 2 tests that did not fail in round 1.');
    expect(text({ failed: ['a'], against: '1' })).toBe('Round 2 still fails 1 test that failed in round 1 too.');
  });

  it('groepeert de tests van een ronde', () => {
    const list = numbered([failed, passed]);

    expect(testGroups(passed, list)).toEqual([]);
    expect(testGroups({ ...failed, failed: ['a'] }, list)).toEqual([{ title: 'Failing tests', names: ['a'] }]);
    expect(testGroups({ ...passed, against: '2', fixed: ['a'] }, list)).toEqual([{ title: 'No longer failing since round 2', names: ['a'] }]);
  });

  it('vergelijkt met de laatste schermfoto ervoor', () => {
    const list = numbered([{ ...running, shot: true }, failed, { ...passed, shot: true }]);

    expect(shotBefore(list, 3)?.num).toBe(1);
    expect(shotBefore(list, 1)).toBeNull();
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
