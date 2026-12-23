import { Comparison } from '../../core/wails/backend';
import { plural, shortHash } from '../../shared/format';

/** De zin bovenaan: wat de vergelijking zegt, met daaronder de details en waar de twee splitsten. */
export interface Summary {
  title: string;
  detail: string;
  /** De merge-base, als link naar Historie; `null` als er geen is of hij niets toevoegt. */
  splitAt: string | null;
  tone: 'plain' | 'muted' | 'warning' | 'danger';
}

/** De beslissing onderaan: wat er met To kan, gezien wat de vergelijking zegt. */
export interface Decision {
  text: string;
  /** Merge To into From…: als From een lokale branch is en To er iets aan toevoegt. */
  merge: boolean;
  /** Delete To…: als To een lokale branch is die helemaal in From zit en niet uitgecheckt is. */
  remove: boolean;
}

/** Wat de beslissing over de lokale branches moet weten. */
export interface LocalBranches {
  isLocal: (name: string) => boolean;
  isCurrent: (name: string) => boolean;
}

/** De zin over een geladen vergelijking: wie wat heeft, en waar ze splitsten. */
export function describe(comparison: Comparison, a: string, b: string): Summary {

  if (comparison.a.hash === comparison.b.hash) {
    return { title: `${a} and ${b} are the same commit`, detail: `Both point to ${shortHash(comparison.a.hash)}; there is nothing to compare.`, splitAt: null, tone: 'plain' };
  }

  if (comparison.mergeBase === '') {
    return { title: `${a} and ${b} share no history`, detail: 'There is no merge base, so the diff compares their files directly.', splitAt: null, tone: 'warning' };
  }

  const theirs = (count: number, who: string, other: string): string => `${who} has ${plural(count, 'commit')} ${other} doesn't`;

  if (comparison.onlyB === 0) {
    return { title: `${b} is already in ${a}`, detail: theirs(comparison.onlyA, a, b), splitAt: comparison.mergeBase, tone: 'plain' };
  }

  if (comparison.onlyA === 0) {
    return { title: `${b} is ${plural(comparison.onlyB, 'commit')} ahead of ${a}`, detail: 'A merge would fast-forward', splitAt: comparison.mergeBase, tone: 'plain' };
  }

  return { title: theirs(comparison.onlyB, b, a), detail: theirs(comparison.onlyA, a, b), splitAt: comparison.mergeBase, tone: 'plain' };
}

/** Wat er onderaan te doen valt bij een geladen vergelijking van twee verschillende commits. */
export function decide(comparison: Comparison, a: string, b: string, branches: LocalBranches): Decision {

  const toLocal = branches.isLocal(comparison.b.rev) && comparison.b.rev !== comparison.a.rev;

  if (comparison.mergeBase === '') {
    return { text: `${a} and ${b} have no history in common`, merge: false, remove: false };
  }

  if (comparison.onlyB === 0) {
    return { text: `Nothing to merge: everything on ${b} is in ${a}`, merge: false, remove: toLocal && !branches.isCurrent(comparison.b.rev) };
  }

  return { text: `${plural(comparison.onlyB, 'commit')} on ${b} ${comparison.onlyB === 1 ? "isn't" : "aren't"} in ${a} yet`, merge: branches.isLocal(comparison.a.rev), remove: false };
}

/** Een volledige hash wordt een korte; een naam blijft zoals hij is. */
export function shortRev(rev: string): string {

  return /^[0-9a-f]{40}([0-9a-f]{24})?$/.test(rev) ? shortHash(rev) : rev;
}
