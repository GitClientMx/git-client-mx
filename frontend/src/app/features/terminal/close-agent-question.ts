import { AgentCleanup, CleanupBlock, Terminal } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { ConfirmOptions } from '../../shared/ui/confirm-dialog';

/** Waarom de worktree blijft, per reden. */
const BLOCKED: Record<Exclude<CleanupBlock, CleanupBlock.CleanupAllowed>, string> = {
  [CleanupBlock.CleanupRepositoryClosed]: 'its repository is not open anymore',
  [CleanupBlock.CleanupWorktreeOpen]: 'it is open as a repository tab',
  [CleanupBlock.CleanupAgentRunning]: 'another agent is still working in it',
  [CleanupBlock.CleanupQueued]: 'its branch is in the merge queue',
};

/**
 * De vraag bij het sluiten van de tab van een agent. Valt er een worktree op te ruimen, dan staat er een vinkje bij, uit;
 * kan dat nu niet, dan zegt de vraag waarom. `plan` is `null` als er niets op te ruimen is.
 */
export function closeAgentQuestion(terminal: Terminal, plan: AgentCleanup | null): ConfirmOptions {

  const paragraphs = [
    terminal.running
      ? 'Claude Code stops, together with everything it started, and the conversation in this terminal is gone. '
        + 'As long as the worktree is there, claude --continue picks it up again.'
      : 'Claude Code has stopped.',
  ];
  const question: ConfirmOptions = {
    title: terminal.running ? `Stop Claude Code in ${terminal.title}?` : `Close the tab of ${terminal.title}?`,
    message: '',
    confirm: terminal.running ? 'Stop and close' : 'Close tab',
    danger: terminal.running,
  };

  if (plan !== null && plan.blocked) {
    paragraphs.push(`The worktree stays: ${BLOCKED[plan.blocked]}.`);
  } else if (plan !== null) {
    paragraphs.push(...lossesOf(plan));
    question.checkbox = {
      label: plan.branch ? `Also remove the worktree and delete the branch ${plan.branch}` : 'Also remove the worktree',
      value: false,
    };
  }

  question.message = paragraphs.join('\n\n');

  return question;
}

/** Wat er met opruimen weggaat en hoe je het terugkrijgt. */
function lossesOf(plan: AgentCleanup): string[] {

  const losses: string[] = [];

  if (plan.changed > 0) {
    losses.push(`The worktree has ${plural(plan.changed, 'uncommitted file')}. If you remove it, the folder goes to the Recycle Bin.`);
  }

  if (plan.ahead > 0 && plan.branch) {
    const verb = plan.ahead === 1 ? 'is' : 'are';

    losses.push(`${plan.branch} has ${plural(plan.ahead, 'commit')} that ${verb} not in ${plan.base}. If you delete it, Undo brings the branch back.`);
  }

  if (plan.tabs.length > 0) {
    losses.push(`Removing the worktree also closes ${plural(plan.tabs.length, 'other terminal tab')} in it.`);
  }

  return losses;
}
