import { RelatedTests, ReflogEntry, Snapshot, SnapshotReason, UndoItem, WorktreeOverlap } from '../../core/wails/backend';
import { describeBlocked, describeUndo } from '../../core/state/undo-store';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { EvidenceItem } from './review-evidence';

/** Waar een moment op de tijdlijn vandaan komt: Undo, een snapshot of een verloren commit uit de reflog. */
export type MomentKind = 'undo' | 'snapshot' | 'lost';

/** Eén moment dat terug kan, met de bron erbij voor de actie. */
export interface Moment {
  id: string;
  kind: MomentKind;
  at: Date;
  title: string;
  detail: string;
  undo: UndoItem | null;
  snapshot: Snapshot | null;
  lost: ReflogEntry | null;
}

/** Een dag op de tijdlijn: "Today", "Yesterday" of een datum. */
export interface MomentDay {
  label: string;
  moments: Moment[];
}

const SNAPSHOT_TITLES: Partial<Record<SnapshotReason, string>> = {
  [SnapshotReason.SnapshotInterval]: 'Saved along the way',
  [SnapshotReason.SnapshotOpen]: 'Saved when the repository opened',
  [SnapshotReason.SnapshotManual]: 'Snapshot you took',
  [SnapshotReason.SnapshotReset]: 'Before a reset',
  [SnapshotReason.SnapshotDiscard]: 'Before you discarded changes',
  [SnapshotReason.SnapshotSwitch]: 'Before switching branch',
  [SnapshotReason.SnapshotRebase]: 'Before a rebase',
  [SnapshotReason.SnapshotRestore]: 'Before restoring a snapshot',
  [SnapshotReason.SnapshotRemoveWorktree]: 'Before removing a worktree',
  [SnapshotReason.SnapshotApply]: 'Before you applied a patch',
  [SnapshotReason.SnapshotHandover]: 'Before a handover to another agent',
  [SnapshotReason.SnapshotMergeTool]: 'Before a merge tool',
};

/**
 * De tijdlijn van wat terug kan, de nieuwste eerst: acties voor Undo, snapshots van ongecommit
 * werk, en commits die op geen branch of tag meer staan (elk één keer, op zijn nieuwste plek in de
 * reflog).
 */
export function buildTimeline(undo: readonly UndoItem[], snapshots: readonly Snapshot[], reflog: readonly ReflogEntry[]): Moment[] {

  const moments: Moment[] = [];

  for (const item of undo) {
    moments.push({ id: `undo:${item.id}`, kind: 'undo', at: item.at, title: item.title, detail: describeUndo(item), undo: item, snapshot: null, lost: null });
  }

  for (const snapshot of snapshots) {
    const where = [plural(snapshot.fileCount, 'file'), snapshot.branch, snapshot.current ? '' : worktreeName(snapshot.worktree)].filter((part) => part !== '');

    moments.push({
      id: `snapshot:${snapshot.hash}`,
      kind: 'snapshot',
      at: snapshot.time,
      title: SNAPSHOT_TITLES[snapshot.reason] ?? 'Snapshot',
      detail: where.join(' · '),
      undo: null,
      snapshot,
      lost: null,
    });
  }

  const seen = new Set<string>();

  for (const entry of [...reflog].sort((a, b) => b.time.getTime() - a.time.getTime())) {
    if (!entry.lost || seen.has(entry.hash)) {
      continue;
    }

    seen.add(entry.hash);
    moments.push({
      id: `lost:${entry.hash}`,
      kind: 'lost',
      at: entry.time,
      title: `Lost commit: ${entry.subject}`,
      detail: [entry.hash.slice(0, 7), entry.message].filter((part) => part !== '').join(' · '),
      undo: null,
      snapshot: null,
      lost: entry,
    });
  }

  return moments.sort((a, b) => b.at.getTime() - a.at.getTime());
}

/**
 * De momenten die bij de zoekopdracht horen: elk woord moet ergens voorkomen, zonder letten op hoofdletters, in de titel, de uitleg, de
 * bestandsnamen van een snapshot (de eerste paden die hij bewaarde), de opdracht van de agent erbij, of bij een verloren commit in zijn
 * hash en bericht. Een lege opdracht laat alles zien.
 */
export function searchMoments(moments: readonly Moment[], query: string): Moment[] {

  const words = query.toLowerCase().split(/\s+/).filter((word) => word !== '');

  if (words.length === 0) {
    return [...moments];
  }

  return moments.filter((moment) => {
    const text = [
      moment.title,
      moment.detail,
      ...(moment.snapshot?.files ?? []),
      moment.snapshot?.prompt ?? '',
      moment.lost?.hash ?? '',
      moment.lost?.subject ?? '',
      moment.lost?.message ?? '',
    ].join('\n').toLowerCase();

    return words.every((word) => text.includes(word));
  });
}

/** De momenten per dag, zoals de tijdlijn ze toont. */
export function groupByDay(moments: readonly Moment[], now: Date = new Date()): MomentDay[] {

  const days: MomentDay[] = [];

  for (const moment of moments) {
    const label = dayLabel(moment.at, now);
    const last = days.at(-1);

    if (last?.label === label) {
      last.moments.push(moment);
    } else {
      days.push({ label, moments: [moment] });
    }
  }

  return days;
}

/** Find · Compare · Restore: Compare zodra er een moment gekozen is. */
export function restoreSteps(chosen: boolean): DossierStep[] {

  return chosen ? [step('Find', 'done'), step('Compare', 'current'), step('Restore', 'todo')] : [step('Find', 'current'), step('Compare', 'todo'), step('Restore', 'todo')];
}

/** Wat terugzetten van een moment raakt, wat tegenhoudt bovenaan. */
export function restoreEvidence(moment: Moment): EvidenceItem[] {

  const items: EvidenceItem[] = [];
  const { undo, snapshot, lost } = moment;

  if (undo !== null) {
    if (undo.blocked !== '') {
      items.push({ id: 'blocked', tone: 'danger', icon: 'stop', heading: 'Can no longer be undone', detail: describeBlocked(undo.blocked) });
    } else {
      items.push({ id: 'effect', tone: 'success', icon: 'undo', heading: 'Can be undone', detail: describeUndo(undo) || 'It goes back to how it was before.' });
    }
  }

  if (snapshot !== null) {
    if (!snapshot.current) {
      items.push({
        id: 'worktree',
        tone: 'warning',
        icon: 'worktree',
        heading: `From ${worktreeName(snapshot.worktree)}`,
        detail: 'Another worktree: open it as a tab to restore these files there',
      });
    }

    if (snapshot.skipped.length > 0) {
      items.push({ id: 'skipped', tone: 'warning', icon: 'file', heading: `${plural(snapshot.skipped.length, 'file')} not saved`, detail: listText(shortNames(snapshot.skipped)) });
    }

    items.push({ id: 'files', tone: 'muted', icon: 'file', heading: `Changes ${plural(snapshot.fileCount, 'file')}`, detail: listText(shortNames(snapshot.files, snapshot.fileCount)) });
    items.push({ id: 'kept', tone: 'success', icon: 'shield', heading: 'Today’s version is kept', detail: 'The app saves the current state first, and Undo brings it back' });

    if (snapshot.prompt.trim() !== '') {
      items.push({ id: 'prompt', tone: 'muted', icon: 'message', heading: 'What the agent was asked then', detail: snapshot.prompt.trim() });
    }
  }

  if (lost !== null) {
    items.push({
      id: 'lost',
      tone: 'warning',
      icon: 'branch',
      heading: 'On no branch anymore',
      detail: 'Git cleans such commits up after a while. Restore it as a branch to keep it.',
    });
    items.push({ id: 'how', tone: 'muted', icon: 'history', heading: `Left ${lost.ref}`, detail: lost.message || lost.action });
  }

  const order: Record<EvidenceItem['tone'], number> = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

  return items.sort((a, b) => order[a.tone] - order[b.tone]);
}

/**
 * Wat terugzetten van één bestand raakt: een agent die het bestand nu ook bewerkt (uit `editing` van deze worktree), en de tests
 * die bij het bestand horen. Wat tegenhoudt staat bovenaan, zoals bij het andere bewijs.
 */
export function fileEvidence(file: string, editing: readonly WorktreeOverlap[], tests: RelatedTests | null): EvidenceItem[] {

  const items: EvidenceItem[] = [];

  for (const editor of editing.filter((overlap) => overlap.files.includes(file))) {
    items.push({
      id: `editing:${editor.path}`,
      tone: 'warning',
      icon: 'branch',
      heading: `${editor.name} edits this file too`,
      detail: 'Restoring replaces your copy; what the agent changes in its own worktree is not touched',
    });
  }

  const names = (tests?.tests ?? []).map((test) => test.path.split('/').pop() ?? test.path);

  if (names.length > 0) {
    items.push({
      id: 'tests',
      tone: 'accent',
      icon: 'check',
      heading: `${plural(names.length, 'test')} next to this file`,
      detail: `${listText(names.slice(0, 3))}${names.length > 3 ? ` and ${names.length - 3} more` : ''}: run them after you restore it`,
    });
  }

  return items;
}

/** "Today", "Yesterday", of de datum zoals "Mon 16 Nov". */
export function dayLabel(date: Date, now: Date = new Date()): string {

  const day = (d: Date): number => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(now) - day(date)) / 86_400_000);

  if (days === 0) {
    return 'Today';
  }

  if (days === 1) {
    return 'Yesterday';
  }

  return date.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
}

/** De naam van de map van een worktree. */
function worktreeName(path: string): string {

  return path.split(/[\\/]/).filter((part) => part !== '').pop() ?? path;
}

/** Hoogstens drie bestandsnamen zonder map, met "N more"; total telt ook wat niet in de lijst staat. */
function shortNames(paths: readonly string[], total = paths.length): string[] {

  const names = paths.map((path) => path.split('/').pop() ?? path);

  return total > 3 || total > names.length ? [...names.slice(0, 2), `${total - 2} more`] : names;
}
