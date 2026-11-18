import { AgentState, WorktreeInfo, WorktreeOverlap } from '../../core/wails/backend';

/** De kleur van een status: de kleuren van de app. */
export type StateTone = 'accent' | 'success' | 'warning' | 'danger' | 'muted';

/** Wat een worktree aan het doen is, voor het label in de cockpit. */
export interface WorktreeState {
  label: string;
  tone: StateTone;
  /** De uitleg bij het label, zoals de reden van een lock. */
  title: string;
}

const AGENT_STATES: Record<AgentState, WorktreeState> = {
  [AgentState.$zero]: { label: 'Unknown', tone: 'muted', title: '' },
  [AgentState.AgentWorking]: { label: 'Working', tone: 'accent', title: 'The agent reported that it is working' },
  [AgentState.AgentWaiting]: { label: 'Waiting for you', tone: 'warning', title: 'The agent is waiting for an answer or an approval' },
  [AgentState.AgentDone]: { label: 'Done', tone: 'success', title: 'The agent reported that it is done' },
  [AgentState.AgentBlocked]: { label: 'Blocked', tone: 'danger', title: 'The agent cannot continue without help' },
};

/**
 * De status van een worktree: wat de agent zelf meldde, en anders wat git weet. Claude Code zet
 * een lock op de worktree zolang een agent erin werkt, en de app zolang de Claude Code loopt die
 * hij met Start Claude Code opende. `null` voor een gewone worktree zonder bijzonderheden.
 */
export function worktreeState(worktree: WorktreeInfo): WorktreeState | null {

  if (worktree.status !== null) {
    return AGENT_STATES[worktree.status.state];
  }

  if (worktree.prunable) {
    return { label: 'Folder missing', tone: 'danger', title: 'The folder no longer exists. Prune removes it from the list.' };
  }

  if (worktree.locked) {
    const title = worktree.lockReason === '' ? 'Locked with git worktree lock' : `Locked: ${worktree.lockReason}`;

    return worktree.agent ? { label: 'Running', tone: 'accent', title } : { label: 'Locked', tone: 'muted', title };
  }

  return worktree.agent ? { label: 'Idle', tone: 'muted', title: 'No agent is running in this worktree' } : null;
}

/** Hoeveel een worktree voor en achter loopt op de basis, zoals "↑2 ↓1"; leeg als hij gelijk is. */
export function divergenceText(worktree: WorktreeInfo): string {

  const parts: string[] = [];

  if (worktree.ahead > 0) {
    parts.push(`↑${worktree.ahead}`);
  }

  if (worktree.behind > 0) {
    parts.push(`↓${worktree.behind}`);
  }

  return parts.join(' ');
}

/**
 * Kort voor in de lijst, als een andere worktree nu dezelfde bestanden verandert:
 * "Same file as one right now" of "Same 3 files as one right now".
 */
export function editingText(overlap: WorktreeOverlap): string {

  const files = overlap.files.length === 1 ? 'file' : `${overlap.files.length} files`;

  return `Same ${files} as ${overlap.name} right now`;
}

/** Een aantal met het woord erbij, zoals "1 file" of "3 files". */
export function plural(count: number, word: string): string {

  return `${count} ${word}${count === 1 ? '' : 's'}`;
}

/** Hoe lang geleden, kort: "just now", "4 min ago", "2 h ago" of "3 days ago". */
export function timeAgo(date: Date, now: Date = new Date()): string {

  const seconds = Math.max(0, Math.round((now.getTime() - date.getTime()) / 1000));

  if (seconds < 60) {
    return 'just now';
  }

  const minutes = Math.floor(seconds / 60);

  if (minutes < 60) {
    return `${minutes} min ago`;
  }

  const hours = Math.floor(minutes / 60);

  if (hours < 24) {
    return `${hours} h ago`;
  }

  return plural(Math.floor(hours / 24), 'day') + ' ago';
}

/** Wat een agent zelf meldde (report_status), als label met kleur. */
export function agentState(state: AgentState): WorktreeState {

  return AGENT_STATES[state] ?? AGENT_STATES[AgentState.$zero];
}
