import { QueueItem, QueueState, WorktreeInfo } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { attemptReview, attemptSmells, attemptTests, statText } from './attempt-text';
import { queueState, smellLabel, smellLocation } from './merge-queue-text';
import { divergenceText, StateTone } from './worktree-text';

/**
 * De vergelijking van de pogingen van één opdracht als tabel: een rij per kenmerk, een kolom per
 * poging. Wat goed is kleurt groen, wat aandacht vraagt oranje of rood, wat er nog niet is grijs;
 * zo zie je zonder te lezen welke poging verder is.
 */

/** Hoe een cel eruitziet: `good` en `bad` zijn de uitslag, `muted` is "nog niet", `plain` is gewoon een feit. */
export type CellTone = 'plain' | 'good' | 'warning' | 'bad' | 'muted';

export interface CompareCell {
  text: string;
  tone: CellTone;
  /** Uitleg bij de cel, voor de tooltip; leeg als er niets bij hoeft. */
  title: string;
  /** Alleen bij Changes: hoe groot de wijziging is naast de grootste, van 0 tot 1. */
  size?: number;
}

export interface CompareRow {
  key: string;
  label: string;
  cells: CompareCell[];
}

/** Een poging met zijn plek in de merge-wachtrij, of `null` als hij er niet in staat. */
export interface AttemptSource {
  worktree: WorktreeInfo;
  item: QueueItem | null;
  /** Hoe lang hij liep, al als tekst. */
  ran: string;
  /** De agent en het model, als tekst ("Codex", "Claude Code · Opus"); weg als de bron het niet weet. */
  agent?: string;
}

const cell = (text: string, tone: CellTone = 'plain', title = ''): CompareCell => ({ text, tone, title });

const STATE_TONE: Record<StateTone, CellTone> = { accent: 'plain', success: 'good', warning: 'warning', danger: 'bad', muted: 'muted' };

/** De rijen van de tabel, in de volgorde van belang: wat de poging doet, hoe groot, en dan de uitslagen. */
export function compareRows(sources: readonly AttemptSource[], base: string): CompareRow[] {

  const lines = sources.map(({ worktree }) => (worktree.stat === null ? 0 : worktree.stat.added + worktree.stat.deleted));
  const most = Math.max(1, ...lines);
  const rows: CompareRow[] = [
    {
      key: 'approach',
      label: 'Last commit',
      cells: sources.map(({ worktree }) => (worktree.ahead > 0 && worktree.subject !== '' ? cell(worktree.subject) : cell('No commits yet', 'muted'))),
    },
    {
      key: 'changes',
      label: 'Changes',
      // Zonder eigen commits is er niets te meten: dan geen balkje.
      cells: sources.map(({ worktree }, index) => (worktree.stat === null
        ? cell(statText(null), 'muted')
        : { ...cell(statText(worktree.stat)), size: (lines[index] ?? 0) / most })),
    },
    {
      key: 'commits',
      label: 'Commits',
      cells: sources.map(({ worktree }) => (divergenceText(worktree) === '' ? cell('None yet', 'muted') : cell(divergenceText(worktree)))),
    },
  ];

  // Best-of-N over aanbieders (121): alleen als de pogingen niet allemaal dezelfde agent hebben.
  const agents = sources.map(({ agent }) => agent ?? '');

  if (new Set(agents).size > 1) {
    rows.unshift({ key: 'agent', label: 'Agent', cells: agents.map((agent) => (agent === '' ? cell('–', 'muted') : cell(agent))) });
  }

  if (sources.some(({ worktree }) => worktree.changed > 0)) {
    rows.push({
      key: 'uncommitted',
      label: 'Uncommitted',
      cells: sources.map(({ worktree }) => (worktree.changed > 0 ? cell(plural(worktree.changed, 'file'), 'warning') : cell('–', 'muted'))),
    });
  }

  rows.push(
    { key: 'ran', label: 'Ran', cells: sources.map(({ ran }) => cell(ran)) },
    {
      key: 'queue',
      label: 'Merge queue',
      cells: sources.map(({ item }) => {
        if (item === null) {
          return cell('Not in the queue', 'muted');
        }

        const state = queueState(item);

        return cell(state.label, STATE_TONE[state.tone], state.title);
      }),
    },
    { key: 'tests', label: 'Tests', cells: sources.map(({ item }) => cell(attemptTests(item), testsTone(item))) },
    { key: 'rounds', label: 'Test rounds', cells: sources.map(({ item }) => (item === null ? cell('–', 'muted') : cell(String(item.rounds)))) },
    { key: 'review', label: 'Review', cells: sources.map(({ item }) => cell(attemptReview(item), reviewTone(item))) },
    {
      key: 'smells',
      label: 'Smells',
      cells: sources.map(({ item }) => cell(attemptSmells(item), smellsTone(item), (item?.smells ?? []).map((smell) => `${smellLabel(smell)}: ${smellLocation(smell)}`).join('\n'))),
    },
  );

  if (sources.some(({ worktree }) => worktree.conflicts.length > 0)) {
    rows.push({
      key: 'conflicts',
      label: 'Conflicts',
      cells: sources.map(({ worktree }) => (worktree.conflicts.length > 0
        ? cell(`${plural(worktree.conflicts.length, 'file')} with ${base}`, 'bad', worktree.conflicts.join('\n'))
        : cell('None', 'muted'))),
    });
  }

  if (sources.some(({ item }) => (item?.review?.summary ?? '') !== '')) {
    rows.push({ key: 'summary', label: 'Review says', cells: sources.map(({ item }) => note(item?.review?.summary)) });
  }

  if (sources.some(({ worktree }) => (worktree.status?.message ?? '') !== '')) {
    rows.push({ key: 'agent', label: 'Agent says', cells: sources.map(({ worktree }) => note(worktree.status?.message)) });
  }

  return rows;
}

function note(text: string | undefined): CompareCell {

  const trimmed = text?.trim() ?? '';

  return trimmed === '' ? cell('–', 'muted') : cell(trimmed);
}

function testsTone(item: QueueItem | null): CellTone {

  if (item?.test === null || item?.test === undefined) {
    return 'muted';
  }

  return item.test.passed ? 'good' : 'bad';
}

function reviewTone(item: QueueItem | null): CellTone {

  if (item?.review === null || item?.review === undefined) {
    return 'muted';
  }

  const severities = item.review.findings.map((finding) => finding.severity);

  if (severities.includes('error')) {
    return 'bad';
  }

  return severities.includes('warning') ? 'warning' : 'good';
}

function smellsTone(item: QueueItem | null): CellTone {

  if (item === null || item.merge === '') {
    return 'muted';
  }

  return item.smells.length === 0 ? 'good' : 'warning';
}

/** Of de wachtrij een poging goedkeurde: schone proef-merge en groene tests. */
export function isReady(item: QueueItem | null): boolean {

  return item?.state === QueueState.QueueReady;
}

/** Of de wachtrij klaar is met een poging, goed of fout. */
function isTested(item: QueueItem | null): boolean {

  return item !== null && [QueueState.QueueReady, QueueState.QueueFailed, QueueState.QueueConflict].includes(item.state);
}

/** Een stap van de opdracht: klaar, bezig, aan jou, of nog niet. */
export type StepState = 'done' | 'busy' | 'you' | 'todo';

export interface DecisionStep {
  label: string;
  state: StepState;
}

/** Waar de opdracht staat, in vier stappen: de agents, de tests, jouw keuze, de merge. */
export function decisionSteps(sources: readonly AttemptSource[], base: string): DecisionStep[] {

  const running = sources.filter(({ worktree }) => worktree.locked).length;
  const withCommits = sources.filter(({ worktree }) => worktree.ahead > 0);
  const tested = withCommits.filter(({ item }) => isTested(item)).length;

  return [
    running === 0
      ? { label: 'Agents worked', state: 'done' }
      : { label: `${running} of ${plural(sources.length, 'agent')} working`, state: 'busy' },
    testStep(tested, withCommits.length, sources.some(({ item }) => item !== null)),
    { label: 'You pick', state: 'you' },
    { label: `Merge into ${base}`, state: 'todo' },
  ];
}

/** De stap van de tests: hoeveel pogingen met commits de wachtrij al testte; zonder commits valt er nog niets te testen. */
function testStep(tested: number, total: number, queued: boolean): DecisionStep {

  if (total === 0) {
    return { label: 'Tested', state: 'todo' };
  }

  if (tested === total) {
    return { label: 'Tested', state: 'done' };
  }

  return { label: `Tested ${tested} of ${total}`, state: tested > 0 || queued ? 'busy' : 'todo' };
}

/** Wat je nu het best doet, in een of twee zinnen. */
export function decisionAdvice(sources: readonly AttemptSource[]): string {

  const names = (list: readonly AttemptSource[]): string => listText(list.map(({ worktree }) => `attempt ${worktree.attempt}`));
  const withCommits = sources.filter(({ worktree }) => worktree.ahead > 0);
  const ready = withCommits.filter(({ item }) => isReady(item));
  const untested = withCommits.filter(({ item }) => !isTested(item));

  if (withCommits.length === 0) {
    return 'No attempt has commits yet. Wait until the agents have committed their work.';
  }

  if (ready.length === 0) {
    return untested.length === withCommits.length
      ? 'No attempt is tested yet. Test all in the merge queue runs the tests and a review on each, so you can compare them before you pick.'
      : 'No attempt passed the merge queue yet. Compare what each changed, or wait for the tests that are still running.';
  }

  const passed = ready.length === 1
    ? `${capital(names(ready))} is tested and ready.`
    : `${capital(names(ready))} are tested and ready: compare their size and review.`;

  if (untested.length === 0) {
    return passed;
  }

  const verb = untested.length === 1 ? 'is' : 'are';

  return `${passed} ${capital(names(untested))} ${verb} not tested yet: wait to compare them, or pick now.`;
}

function capital(text: string): string {

  return text.charAt(0).toUpperCase() + text.slice(1);
}
