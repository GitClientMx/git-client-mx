import { DiffStat, QueueItem, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { durationText, findingsText, smellsText, testText } from './merge-queue-text';

/**
 * Hoe lang een poging liep: van het begin van de groep tot de laatste wijziging in de worktree
 * (een commit of een bestand). Draait er nog een agent (de worktree is locked), dan tot nu.
 */
export function attemptDuration(created: Date, worktree: WorktreeInfo, now: Date): string {

  const end = worktree.locked ? now : worktree.lastActivity;
  const ms = end.getTime() - created.getTime();

  if (ms < 1000) {
    return worktree.locked ? 'Just started' : 'No changes yet';
  }

  const text = ms < 60_000 ? durationText(ms) : minutesText(Math.round(ms / 60_000));

  return worktree.locked ? `${text} so far` : text;
}

/** Een duur in minuten, zoals een agent loopt: "45 min", "2 h" of "1 h 5 min". Seconden zeggen dan niets meer. */
function minutesText(minutes: number): string {

  if (minutes < 60) {
    return `${minutes} min`;
  }

  const rest = minutes % 60;

  return rest === 0 ? `${minutes / 60} h` : `${Math.floor(minutes / 60)} h ${rest} min`;
}

/** Wat de branch veranderde: "3 files, +40 −12"; zonder eigen commits "No commits yet". */
export function statText(stat: DiffStat | null): string {

  if (stat === null) {
    return 'No commits yet';
  }

  return `${plural(stat.files, 'file')}, +${stat.added} −${stat.deleted}`;
}

/** De uitslag van de tests in de wachtrij in een paar woorden, of wat er nog niet is. */
export function attemptTests(item: QueueItem | null): string {

  if (item === null) {
    return 'Not tested: not in the merge queue';
  }

  if (item.test !== null) {
    return testText(item.test);
  }

  return item.merge === '' ? 'Not tested yet' : 'No test command';
}

/** Wat Claude vond, kort: de samenvatting met de bevindingen, of waarom er (nog) niets is. */
export function attemptReview(item: QueueItem | null): string {

  if (item === null || item.review === null) {
    // Na de proef-merge zonder review: geen API-sleutel, of de review lukte niet.
    return item === null || item.merge === '' ? 'No review yet' : 'No review';
  }

  const findings = findingsText(item.review);

  return findings === '' ? 'No findings' : findings;
}

/**
 * Wat de wachtrij aan agent-smells in de proef-merge vond, per soort: "1 skipped test". Zonder
 * proef-merge (niet in de rij, wachtend, of met een conflict) is er nog niets nagekeken.
 */
export function attemptSmells(item: QueueItem | null): string {

  if (item === null || item.merge === '') {
    return 'Not checked yet';
  }

  return item.smells.length === 0 ? 'None found' : smellsText(item.smells);
}

/** De eerste regel van een opdracht, voor in de lijst. */
export function firstLine(task: string): string {

  return task.split('\n', 1)[0] ?? '';
}
