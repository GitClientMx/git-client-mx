import { ConflictIntents, OperationKind, OperationState } from '../../core/wails/backend';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { EvidenceItem } from './review-evidence';

/** Waar het conflict-dossier uit bestaat: de lopende bewerking en de bestanden die erbij horen. */
export interface ConflictSources {
  operation: OperationState;
  /** De paden met een conflict, zoals Changes ze toont. */
  conflicted: readonly string[];
  /** Hoeveel bestanden al gestaged zijn: schoon samengevoegd of al opgelost. */
  staged: number;
}

/** Een kant van het conflict met wat hij wilde, voor "What each side wanted" onderaan vlak 2. */
export interface SideWish {
  label: string;
  text: string;
}

/**
 * De stappen van een conflict: Started · Resolve · Finish. Resolve is aan de beurt zolang er een
 * bestand met een conflict is; daarna Finish (Complete merge of Continue).
 */
export function conflictSteps(sources: ConflictSources): DossierStep[] {

  const left = sources.conflicted.length;
  const { operation } = sources;
  const started = operation.total > 0 ? step('Started', 'done', `Step ${operation.step} of ${operation.total}`) : step('Started', 'done');

  return [started, step('Resolve', left > 0 ? 'current' : 'done'), step('Finish', left > 0 ? 'todo' : 'current')];
}

/** De kaarten van het bewijs bij een conflict, wat tegenhoudt bovenaan. */
export function conflictEvidence(sources: ConflictSources): EvidenceItem[] {

  const { operation, conflicted, staged } = sources;
  const items: EvidenceItem[] = [];

  if (conflicted.length > 0) {
    items.push({
      id: 'left',
      tone: 'danger',
      icon: 'merge',
      heading: `${plural(conflicted.length, 'file')} with a conflict`,
      detail: listText(shortNames(conflicted)),
    });
  } else {
    items.push({ id: 'left', tone: 'success', icon: 'check', heading: 'All conflicts resolved', detail: finishText(operation) });
  }

  if (operation.edit) {
    items.push({ id: 'edit', tone: 'warning', icon: 'rebase', heading: 'Stopped to edit a commit', detail: 'Stage what you change; Continue adds it to this commit' });
  }

  if (staged > 0) {
    items.push({ id: 'clean', tone: 'muted', icon: 'check', heading: `${plural(staged, 'other file')} ready`, detail: 'Merged cleanly or already resolved; they go in as they are' });
  }

  if (operation.total > 0) {
    items.push({ id: 'steps', tone: 'muted', icon: 'list', heading: `Step ${operation.step} of ${operation.total}`, detail: 'Later steps can stop on a conflict again' });
  }

  items.push({ id: 'safe', tone: 'muted', icon: 'undo', heading: 'Safe to try', detail: 'Abort puts everything back as it was before you started' });

  return items;
}

/** Wat elke kant wilde, uit de notities, de opdracht of het commitbericht; leeg als er niets is. */
export function sideWishes(intents: ConflictIntents | null, oursLabel: string, theirsLabel: string): SideWish[] {

  if (intents === null) {
    return [];
  }

  const wishes: SideWish[] = [];
  const ours = intents.ours.entries[0]?.text.trim() ?? '';
  const theirs = intents.theirs.entries[0]?.text.trim() ?? '';

  if (ours !== '') {
    wishes.push({ label: oursLabel, text: ours });
  }

  if (theirs !== '') {
    wishes.push({ label: theirsLabel, text: theirs });
  }

  return wishes;
}

/** Wat Finish doet, per soort bewerking. */
export function finishText(operation: OperationState): string {

  switch (operation.kind) {
    case OperationKind.OperationMerge:
      return 'Complete merge makes the merge commit';
    case OperationKind.OperationRebase:
      return 'Continue goes on with the next commit of the rebase';
    default:
      return 'Continue makes the commit';
  }
}

/** Hoogstens drie bestandsnamen zonder map, met "N more". */
function shortNames(paths: readonly string[]): string[] {

  const names = paths.map((path) => path.split('/').pop() ?? path);

  return names.length > 3 ? [...names.slice(0, 2), `${names.length - 2} more`] : names;
}
