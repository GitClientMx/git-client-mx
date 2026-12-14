import { LessonEvent, RuleEffect, SmellKind } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { smellKindName } from './merge-queue-text';

/** Hoeveel notities een patroon nodig heeft om een regel te worden (MinLessonEvents in internal/services/lessons.go). */
export const READY_AT = 3;

/** Hoeveel dagen een regel in CLAUDE.md staat voordat de app een oordeel geeft (MinRuleAge in internal/services/lessons_rules.go). */
export const RULE_MIN_DAYS = 7;

/** Wat een agent deed als een teken in de wachtrij steeds terugkomt, als gewoonte in gewone woorden (canvas D31). */
const HABITS: Record<SmellKind, string> = {
  [SmellKind.SmellSecret]: 'Puts something that looks like a secret in the code',
  [SmellKind.SmellLookalike]: 'Adds a package whose name looks like a well-known one',
  [SmellKind.SmellDependency]: 'Adds a dependency',
  [SmellKind.SmellIndirectDependency]: 'Pulls in indirect packages',
  [SmellKind.SmellSkippedTest]: 'Skips tests to get a branch through',
  [SmellKind.SmellRemovedTest]: 'Removes test files',
  [SmellKind.SmellSuppressed]: 'Silences warnings instead of fixing them',
  [SmellKind.SmellEmptyCatch]: 'Swallows errors',
  [SmellKind.SmellBaseline]: 'Adds to a baseline instead of fixing the cause',
  [SmellKind.SmellLoosenedConfig]: 'Loosens a config to make things pass',
  [SmellKind.SmellLintConfig]: 'Changes the lint config',
  [SmellKind.SmellSnapshot]: 'Updates snapshots to make tests pass',
  [SmellKind.$zero]: 'Something else the queue noticed',
};

/** De gewoonte achter een soort teken: "Skips tests to get a branch through". */
export function habitOf(kind: string): string {

  return HABITS[kind as SmellKind] ?? HABITS[SmellKind.$zero];
}

/** Wat er met een notitie gebeurde, als label met een kleur. */
export function eventKind(event: LessonEvent): { label: string; tone: string } {

  switch (event.kind) {
    case 'rejected':
      return { label: 'Rejected', tone: 'rejected' };
    case 'repair':
      return { label: 'Correction', tone: 'correction' };
    case 'comment':
      return { label: 'Comment', tone: 'comment' };
    case 'smell':
      return { label: 'Merged with signs', tone: 'signs' };
    case 'scope':
      return { label: 'Outside the request', tone: 'scope' };
    default:
      return { label: 'Note', tone: 'signs' };
  }
}

/** Wat er onder een notitie staat: "4 files · signs: suppressed warning, skipped test". */
export function eventDetail(event: LessonEvent): string {

  const parts = [];

  if (event.files.length > 0) {
    parts.push(plural(event.files.length, 'file'));
  }

  if (event.smells.length > 0) {
    parts.push(`signs: ${event.smells.map(smellKindName).join(', ')}`);
  }

  return parts.join(' · ');
}

/** De tekst van een notitie zonder eigen tekst: wat de bron dan wel is. */
export function silentText(event: LessonEvent): string {

  if (event.kind === 'smell') {

    return event.smells.length > 0 ? `No text: you merged it while the queue saw ${listOf(event.smells.map(smellKindName))}.` : 'No text: you merged it with signs in it.';
  }

  return 'No text; the files and signs of the branch are what counts.';
}

function listOf(items: readonly string[]): string {

  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

/** De zin bovenaan: hoe vaak de gebruiker werk terugstuurde, en hoeveel patronen klaar zijn voor een regel. */
export function lessonSentence(events: number, ready: number): string {

  const first = `${events === 1 ? 'Once' : `${events} times`} you turned back or corrected an agent.`;

  if (ready === 0) {

    return `${first} Nothing came back ${READY_AT} times yet, so there is no rule to suggest.`;
  }

  return `${first} ${ready === 1 ? '1 pattern' : `${ready} patterns`} came back often enough to become a rule in CLAUDE.md.`;
}

/** Wat de app van een toegevoegde regel zegt, als label met een kleur (RuleEarly, RuleQuiet, RuleRecurring en RuleUnmeasured in Go). */
export function ruleVerdict(rule: RuleEffect): { label: string; tone: string } {

  switch (rule.verdict) {
    case 'early':
      return { label: 'Too early to say', tone: 'early' };
    case 'quiet':
      return { label: 'Has not come back', tone: 'quiet' };
    case 'recurring':
      return { label: 'Came back', tone: 'recurring' };
    default:
      return { label: 'Not measurable', tone: 'unmeasured' };
  }
}

/** Waarop een regel geteld wordt: de gewoonten en bestanden die de notities erachter gemeen hadden. */
export function ruleSubject(rule: RuleEffect): string {

  if (rule.patterns.length === 0) {

    return 'The notes behind this rule had no sign or file in common, so there is nothing to count.';
  }

  const names = rule.patterns.map((pattern) => {
    const [kind, ...name] = pattern.split(':');

    return kind === 'smell' ? habitOf(name.join(':')) : name.join(':');
  });

  return listOf(names);
}

/** Het aantal notities met dat patroon vóór en na het toevoegen: "3 before · 1 since". */
export function ruleCounts(rule: RuleEffect): string {

  return `${plural(rule.before, 'note')} before · ${rule.after} since`;
}

/** Wat een oordeel betekent, voor onder de muis. */
export function ruleHint(rule: RuleEffect): string {

  switch (rule.verdict) {
    case 'early':
      return `The rule has been in CLAUDE.md less than ${RULE_MIN_DAYS} days. A quiet pattern may only mean no agent got to it yet.`;
    case 'quiet':
      return 'No note with this pattern since the rule was added. That is a good sign, not a proof.';
    case 'recurring':
      return 'Notes with this pattern still came in after the rule was added. The rule may be too vague, or agents may not read it.';
    default:
      return 'Only rules that came from a suggestion with a pattern behind it can be counted. The app does not guess a pattern from the text.';
  }
}

/** Hoeveel notities een patroon nog nodig heeft; 0 als het klaar is. */
export function stillNeeded(count: number): number {

  return Math.max(0, READY_AT - count);
}
