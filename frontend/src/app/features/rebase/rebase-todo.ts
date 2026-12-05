import { RebaseAction, RebaseCommit, RebasePlan, RebaseRequest, RebaseStep } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';

/** Een regel in de editor: een commit en wat ermee gebeurt. */
export interface TodoItem {
  commit: RebaseCommit;
  action: RebaseAction;
  /** Het nieuwe bericht bij reword; begint als het huidige bericht. */
  message: string;
}

/** Een commit die blijft, met de squash- en fixup-regels eronder die erin opgaan. */
export interface TodoGroup {
  /** De plaats van de commit waarin de rest opgaat. */
  head: number;
  /** De plaatsen van de squash- en fixup-regels, op volgorde. */
  members: number[];
  /** Of er een squash bij is: dan krijgt het geheel een nieuw bericht. */
  squashed: boolean;
}

/** De berichten die de gebruiker voor een samengevoegde commit typte, per hash van de bovenste commit. */
export type GroupMessages = Readonly<Record<string, string>>;

/** De keuzes per commit, met wat ze doen. */
export const ACTIONS: readonly { action: RebaseAction; label: string }[] = [
  { action: RebaseAction.RebasePick, label: 'Pick' },
  { action: RebaseAction.RebaseReword, label: 'Reword' },
  { action: RebaseAction.RebaseEdit, label: 'Edit (stop here)' },
  { action: RebaseAction.RebaseSquash, label: 'Squash into above' },
  { action: RebaseAction.RebaseFixup, label: 'Fixup into above' },
  { action: RebaseAction.RebaseDrop, label: 'Drop' },
];

/** De lijst zoals hij begint: elke commit blijft zoals hij is, op zijn plaats. */
export function initialTodo(plan: RebasePlan): TodoItem[] {

  return plan.commits.map((commit) => ({ commit, action: RebaseAction.RebasePick, message: commit.message }));
}

/** Verplaatst de regel op `from` naar `to`; de rest schuift op. */
export function moveItem(items: readonly TodoItem[], from: number, to: number): TodoItem[] {

  const moved = [...items];
  const [item] = moved.splice(from, 1);

  moved.splice(Math.max(0, Math.min(to, moved.length)), 0, item);

  return moved;
}

function joins(action: RebaseAction): boolean {

  return action === RebaseAction.RebaseSquash || action === RebaseAction.RebaseFixup;
}

/**
 * De commits die overblijven, elk met wat erin opgaat. Een drop telt niet mee, ook niet tussen een
 * commit en zijn squash (zoals in git). Een squash zonder commit erboven hoort bij geen groep; zie
 * todoProblems.
 */
export function todoGroups(items: readonly TodoItem[]): TodoGroup[] {

  const groups: TodoGroup[] = [];

  items.forEach((item, index) => {
    if (item.action === RebaseAction.RebaseDrop) {
      return;
    }

    const current = groups.at(-1);

    if (!joins(item.action)) {
      groups.push({ head: index, members: [], squashed: false });
    } else if (current !== undefined) {
      current.members.push(index);
      current.squashed ||= item.action === RebaseAction.RebaseSquash;
    }
  });

  return groups;
}

/** Het bericht van een regel na de rebase, als hij niet samengevoegd wordt. */
function messageOf(item: TodoItem): string {

  return item.action === RebaseAction.RebaseReword ? item.message : item.commit.message;
}

/** Het bericht dat een groep met squash voorgesteld krijgt: dat van de commit en van elke squash, zoals git ze samenvoegt. */
export function combinedMessage(items: readonly TodoItem[], group: TodoGroup): string {

  const parts = [group.head, ...group.members.filter((index) => items[index].action === RebaseAction.RebaseSquash)];

  return parts
    .map((index) => (index === group.head ? messageOf(items[index]) : items[index].commit.message).trim())
    .filter((message) => message !== '')
    .join('\n\n');
}

/** Het bericht van een samengevoegde commit: wat de gebruiker typte, anders het voorstel. */
export function groupMessage(items: readonly TodoItem[], group: TodoGroup, messages: GroupMessages): string {

  return messages[items[group.head].commit.hash] ?? combinedMessage(items, group);
}

/** De onderwerpregel tussen aanhalingstekens, ingekort als hij lang is. */
export function quoted(commit: RebaseCommit): string {

  const subject = commit.subject.length > 50 ? `${commit.subject.slice(0, 49)}…` : commit.subject;

  return `“${subject}”`;
}

/** Wat er nog niet klopt; leeg als de rebase kan starten. */
export function todoProblems(items: readonly TodoItem[], messages: GroupMessages): string[] {

  const problems: string[] = [];
  const first = items.find((item) => item.action !== RebaseAction.RebaseDrop);

  if (first === undefined) {
    return ['Keep at least one commit.'];
  }

  if (joins(first.action)) {
    problems.push(`${quoted(first.commit)} has no commit above it to be combined with.`);
  }

  const groups = todoGroups(items);

  for (const group of groups) {
    const head = items[group.head];

    if (group.squashed && groupMessage(items, group, messages).trim() === '') {
      problems.push(`The combined commit of ${quoted(head.commit)} needs a message.`);
    } else if (!group.squashed && head.action === RebaseAction.RebaseReword && head.message.trim() === '') {
      problems.push(`${quoted(head.commit)} needs a message.`);
    }
  }

  return problems;
}

/** Of de lijst iets verandert: een andere volgorde of een andere stap dan pick. */
export function todoChanged(plan: RebasePlan, items: readonly TodoItem[]): boolean {

  return items.some((item, index) => item.commit.hash !== plan.commits[index]?.hash || item.action !== RebaseAction.RebasePick);
}

/**
 * De gepushte commits die de lijst herschrijft. Zolang de regels bovenaan de commits ongewijzigd
 * en op hun plaats houden, laat git die staan; alles daarna krijgt een nieuwe hash of valt weg.
 * Zo rekent de backend ook (rewritesPushed).
 */
export function rewrittenPushed(plan: RebasePlan, items: readonly TodoItem[]): RebaseCommit[] {

  let unchanged = 0;

  while (unchanged < items.length && items[unchanged].action === RebaseAction.RebasePick && items[unchanged].commit.hash === plan.commits[unchanged]?.hash) {
    unchanged++;
  }

  return plan.commits.slice(unchanged).filter((commit) => commit.pushed);
}

/** Wat de rebase gaat doen, in korte zinnen. */
export function todoSummary(plan: RebasePlan, items: readonly TodoItem[]): string[] {

  const lines: string[] = [];
  const groups = todoGroups(items);

  for (const group of groups) {
    const head = items[group.head];

    if (group.members.length > 0) {
      const names = listText([head, ...group.members.map((index) => items[index])].map((item) => quoted(item.commit)));

      lines.push(group.squashed ? `Combine ${names} into one commit, with a new message.` : `Combine ${names} into one commit, keeping the message of ${quoted(head.commit)}.`);
    } else if (head.action === RebaseAction.RebaseReword) {
      lines.push(`Reword ${quoted(head.commit)}.`);
    }

    if (head.action === RebaseAction.RebaseEdit) {
      lines.push(`Stop after ${quoted(head.commit)} so you can change it; then continue from the bar at the top.`);
    }
  }

  const dropped = items.filter((item) => item.action === RebaseAction.RebaseDrop);

  if (dropped.length > 0) {
    lines.push(`Drop ${listText(dropped.map((item) => quoted(item.commit)))}: the changes disappear from ${plan.branch}.`);
  }

  const kept = items.filter((item) => item.action !== RebaseAction.RebaseDrop).map((item) => item.commit.hash);
  const original = plan.commits.map((commit) => commit.hash).filter((hash) => kept.includes(hash));

  if (kept.some((hash, index) => hash !== original[index])) {
    lines.push('Change the order of the commits.');
  }

  if (lines.length === 0) {
    return ['Nothing changes yet: choose what happens to the commits above.'];
  }

  if (groups.length !== plan.commits.length) {
    lines.push(`${plan.branch} will have ${plural(groups.length, 'commit')} here instead of ${plan.commits.length}.`);
  }

  return lines;
}

/**
 * De aanvraag voor de backend. Het bericht van een samengevoegde commit staat op de laatste regel
 * van de groep: daar vraagt git erom. Een reword bovenaan een groep met squash wordt een pick, want
 * het bericht van het geheel vervangt het toch.
 */
export function toRequest(
  plan: RebasePlan,
  items: readonly TodoItem[],
  messages: GroupMessages,
  allowPushed: boolean,
  moveBranches: string[] = [],
): RebaseRequest {

  const steps: RebaseStep[] = items.map((item) => ({
    hash: item.commit.hash,
    action: item.action,
    message: item.action === RebaseAction.RebaseReword ? item.message : '',
  }));

  for (const group of todoGroups(items)) {
    if (!group.squashed) {
      continue;
    }

    const head = steps[group.head];

    if (head.action === RebaseAction.RebaseReword) {
      steps[group.head] = { ...head, action: RebaseAction.RebasePick, message: '' };
    }

    steps[group.members[group.members.length - 1]].message = groupMessage(items, group, messages);
  }

  return { from: plan.commits[0].hash, head: plan.head, steps, allowPushed, moveBranches };
}

/** De andere branches op de commits van het plan die met hun commit mee kunnen verschuiven. */
export function movableBranches(plan: RebasePlan): string[] {

  return plan.commits.flatMap((commit) => commit.branches ?? []);
}

/** De branches op de commits van het plan die blijven staan, omdat een worktree ze uitgecheckt heeft. */
export function heldBranches(plan: RebasePlan): string[] {

  return plan.commits.flatMap((commit) => commit.held ?? []);
}
