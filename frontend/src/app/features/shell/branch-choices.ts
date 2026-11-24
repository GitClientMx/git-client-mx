import { BranchRow, groupOf } from '../branches/branch-rows';
import { plural } from '../../shared/format';
import { timeAgo } from '../worktrees/worktree-text';

/**
 * De regels van het branch-menu in de top bar (canvas D22): één regel per branch, waar hij ook staat, in de groepen van
 * Branches. De huidige branch staat er niet tussen; die staat bovenaan als kaart.
 */

/** Wat Enter met een regel doet. */
export type ChoiceKind = 'switch' | 'checkout' | 'worktree' | 'create';

/** Een label met waar de branch staat. */
export interface ChoicePlace {
  text: string;
  tone: 'local' | 'remote' | 'agent';
}

export interface BranchChoice {
  kind: ChoiceKind;
  /** De naam zoals hij in de lijst staat, zonder remote. */
  name: string;
  /** Waar naartoe: de lokale branch, of bij uitchecken de remote branch (`origin/x`). */
  ref: string;
  places: ChoicePlace[];
  sub: string;
  /** Bij `worktree`: het pad van de worktree waar de branch uitgecheckt is. */
  worktree: string;
  merged: boolean;
}

/** Een groep regels: nog bezig, of gemerged. */
export interface ChoiceGroup {
  id: 'progress' | 'merged';
  title: string;
  hint: string;
  choices: BranchChoice[];
}

/** Een worktree, voor zover het menu hem nodig heeft. */
export interface CheckedOut {
  branch: string;
  path: string;
  current: boolean;
}

export interface BranchChoices {
  groups: ChoiceGroup[];
  /** Hoeveel gemergede branches er zijn (ook als de groep dicht is). */
  merged: number;
  /** Een nieuwe branch met de getypte naam, als die nog niet bestaat. */
  create: BranchChoice | null;
}

/**
 * De regels voor het menu. Wat er getypt is (`filter`) filtert op de naam, ook met de remote ervoor; zonder filter
 * blijven de gemergede branches weg, tenzij `showMerged`.
 */
export function branchChoices(
  rows: readonly BranchRow[],
  filter: string,
  showMerged: boolean,
  worktrees: readonly CheckedOut[],
  current: string,
  now = new Date(),
): BranchChoices {

  const query = filter.trim().toLowerCase();
  const matches = (row: BranchRow): boolean =>
    query === '' || row.name.toLowerCase().includes(query) || row.remotes.some((place) => place.branch.name.toLowerCase().includes(query));
  const others = rows.filter((row) => !row.current);
  const progress = others.filter((row) => groupOf(row) === 'progress');
  const merged = others.filter((row) => groupOf(row) === 'merged');
  const choice = (row: BranchRow): BranchChoice => toChoice(row, worktrees, current, now);
  const groups: ChoiceGroup[] = [
    { id: 'progress', title: 'In progress', hint: `work not in ${current}`, choices: progress.filter(matches).map(choice) },
  ];

  if (showMerged || query !== '') {
    groups.push({ id: 'merged', title: `Merged into ${current}`, hint: `everything in them is in ${current}`, choices: merged.filter(matches).map(choice) });
  }

  return {
    groups: groups.filter((group) => group.choices.length > 0 || (group.id === 'progress' && query === '')),
    merged: merged.length,
    create: createChoice(filter.trim(), rows, current),
  };
}

function toChoice(row: BranchRow, worktrees: readonly CheckedOut[], current: string, now: Date): BranchChoice {

  const places: ChoicePlace[] = [
    ...(row.local !== null ? [{ text: 'here', tone: 'local' as const }] : []),
    ...row.remotes.map((place) => ({ text: place.where, tone: 'remote' as const })),
    ...(row.agent ? [{ text: 'Agent', tone: 'agent' as const }] : []),
  ];
  const merged = groupOf(row) === 'merged';
  const when = timeAgo(new Date(row.newest.commitTime), now);
  const elsewhere = worktrees.find((worktree) => !worktree.current && worktree.branch === row.name);

  if (elsewhere !== undefined) {
    return { kind: 'worktree', name: row.name, ref: row.name, places, sub: `In a worktree · ${row.newest.subject} · ${when}`, worktree: elsewhere.path, merged };
  }

  if (row.local === null) {
    const remotes = row.remotes.map((place) => place.where).join(', ');
    const what = merged ? `in ${current}` : plural(row.ahead, 'commit');

    return { kind: 'checkout', name: row.name, ref: row.remotes[0].branch.name, places, sub: `${what} · only on ${remotes} · ${when}`, worktree: '', merged };
  }

  const what = merged ? `in ${current}` : plural(row.ahead, 'commit');

  return { kind: 'switch', name: row.name, ref: row.name, places, sub: `${what} · ${row.newest.subject} · ${when}`, worktree: '', merged };
}

/**
 * Een nieuwe branch met de getypte naam, als het een naam kan zijn en hij er nog niet is. Wie `origin/` typt, zoekt een
 * remote branch: dat wordt geen nieuwe branch.
 */
function createChoice(name: string, rows: readonly BranchRow[], current: string): BranchChoice | null {

  const remotes = new Set(rows.flatMap((row) => row.remotes.map((place) => place.where)));
  const invalid = name === '' || /[\s~^:?*[\\]/.test(name) || name.startsWith('-') || /[/.]$/.test(name) || name.includes('..');

  if (invalid || remotes.has(name.split('/')[0]) || rows.some((row) => row.name === name)) {
    return null;
  }

  return { kind: 'create', name, ref: '', places: [], sub: `From ${current}, where you are now`, worktree: '', merged: false };
}

/** Wat er met je wijzigingen gebeurt als je wisselt. */
export interface SwitchOutlook {
  /** Hoeveel bestanden je gewijzigd hebt. */
  changed: number;
  /** Je gewijzigde bestanden die de andere branch ook anders heeft: daar stopt git. */
  clashes: string[];
  /** Of de lijst van de andere branch compleet was; zo niet, dan is "geen botsing" niet zeker. */
  complete: boolean;
}

/**
 * Welke van je gewijzigde bestanden de andere branch anders heeft. Git wisselt niet als zo'n bestand dan overschreven zou
 * worden; de rest komt mee.
 */
export function switchOutlook(changed: readonly string[], differs: readonly string[], complete: boolean): SwitchOutlook {

  const other = new Set(differs);

  return { changed: changed.length, clashes: changed.filter((path) => other.has(path)), complete };
}
