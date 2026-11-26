import { BranchInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * Branches (canvas D17): één regel per branch, waar hij ook staat (hier en op elke remote), in groepen naar wat hij
 * is ten opzichte van de huidige branch: de huidige, nog bezig (werk dat er niet in zit), of gemerged.
 */

/** Waar een branch staat: hier, of op een remote. */
export interface Place {
  /** "here" voor de lokale branch, anders de naam van de remote. */
  where: string;
  branch: BranchInfo;
}

/** Eén branch, met alle plekken waar hij staat. */
export interface BranchRow {
  /** De naam zonder remote: "ontwerp/compare". */
  name: string;
  local: BranchInfo | null;
  /** De remotes waar hij staat, in de volgorde van de remotes. */
  remotes: Place[];
  /** De plek met de nieuwste commit: daarvan staan het onderwerp en de datum in de lijst. */
  newest: BranchInfo;
  current: boolean;
  /** De meeste commits die hij op een van zijn plekken heeft en de huidige branch niet. */
  ahead: number;
  /**
   * Het werk dat de huidige branch mist, zit er al in onder een andere hash (rebase of cherry-pick, roadmap 85): elke plek
   * met eigen commits is `sameChange`. Een squash-merge vindt dit niet.
   */
  sameChange: boolean;
  agent: boolean;
}

export type BranchGroup = 'current' | 'progress' | 'merged';

/** Een chip met waar de branch staat, en hoe die plek zich verhoudt. */
export interface Chip {
  text: string;
  tone: 'current' | 'local' | 'same' | 'push' | 'pull' | 'plain' | 'gone';
  title: string;
}

/** Voegt de lokale en remote branches samen tot één regel per naam, de nieuwste eerst. */
export function branchRows(branches: readonly BranchInfo[], remotes: readonly string[]): BranchRow[] {

  const byName = new Map<string, { local: BranchInfo | null; remotes: Place[] }>();
  const entry = (name: string): { local: BranchInfo | null; remotes: Place[] } => {
    const found = byName.get(name) ?? { local: null, remotes: [] };

    byName.set(name, found);

    return found;
  };

  for (const branch of branches) {
    if (!branch.remote) {
      entry(branch.name).local = branch;
      continue;
    }

    const remote = remotes.find((name) => branch.name.startsWith(`${name}/`));

    if (remote !== undefined) {
      entry(branch.name.slice(remote.length + 1)).remotes.push({ where: remote, branch });
    }
  }

  const rows: BranchRow[] = [];

  for (const [name, { local, remotes: places }] of byName) {
    places.sort((a, b) => remotes.indexOf(a.where) - remotes.indexOf(b.where));

    const all = [...(local === null ? [] : [local]), ...places.map((place) => place.branch)];
    const newest = all.reduce((best, branch) => (time(branch) > time(best) ? branch : best));

    rows.push({
      name,
      local,
      remotes: places,
      newest,
      current: local?.current ?? false,
      ahead: Math.max(...all.map((branch) => branch.baseAhead)),
      sameChange: !(local?.current ?? false) && all.some((branch) => branch.baseAhead > 0) && all.every((branch) => branch.baseAhead === 0 || branch.sameChange),
      agent: name.startsWith('agent/'),
    });
  }

  return rows.sort((a, b) => time(b.newest) - time(a.newest) || a.name.localeCompare(b.name));
}

/** In welke groep een branch hoort. */
export function groupOf(row: BranchRow): BranchGroup {

  if (row.current) {
    return 'current';
  }

  return row.ahead > 0 ? 'progress' : 'merged';
}

/** De chips met waar een branch staat. Bij de huidige branch zegt een remote hoeveel er nog naartoe moet. */
export function chips(row: BranchRow): Chip[] {

  const result: Chip[] = [];
  const local = row.local;

  if (local !== null) {
    result.push(local.current ? { text: '● here', tone: 'current', title: 'Checked out' } : { text: 'here', tone: 'local', title: 'On this computer' });
  }

  for (const place of row.remotes) {
    result.push(remoteChip(row, place));
  }

  if (local !== null && local.upstreamGone) {
    result.push({ text: `${local.upstream} is gone`, tone: 'gone', title: 'The branch was deleted on the remote' });
  }

  return result;
}

function remoteChip(row: BranchRow, place: Place): Chip {

  const remote = place.branch;
  const local = row.local;

  if (row.current) {
    // Ten opzichte van de huidige branch: wat de remote mist, en wat hij heeft dat hier niet is.
    if (remote.baseBehind > 0) {
      return { text: `${place.where} · ${remote.baseBehind} to push`, tone: 'push', title: `${plural(remote.baseBehind, 'commit')} here are not on ${place.where} yet` };
    }

    if (remote.baseAhead > 0) {
      return { text: `${place.where} · ${remote.baseAhead} to pull`, tone: 'pull', title: `${place.where} has ${plural(remote.baseAhead, 'commit')} that are not here` };
    }

    return { text: place.where, tone: 'same', title: 'The same commit as here' };
  }

  if (local !== null && local.commit === remote.commit) {
    return { text: place.where, tone: 'same', title: 'The same commit as here' };
  }

  if (local !== null && local.upstream === remote.name && (local.ahead > 0 || local.behind > 0)) {
    const parts = [local.ahead > 0 ? `${local.ahead} to push` : '', local.behind > 0 ? `${local.behind} to pull` : ''].filter((part) => part !== '');

    return { text: `${place.where} · ${parts.join(', ')}`, tone: local.ahead > 0 ? 'push' : 'pull', title: `Compared with ${remote.name}` };
  }

  return { text: place.where, tone: 'plain', title: remote.name };
}

/** De kop in één zin: wat er bezig is, wat weg kan, en hoe ver de remotes achter de huidige branch zijn. */
export function summary(rows: readonly BranchRow[], current: string): string {

  const progress = rows.filter((row) => groupOf(row) === 'progress').length;
  const merged = rows.filter((row) => groupOf(row) === 'merged').length;
  const head = rows.find((row) => row.current);
  const parts = [
    progress === 0 ? `${current} is the only branch with work of its own` : `${plural(progress, 'branch', 'branches')} with work not in ${current}`,
    merged > 0 ? `${merged} merged into ${current} and can go` : '',
  ];
  const behind = (head?.remotes ?? []).filter((place) => place.branch.baseBehind > 0);

  if (behind.length > 0) {
    const text = (place: Place, index: number): string =>
      index === 0 ? `${place.where} is ${plural(place.branch.baseBehind, 'commit')} behind ${current}` : `${place.where} ${place.branch.baseBehind}`;

    parts.push(behind.map(text).join(', '));
  }

  return parts.filter((part) => part !== '').join(' · ');
}

function time(branch: BranchInfo): number {

  return new Date(branch.commitTime).getTime();
}
