import { AcrossRepository, Group } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * Hoe de repositories van een groep erbij staan (canvas D26): per repository labels met de branch en de stand, per groep één
 * regel in de lijst links en één zin boven de gekozen groep. De stand komt van `AcrossService.Local`: alleen git, geen forge.
 */

/** Een label bij een repository. */
export interface StateChip {
  text: string;
  tone: 'branch' | 'ok' | 'warn' | 'plain';
}

/** De labels van één repository: de branch, schoon of hoeveel er veranderd is, en hoe hij tot zijn upstream staat. */
export function stateChips(repository: AcrossRepository): StateChip[] {

  const local = repository.local;

  if (local === null) {
    return [];
  }

  const chips: StateChip[] = [
    { text: local.detached ? 'detached HEAD' : local.branch || 'no commits yet', tone: 'branch' },
    local.changes === 0 ? { text: 'clean', tone: 'ok' } : { text: plural(local.changes, 'change'), tone: 'warn' },
  ];

  if (local.upstream === '') {
    chips.push({ text: 'no upstream', tone: 'plain' });
  } else if (local.ahead === 0 && local.behind === 0) {
    chips.push({ text: 'in sync', tone: 'plain' });
  } else {
    if (local.ahead > 0) {
      chips.push({ text: `${local.ahead} to push`, tone: 'warn' });
    }

    if (local.behind > 0) {
      chips.push({ text: `${local.behind} to pull`, tone: 'warn' });
    }
  }

  return chips;
}

/** Wat er van een groep bekend is: welke mappen weg zijn, en de stand van de rest voor zover die binnen is. */
interface Tally {
  total: number;
  gone: number;
  known: AcrossRepository[];
  changed: AcrossRepository[];
  ahead: AcrossRepository[];
  behind: AcrossRepository[];
}

function tally(group: Group, states: ReadonlyMap<string, AcrossRepository>): Tally {

  const known = group.folders.map((folder) => states.get(folder.path)).filter((state): state is AcrossRepository => state !== undefined && state.local !== null);

  return {
    total: group.folders.length,
    gone: group.folders.filter((folder) => folder.status !== 'ok').length,
    known,
    changed: known.filter((state) => (state.local?.changes ?? 0) > 0),
    ahead: known.filter((state) => (state.local?.ahead ?? 0) > 0),
    behind: known.filter((state) => (state.local?.behind ?? 0) > 0),
  };
}

/** De regel onder een groep in de lijst links: "all clean · 1 to push", "2 with changes", "1 folder is gone". */
export function groupLine(group: Group, states: ReadonlyMap<string, AcrossRepository>): string {

  const count = tally(group, states);

  if (count.total === 0) {
    return 'empty';
  }

  if (count.known.length === 0 && count.gone < count.total) {
    return 'looking…';
  }

  const parts: string[] = [];

  if (count.gone > 0) {
    parts.push(count.gone === 1 ? '1 folder is gone' : `${count.gone} folders are gone`);
  }

  if (count.changed.length > 0) {
    parts.push(`${count.changed.length} with changes`);
  } else if (count.gone === 0) {
    parts.push('all clean');
  }

  if (count.ahead.length > 0) {
    parts.push(`${count.ahead.length} to push`);
  }

  if (count.behind.length > 0) {
    parts.push(`${count.behind.length} to pull`);
  }

  return parts.join(' · ');
}

/** De zin boven de gekozen groep: "3 repositories, all clean. favorites has 1 commit to push." */
export function groupSentence(group: Group, states: ReadonlyMap<string, AcrossRepository>): string {

  const count = tally(group, states);

  if (count.total === 0) {
    return 'No repositories in this group yet. Add one, then open them all as tabs or fetch them in one go.';
  }

  const head = plural(count.total, 'repository', 'repositories');
  const clean = count.changed.length === 0 && count.gone === 0 && count.known.length === count.total;
  const sentences = [`${head}${clean ? ', all clean' : ''}.`];

  if (count.changed.length > 0) {
    sentences.push(about(count.changed, (state) => plural(state.local?.changes ?? 0, 'changed file'), 'changed files'));
  }

  if (count.ahead.length > 0) {
    sentences.push(about(count.ahead, (state) => `${plural(state.local?.ahead ?? 0, 'commit')} to push`, 'commits to push'));
  }

  if (count.behind.length > 0) {
    sentences.push(about(count.behind, (state) => `${plural(state.local?.behind ?? 0, 'commit')} to pull`, 'commits to pull'));
  }

  if (count.gone > 0) {
    sentences.push(count.gone === 1 ? '1 folder is gone.' : `${count.gone} folders are gone.`);
  }

  return sentences.join(' ');
}

/** "favorites has 1 commit to push." of, met meer, "favorites and work have commits to push." */
function about(states: readonly AcrossRepository[], what: (state: AcrossRepository) => string, many: string): string {

  if (states.length === 1) {
    return `${states[0].name} has ${what(states[0])}.`;
  }

  const names = states.length === 2 ? `${states[0].name} and ${states[1].name}` : `${states[0].name}, ${states[1].name} and ${plural(states.length - 2, 'more')}`;
  return `${names} have ${many}.`;
}
