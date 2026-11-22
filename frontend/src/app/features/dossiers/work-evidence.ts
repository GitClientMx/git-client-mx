import { ChangeKind, ConflictKind, OperationKind, Stash, Status, WorktreeInfo } from '../../core/wails/backend';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { EvidenceItem } from './review-evidence';

/** Waar het Your work-dossier uit bestaat: de status van de werkmap, de worktree van de tab en de stashes. */
export interface WorkSources {
  status: Status | null;
  /** De worktree van deze tab, met de agents die nu dezelfde bestanden veranderen; `null` zolang de cockpit laadt. */
  current: WorktreeInfo | null;
  stashes: readonly Stash[];
}

/** Wat er aan eigen werk ligt: gewijzigde bestanden (zonder conflicten) en hoeveel daarvan gestaged. */
export function workCounts(status: Status | null): { changed: number; staged: number; untracked: number } {

  const files = (status?.files ?? []).filter((file) => file.conflict === ConflictKind.ConflictNone);

  return {
    changed: files.length,
    staged: files.filter((file) => file.staged !== ChangeKind.ChangeNone).length,
    untracked: files.filter((file) => file.unstaged === ChangeKind.ChangeUntracked && file.staged === ChangeKind.ChangeNone).length,
  };
}

/**
 * De stappen van eigen werk: Changed · Staged · Committed · Pushed. Met wijzigingen is Staged aan de
 * beurt zolang er niets gestaged is, daarna Committed; zonder wijzigingen maar met commits die nog
 * niet op de remote staan Pushed. Is alles gepusht, dan is alles af.
 */
export function workSteps(status: Status | null): DossierStep[] {

  const { changed, staged } = workCounts(status);
  const ahead = status?.ahead ?? 0;

  if (changed > 0) {
    return [step('Changed', 'done'), step('Staged', staged > 0 ? 'done' : 'current'), step('Committed', staged > 0 ? 'current' : 'todo'), step('Pushed', 'todo')];
  }

  return [step('Changed', 'done'), step('Staged', 'done'), step('Committed', 'done'), step('Pushed', ahead > 0 ? 'current' : 'done')];
}

/** De kaarten van het bewijs bij eigen werk, wat tegenhoudt bovenaan. */
export function workEvidence(sources: WorkSources): EvidenceItem[] {

  const { status, current, stashes } = sources;
  const items: EvidenceItem[] = [];

  if (status === null) {
    return items;
  }

  const operation = status.operation.kind;

  if (operation !== OperationKind.OperationNone && operation !== OperationKind.OperationBisect) {
    items.push({ id: 'operation', tone: 'danger', icon: 'merge', heading: 'An operation is in progress', detail: 'Finish or abort it in Changes before you commit here' });
  }

  for (const editing of current?.editing ?? []) {
    items.push({
      id: `editing:${editing.path}`,
      tone: 'warning',
      icon: 'branch',
      heading: `Clash ahead with ${editing.name}`,
      detail: `It changes ${listText(shortNames(editing.files))} too; commit or tell the agent before one of you merges`,
    });
  }

  if (status.behind > 0) {
    items.push({ id: 'behind', tone: 'warning', icon: 'pull', heading: `${plural(status.behind, 'commit')} to pull first`, detail: `${status.upstream} moved on; pull before you push` });
  }

  const { untracked } = workCounts(status);

  if (untracked > 0) {
    items.push({ id: 'untracked', tone: 'muted', icon: 'file', heading: `${plural(untracked, 'new file')} not tracked yet`, detail: 'Stage them to put them in the commit' });
  }

  if (status.upstream === '') {
    items.push({ id: 'upstream', tone: 'muted', icon: 'publish', heading: 'Not on a remote yet', detail: 'Publish puts this branch on the remote' });
  } else if (status.ahead > 0) {
    items.push({ id: 'upstream', tone: 'muted', icon: 'push', heading: `${plural(status.ahead, 'commit')} not pushed yet`, detail: `Ahead of ${status.upstream}` });
  } else if (status.behind === 0) {
    items.push({ id: 'upstream', tone: 'success', icon: 'check', heading: `Up to date with ${status.upstream}`, detail: 'A push needs no pull first' });
  }

  if (stashes.length > 0) {
    const newest = stashes[0].message.trim();

    items.push({
      id: 'stashes',
      tone: 'muted',
      icon: 'stash',
      heading: `Parked work: ${plural(stashes.length, 'stash', 'stashes')}`,
      detail: newest === '' ? 'Look them up under Parked work' : `Newest: “${newest}”`,
    });
  }

  const order: Record<EvidenceItem['tone'], number> = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

  return items.sort((a, b) => order[a.tone] - order[b.tone]);
}

/** Hoogstens drie bestandsnamen zonder map, met "N more". */
function shortNames(paths: readonly string[]): string[] {

  const names = paths.map((path) => path.split('/').pop() ?? path);

  return names.length > 3 ? [...names.slice(0, 2), `${names.length - 2} more`] : names;
}
