import { file, HEAD, status } from '../../testing/fake-backend';
import { agentName, allClearText, planProgress } from './dossier-start-text';

describe('dossier-start-text', () => {
  it('zegt in de groene regel hoe het ervoor staat', () => {
    const tracked = (ahead: number, behind: number): ReturnType<typeof status> => ({ ...status([]), upstream: 'origin/main', ahead, behind });

    expect(allClearText(1, tracked(0, 0))).toBe('1 agent is working; main is up to date with origin/main.');
    expect(allClearText(0, tracked(2, 0))).toBe('No agent is running; main has 2 commits to push.');
    expect(allClearText(2, tracked(0, 3))).toBe('2 agents are working; main is 3 commits behind origin/main.');
    expect(allClearText(0, { ...status([file('a')]), head: HEAD, upstream: '' })).toBe('No agent is running; main has no upstream.');
    expect(allClearText(0, null)).toBe('No agent is running.');
  });

  it('maakt een naam uit de soort en de datum, niet uit de opdracht, en een nummer als hij al bestaat', () => {
    const today = new Date(2026, 11, 3);

    expect(agentName('bugfix', today)).toBe('bugfix-1203');
    expect(agentName('new feature', today)).toBe('new-feature-1203');
    expect(agentName('', today)).toBe('task-1203');
    expect(agentName('test', today, ['test-1203', 'test-1203-2'])).toBe('test-1203-3');
  });

  it('leest de voortgang uit het plan van een agent', () => {
    expect(planProgress(['a', 'b', 'c'], 2)).toEqual({ step: 2, total: 3, now: 'b' });
    expect(planProgress(['a'], 5)).toEqual({ step: 1, total: 1, now: 'a' });
    expect(planProgress([], 1)).toBeNull();
  });
});
