import { RoutineInfo, ScheduleRecord } from '../../core/wails/backend';
import { IconName } from '../../shared/ui/icon';

/** De toon van een uitkomst, voor de kleur. */
export type RunTone = 'success' | 'danger' | 'warning' | 'muted';

/** Wat er van een run werd, in woorden en met een toon. */
export interface RunStatus {
  text: string;
  tone: RunTone;
}

/** De runs van één item op één dag: één regel op het bord. */
export interface RunGroup {
  /** De bron en het ID samen. */
  key: string;
  source: string;
  id: string;
  /** De titel van de nieuwste run: een hernoemde routine heet zoals nu. */
  title: string;
  /** De runs van die dag, de oudste eerst, zoals de tijden op de regel staan. */
  runs: ScheduleRecord[];
  /** De nieuwste run van die dag. */
  latest: ScheduleRecord;
}

/** Wat er op één lokale dag gebeurde: de items, met het item van de nieuwste run eerst. */
export interface RunDay {
  /** De lokale datum als "2026-12-14". */
  key: string;
  /** Een moment op die dag, voor het opschrift. */
  at: Date;
  groups: RunGroup[];
}

/** De uitkomst van een geplande start in gewone woorden. */
export function resultText(result: string): string {

  switch (result) {
    case 'started':
      return 'Started';
    case 'failed':
      return 'Could not start';
    case 'suspended':
      return 'Paused after failures';
    case 'passed':
      return 'Tests passed';
    case 'red':
      return 'Tests red';
    case 'not-run':
      return 'Tests not run';
    default:
      return result;
  }
}

/** De toon van de uitkomst: groen, rood of neutraal. Een start is nog geen uitslag, dus neutraal. */
export function resultTone(result: string): RunTone {

  if (result === 'passed') {
    return 'success';
  }

  return result === 'failed' || result === 'suspended' || result === 'red' ? 'danger' : 'muted';
}

/** Wat de agent of de merge-wachtrij over een gestarte run meldde (ScheduleRecord.outcome). */
const OUTCOMES: Readonly<Record<string, RunStatus>> = {
  working: { text: 'Working', tone: 'muted' },
  waiting: { text: 'Waiting for you', tone: 'warning' },
  done: { text: 'Done', tone: 'success' },
  blocked: { text: 'Blocked', tone: 'danger' },
  merged: { text: 'Merged', tone: 'success' },
  rejected: { text: 'Rejected', tone: 'danger' },
};

/** Wat de routines van de laatste run van een routine weten (RoutineInfo.lastResult); "waiting" en "gone" zeggen te weinig. */
const ROUTINE_RESULTS: Readonly<Record<string, RunStatus>> = {
  nothing: { text: 'Nothing to do', tone: 'muted' },
  proposed: { text: 'Proposal waiting', tone: 'success' },
  merged: { text: 'Merged', tone: 'success' },
  rejected: { text: 'Rejected', tone: 'danger' },
};

/** Uitkomsten die om de gebruiker vragen of vastliggen: die gaan voor wat de routine van zijn branch weet. */
const DECISIVE = new Set(['waiting', 'blocked', 'merged', 'rejected']);

/** Hoe dicht de laatste run van een routine bij een geplande start ligt als het dezelfde run is. */
const SAME_RUN_MS = 2 * 60_000;

/**
 * Wat er van een run werd. Een start die niet lukte of een testronde zegt het zelf. Van een gestarte run telt eerst wat om
 * de gebruiker vraagt of vastligt, dan wat de routine van zijn laatste run weet (alleen als dat deze run is: "niets te doen"
 * en "voorstel wacht" ziet alleen de routine), en anders de laatste melding van de agent.
 */
export function runStatus(record: ScheduleRecord, routine: RoutineInfo | undefined): RunStatus {

  if (record.result !== 'started') {
    return { text: resultText(record.result), tone: resultTone(record.result) };
  }

  if (DECISIVE.has(record.outcome)) {
    return OUTCOMES[record.outcome];
  }

  const fromRoutine = routine !== undefined && isLastRun(routine, record) ? ROUTINE_RESULTS[routine.lastResult] : undefined;

  return fromRoutine ?? OUTCOMES[record.outcome] ?? { text: 'Started', tone: 'muted' };
}

/** Of de laatste run van de routine deze geplande start is, en niet een latere Run now. */
function isLastRun(routine: RoutineInfo, record: ScheduleRecord): boolean {

  return routine.lastRun !== null && Math.abs(routine.lastRun.getTime() - record.at.getTime()) < SAME_RUN_MS;
}

/** Waar de run vandaan kwam. */
export function sourceText(source: string): string {

  switch (source) {
    case 'routines':
      return 'Routine';
    case 'tasks':
      return 'Task queue';
    case 'test-round':
      return 'Test round';
    default:
      return source;
  }
}

/** Het icoon van de bron, dat op het bord het woord vervangt. */
export function sourceIcon(source: string): IconName {

  switch (source) {
    case 'routines':
      return 'refresh';
    case 'tasks':
      return 'list';
    case 'test-round':
      return 'activity';
    default:
      return 'play';
  }
}

/** Het uur van een moment, als "14:25". */
export function clockText(moment: Date): string {

  return moment.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
}

/** Hoeveel lokale dagen `moment` na `now` valt: 0 vandaag, 1 morgen, -1 gisteren. Rondt af, zodat een zomertijddag van 23 of 25 uur telt als een dag. */
function daysFrom(now: Date, moment: Date): number {

  const start = (date: Date) => new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();

  return Math.round((start(moment) - start(now)) / 86_400_000);
}

/** De datum zonder uur, als "Sun 13 Dec", met het jaar erbij als het een ander jaar is. */
function dateText(moment: Date, now: Date): string {

  const year = moment.getFullYear() === now.getFullYear() ? undefined : 'numeric';

  return moment.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year });
}

/**
 * Een moment van de scheduler: alleen het uur voor vandaag, "tomorrow" met het uur voor morgen, anders met de dag. De
 * nulwaarde van Go (jaar 1) betekent niets.
 */
export function momentText(moment: Date, now: Date): string | null {

  if (moment.getFullYear() <= 1) {
    return null;
  }

  const days = daysFrom(now, moment);

  if (days === 0) {
    return clockText(moment);
  }

  return days === 1 ? `tomorrow ${clockText(moment)}` : `${dateText(moment, now)} ${clockText(moment)}`;
}

/** Het opschrift van een dag in de geschiedenis: "Today", "Yesterday" of de datum. */
export function dayText(moment: Date, now: Date): string {

  const days = daysFrom(now, moment);

  if (days === 0) {
    return 'Today';
  }

  return days === -1 ? 'Yesterday' : dateText(moment, now);
}

/** Hoe lang het nog duurt tot `moment`: "in 5 min", "in 23 h", "in 3 days", of "due now" als het al aan de beurt is. */
export function untilText(moment: Date, now: Date): string {

  const minutes = Math.ceil((moment.getTime() - now.getTime()) / 60_000);

  if (minutes <= 0) {
    return 'due now';
  }

  if (minutes < 60) {
    return `in ${minutes} min`;
  }

  const hours = Math.floor(minutes / 60);

  return hours < 48 ? `in ${hours} h` : `in ${Math.floor(hours / 24)} days`;
}

/** De uitkomsten die bij deze repository horen, de nieuwste eerst (de backend levert ze zo). */
export function recordsOf(history: readonly ScheduleRecord[], root: string | undefined): ScheduleRecord[] {

  return history.filter((record) => record.root === root);
}

/** De lokale datum van een moment, als sleutel. */
function dayKey(moment: Date): string {

  return `${moment.getFullYear()}-${moment.getMonth() + 1}-${moment.getDate()}`;
}

/**
 * Zet de uitkomsten (de nieuwste eerst) in dagen, de nieuwste eerst, en per dag in één regel per item: wat vier keer
 * draaide, staat er één keer met vier tijden.
 */
export function groupRuns(records: readonly ScheduleRecord[]): RunDay[] {

  const days = new Map<string, RunDay>();

  for (const record of records) {
    const key = dayKey(record.at);
    const day = days.get(key) ?? { key, at: record.at, groups: [] };
    const groupKey = `${record.source}/${record.id}`;
    let group = day.groups.find((candidate) => candidate.key === groupKey);

    days.set(key, day);

    if (group === undefined) {
      group = { key: groupKey, source: record.source, id: record.id, title: record.title, runs: [], latest: record };
      day.groups.push(group);
    }

    group.runs.unshift(record);
  }

  return [...days.values()];
}
