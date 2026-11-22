import { dayLabel } from '../dossiers/restore-timeline';

/** Een dag in een lijst: "Today", "Yesterday" of een datum, met wat die dag gebeurde. */
export interface DayGroup<T> {
  label: string;
  items: T[];
}

/**
 * Groepeert een lijst die al van nieuw naar oud staat per dag, zoals de tijdlijn van Get it back
 * (zelfde `dayLabel`). De volgorde binnen en tussen de dagen blijft zoals ze was.
 */
export function groupByDay<T>(items: readonly T[], time: (item: T) => Date, now: Date = new Date()): DayGroup<T>[] {

  const days: DayGroup<T>[] = [];

  for (const item of items) {
    const label = dayLabel(new Date(time(item)), now);
    const last = days.at(-1);

    if (last?.label === label) {
      last.items.push(item);
    } else {
      days.push({ label, items: [item] });
    }
  }

  return days;
}
