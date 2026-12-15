import { AuditEntry, MCPActions } from '../../core/wails/backend';

/** Een groep acties die een MCP-client (of de assistent) mag vragen: de sleutel in MCPActions, de naam en wat hij doet. */
export interface ActionOption {
  key: keyof MCPActions;
  label: string;
  hint: string;
}

/** De groepen die een MCP-client kan krijgen, met de sleutels van internal/settings.MCPActions. */
export const ACTIONS: readonly ActionOption[] = [
  { key: 'stage', label: 'Stage and unstage', hint: 'Whole files into or out of the index.' },
  { key: 'commit', label: 'Commit', hint: 'A commit of what is staged, with the message the client suggests.' },
  { key: 'branches', label: 'Switch and create branches', hint: 'Switch to an existing branch, or create a new one.' },
  { key: 'sync', label: 'Fetch, pull and push', hint: 'Sync with the remote. Push publishes your commits.' },
  { key: 'stash', label: 'Stash', hint: 'Put changes in a stash, apply a stash, or drop one (Undo brings it back).' },
  { key: 'history', label: 'Cherry-pick and revert', hint: 'Apply or undo one commit on the current branch. Conflicts are left for you.' },
  { key: 'undo', label: 'Undo', hint: 'Undo an action from the Undo list, such as a commit, a merge or a dropped stash.' },
  { key: 'snapshots', label: 'Restore snapshots', hint: 'Put a snapshot of uncommitted work back in the working tree. It never overwrites newer changes.' },
  { key: 'notes', label: 'Write notes', hint: 'Let agents write notes in the shared notebook of the repository. Reading the notes is always allowed.' },
  { key: 'issues', label: 'Create and close issues', hint: 'Let agents create, close or comment on an issue on the forge, using the token you stored in this app. They never see the token.' },
  { key: 'rebase', label: 'Fold into earlier commits and rebase', hint: 'Let agents fold changes into earlier commits, or rebase the current or an agent branch. Pushed commits are never rewritten.' },
  { key: 'merge', label: 'Merge into the current branch', hint: 'Let agents merge a branch or tag into the current branch. You see a trial merge first, and conflicts stay yours.' },
  { key: 'operation', label: 'Continue or abort a merge or rebase', hint: 'Let agents continue, skip or abort what is in progress, after resolving conflicts. It may be one you started yourself.' },
  { key: 'refs', label: 'Tag, rename and delete branches', hint: 'Let agents create a tag, and rename or delete a local branch. Deleting is never forced, and pushing the tag stays yours.' },
  { key: 'forge', label: 'Pull requests and comments', hint: 'Let agents open a pull request (it pushes the branch, never forced) or comment on one, with your stored token.' },
  { key: 'bisect', label: 'Bisect: search for the commit that broke something', hint: 'Let agents start, mark, run and stop a bisect. It checks out other commits and runs your tests on old code.' },
];

/** Wat alleen de assistent mag voorstellen: een MCP-client krijgt dit nooit, ook niet als het aan staat. */
export const ASSISTANT_ONLY_ACTIONS: readonly ActionOption[] = [
  {
    key: 'agents',
    label: 'Start and clean up agents',
    hint: 'Start Claude Code agents in new worktrees (at most three at once), queue their branches, and remove worktrees that are done. You read the task in the plan first.',
  },
];

/** De acties op het tabblad MCP endpoint in vier groepen (canvas D30), in twee kolommen: eigen werk en branches naast elkaar, dan remote en agents. */
export const ACTION_GROUPS: readonly { readonly label: string; readonly keys: readonly (keyof MCPActions)[] }[] = [
  { label: 'Your work', keys: ['stage', 'commit', 'stash', 'snapshots', 'undo'] },
  { label: 'Branches and history', keys: ['branches', 'refs', 'history', 'merge', 'rebase', 'operation', 'bisect'] },
  { label: 'Remote and forge', keys: ['sync', 'issues', 'forge'] },
  { label: 'Agents', keys: ['notes'] },
];

/** De groepen op het tabblad Claude (canvas D40): die van het MCP-tabblad, met het starten van agents bij Agents. */
export const ASSISTANT_GROUPS: readonly { readonly label: string; readonly keys: readonly (keyof MCPActions)[] }[] = ACTION_GROUPS.map((group) =>
  group.label === 'Agents' ? { ...group, keys: [...group.keys, 'agents'] } : group,
);

/** De naam van een groep acties, of null als de app hem niet kent. */
export function actionOf(key: string): ActionOption | null {

  return [...ACTIONS, ...ASSISTANT_ONLY_ACTIONS].find((item) => item.key === key) ?? null;
}

/** Hoe vaak een regel dezelfde aanvraag was. Een log van vóór de teller heeft 0, en dat is één keer. */
export function timesOf(entry: AuditEntry): number {

  return Math.max(entry.count, 1);
}

const WEEK = 7 * 24 * 60 * 60 * 1000;

/** Wat er de afgelopen week met een groep gevraagd is: alle aanvragen, en hoeveel daarvan tegen een uitgezette groep aanliepen. */
export interface Usage {
  asked: number;
  off: number;
}

/**
 * Telt het auditlog van de laatste zeven dagen per groep acties, in aanvragen (een regel met ×N telt N keer). `groups` zegt per
 * tool in welke groep hij valt (EndpointStatus.groups); een tool die daar niet in staat, telt nergens mee.
 */
export function usageByAction(entries: readonly AuditEntry[], groups: Readonly<Record<string, string | undefined>>, now: Date): Map<string, Usage> {

  const usage = new Map<string, Usage>();

  for (const entry of entries) {
    const group = groups[entry.tool];

    if (group === undefined || now.getTime() - entry.at.getTime() > WEEK) {
      continue;
    }

    const current = usage.get(group) ?? { asked: 0, off: 0 };

    current.asked += timesOf(entry);
    current.off += entry.outcome === 'disabled' ? timesOf(entry) : 0;
    usage.set(group, current);
  }

  return usage;
}

/** Wat er rechts naast een actie staat: amber als hij uit staat en toch gevraagd werd, anders hoe vaak, of een streepje. */
export function usageText(usage: Usage | undefined, on: boolean): { text: string; warn: boolean } {

  if (usage === undefined || usage.asked === 0) {

    return { text: '—', warn: false };
  }

  if (!on && usage.off > 0) {

    return { text: `asked ${usage.off}× while off`, warn: true };
  }

  return { text: `${usage.asked}× this week`, warn: false };
}

/** Hoeveel aanvragen de afgelopen week tegen een uitgezette groep aanliepen: het getal naast Audit log in de zijbalk. */
export function offThisWeek(entries: readonly AuditEntry[], now: Date): number {

  return entries.filter((entry) => entry.outcome === 'disabled' && now.getTime() - entry.at.getTime() <= WEEK).reduce((sum, entry) => sum + timesOf(entry), 0);
}
