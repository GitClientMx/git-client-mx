import { MergeDossier, QueueItem, QueueState, WorktreeInfo } from '../../core/wails/backend';
import { DossierTone } from '../../shared/dossier/dossier-kind';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { IconName } from '../../shared/ui/icon';
import { scopeText } from '../worktrees/dossier-scope-text';
import { findingsText, smellsText, testText } from '../worktrees/merge-queue-text';

/** Waar het review-dossier uit bestaat: de worktree, wat de backend erover weet, en de wachtrij. */
export interface ReviewSources {
  worktree: WorktreeInfo;
  /** `null` zolang het dossier laadt, of als het niet laden kon. */
  dossier: MergeDossier | null;
  queue: QueueItem | null;
  base: string;
  /** De werkmap van deze tab: botst een agent daarmee, dan is het "your working copy". */
  own?: string;
}

/** Eén kaart in het bewijs. */
export interface EvidenceItem {
  id: string;
  tone: DossierTone;
  icon: IconName;
  heading: string;
  detail: string;
}

/** Wat tegenhoudt eerst, dan wat geruststelt, dan wat neutraal is (docs/ONTWERP-DOSSIERS.md, vlak 4). */
const TONE_ORDER: Record<DossierTone, number> = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

/**
 * De stappen van een review: Asked · Built · Tested · You review · Merged. Zonder vraag in de
 * notities is Asked overgeslagen; zonder wachtrij of testcommando ook Tested.
 */
export function reviewSteps(sources: ReviewSources): DossierStep[] {

  const { worktree, dossier, queue } = sources;
  const asked = dossier === null || dossier.requests.length > 0 ? step('Asked', 'done') : step('Asked', 'skipped', 'The agent recorded no request');
  const built = step('Built', worktree.ahead > 0 ? 'done' : 'current');

  let tested: DossierStep;

  if (queue === null) {
    tested = step('Tested', 'skipped', 'Not in the merge queue, so nothing tested a trial merge');
  } else if (queue.state === QueueState.QueueWaiting || queue.state === QueueState.QueueTesting) {
    tested = step('Tested', 'current', queue.state === QueueState.QueueTesting ? 'The merge queue is testing it now' : 'Waiting in the merge queue');
  } else if (queue.state === QueueState.QueueFailed || queue.state === QueueState.QueueConflict) {
    tested = step('Tested', 'current', queue.state === QueueState.QueueConflict ? 'The trial merge has conflicts' : 'The tests failed');
  } else if (queue.test === null) {
    tested = step('Tested', 'skipped', 'The merge queue has no test command');
  } else {
    tested = step('Tested', 'done');
  }

  const reviewing = worktree.ahead > 0 && tested.state !== 'current';

  return [asked, built, tested, step('You review', reviewing ? 'current' : 'todo'), step('Merged', 'todo')];
}

/** De kaarten van het bewijs, wat tegenhoudt bovenaan. */
export function reviewEvidence(sources: ReviewSources): EvidenceItem[] {

  const { worktree, dossier, queue, base } = sources;
  const items: EvidenceItem[] = [];
  const add = (item: EvidenceItem): void => void items.push(item);

  if (worktree.conflicts.length > 0) {
    add({ id: 'conflicts', tone: 'danger', icon: 'merge', heading: `Conflicts with ${base}`, detail: listText(names(worktree.conflicts)) });
  }

  if (queue?.state === QueueState.QueueConflict) {
    add({ id: 'queue-conflict', tone: 'danger', icon: 'merge', heading: 'The trial merge has conflicts', detail: listText(names(queue.conflicts)) });
  }

  if (queue !== null && queue.error !== '') {
    add({ id: 'queue-error', tone: 'danger', icon: 'stop', heading: 'The merge queue ran into an error', detail: queue.error });
  }

  if (queue?.test != null) {
    add({
      id: 'tests',
      tone: queue.test.passed ? 'success' : 'danger',
      icon: queue.test.passed ? 'check' : 'stop',
      heading: queue.test.passed ? 'Tests passed' : 'Tests failed',
      detail: testText(queue.test),
    });
  } else if (queue?.state === QueueState.QueueTesting) {
    add({ id: 'tests', tone: 'muted', icon: 'refresh', heading: 'Testing now', detail: 'The merge queue is running the tests on a trial merge' });
  } else if (queue === null) {
    add({ id: 'tests', tone: 'muted', icon: 'list', heading: 'Not tested yet', detail: 'Add it to the merge queue to test a trial merge with the base' });
  }

  const review = queue?.review ?? null;

  if (review !== null) {
    const remarks = review.findings.filter((finding) => finding.severity !== 'info').length;

    add({
      id: 'claude',
      tone: remarks > 0 ? 'warning' : 'success',
      icon: 'sparkles',
      heading: remarks > 0 ? `Claude review: ${plural(remarks, 'remark')}` : 'Claude review found nothing to fix',
      detail: review.findings.length > 0 ? findingsText(review) : review.summary,
    });
  }

  if (queue !== null && queue.smells.length > 0) {
    add({ id: 'smells', tone: 'warning', icon: 'shield', heading: plural(queue.smells.length, 'agent smell'), detail: smellsText(queue.smells) });
  }

  const outside = dossier?.scope.outside ?? [];

  if (outside.length > 0) {
    add({ id: 'scope', tone: 'warning', icon: 'file', heading: 'Outside the request', detail: `${scopeText(outside)}: ${listText(shortList(names(outside.map((file) => file.path))))}` });
  }

  const boundaries = worktree.boundaries.filter((file) => file.committed);

  if (boundaries.length > 0) {
    add({
      id: 'boundaries',
      tone: 'warning',
      icon: 'shield',
      heading: `${plural(boundaries.length, 'file')} inside a boundary`,
      detail: `${listText(shortList(names(boundaries.map((file) => file.file))))}. You confirm them when you merge.`,
    });
  }

  for (const overlap of worktree.overlaps) {
    const who = overlap.path === sources.own ? 'your working copy' : overlap.name;

    add({ id: `overlap:${overlap.path}`, tone: 'warning', icon: 'branch', heading: `Overlaps with ${who}`, detail: listText(shortList(names(overlap.files))) });
  }

  for (const editing of worktree.editing) {
    const who = editing.path === sources.own ? 'Your working copy' : editing.name;

    add({ id: `editing:${editing.path}`, tone: 'warning', icon: 'branch', heading: `${who} edits the same files`, detail: listText(shortList(names(editing.files))) });
  }

  if (worktree.conflicts.length === 0 && queue?.state !== QueueState.QueueConflict) {
    add({ id: 'clean', tone: 'success', icon: 'merge', heading: `Merges cleanly into ${base}`, detail: 'Git expects no conflicts' });
  }

  const reported = (dossier?.status?.message ?? worktree.status?.message ?? '').trim();

  if (reported !== '') {
    add({ id: 'reported', tone: 'muted', icon: 'message', heading: 'What the agent reported', detail: reported });
  }

  return items.sort((a, b) => TONE_ORDER[a.tone] - TONE_ORDER[b.tone]);
}

/** Wat de gebruiker vroeg: de eerste vraag uit de notities, en hoeveel er nog meer zijn. */
export function askedText(dossier: MergeDossier | null): string {

  const requests = dossier?.requests ?? [];

  if (requests.length === 0) {
    return '';
  }

  const first = requests[0].request.trim();

  return requests.length === 1 ? first : `${first} (and ${plural(requests.length - 1, 'later request')})`;
}

/** De bestandsnamen zonder map. */
function names(paths: readonly string[]): string[] {

  return paths.map((path) => path.split('/').pop() ?? path);
}

/** Hoogstens drie, met "N more" als er meer zijn. */
function shortList(items: string[]): string[] {

  return items.length > 3 ? [...items.slice(0, 2), `${items.length - 2} more`] : items;
}
