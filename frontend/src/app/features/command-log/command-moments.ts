import { CommandEntry } from '../../core/wails/backend';
import { isCloudProvider, isModelKind, providerName } from '../../shared/ai-providers';
import { plural } from '../../shared/format';

/**
 * Het commandolog in momenten (canvas D13): aanroepen die vlak na elkaar draaien horen bij één
 * druk op een knop. Een moment heet naar wat het veranderde (Commit, Stage, Fetch); wat alleen las
 * heet Refresh. Wat iets veranderde, mislukte of naar een model ging staat voluit; de reads die
 * lukten zijn ingeklapt.
 */

/** Hoeveel stilte er tussen twee aanroepen mag zitten om nog bij hetzelfde moment te horen. */
export const MOMENT_GAP_MS = 1000;

/** Wat een aanroep was: iets veranderen, alleen lezen, mislukt, of een vraag aan een model. */
export type CommandTone = 'change' | 'read' | 'failed' | 'model';

export interface CommandMoment {
  /** Het ID van de oudste aanroep: blijft gelijk als er nieuwe bij komen. */
  id: number;
  start: Date;
  title: string;
  tone: CommandTone;
  /** Wat opvalt: veranderingen, fouten en vragen aan een model, de nieuwste eerst. */
  shown: CommandEntry[];
  /** De reads die lukten, de nieuwste eerst; ingeklapt. */
  reads: CommandEntry[];
  /** Een paar woorden naast de titel, zoals "2 changes". */
  hint: string;
  /** De ingeklapte regel, zoals "14 reads · log, diff-tree, show". */
  readsText: string;
}

/** Hoe git-subcommando's als moment heten, als dat anders is dan het subcommando zelf. */
const TITLES: Record<string, string> = {
  add: 'Stage',
  'update-index': 'Stage',
  'cherry-pick': 'Cherry-pick',
  'update-ref': 'Update a ref',
};

/** Wat een aanroep was, voor de kleur en het teken ervoor. */
export function toneOf(entry: CommandEntry): CommandTone {

  if (entry.exitCode !== 0) {
    return 'failed';
  }

  if (isModel(entry)) {
    return 'model';
  }

  return entry.readOnly ? 'read' : 'change';
}

/** Of de aanroep naar Claude, een lokaal model of een aanbieder in de cloud ging, in plaats van naar git. */
export function isModel(entry: CommandEntry): boolean {

  return isModelKind(entry.kind);
}

/** Het subcommando van git ("commit" uit "git commit -F -"), of het eerste woord. */
export function subcommand(command: string): string {

  const words = command.trim().split(/\s+/);
  let index = words[0] === 'git' ? 1 : 0;

  while (index < words.length && words[index].startsWith('-')) {
    index += words[index] === '-c' || words[index] === '-C' ? 2 : 1;
  }

  return words[index] ?? words[0] ?? '';
}

/** Wat er na "claude model:" of "local model @ host:" staat: waar de vraag over ging. */
export function modelLabel(entry: CommandEntry): string {

  const colon = entry.command.indexOf(': ');

  return colon < 0 ? entry.command : entry.command.slice(colon + 2);
}

/** De titel van een aanroep in het dossier rechts: "git commit", "git fetch failed", "Claude: Commit message". */
export function commandTitle(entry: CommandEntry): string {

  if (isModel(entry)) {
    return `${providerName(entry.kind)}: ${modelLabel(entry)}`;
  }

  return `git ${subcommand(entry.command)}${entry.exitCode !== 0 ? ' failed' : ''}`;
}

/** Wat voor aanroep het was, in een zin. */
export function kindText(entry: CommandEntry): string {

  if (entry.kind === 'claude') {
    return 'A call to an AI provider; nothing in the repository changed';
  }

  if (entry.kind === 'local') {
    return 'A call to a local model; nothing in the repository changed';
  }

  if (isCloudProvider(entry.kind)) {
    return `A call to ${providerName(entry.kind)}; nothing in the repository changed`;
  }

  return entry.readOnly ? 'Read: it only looks' : 'Change: it writes to the repository';
}

/** Hoe lang een aanroep duurde: "212 ms" of "2.5 s". */
export function duration(entry: CommandEntry): string {

  return entry.durationMs >= 1000 ? `${(entry.durationMs / 1000).toFixed(1)} s` : `${entry.durationMs} ms`;
}

/** Groepeert aanroepen (de nieuwste eerst) in momenten, de nieuwste eerst. */
export function groupMoments(entries: readonly CommandEntry[], gap = MOMENT_GAP_MS): CommandMoment[] {

  const groups: CommandEntry[][] = [];
  let current: CommandEntry[] = [];
  let newer: CommandEntry | null = null;

  for (const entry of entries) {
    if (newer !== null && startOf(newer) - (startOf(entry) + entry.durationMs) > gap) {
      groups.push(current);
      current = [];
    }

    current.push(entry);
    newer = entry;
  }

  if (current.length > 0) {
    groups.push(current);
  }

  return groups.map(toMoment);
}

function toMoment(group: CommandEntry[]): CommandMoment {

  const shown = group.filter((entry) => toneOf(entry) !== 'read');
  const reads = group.filter((entry) => toneOf(entry) === 'read');
  const oldest = group[group.length - 1];
  // Wat het moment begon: de oudste aanroep die opvalt.
  const leading = shown.length > 0 ? shown[shown.length - 1] : null;
  const failed = shown.filter((entry) => entry.exitCode !== 0).length;
  const models = shown.filter((entry) => isModel(entry) && entry.exitCode === 0).length;
  const changes = shown.length - failed - models;

  return {
    id: oldest.id,
    start: new Date(oldest.start),
    title: leading === null ? 'Refresh' : titleOf(leading),
    tone: failed > 0 ? 'failed' : leading === null ? 'read' : toneOf(leading),
    shown,
    reads,
    hint: [
      changes > 0 ? plural(changes, 'change') : '',
      models > 0 ? plural(models, 'call to a model', 'calls to a model') : '',
      failed > 0 ? `${failed} failed` : '',
    ]
      .filter((part) => part !== '')
      .join(' · '),
    readsText: reads.length === 0 ? '' : `${plural(reads.length, 'read')} · ${readNames(reads)}`,
  };
}

function titleOf(entry: CommandEntry): string {

  if (isModel(entry)) {
    return entry.kind === 'claude' ? 'Ask Claude' : 'Ask a local model';
  }

  const sub = subcommand(entry.command);

  return TITLES[sub] ?? sub.charAt(0).toUpperCase() + sub.slice(1);
}

/** De subcommando's van de reads, oudste eerst en elk één keer: "log, diff-tree, show…". */
function readNames(reads: CommandEntry[]): string {

  const names = [...new Set([...reads].reverse().map((entry) => subcommand(entry.command)))];

  return names.length > 5 ? `${names.slice(0, 5).join(', ')}…` : names.join(', ');
}

function startOf(entry: CommandEntry): number {

  return new Date(entry.start).getTime();
}
