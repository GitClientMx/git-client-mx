import { AgentCleanup, CleanupBlock } from '../../core/wails/backend';

/** Waarom de worktree blijft, per reden. */
const BLOCKED: Record<Exclude<CleanupBlock, CleanupBlock.CleanupAllowed>, string> = {
  [CleanupBlock.CleanupRepositoryClosed]: 'its repository is not open anymore',
  [CleanupBlock.CleanupWorktreeOpen]: 'it is open as a repository tab',
  [CleanupBlock.CleanupAgentRunning]: 'another agent is still working in it',
  [CleanupBlock.CleanupQueued]: 'its branch is in the merge queue',
};

/** Iets dat met opruimen meegaat: een getal, wat het is, en hoe je het terugkrijgt. */
export interface CleanupLoss {
  count: number;
  text: string;
  /** Hoe je het terugkrijgt; leeg als dat niet geldt. */
  undo: string;
  tone: 'warning' | 'danger' | 'muted';
}

/** Waarom opruimen nu niet kan; `null` als het wel kan. */
export function blockedReason(plan: AgentCleanup): string | null {

  return plan.blocked ? BLOCKED[plan.blocked] : null;
}

/** Wat er met opruimen weggaat en hoe je het terugkrijgt (canvas D45); leeg als er niets verloren gaat. */
export function cleanupLosses(plan: AgentCleanup): CleanupLoss[] {

  const losses: CleanupLoss[] = [];

  if (plan.changed > 0) {
    const what = plan.changed === 1 ? 'uncommitted file goes to the Recycle Bin' : 'uncommitted files go to the Recycle Bin';

    losses.push({ count: plan.changed, text: what, undo: '', tone: 'warning' });
  }

  if (plan.ahead > 0 && plan.branch) {
    const what = `${plan.ahead === 1 ? 'commit that is' : 'commits that are'} not in ${plan.base} ${plan.ahead === 1 ? 'goes' : 'go'} with the branch`;

    losses.push({ count: plan.ahead, text: what, undo: 'Undo brings it back', tone: 'danger' });
  }

  if (plan.tabs.length > 0) {
    const what = plan.tabs.length === 1 ? 'other terminal tab in this worktree closes too' : 'other terminal tabs in this worktree close too';

    losses.push({ count: plan.tabs.length, text: what, undo: '', tone: 'muted' });
  }

  return losses;
}

/** Het pad van de worktree vanaf de repository, met /; buiten de repository het hele pad. */
export function worktreePlace(plan: AgentCleanup): string {

  const path = plan.path.replaceAll('\\', '/');
  const root = plan.root.replaceAll('\\', '/').replace(/\/$/, '');

  return path.toLowerCase().startsWith(`${root.toLowerCase()}/`) ? path.slice(root.length + 1) : path;
}
