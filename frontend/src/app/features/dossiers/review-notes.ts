import { LocalThread, LocalThreadStatus, QueueFinding } from '../../core/wails/backend';
import { DiffNote } from '../../shared/diff/diff-rows';
import { describeStatus, threadState } from '../review/local-review';

/** Het begin van de id van een rij voor een gesprek van de gebruiker; erachter staat de id van het gesprek. */
export const THREAD_NOTE = 'thread:';

/** Hoe lang een opmerking in de diff mag zijn voor hij een "…" krijgt; de volledige tekst staat in de title. */
const MAX_NOTE = 240;

/** De tekst op één regel, afgekapt: een opmerking is één rij hoog. */
function oneLine(text: string): string {

  const flat = text.replace(/\s+/g, ' ').trim();

  return flat.length > MAX_NOTE ? `${flat.slice(0, MAX_NOTE - 1)}…` : flat;
}

/**
 * De opmerkingen bij de regels van één bestand: de gesprekken van de gebruiker (`LocalThread`, met hun stand) en de
 * bevindingen van de review van Claude in de wachtrij. Een gesprek over een reeks regels komt onder de laatste regel.
 * De statussen staan in dezelfde volgorde als de gesprekken (zoals `localReviewStatuses` ze geeft).
 */
export function reviewNotes(
  path: string | null,
  threads: readonly LocalThread[],
  statuses: readonly LocalThreadStatus[],
  findings: readonly QueueFinding[],
): DiffNote[] {

  if (path === null) {
    return [];
  }

  const notes: DiffNote[] = [];

  threads.forEach((thread, index) => {
    if (thread.path !== path) {
      return;
    }

    notes.push({
      id: `${THREAD_NOTE}${thread.id}`,
      author: 'you',
      side: thread.side === 'old' ? 'old' : 'new',
      line: thread.endLine > thread.line ? thread.endLine : thread.line,
      text: oneLine(thread.body),
      badge: threadState(statuses[index]) === 'unknown' ? describeStatus(statuses[index]).split(':')[0] : threadState(statuses[index]),
    });

    // De antwoorden van de agent staan onder het gesprek, op dezelfde regel.
    thread.replies.forEach((reply, replyIndex) => {
      notes.push({
        id: `reply:${thread.id}:${replyIndex}`,
        author: 'claude',
        side: thread.side === 'old' ? 'old' : 'new',
        line: thread.endLine > thread.line ? thread.endLine : thread.line,
        text: oneLine(reply.body),
        badge: 'reply',
      });
    });
  });

  findings.forEach((finding, index) => {
    if (finding.file === path && finding.line > 0) {
      notes.push({ id: `finding:${index}`, author: 'claude', side: 'new', line: finding.line, text: oneLine(finding.message), badge: finding.severity });
    }
  });

  return notes;
}
