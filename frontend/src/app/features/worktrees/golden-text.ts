import { GoldenReplayState, GoldenResult, GoldenRun } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** Hoeveel taken tegelijk starten bij een run (MaxGoldenTasks in internal/services/golden.go). */
export const MAX_TASKS = 10;

/** Hoeveel procent van de bestanden van het origineel een herhaling minstens moet raken (MinGoldenOverlap in internal/services/golden.go). */
export const MIN_OVERLAP = 50;

/** Hoe goed een run ging: het percentage geslaagd, en of de drempel van dat moment gehaald is. */
export function runScore(run: GoldenRun): { percent: number; met: boolean; label: string } {

  const total = run.results.length;
  const percent = total === 0 ? 0 : Math.floor((run.passed * 100) / total);

  return { percent, met: percent >= run.bar, label: `${run.passed} of ${plural(total, 'task')} passed` };
}

/** De zin bovenaan: hoe groot de set is en hoe de laatste run ging. */
export function goldenSentence(tasks: number, candidates: number, runs: GoldenRun[]): string {

  if (tasks === 0) {

    return candidates === 0
      ? 'Finished tasks that went well can be repeated later to see whether a change made your agents worse. None are ready yet.'
      : `Pick finished tasks that went well. ${plural(candidates, 'task')} can be added.`;
  }

  const first = `${plural(tasks, 'task')} in the set.`;
  const last = runs[0];

  if (last === undefined) {

    return `${first} It has not been run yet.`;
  }

  const score = runScore(last);

  return `${first} The last run: ${score.label}, ${score.percent}% against a bar of ${last.bar}%.`;
}

/** Hoe de score van een run zich verhoudt tot de vorige, in een paar woorden; leeg bij de eerste run. */
export function trendText(run: GoldenRun, previous: GoldenRun | undefined): string {

  if (previous === undefined) {

    return '';
  }

  const change = runScore(run).percent - runScore(previous).percent;

  if (change === 0) {

    return 'same as the run before';
  }

  return `${change > 0 ? 'up' : 'down'} ${Math.abs(change)} points`;
}

/** Het oordeel over één taak, als label met een kleur. */
export function resultVerdict(result: GoldenResult): { label: string; tone: string } {

  switch (result.verdict) {
    case 'pass':
      return { label: 'Passed', tone: 'pass' };
    case 'fail':
      return { label: 'Failed', tone: 'fail' };
    default:
      return { label: 'No verdict', tone: 'error' };
  }
}

/** Wat de controles van een taak zeiden, op één regel: "tests passed · 100% of the files · Claude: same". */
export function resultDetail(result: GoldenResult): string {

  const parts = [];

  if (result.tests !== 'none') {
    parts.push(`tests ${result.tests}`);
  }

  parts.push(`${result.overlap}% of the files`);

  if (result.compare !== null) {
    parts.push(`Claude: ${result.compare.verdict}`);
  }

  return parts.join(' · ');
}

/** Waar een lopende herhaling staat: wat de agent meldde, dat hij op een testslot wacht, dat de app oordeelt, of het oordeel. */
export function replayLine(replay: GoldenReplayState): string {

  if (replay.judged) {

    return replay.verdict === 'pass' ? 'judged: passed' : replay.verdict === 'fail' ? 'judged: failed' : 'judged: no verdict';
  }

  if (replay.waiting) {

    return 'waiting for tests';
  }

  if (replay.judging) {

    return 'judging…';
  }

  return replay.message === '' ? 'working…' : replay.message;
}
