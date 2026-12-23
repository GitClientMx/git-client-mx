import { AgentRound, RoundState, Snapshot } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** Zoveel stappen toont de tijdlijn meteen; de oudere komen na een klik. */
export const SHOWN_ENTRIES = 8;

/** Een ronde met zijn nummer: 1 is de oudste die de app nog weet. */
export interface NumberedRound {
  num: number;
  round: AgentRound;
}

/** De rondes van oud naar nieuw, genummerd vanaf 1; `rounds` komt de nieuwste eerst. */
export function numbered(rounds: readonly AgentRound[]): NumberedRound[] {

  return [...rounds].reverse().map((round, i) => ({ num: i + 1, round }));
}

/** De uitslag van een ronde in een paar woorden. */
export function roundResult(round: AgentRound): string {

  switch (round.state) {
    case RoundState.RoundRunning:
      return round.waiting ? 'waiting for the merge queue' : 'testing…';
    case RoundState.RoundPassed:
      return round.related ? 'touched tests passed' : 'tests passed';
    case RoundState.RoundFailed:
      if (round.timedOut) {
        return 'tests timed out';
      }

      return round.failed.length > 0
        ? `${plural(round.failed.length, 'test')}${round.failedCut ? ' or more' : ''} failed`
        : `tests failed (exit code ${round.exitCode})`;
    case RoundState.RoundNotStarted:
      return 'tests did not start';
    case RoundState.RoundNoTests:
      return 'no tests to run';
    default:
      return 'stopped';
  }
}

/** De toon van een ronde, voor zijn kleur in de tijdlijn. */
export function roundTone(round: AgentRound): 'ok' | 'bad' | 'warn' | 'busy' | 'muted' {

  switch (round.state) {
    case RoundState.RoundPassed:
      return 'ok';
    case RoundState.RoundFailed:
      return 'bad';
    case RoundState.RoundRunning:
      return 'busy';
    case RoundState.RoundNotStarted:
      return 'warn';
    default:
      return 'muted';
  }
}

/** Wat de agent in de ronde deed: commits, of alleen ongecommit werk, of niets. */
export function roundWork(round: AgentRound): string {

  if (round.commits.length > 0) {
    return plural(round.commits.length, 'commit');
  }

  return round.changed ? 'uncommitted changes' : 'no changes';
}

/** De rode ronde bovenaan en de groene ronde ervoor, als de laatste ronde met een uitslag rood is. */
export interface Broken {
  failed: NumberedRound;
  green: NumberedRound | null;
}

/** Of de laatste ronde met een uitslag rood is, met de laatste groene ervoor. */
export function brokenAt(rounds: readonly AgentRound[]): Broken | null {

  const list = numbered(rounds).reverse();
  const latest = list.find(({ round }) => round.state === RoundState.RoundPassed || round.state === RoundState.RoundFailed);

  if (latest === undefined || latest.round.state !== RoundState.RoundFailed) {
    return null;
  }

  const green = list.find(({ num, round }) => num < latest.num && round.state === RoundState.RoundPassed) ?? null;

  return { failed: latest, green };
}

/** Wat er brak, voor de melding bovenaan: hoeveel tests nieuw falen, of dat het dezelfde zijn als de ronde ervoor. */
export function brokenText({ num, round }: NumberedRound, rounds: readonly NumberedRound[]): string {

  const before = rounds.find((entry) => entry.round.id === round.against);
  const more = round.failedCut ? ' or more' : '';

  if (before === undefined || round.failed.length === 0) {
    return `Round ${num} broke the tests.`;
  }

  if (round.newFailed.length === 0) {
    return `Round ${num} still fails ${plural(round.failed.length, 'test')}${more} that failed in round ${before.num} too.`;
  }

  return `Round ${num} broke ${plural(round.newFailed.length, 'test')}${more} that did not fail in round ${before.num}.`;
}

/** Een lijstje tests onder een ronde. */
export interface TestGroup {
  title: string;
  names: readonly string[];
}

/** De tests van een ronde in groepjes: wat nieuw faalt, wat al faalde, en wat niet meer faalt. Lege groepjes vallen weg. */
export function testGroups(round: AgentRound, rounds: readonly NumberedRound[]): TestGroup[] {

  const before = rounds.find((entry) => entry.round.id === round.against);

  if (before === undefined) {
    return round.failed.length === 0 ? [] : [{ title: 'Failing tests', names: round.failed }];
  }

  return [
    { title: `Newly failing (not failing in round ${before.num})`, names: round.newFailed },
    { title: `Already failing in round ${before.num}`, names: round.failed.filter((name) => !round.newFailed.includes(name)) },
    { title: `No longer failing since round ${before.num}`, names: round.fixed },
  ].filter(({ names }) => names.length > 0);
}

/** De laatste ronde voor `num` met een schermfoto, om mee te vergelijken. */
export function shotBefore(rounds: readonly NumberedRound[], num: number): NumberedRound | null {

  return rounds.filter((entry) => entry.num < num && entry.round.shot).at(-1) ?? null;
}

/**
 * Een stap in de tijdlijn van een agent: een ronde (of een paar gelijke achter elkaar), of een opdracht waar geen ronde bij hoort.
 * `point` is de snapshot van vlak voor de opdracht, om naar terug te spoelen; null als die er niet (meer) is.
 */
export interface TimelineEntry {
  id: string;
  time: Date;
  prompt: string;
  /** De rondes, de oudste eerst; leeg bij alleen een opdracht. */
  rounds: readonly NumberedRound[];
  point: Snapshot | null;
}

/** Rondes waarin niets gebeurde en die hetzelfde afliepen, zeggen samen net zoveel als apart. */
function alike(a: AgentRound, b: AgentRound): boolean {

  const idle = (round: AgentRound): boolean => !round.changed && round.commits.length === 0 && !round.shot;

  return idle(a) && idle(b) && a.prompt === b.prompt && a.state === b.state && a.exitCode === b.exitCode;
}

/** De stappen van de tijdlijn, de nieuwste eerst, uit de rondes en de snapshots van vlak voor elke opdracht. */
export function timelineEntries(rounds: readonly NumberedRound[], points: readonly Snapshot[]): TimelineEntry[] {

  const byHash = new Map(points.map((point) => [point.hash, point]));
  const entries: TimelineEntry[] = [];

  for (const entry of rounds) {
    const { round } = entry;
    const previous = entries.at(-1);
    const last = previous?.rounds.at(-1);
    const together = last !== undefined && alike(last.round, round);

    if (together) {
      entries.pop();
    }

    entries.push({
      id: round.id,
      time: new Date(round.started),
      prompt: round.prompt,
      rounds: together ? [...(previous?.rounds ?? []), entry] : [entry],
      point: byHash.get(round.point) ?? null,
    });
  }

  const tested = new Set(rounds.map(({ round }) => round.point));

  for (const point of points) {
    if (!tested.has(point.hash)) {
      entries.push({ id: point.hash, time: new Date(point.time), prompt: point.prompt, rounds: [], point });
    }
  }

  return entries.sort((a, b) => b.time.getTime() - a.time.getTime());
}

/** Hoe de rondes samen heten: "Round 3", of "Rounds 1 to 3". */
export function roundsName(rounds: readonly NumberedRound[]): string {

  const first = rounds.at(0)?.num ?? 0;
  const last = rounds.at(-1)?.num ?? 0;

  return first === last ? `Round ${last}` : `Rounds ${first} to ${last}`;
}

/** Hoe het er met de tests voor staat, naast de kop van de tijdlijn. */
export function timelineSummary(rounds: readonly NumberedRound[]): string {

  if (rounds.length === 0) {
    return 'No rounds yet';
  }

  const count = plural(rounds.length, 'round');
  const finished = rounds.filter(({ round }) => round.state === RoundState.RoundPassed || round.state === RoundState.RoundFailed);
  const latest = finished.at(-1);

  if (latest === undefined) {
    return `${count}, none tested`;
  }

  if (latest.round.state === RoundState.RoundPassed) {
    return `${count}, the tests passed in round ${latest.num}`;
  }

  const green = finished.filter(({ round }) => round.state === RoundState.RoundPassed).at(-1);

  return green === undefined ? `${count}, none passed yet` : `${count}, last green is round ${green.num}`;
}
