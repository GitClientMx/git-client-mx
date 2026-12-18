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

/** Een ding van de forge met een nummer en een laatste wijziging: een issue of een pull request. */
export interface ForgeListed {
  number: number;
  /** RFC 3339, of leeg. */
  updated: string;
}

/** De dingen met de nieuwste activiteit eerst. Een datum die niet te lezen is, komt achteraan. */
export function newestFirst<T extends ForgeListed>(items: readonly T[]): T[] {

  const time = (item: T): number => {
    const value = Date.parse(item.updated);

    return Number.isNaN(value) ? 0 : value;
  };

  return [...items].sort((a, b) => time(b) - time(a) || b.number - a.number);
}

/** Of `user` in de namen staat; zonder gebruiker nooit. Forges schrijven namen soms met andere hoofdletters. */
export function namesUser(names: readonly string[] | undefined, user: string): boolean {

  const name = user.trim().toLowerCase();

  return name !== '' && (names ?? []).some((candidate) => candidate.toLowerCase() === name);
}

/** De namen voor een kolom: "you" als de gebruiker erbij staat, dan de anderen; leeg als er niemand is. */
export function namesText(names: readonly string[] | undefined, user: string): string {

  const others = (names ?? []).filter((name) => name.toLowerCase() !== user.trim().toLowerCase());

  return [...(namesUser(names, user) ? ['you'] : []), ...others].join(', ');
}

/** Het nummer waar het filterveld om vraagt (`12` of `#12`), of null als het geen nummer is. */
export function numberQuery(query: string): string | null {

  return /^#?(\d+)$/.exec(query)?.[1] ?? null;
}

/** De issues, die met de nieuwste activiteit eerst. */
export function sortIssues(issues: readonly IssueItem[]): IssueItem[] {

  return newestFirst(issues);
}

/** Of de issue aan `user` is toegewezen; zonder gebruiker nooit. */
export function assignedTo(issue: IssueItem, user: string): boolean {

  return namesUser(issue.assignees, user);
}

/** Wat het filterveld vindt: een stuk van de titel of de auteur, of het nummer (`12` of `#12`). */
export function matchesIssue(issue: IssueItem, text: string): boolean {

  const query = text.trim().toLowerCase();

  if (query === '') {
    return true;
  }

  const number = numberQuery(query);

  if (number !== null) {
    return String(issue.number).startsWith(number);
  }

  return issue.title.toLowerCase().includes(query) || issue.author.toLowerCase().includes(query);
}

/** Aan wie de issue is toegewezen, voor de kolom: "you", de namen, of leeg als niemand. Jij komt eerst. */
export function assigneeText(issue: IssueItem, user: string): string {

  return namesText(issue.assignees, user);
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

  return { supported: true, found: true, number: issue.number, url: issue.url, title: issue.title, body: '', state: 'open', author: issue.author, key: '', status: '', hidden: false };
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
