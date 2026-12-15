import { IssueDetails, IssueItem, WorktreeInfo } from '../../core/wails/backend';
import { issueAgentName } from '../worktrees/issue-task';
import { DossierItem, DossierOverview, WorkingAgent } from './dossier-list';
import { planProgress } from './dossier-start-text';

/** Wat er met een issue gebeurt, voor de laatste kolom: niets, een agent aan het werk, iets voor jou, of een agent die er staat. */
export type IssueAgent =
  | { kind: 'none' }
  | { kind: 'working'; agent: WorkingAgent; text: string }
  | { kind: 'turn'; item: DossierItem }
  | { kind: 'idle'; worktree: WorktreeInfo };

/** De issues, die met de nieuwste activiteit eerst. Een datum die niet te lezen is, komt achteraan. */
export function sortIssues(issues: readonly IssueItem[]): IssueItem[] {

  const time = (issue: IssueItem): number => {
    const value = Date.parse(issue.updated);

    return Number.isNaN(value) ? 0 : value;
  };

  return [...issues].sort((a, b) => time(b) - time(a) || b.number - a.number);
}

/** Of de issue aan `user` is toegewezen; zonder gebruiker nooit. Forges schrijven namen soms met andere hoofdletters. */
export function assignedTo(issue: IssueItem, user: string): boolean {

  const name = user.trim().toLowerCase();

  return name !== '' && (issue.assignees ?? []).some((assignee) => assignee.toLowerCase() === name);
}

/** Wat het filterveld vindt: een stuk van de titel of de auteur, of het nummer (`12` of `#12`). */
export function matchesIssue(issue: IssueItem, text: string): boolean {

  const query = text.trim().toLowerCase();

  if (query === '') {
    return true;
  }

  const number = /^#?(\d+)$/.exec(query);

  if (number !== null) {
    return String(issue.number).startsWith(number[1]);
  }

  return issue.title.toLowerCase().includes(query) || issue.author.toLowerCase().includes(query);
}

/** Aan wie de issue is toegewezen, voor de kolom: "you", de namen, of leeg als niemand. Jij komt eerst. */
export function assigneeText(issue: IssueItem, user: string): string {

  const names = issue.assignees ?? [];
  const mine = assignedTo(issue, user);
  const others = names.filter((name) => name.toLowerCase() !== user.trim().toLowerCase());

  return [...(mine ? ['you'] : []), ...others].join(', ');
}

/** Of een worktree bij de issue hoort: `issue-12`, of een poging daarvan (`issue-12-2`). */
export function belongsToIssue(worktree: WorktreeInfo, number: number): boolean {

  const name = issueAgentName(number);

  return worktree.name === name || new RegExp(`^${name}-\\d+$`).test(worktree.name);
}

/**
 * Wat een agent met de issue doet, uit wat de werkbak al weet: iets voor jou gaat voor (een vraag of review), dan een agent
 * aan het werk, dan een agent die er alleen staat. Bij pogingen telt de eerste die iets van jou vraagt of werkt.
 */
export function issueAgent(number: number, worktrees: readonly WorktreeInfo[], overview: DossierOverview): IssueAgent {

  const mine = worktrees.filter((worktree) => !worktree.main && belongsToIssue(worktree, number));

  if (mine.length === 0) {
    return { kind: 'none' };
  }

  const paths = new Set(mine.map((worktree) => worktree.path));
  const turn = overview.yourTurn.find((item) => item.target.worktree !== null && paths.has(item.target.worktree));

  if (turn !== undefined) {
    return { kind: 'turn', item: turn };
  }

  const agent = overview.working.find((candidate) => paths.has(candidate.worktree));

  if (agent !== undefined) {
    const progress = planProgress(agent.plan, agent.step);

    return { kind: 'working', agent, text: progress === null ? agent.label : `Agent · step ${progress.step} of ${progress.total}` };
  }

  return { kind: 'idle', worktree: mine[0] };
}

/**
 * De issue zoals de opdracht hem nodig heeft, als de forge de beschrijving niet gaf (offline, of geen rechten): de titel en
 * het adres uit de lijst, zonder beschrijving.
 */
export function detailsFromItem(issue: IssueItem): IssueDetails {

  return { supported: true, found: true, number: issue.number, url: issue.url, title: issue.title, body: '', state: 'open', author: issue.author, key: '', status: '' };
}

/** Wat de chip zegt als een agent van de issue iets van jou wil. */
export function turnText(item: DossierItem): string {

  switch (item.kind) {
    case 'review':
      return 'Waiting for your review';
    case 'question':
      return 'Asks you something';
    case 'conflict':
      return 'Has a conflict';
    default:
      return 'Waiting for you';
  }
}
