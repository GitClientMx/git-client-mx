import { LessonEvent } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { smellKindName } from './merge-queue-text';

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
    case 'failed':
      return { label: 'Tests failed twice', tone: 'rejected' };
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

/** De tekst van een notitie; zonder eigen woorden (een bestand buiten de opdracht) zegt de app wat er was. */
export function noteText(event: LessonEvent): string {

  return event.note || `Changed files outside the request: ${event.files.join(', ')}`;
}

/** De zin bovenaan het bord. */
export function rulesSentence(rules: number, notes: number): string {

  const first = rules === 0 ? 'No rule in CLAUDE.md yet.' : `${plural(rules, 'rule')} in CLAUDE.md.`;

  return notes === 0 ? first : `${first} ${plural(notes, 'note')} without a rule.`;
}
