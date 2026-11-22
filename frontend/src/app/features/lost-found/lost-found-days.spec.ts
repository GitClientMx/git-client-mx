import { describe, expect, it } from 'vitest';

import { groupByDay } from './lost-found-days';

describe('groupByDay', () => {

  const now = new Date(2026, 10, 23, 12, 0);
  const at = (day: number, hour: number): Date => new Date(2026, 10, day, hour, 0);

  it('groepeert een lijst van nieuw naar oud per dag, met Today en Yesterday', () => {
    const items = [at(23, 10), at(23, 8), at(22, 20), at(19, 9)];
    const days = groupByDay(items, (item) => item, now);

    expect(days.map((day) => day.label)).toEqual(['Today', 'Yesterday', 'Thu 19 Nov']);
    expect(days.map((day) => day.items.length)).toEqual([2, 1, 1]);
  });

  it('geeft niets terug voor een lege lijst', () => {
    expect(groupByDay([], (item: Date) => item, now)).toEqual([]);
  });
});
