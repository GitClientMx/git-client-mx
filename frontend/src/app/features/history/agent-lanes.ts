import { AgentState, EdgeKind, GraphRow, LogEntry, QueueItem, WorktreeInfo } from '../../core/wails/backend';

/** Het aantal kleuren in het palet voor agent-lanes (--agent-lane-0 tot en met --agent-lane-7). */
export const AGENT_COLORS = 8;

/** Kleurnummers vanaf hier horen bij een agent in plaats van bij het gewone palet van de graph. */
export const AGENT_COLOR_BASE = 1000;

/** De stand van een agent-branch zoals het label hem toont. */
export type AgentLaneState = 'working' | 'waiting' | 'queued' | 'landed' | 'done' | 'blocked' | 'idle';

const LABELS: Record<AgentLaneState, string> = {
  working: 'Working',
  waiting: 'Waiting',
  queued: 'In the queue',
  landed: 'Landed',
  done: 'Done',
  blocked: 'Blocked',
  idle: 'Idle',
};

/** Het label bij de kop van een agent-branch. */
export interface AgentTag {
  /** De naam van de agent: de map van zijn worktree. */
  name: string;
  /** De worktree, voor het dossier. */
  path: string;
  branch: string;
  state: AgentLaneState;
  label: string;
  /** De worktree of branch waarop deze keten voortbouwt (44); leeg als hij er niet op voortbouwt. */
  parent: string;
  /** Welke van de agent-kleuren de agent heeft, stabiel per naam. */
  color: number;
}

/** Wat de graph nodig heeft: de labels per commit en de herkleurde rijen. */
export interface AgentLanes {
  /** De labels per hash van de kop van een branch. */
  tags: ReadonlyMap<string, AgentTag[]>;
  /** De rijen met een agent-kleur, per hash; wat er niet in staat blijft zoals het is. */
  rows: ReadonlyMap<string, GraphRow>;
  /** De commits op een agent-lane, om op te filteren. */
  owned: ReadonlySet<string>;
  /** Per commit op een agent-lane de naam van de agent, om op één keten te filteren. */
  ownedBy: ReadonlyMap<string, string>;
  /** Per commit waar een keten-kind van afsplitst: de kinderen, voor de ouder-kindlijn. */
  forks: ReadonlyMap<string, AgentTag[]>;
}

/** Een keten van agents: de wortel (de agent die op niets anders voortbouwt) en alle namen erin. */
export interface AgentChain {
  root: string;
  members: string[];
}

/**
 * De ketens (44) van de agents in beeld: groepen van twee of meer agents die op elkaar voortbouwen. Een
 * ouder kan als worktree-naam of als branch bekend staan; een ouder die geen agent is, maakt geen keten.
 */
export function agentChains(tags: readonly AgentTag[]): AgentChain[] {

  const byKey = new Map<string, AgentTag>();

  for (const tag of tags) {
    byKey.set(tag.name, tag);
    byKey.set(tag.branch, tag);
  }

  const rootOf = (tag: AgentTag): AgentTag => {
    let current = tag;

    // De stap-teller houdt een kring in de gegevens van een oneindige lus af.
    for (let step = 0; step < tags.length; step++) {
      const parent = current.parent === '' ? undefined : byKey.get(current.parent);

      if (parent === undefined || parent === current) {
        break;
      }

      current = parent;
    }

    return current;
  };

  const chains = new Map<string, string[]>();

  for (const tag of tags) {
    const root = rootOf(tag).name;

    chains.set(root, [...(chains.get(root) ?? []), tag.name]);
  }

  return [...chains.entries()].filter(([, members]) => members.length > 1).map(([root, members]) => ({ root, members }));
}

/** Een vaste kleur per naam (FNV-1a), zodat dezelfde agent altijd dezelfde kleur houdt. */
export function agentColor(name: string): number {

  let hash = 0x811c9dc5;

  for (let i = 0; i < name.length; i++) {
    hash = Math.imul(hash ^ name.charCodeAt(i), 0x01000193) >>> 0;
  }

  return hash % AGENT_COLORS;
}

/**
 * De agent-branches van de cockpit als labels: elke agent-worktree met een branch, behalve de eigen
 * werkmap van de tab. De stand komt uit de wachtrij, de basis en wat de agent meldde; geen git-aanroep.
 */
export function agentTags(worktrees: readonly WorktreeInfo[], queue: readonly QueueItem[], baseCommit: string): AgentTag[] {

  const queued = new Set(queue.map((item) => item.path));

  return worktrees
    .filter((worktree) => worktree.agent && !worktree.current && !worktree.main && worktree.branch !== '' && worktree.head !== '')
    .map((worktree) => {
      const state = laneState(worktree, queued.has(worktree.path), baseCommit);

      return {
        name: worktree.name,
        path: worktree.path,
        branch: worktree.branch,
        state,
        label: LABELS[state],
        parent: worktree.parentName,
        color: agentColor(worktree.name),
      };
    });
}

function laneState(worktree: WorktreeInfo, queued: boolean, baseCommit: string): AgentLaneState {

  if (queued) {
    return 'queued';
  }

  // Geen eigen commits meer en toch niet op de basis: de branch is in de basis gemerged.
  if (worktree.ahead === 0 && worktree.head !== baseCommit) {
    return 'landed';
  }

  switch (worktree.status?.state) {
    case AgentState.AgentWorking:
      return 'working';
    case AgentState.AgentWaiting:
      return 'waiting';
    case AgentState.AgentDone:
      return 'done';
    case AgentState.AgentBlocked:
      return 'blocked';
    default:
      return worktree.locked ? 'working' : 'idle';
  }
}

/** De tekst van het label: "agent-a · Working", met "on <ouder>" als de branch in een keten zit. */
export function tagText(tag: AgentTag): string {

  const base = `${tag.name} · ${tag.label}`;

  return tag.parent === '' ? base : `${base} · on ${tag.parent}`;
}

/**
 * Legt de agent-branches in de geladen commits: de labels bij de koppen, en de lijn van elke branch (de
 * eerste-ouder-lijn over zijn eigen commits, tot waar hij afsplitste) in zijn eigen kleur. Eén keer
 * lopen over de commits; zonder agent in beeld gebeurt er niets.
 *
 * `ahead` begrenst de lijn: dat zijn de commits die nog niet in de basis zitten. Bij een keten telt dat
 * ook de commits van de ouder mee, dus de lijn stopt bij de kop van een andere agent.
 */
export function buildAgentLanes(entries: readonly LogEntry[], tags: readonly AgentTag[], worktrees: readonly WorktreeInfo[]): AgentLanes | null {

  if (tags.length === 0 || entries.length === 0) {
    return null;
  }

  const index = new Map<string, number>();

  entries.forEach((entry, i) => index.set(entry.hash, i));

  const aheadOf = new Map(worktrees.map((worktree) => [worktree.path, worktree.ahead]));
  const headOf = new Map(worktrees.map((worktree) => [worktree.path, worktree.head]));
  const heads = new Set(tags.map((tag) => headOf.get(tag.path) ?? ''));
  const result: AgentLanes = { tags: new Map(), rows: new Map(), owned: new Set(), ownedBy: new Map(), forks: new Map() };
  const ownedBy = result.ownedBy as Map<string, string>;
  const forks = result.forks as Map<string, AgentTag[]>;
  const rows = result.rows as Map<string, GraphRow>;
  const owned = result.owned as Set<string>;
  const byHead = result.tags as Map<string, AgentTag[]>;

  for (const tag of tags) {
    const head = headOf.get(tag.path) ?? '';
    const start = index.get(head);

    if (start === undefined) {
      continue;
    }

    byHead.set(head, [...(byHead.get(head) ?? []), tag]);

    // Een landed of idle branch heeft geen eigen commits: alleen het label, geen lijn.
    const limit = aheadOf.get(tag.path) ?? 0;

    if (tag.state !== 'landed') {
      const fork = colorLine(entries, index, rows, owned, ownedBy, tag.name, heads, start, limit, AGENT_COLOR_BASE + tag.color);

      // Een keten-kind laat zien waar hij van zijn ouder afsplitste.
      if (tag.parent !== '' && fork !== null) {
        forks.set(fork, [...(forks.get(fork) ?? []), tag]);
      }
    }
  }

  return result;
}

/**
 * Kleurt de eerste-ouder-lijn vanaf `start`, hoogstens `limit` commits, en het stukje naar waar hij
 * afsplitste. Geeft de hash van die afsplitsing terug, of `null` als de lijn eerder stopte.
 */
function colorLine(
  entries: readonly LogEntry[],
  index: ReadonlyMap<string, number>,
  rows: Map<string, GraphRow>,
  owned: Set<string>,
  ownedBy: Map<string, string>,
  name: string,
  heads: ReadonlySet<string>,
  start: number,
  limit: number,
  color: number,
): string | null {

  let current = start;

  for (let step = 0; step < limit; step++) {
    const entry = entries[current];

    // Wat een andere branch al claimde of de kop van een andere agent is, blijft van die ander.
    if (owned.has(entry.hash) || (step > 0 && heads.has(entry.hash))) {
      return step > 0 ? entry.hash : null;
    }

    owned.add(entry.hash);
    ownedBy.set(entry.hash, name);

    const parent = entry.parents.length > 0 ? index.get(entry.parents[0]) : undefined;
    const base = rows.get(entry.hash) ?? entry.graph;
    const lane = firstParentLane(base);

    rows.set(entry.hash, { ...base, color, edges: base.edges.map((edge) => (edge.kind === EdgeKind.EdgeTop && edge.to === base.column && edge.color === base.color
      ? { ...edge, color }
      : edge)) });

    if (lane === null || parent === undefined) {
      return null;
    }

    paintBetween(entries, rows, current, parent, lane, base.color, color);

    current = parent;

    if (step === limit - 1) {
      // Het stukje van de laatste eigen commit naar de basis: waar de branch afsplitste.
      recolorTop(entries[current], rows, lane, base.color, color);

      return entries[current].hash;
    }
  }

  return null;
}

/** De baan waarin de lijn naar de eerste ouder de rij uitgaat, of `null` zonder zo'n lijn. */
function firstParentLane(row: GraphRow): number | null {

  const edge = row.edges.find((candidate) => candidate.kind === EdgeKind.EdgeBottom && candidate.from === row.column && candidate.color === row.color);

  return edge === undefined ? null : edge.to;
}

/** Herkleurt de onderlijn van de commit op rij `from`, en de doorlopende lijnen in `lane` tot rij `to`. */
function paintBetween(
  entries: readonly LogEntry[],
  rows: Map<string, GraphRow>,
  from: number,
  to: number,
  lane: number,
  old: number,
  color: number,
): void {

  const start = entries[from];
  const startRow = rows.get(start.hash) ?? start.graph;

  rows.set(start.hash, {
    ...startRow,
    edges: startRow.edges.map((edge) => (edge.kind === EdgeKind.EdgeBottom && edge.from === startRow.column && edge.color === old ? { ...edge, color } : edge)),
  });

  for (let i = from + 1; i < to; i++) {
    const entry = entries[i];
    const row = rows.get(entry.hash) ?? entry.graph;

    if (row.edges.some((edge) => edge.kind === EdgeKind.EdgeThrough && edge.from === lane && edge.color === old)) {
      rows.set(entry.hash, { ...row, edges: row.edges.map((edge) => (edge.kind === EdgeKind.EdgeThrough && edge.from === lane && edge.color === old ? { ...edge, color } : edge)) });
    }
  }
}

/** Herkleurt de lijn die van boven in baan `lane` op de commit uitkomt, het laatste stukje van de branch. */
function recolorTop(entry: LogEntry, rows: Map<string, GraphRow>, lane: number, old: number, color: number): void {

  const row = rows.get(entry.hash) ?? entry.graph;

  if (row.edges.some((edge) => edge.kind === EdgeKind.EdgeTop && edge.from === lane && edge.color === old)) {
    rows.set(entry.hash, { ...row, edges: row.edges.map((edge) => (edge.kind === EdgeKind.EdgeTop && edge.from === lane && edge.color === old ? { ...edge, color } : edge)) });
  }
}
