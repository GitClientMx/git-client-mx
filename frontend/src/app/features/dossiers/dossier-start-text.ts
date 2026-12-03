import { Hotspot, IssueItem, LessonCandidate, PromptRecord, RiskLevel, RoutineInfo, Status, UndoItem, WorktreeInfo } from '../../core/wails/backend';
import { IconName } from '../../shared/ui/icon';
import { plural } from '../../shared/format';
import { habitOf } from '../worktrees/lessons-text';
import { outcomeOf } from '../worktrees/prompt-library-text';

/** Waar een idee vandaan komt; dat bepaalt ook wat de knop doet. */
export type IdeaSource = 'issue' | 'routine' | 'lessons' | 'hotspot';

/** Iets wat een agent zou kunnen oppakken, met waar het vandaan komt (canvas D33, Ideas from this repository). */
export interface Idea {
  id: string;
  source: IdeaSource;
  icon: IconName;
  tone: 'danger' | 'warning' | 'claude' | 'accent';
  title: string;
  /** Het label voor de bron, zoals "issue #142". */
  tag: string;
  detail: string;
  /** Wat de knop zegt. */
  action: string;
  /** Het nummer van een issue, het id van een routine, of het pad van een hotspot. */
  ref: string;
}

/** Wat de ideeën nodig hebben: wat de stores al weten. Niets hier vraagt de forge zelf. */
export interface IdeaSources {
  issues: readonly IssueItem[];
  worktrees: readonly WorktreeInfo[];
  routines: readonly RoutineInfo[];
  lessons: readonly LessonCandidate[];
  hotspots: readonly Hotspot[];
}

/** Zoveel ideeën staan er hoogstens. */
export const MAX_IDEAS = 5;

/** Of er voor een issue al een agent is: een worktree die `issue-<nummer>` heet of zo begint. */
function hasAgent(number: number, worktrees: readonly WorktreeInfo[]): boolean {

  const name = `issue-${number}`;

  return worktrees.some((worktree) => worktree.name === name || worktree.name.startsWith(`${name}-`) || worktree.branch === `agent/${name}`);
}

/**
 * De ideeën, in een vaste volgorde: open issues zonder agent (hoogstens twee), routines die aan de beurt zijn, lessen die klaar
 * zijn voor een regel, en de riskantste hotspot. Een idee start nooit zelf iets; de knop zet het in het vak of opent het.
 */
export function buildIdeas(sources: IdeaSources): Idea[] {

  const ideas: Idea[] = [];

  for (const issue of sources.issues.filter((item) => !hasAgent(item.number, sources.worktrees)).slice(0, 2)) {
    ideas.push({
      id: `issue:${issue.number}`,
      source: 'issue',
      icon: 'message',
      tone: 'danger',
      title: issue.title,
      tag: `issue #${issue.number}`,
      detail: `by ${issue.author || 'someone'}${issue.comments > 0 ? ` · ${plural(issue.comments, 'comment')}` : ''} · no agent yet`,
      action: 'Give to an agent',
      ref: String(issue.number),
    });
  }

  for (const routine of sources.routines.filter((item) => item.due && item.canRun && !item.paused)) {
    ideas.push({
      id: `routine:${routine.id}`,
      source: 'routine',
      icon: 'refresh',
      tone: 'warning',
      title: routine.title,
      tag: 'routine',
      detail: routine.lastRun === null ? 'due · never ran' : 'due · it only proposes a branch',
      action: 'Run now',
      ref: routine.id,
    });
  }

  const ready = sources.lessons.filter((candidate) => candidate.enough);

  if (ready.length > 0) {
    ideas.push({
      id: 'lessons',
      source: 'lessons',
      icon: 'eye',
      tone: 'claude',
      title: `${plural(ready.length, 'pattern')} in your notes ${ready.length === 1 ? 'is' : 'are'} ready for a rule`,
      tag: 'lessons',
      detail: ready.slice(0, 2).map((candidate) => (candidate.kind === 'smell' ? habitOf(candidate.label).toLowerCase() : candidate.label)).join(' · '),
      action: 'Open Lessons',
      ref: '',
    });
  }

  const risky = sources.hotspots.find((file) => file.risk === RiskLevel.RiskHigh);

  if (risky !== undefined) {
    ideas.push({
      id: `hotspot:${risky.path}`,
      source: 'hotspot',
      icon: 'shield',
      tone: 'accent',
      title: `${baseName(risky.path)} changed in ${plural(risky.commits, 'commit')}${risky.fixes > 0 ? ` with ${plural(risky.fixes, 'fix', 'fixes')}` : ''}`,
      tag: 'hotspot',
      detail: `high risk hint · ${risky.path}`,
      action: 'Ask for a refactor',
      ref: risky.path,
    });
  }

  return ideas.slice(0, MAX_IDEAS);
}

function baseName(path: string): string {

  return path.slice(path.lastIndexOf('/') + 1);
}

/** De opdracht voor een refactor van een hotspot: wat er voor de agent toe doet, en dat het gedrag hetzelfde blijft. */
export function hotspotTask(file: Hotspot): string {

  return `Refactor ${file.path}: it changed in ${plural(file.commits, 'commit')}${file.fixes > 0 ? `, ${plural(file.fixes, 'fix', 'fixes')} among them` : ''}. ` +
    'Make it easier to change without changing what it does: split what does not belong together, and add tests for the behaviour first where they are missing.';
}

/** Een opdracht uit de promptbibliotheek die schoon landde, met hoe vaak. */
export interface Template {
  task: string;
  label: string;
  clean: number;
}

/** Zoveel opdrachten die werkten staan er hoogstens. */
export const MAX_TEMPLATES = 3;

/** De opdrachten die zonder herstelronde landden, dezelfde tekst samen; de vaakste eerst, dan de nieuwste. */
export function cleanTemplates(records: readonly PromptRecord[]): Template[] {

  const byTask = new Map<string, Template & { latest: number }>();

  for (const record of records) {
    if (outcomeOf(record) !== 'clean' || record.task.trim() === '') {
      continue;
    }

    const found = byTask.get(record.task);
    const at = record.created.getTime();

    if (found === undefined) {
      byTask.set(record.task, { task: record.task, label: record.label, clean: 1, latest: at });
    } else {
      found.clean++;
      found.latest = Math.max(found.latest, at);
      found.label ||= record.label;
    }
  }

  return [...byTask.values()]
    .sort((a, b) => b.clean - a.clean || b.latest - a.latest)
    .slice(0, MAX_TEMPLATES)
    .map(({ task, label, clean }) => ({ task, label, clean }));
}

/** Wat er vandaag in de app gebeurde, uit de lijst van Undo: de nieuwste eerst, hoogstens vijf. */
export function todayItems(items: readonly UndoItem[], now: Date): UndoItem[] {

  return items.filter((item) => item.at.toDateString() === now.toDateString()).slice(0, 5);
}

/**
 * De groene regel als niets op je wacht: hoeveel agents werken, en hoe de branch ervoor staat tegenover zijn upstream. Alleen
 * wat de app al weet; de forge wordt er niet voor gevraagd.
 */
export function allClearText(agents: number, status: Status | null): string {

  const parts = [agents === 0 ? 'no agent is running' : `${plural(agents, 'agent')} ${agents === 1 ? 'is' : 'are'} working`];
  const branch = status?.head.branch ?? '';

  if (status !== null && branch !== '' && !status.head.detached) {
    if (status.upstream === '') {
      parts.push(`${branch} has no upstream`);
    } else if (status.ahead === 0 && status.behind === 0) {
      parts.push(`${branch} is up to date with ${status.upstream}`);
    } else if (status.behind === 0) {
      parts.push(`${branch} has ${plural(status.ahead, 'commit')} to push`);
    } else if (status.ahead === 0) {
      parts.push(`${branch} is ${plural(status.behind, 'commit')} behind ${status.upstream}`);
    } else {
      parts.push(`${branch} and ${status.upstream} have both moved on`);
    }
  }

  const text = parts.join('; ');

  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

/** Klein woordenlijstje dat niet in een branchnaam hoort. */
const SKIP = new Set(['the', 'a', 'an', 'to', 'of', 'in', 'on', 'for', 'and', 'with', 'please', 'de', 'het', 'een', 'en', 'van', 'te', 'op', 'je', 'dat']);

/**
 * Een naam voor de agent uit de opdracht: de eerste vier woorden die iets zeggen, klein en met streepjes, zonder accenten;
 * hoogstens 40 tekens. Bestaat hij al, dan komt er een nummer achter.
 */
export function nameFromTask(task: string, taken: readonly string[] = []): string {

  const words = task.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().match(/[a-z0-9]+/g) ?? [];
  const base = words.filter((word) => !SKIP.has(word)).slice(0, 4).join('-').slice(0, 40).replace(/-+$/, '');

  if (base === '' || !taken.includes(base)) {

    return base;
  }

  let n = 2;

  while (taken.includes(`${base}-${n}`)) {
    n++;
  }

  return `${base}-${n}`;
}

/** De voortgang van een agent uit zijn plan (report_status): de stap, hoeveel er zijn, en wat hij nu doet. */
export function planProgress(plan: readonly string[], step: number): { step: number; total: number; now: string } | null {

  if (plan.length === 0 || step < 1) {

    return null;
  }

  const current = Math.min(step, plan.length);

  return { step: current, total: plan.length, now: plan[current - 1] };
}
