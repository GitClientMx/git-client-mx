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

/** De uitslag van de ronde na de opdracht met snapshot `point` (41), of null als die ronde er niet is. */
export function roundAfter(rounds: readonly AgentRound[], point: string): AgentRound | null {

  return rounds.find((round) => round.point === point) ?? null;
}
