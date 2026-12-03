/** Eén dag in de grafiek: de datum, hoeveel commits, en hoe donker (0 tot en met 4). */
export interface ContributionDay {
  /** "2026-11-30" */
  date: string;
  count: number;
  level: number;
  /** Na vandaag: het vak blijft leeg. */
  future: boolean;
}

/** De grafiek: een kolom per week (maandag eerst), en waar een maand begint. */
export interface ContributionGrid {
  weeks: ContributionDay[][];
  months: { label: string; column: number }[];
}

/** Zoveel weken staat er in de grafiek: een jaar en de week van vandaag. */
export const WEEKS = 53;

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** De datum als sleutel, in de tijd van deze computer: "2026-11-30". */
export function dayKey(date: Date): string {

  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`;
}

/** Hoe donker een dag is: 0 zonder commits, anders 1 tot en met 4 naar de drukste dag. */
export function levelOf(count: number, max: number): number {

  if (count <= 0 || max <= 0) {

    return 0;
  }

  return Math.min(4, Math.max(1, Math.ceil((count / max) * 4)));
}

/**
 * Het raster voor de grafiek op Dossiers: 53 weken tot en met die van vandaag, elke kolom van maandag tot en met zondag. Dagen na
 * vandaag staan erin maar blijven leeg. Een maand krijgt een label boven de eerste week waarin hij begint.
 */
export function contributionGrid(days: Readonly<Record<string, number | undefined>>, today: Date): ContributionGrid {

  const end = new Date(today.getFullYear(), today.getMonth(), today.getDate());
  // Maandag van deze week, dan 52 weken terug.
  const start = new Date(end);

  start.setDate(end.getDate() - ((end.getDay() + 6) % 7) - (WEEKS - 1) * 7);

  const max = Math.max(0, ...Object.values(days).map((count) => count ?? 0));
  const weeks: ContributionDay[][] = [];
  const months: { label: string; column: number }[] = [];
  const cursor = new Date(start);

  for (let column = 0; column < WEEKS; column++) {
    const week: ContributionDay[] = [];

    for (let row = 0; row < 7; row++) {
      const date = dayKey(cursor);
      const count = days[date] ?? 0;

      if (cursor.getDate() === 1 || (column === 0 && row === 0 && cursor.getDate() <= 7)) {
        months.push({ label: MONTHS[cursor.getMonth()], column });
      }

      week.push({ date, count, level: levelOf(count, max), future: cursor > end });
      cursor.setDate(cursor.getDate() + 1);
    }

    weeks.push(week);
  }

  return { weeks, months };
}

/** De tekst bij een vak: "3 commits on Mon 30 Nov 2026". */
export function dayTitle(day: ContributionDay): string {

  const [year, month, date] = day.date.split('-').map(Number);
  const when = new Date(year, month - 1, date);
  const weekday = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][when.getDay()];
  const what = day.count === 0 ? 'No commits' : `${day.count} ${day.count === 1 ? 'commit' : 'commits'}`;

  return `${what} on ${weekday} ${date} ${MONTHS[month - 1]} ${year}`;
}
