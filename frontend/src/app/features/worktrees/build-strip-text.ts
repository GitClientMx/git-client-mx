import { AgentRound, RoundState } from '../../core/wails/backend';
import { plural } from '../../shared/format';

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
      return round.timedOut ? 'tests timed out' : `tests failed (exit code ${round.exitCode})`;
    case RoundState.RoundNoTests:
      return 'no tests to run';
    default:
      return 'stopped';
  }
}

/** De toon van een ronde, voor de kleur in de strip. */
export function roundTone(round: AgentRound): 'ok' | 'bad' | 'busy' | 'muted' {

  switch (round.state) {
    case RoundState.RoundPassed:
      return 'ok';
    case RoundState.RoundFailed:
      return 'bad';
    case RoundState.RoundRunning:
      return 'busy';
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

/** De uitslag van de ronde na de opdracht met snapshot `point` (41), of null als die ronde er niet is. */
export function roundAfter(rounds: readonly AgentRound[], point: string): AgentRound | null {

  return rounds.find((round) => round.point === point) ?? null;
}
