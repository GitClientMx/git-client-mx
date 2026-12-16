import { LocalThread, LocalThreadStatus } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { threadState, wasSent } from './local-review';

/**
 * Waar de review van een agent-branch staat, uit de gesprekken van de gebruiker en hun stand: wat er nog open is, wat
 * nog niet naar de agent ging, en of de agent na het laatste versturen weer iets committe.
 */
export interface ReviewRound {
  /** Alle gesprekken, ook afgehandelde. */
  total: number;
  /** Nog niet afgehandeld (open of onbekend), per bestand. */
  openByPath: ReadonlyMap<string, number>;
  open: number;
  /** Open gesprekken die nog niet naar de agent gingen: wat Send to agent nu zou versturen. */
  unsent: string[];
  /** Gesprekken die ooit verstuurd zijn, en hoeveel daarvan afgehandeld. */
  sent: number;
  addressed: number;
  /** Wanneer er voor het laatst iets verstuurd is; `null` als nooit. */
  lastSent: Date | null;
  /** Of de agent na het laatste versturen een commit maakte: dan is er een nieuwe ronde om te lezen. */
  back: boolean;
}

/** Geen gesprekken: niets open, niets verstuurd. */
export const NO_ROUND: ReviewRound = { total: 0, openByPath: new Map(), open: 0, unsent: [], sent: 0, addressed: 0, lastSent: null, back: false };

/**
 * De ronde uit de gesprekken en hun stand (op id gekoppeld) en de tijd van de laatste commit van de branch. Een
 * gesprek zonder bekende stand telt als open: het vraagt aandacht, net als in de lijst.
 */
export function reviewRound(threads: readonly LocalThread[], statuses: readonly LocalThreadStatus[], commitTime: Date | null): ReviewRound {

  const byId = new Map(statuses.map((status) => [status.id, status]));
  const openByPath = new Map<string, number>();
  const unsent: string[] = [];
  let open = 0;
  let sent = 0;
  let addressed = 0;
  // In milliseconden; 0 is nooit verstuurd.
  let latest = 0;

  for (const thread of threads) {
    const done = threadState(byId.get(thread.id)) === 'addressed';

    if (!done) {
      open++;
      openByPath.set(thread.path, (openByPath.get(thread.path) ?? 0) + 1);
    }

    if (wasSent(thread)) {
      sent++;
      addressed += done ? 1 : 0;
      latest = Math.max(latest, thread.sent.getTime());
    } else if (!done) {
      unsent.push(thread.id);
    }
  }

  const lastSent = latest === 0 ? null : new Date(latest);
  const back = latest !== 0 && commitTime !== null && commitTime.getTime() > latest;

  return { total: threads.length, openByPath, open, unsent, sent, addressed, lastSent, back };
}

/** De stand in een paar woorden, voor de kop van het dossier: `2 open comments · 1 not sent`; leeg zonder gesprekken. */
export function roundSummary(round: ReviewRound): string {

  if (round.total === 0) {
    return '';
  }

  const parts = [round.open === 0 ? 'all comments addressed' : plural(round.open, 'open comment')];

  if (round.unsent.length > 0) {
    parts.push(`${round.unsent.length} not sent`);
  }

  return parts.join(' · ');
}

/**
 * Wat de ronde betekent voor de beslissing: nog te versturen, wachten op de agent, of terug met N van M afgehandeld.
 * Leeg als er niets verstuurd is en niets te versturen valt.
 */
export function roundStatus(round: ReviewRound, now: Date = new Date()): string {

  if (round.unsent.length > 0) {
    return `${plural(round.unsent.length, 'comment')} not sent yet`;
  }

  if (round.lastSent === null) {
    return '';
  }

  if (round.back) {
    return `${round.addressed} of ${plural(round.sent, 'comment')} addressed`;
  }

  return `Comments sent ${clock(round.lastSent, now)}; waiting for the agent`;
}

/** Het tijdstip van vandaag (`at 14:32`), of de datum van eerder (`on 15 Dec`). */
function clock(date: Date, now: Date): string {

  const sameDay = date.toDateString() === now.toDateString();

  return sameDay
    ? `at ${date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`
    : `on ${date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}`;
}
