import { contributionGrid, dayKey, dayTitle, levelOf, WEEKS } from './contribution-grid';

describe('contribution-grid', () => {
  // Donderdag 3 december 2026.
  const today = new Date(2026, 11, 3, 15, 0);

  it('maakt 53 weken van maandag tot en met zondag, tot en met de week van vandaag', () => {
    const grid = contributionGrid({}, today);

    expect(grid.weeks).toHaveLength(WEEKS);
    expect(grid.weeks.every((week) => week.length === 7)).toBe(true);
    expect(grid.weeks[0][0].date).toBe('2025-12-01');
    expect(grid.weeks[WEEKS - 1][0].date).toBe('2026-11-30');
    // Donderdag is vandaag; vrijdag tot en met zondag liggen nog in de toekomst.
    expect(grid.weeks[WEEKS - 1].map((day) => day.future)).toEqual([false, false, false, false, true, true, true]);
  });

  it('zet een maand boven de week waarin hij begint', () => {
    const grid = contributionGrid({}, today);
    const december = grid.months.find((month) => month.label === 'Dec' && month.column > 0);

    expect(grid.months[0]).toEqual({ label: 'Dec', column: 0 });
    expect(grid.weeks[december?.column ?? -1].some((day) => day.date === '2026-12-01')).toBe(true);
    expect(grid.months.map((month) => month.label)).toEqual(['Dec', 'Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']);
  });

  it('kleurt naar de drukste dag', () => {
    const grid = contributionGrid({ '2026-12-01': 8, '2026-12-02': 1, '2026-11-30': 5 }, today);
    const last = grid.weeks[WEEKS - 1];

    expect(last.slice(0, 4).map((day) => [day.count, day.level])).toEqual([[5, 3], [8, 4], [1, 1], [0, 0]]);
    expect(levelOf(0, 10)).toBe(0);
    expect(levelOf(10, 0)).toBe(0);
  });

  it('noemt de dag in de tekst bij een vak', () => {
    expect(dayTitle({ date: '2026-11-30', count: 3, level: 2, future: false })).toBe('3 commits on Mon 30 Nov 2026');
    expect(dayTitle({ date: '2026-12-01', count: 1, level: 1, future: false })).toBe('1 commit on Tue 1 Dec 2026');
    expect(dayTitle({ date: '2026-12-02', count: 0, level: 0, future: false })).toBe('No commits on Wed 2 Dec 2026');
    expect(dayKey(new Date(2026, 0, 5))).toBe('2026-01-05');
  });
});
