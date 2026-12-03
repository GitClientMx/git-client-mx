import { file, HEAD, status } from '../../testing/fake-backend';
import { allClearText, nameFromTask, planProgress } from './dossier-start-text';

describe('dossier-start-text', () => {
  it('zegt in de groene regel hoe het ervoor staat', () => {
    const tracked = (ahead: number, behind: number): ReturnType<typeof status> => ({ ...status([]), upstream: 'origin/main', ahead, behind });

    expect(allClearText(1, tracked(0, 0))).toBe('1 agent is working; main is up to date with origin/main.');
    expect(allClearText(0, tracked(2, 0))).toBe('No agent is running; main has 2 commits to push.');
    expect(allClearText(2, tracked(0, 3))).toBe('2 agents are working; main is 3 commits behind origin/main.');
    expect(allClearText(0, { ...status([file('a')]), head: HEAD, upstream: '' })).toBe('No agent is running; main has no upstream.');
    expect(allClearText(0, null)).toBe('No agent is running.');
  });

  it('maakt een naam uit de opdracht, en een nummer als hij al bestaat', () => {
    expect(nameFromTask('Fix the crash when a new empty repository is opened')).toBe('fix-crash-when-new');
    expect(nameFromTask('Voeg één test toe aan de parser')).toBe('voeg-test-toe-aan');
    expect(nameFromTask('Fix the crash', ['fix-crash', 'fix-crash-2'])).toBe('fix-crash-3');
    expect(nameFromTask('   ')).toBe('');
  });

  it('leest de voortgang uit het plan van een agent', () => {
    expect(planProgress(['a', 'b', 'c'], 2)).toEqual({ step: 2, total: 3, now: 'b' });
    expect(planProgress(['a'], 5)).toEqual({ step: 1, total: 1, now: 'a' });
    expect(planProgress([], 1)).toBeNull();
  });
});
