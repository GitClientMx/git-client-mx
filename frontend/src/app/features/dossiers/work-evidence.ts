import { Landing, NO_LANDING } from '../../core/state/landing-store';
import { ChangeKind, ConflictKind, OperationKind, RequestInfo, Stash, Status, WorktreeInfo } from '../../core/wails/backend';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { EvidenceItem } from './review-evidence';

/** Waar het Your work-dossier uit bestaat: de status van de werkmap, de worktree van de tab en de stashes. */
export interface WorkSources {
  status: Status | null;
  /** De worktree van deze tab, met de agents die nu dezelfde bestanden veranderen; `null` zolang de cockpit laadt. */
  current: WorktreeInfo | null;
  stashes: readonly Stash[];
  /** Waar eigen werk landt (core/state/landing-store); weg als dat niet bekend is. */
  landing?: Landing;
  /** Bestanden die de gebruiker bewust buiten zijn commits houdt (Kept out). */
  keptOut?: readonly string[];
  /** Per geparkeerde stash de gewijzigde bestanden die hij ook raakt (zie `stashOverlap`). */
  overlapping?: readonly StashOverlap[];
}

/** Een stash die dezelfde bestanden raakt als de wijzigingen nu. */
export interface StashOverlap {
  stash: Stash;
  paths: string[];
}

/** Per stash de bestanden die ook nu gewijzigd zijn; een stash zonder gemeenschappelijke bestanden valt weg. */
export function stashOverlap(status: Status | null, stashes: readonly { stash: Stash; files: readonly string[] }[]): StashOverlap[] {

  const changed = new Set((status?.files ?? []).map((file) => file.path));

  return stashes
    .map(({ stash, files }) => ({ stash, paths: files.filter((path) => changed.has(path)) }))
    .filter((overlap) => overlap.paths.length > 0);
}

/** Of de branch van deze tab een eigen branch naast de hoofdbranch is: dan is het werk pas af als het daar in zit. */
export function isFeature(status: Status | null, landing: Landing): boolean {

  const head = status?.head;

  return head !== undefined && !head.detached && head.branch !== '' && landing.base !== '' && head.branch !== landing.base;
}

/** De open pull of merge request van deze branch, of `null`. */
export function openRequest(landing: Landing): RequestInfo | null {

  return landing.request?.state === 'open' ? landing.request : null;
}

/**
 * Hoeveel commits van deze branch nog niet in de hoofdbranch zitten; 0 op de hoofdbranch zelf, en 0
 * als de request al gemerged is (ook als dat met squash ging en de commits zelf er nooit in komen).
 */
export function notInBase(status: Status | null, landing: Landing): number {

  return isFeature(status, landing) && landing.request?.state !== 'merged' ? landing.ahead : 0;
}

/**
 * Hoeveel commits nog op geen remote staan: tegenover de upstream, of, zonder upstream, wat nog niet in
 * de hoofdbranch zit (git zegt dan 0 vooruit, ook al staat de branch nergens).
 */
export function unpushed(status: Status | null, landing: Landing): number {

  if (status === null) {
    return 0;
  }

  return status.upstream === '' ? notInBase(status, landing) : status.ahead;
}

/** "Pull request #12" of "Merge request #3". */
export function requestLabel(request: RequestInfo): string {

  const name = request.name || 'pull request';

  return `${name.charAt(0).toUpperCase()}${name.slice(1)} #${request.number}`;
}

/** Wat er aan eigen werk ligt: gewijzigde bestanden (zonder conflicten) en hoeveel daarvan gestaged. */
export function workCounts(
  status: Status | null,
  keptOut: readonly string[] = [],
): { changed: number; staged: number; untracked: number; kept: number } {

  const all = (status?.files ?? []).filter((file) => file.conflict === ConflictKind.ConflictNone);
  // Wat de gebruiker bewust buiten de commit houdt telt niet als vergeten; is zo'n bestand toch gestaged, dan gaat het mee.
  const files = all.filter((file) => !keptOut.includes(file.path) || file.staged !== ChangeKind.ChangeNone);

  return {
    changed: files.length,
    staged: files.filter((file) => file.staged !== ChangeKind.ChangeNone).length,
    untracked: files.filter((file) => file.unstaged === ChangeKind.ChangeUntracked && file.staged === ChangeKind.ChangeNone).length,
    kept: all.length - files.length,
  };
}

/**
 * De stappen van eigen werk: Changed · Staged · Committed · Pushed, en op een eigen branch naast de
 * basis ook In <basis>. Met wijzigingen is Staged aan de beurt zolang er niets gestaged is, daarna
 * Committed; zonder wijzigingen maar met commits die nog op geen remote staan Pushed; daarna, op een
 * eigen branch, In <basis> tot de commits daar zitten.
 */
export function workSteps(status: Status | null, landing: Landing = NO_LANDING, keptOut: readonly string[] = []): DossierStep[] {

  const { changed, staged } = workCounts(status, keptOut);
  const pending = unpushed(status, landing);
  const feature = isFeature(status, landing);
  const base = landing.base;

  if (changed > 0) {
    return [
      step('Changed', 'done'),
      step('Staged', staged > 0 ? 'done' : 'current'),
      step('Committed', staged > 0 ? 'current' : 'todo'),
      step('Pushed', 'todo'),
      ...(feature ? [step(`In ${base}`, 'todo')] : []),
    ];
  }

  return [
    step('Changed', 'done'),
    step('Staged', 'done'),
    step('Committed', 'done'),
    step('Pushed', pending > 0 ? 'current' : 'done'),
    ...(feature ? [step(`In ${base}`, pending > 0 ? 'todo' : notInBase(status, landing) > 0 ? 'current' : 'done')] : []),
  ];
}

/** De kaarten van het bewijs bij eigen werk, wat tegenhoudt bovenaan. */
export function workEvidence(sources: WorkSources): EvidenceItem[] {

  const { status, current, stashes } = sources;
  const landing = sources.landing ?? NO_LANDING;
  const base = landing.base;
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

  const { untracked, kept } = workCounts(status, sources.keptOut);

  if (untracked > 0) {
    items.push({ id: 'untracked', tone: 'muted', icon: 'file', heading: `${plural(untracked, 'new file')} not tracked yet`, detail: 'Stage them to put them in the commit' });
  }

  if (kept > 0) {
    items.push({ id: 'kept', tone: 'muted', icon: 'eye', heading: `${plural(kept, 'file')} kept out of the commit`, detail: 'You chose to leave these out, so they are not counted as forgotten' });
  }

  for (const { stash, paths } of sources.overlapping ?? []) {
    items.push({
      id: `stash:${stash.hash}`,
      tone: 'warning',
      icon: 'stash',
      heading: `Parked work touches ${plural(paths.length, 'file')} you changed too`,
      detail: `${stash.message.trim() || 'A stash'}: ${listText(shortNames(paths))}. Applying it later can conflict with what you change now`,
    });
  }

  const pending = unpushed(status, landing);
  const toBase = notInBase(status, landing);
  const request = openRequest(landing);

  if (status.upstream === '') {
    items.push({
      id: 'upstream',
      tone: pending > 0 ? 'accent' : 'muted',
      icon: 'publish',
      heading: pending > 0 ? `${plural(pending, 'commit')} not on a remote yet` : 'Not on a remote yet',
      detail: 'Publish puts this branch on the remote',
    });
  } else if (status.ahead > 0) {
    items.push({ id: 'upstream', tone: 'muted', icon: 'push', heading: `${plural(status.ahead, 'commit')} not pushed yet`, detail: `Ahead of ${status.upstream}` });
  } else if (status.behind === 0) {
    items.push({ id: 'upstream', tone: 'success', icon: 'check', heading: `Up to date with ${status.upstream}`, detail: 'A push needs no pull first' });
  }

  if (toBase > 0 && request !== null) {
    const conflicts = request.mergeable === 'conflicts';

    items.push({
      id: 'base',
      tone: conflicts ? 'danger' : 'accent',
      icon: 'merge',
      heading: `${requestLabel(request)} is ${request.draft ? 'a draft' : 'open'}`,
      detail: conflicts
        ? `${request.title} · it conflicts with ${request.base}; update the branch first`
        : `${request.title} · ${plural(toBase, 'commit')} land in ${request.base} when it is merged`,
    });
  } else if (toBase > 0) {
    items.push({
      id: 'base',
      tone: 'accent',
      icon: 'merge',
      heading: `${plural(toBase, 'commit')} not in ${base} yet`,
      detail: `Merge into ${base} to finish, or compare first`,
    });
  } else if (landing.request?.state === 'merged') {
    items.push({ id: 'base', tone: 'success', icon: 'check', heading: `${requestLabel(landing.request)} is merged`, detail: `Pull ${base} to get it here` });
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
