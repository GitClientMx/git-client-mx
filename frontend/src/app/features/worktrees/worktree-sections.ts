import { AgentState, QueueItem, QueueState, SemanticWarning, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { DossierTone } from '../../shared/dossier/dossier-kind';
import { plural } from '../../shared/format';
import { IconName } from '../../shared/ui/icon';
import { firstLine } from './attempt-text';
import { boundaryLine, boundaryText } from './boundaries';
import { semanticShort } from './semantic-text';
import { editingText } from './worktree-text';

/** De secties van de lijst, in deze volgorde: wat van je vraagt eerst (canvas D10). */
export type SectionKey = 'needs' | 'ready' | 'working' | 'other';

export const SECTION_ORDER: readonly SectionKey[] = ['needs', 'ready', 'working', 'other'];

export const SECTION_TITLE: Record<SectionKey, string> = { needs: 'Needs you', ready: 'Ready', working: 'Working', other: 'Other' };

export const SECTION_TONE: Record<SectionKey, DossierTone> = { needs: 'warning', ready: 'success', working: 'accent', other: 'muted' };

/** Een klein label onder de regel, voor wat er verder speelt; de rest staat in de title. */
export interface RowChip {
  text: string;
  tone: DossierTone;
  title: string;
}

/** Hoe een rij eruitziet: het icoonvlak, één regel uitleg, en hoogstens één chip. */
export interface RowLook {
  icon: IconName;
  tone: DossierTone;
  line: string;
  /** De kleur van de regel: gedempt, of die van wat er misgaat. */
  lineTone: DossierTone;
  chip: RowChip | null;
}

/** Wat een rij nodig heeft om te weten waar hij staat. */
export interface RowSources {
  worktree: WorktreeInfo;
  queue: QueueItem | null;
  semantic: readonly SemanticWarning[];
  base: string;
}

/** Waar een worktree in de lijst staat: wat van je vraagt, klaar, bezig, of de rest. */
export function sectionOf(worktree: WorktreeInfo, queue: QueueItem | null): SectionKey {

  const state = worktree.status?.state;

  if (worktree.current) {
    return 'other';
  }

  if (
    worktree.prunable ||
    state === AgentState.AgentWaiting ||
    state === AgentState.AgentBlocked ||
    worktree.stuck !== null ||
    worktree.conflicts.length > 0 ||
    queue?.state === QueueState.QueueConflict ||
    queue?.state === QueueState.QueueFailed
  ) {
    return 'needs';
  }

  if (queue?.state === QueueState.QueueReady) {
    return 'ready';
  }

  if (worktree.locked || state === AgentState.AgentWorking || queue?.state === QueueState.QueueWaiting || queue?.state === QueueState.QueueTesting) {
    return 'working';
  }

  return worktree.ahead > 0 && !worktree.contained ? 'ready' : 'other';
}

/** De sectie van een opdracht met pogingen: die van de poging die het meest van je vraagt. */
export function groupSection(attempts: readonly SectionKey[]): SectionKey {

  return SECTION_ORDER.find((key) => attempts.includes(key)) ?? 'other';
}

/** Het icoonvlak, de regel en de chip van een worktree in de lijst. */
export function rowLook(sources: RowSources): RowLook {

  const { worktree, queue, base } = sources;
  const section = sectionOf(worktree, queue);
  const icon: IconName = worktree.agent ? 'sparkles' : 'worktree';
  const commits = worktree.ahead > 0 ? plural(worktree.ahead, 'commit') : '';
  const message = worktree.status?.message.trim() ?? '';
  const state = worktree.status?.state;
  const chip = firstChip(sources);

  if (section === 'needs') {
    if (worktree.prunable) {
      return { icon, tone: 'danger', line: 'Folder missing: Prune removes it from the list', lineTone: 'danger', chip };
    }

    if (state === AgentState.AgentWaiting || state === AgentState.AgentBlocked) {
      const tone: DossierTone = state === AgentState.AgentBlocked ? 'danger' : 'warning';
      const fallback = state === AgentState.AgentBlocked ? 'Blocked: it cannot continue without help' : 'Waits for your answer';

      return { icon, tone, line: message || fallback, lineTone: tone, chip };
    }

    if (worktree.stuck !== null) {
      return { icon, tone: 'warning', line: `Looks stuck: ${worktree.stuck.reason}`, lineTone: 'warning', chip };
    }

    if (worktree.conflicts.length > 0) {
      return { icon, tone: 'danger', line: `Conflicts with ${base} in ${plural(worktree.conflicts.length, 'file')}`, lineTone: 'danger', chip };
    }

    const line = queue?.state === QueueState.QueueConflict ? 'The trial merge has conflicts' : 'Tests failed in the merge queue';

    return { icon, tone: 'danger', line, lineTone: 'danger', chip };
  }

  if (section === 'ready') {
    const line = queue?.state === QueueState.QueueReady ? join('Tested', commits) : join(commits, 'ready to review');

    return { icon, tone: 'success', line, lineTone: 'muted', chip };
  }

  if (section === 'working') {
    let what = 'Running';

    if (queue?.state === QueueState.QueueTesting) {
      what = 'Testing in the merge queue';
    } else if (queue?.state === QueueState.QueueWaiting) {
      what = 'Waiting in the merge queue';
    }

    return { icon, tone: 'accent', line: message || join(what, commits), lineTone: 'muted', chip };
  }

  if (worktree.contained && !worktree.current) {
    return { icon, tone: 'muted', line: `Already in ${base}: nothing to merge`, lineTone: 'muted', chip };
  }

  const line = worktree.current ? join(worktree.branch || 'detached HEAD', 'this tab') : join(worktree.branch || 'detached HEAD', commits || 'no commits of its own');

  return { icon, tone: 'muted', line, lineTone: 'muted', chip };
}

/** De regel van een opdracht met pogingen: de opdracht, kort. */
export function groupLine(group: WorktreeGroup): string {

  return group.task ? firstLine(group.task) : 'Compare the attempts side by side';
}

/** Wat er naast de regel speelt, het belangrijkste eerst; de chip toont het eerste, de title alles. */
function firstChip(sources: RowSources): RowChip | null {

  const { worktree } = sources;
  const plain = (text: string, tone: DossierTone): RowChip => ({ text, tone, title: text });
  const all: RowChip[] = [
    ...worktree.overlaps.map((overlap) => plain(`Conflicts with ${overlap.name} in ${plural(overlap.files.length, 'file')}`, 'danger')),
    ...worktree.editing.map((editing) => plain(editingText(editing), 'warning')),
    ...sources.semantic.map((warning) => plain(semanticShort(warning, worktree.path), 'warning')),
    // Bij een grens noemt de title de bestanden met de reden en de grens.
    ...(worktree.boundaries.length > 0
      ? [{ text: boundaryText(worktree.boundaries), tone: 'warning' as const, title: worktree.boundaries.map(boundaryLine).join('\n') }]
      : []),
  ];

  if (all.length === 0) {
    return null;
  }

  const more = all.length > 1 ? ` +${all.length - 1}` : '';

  return { text: all[0].text + more, tone: all[0].tone, title: all.map((item) => item.title).join('\n') };
}

/** Delen met " · " ertussen, lege weggelaten. */
function join(...parts: string[]): string {

  return parts.filter((part) => part !== '').join(' · ');
}
