import { RunInfo } from '../../core/wails/backend';

/** Hoe het met een commit of een workflow staat: de slechtste run telt. */
export type RunState = 'failed' | 'running' | 'passed' | 'none';

/** Eén workflow op een commit: de nieuwste run van die naam. */
export interface WorkflowRun {
  name: string;
  state: RunState;
  started: string;
  url: string;
}

/** De runs van één commit, met elke workflow één keer. */
export interface CommitRuns {
  sha: string;
  /** Het onderwerp van de commit, zoals de forge het bij de run noemt. */
  subject: string;
  /** De branches en tags waarop de runs liepen, in de volgorde van de forge. */
  refs: string[];
  workflows: WorkflowRun[];
  /** Alle runs, ook herhaalde van dezelfde workflow. */
  count: number;
  state: RunState;
  /** Het begin van de nieuwste run. */
  started: string;
}

/** Wat CI zegt op een branch of tag: de nieuwste commit met runs daar. */
export interface Lane {
  ref: string;
  state: RunState;
  commit: CommitRuns;
}

/** De runs per commit, de nieuwste eerst. Runs zonder hash staan elk apart. */
export function groupRuns(runs: readonly RunInfo[]): CommitRuns[] {

  const groups = new Map<string, { sha: string; runs: RunInfo[] }>();

  runs.forEach((run, index) => {
    const key = run.sha === '' ? `#${index}` : run.sha;
    const group = groups.get(key) ?? { sha: run.sha, runs: [] };

    group.runs.push(run);
    groups.set(key, group);
  });

  return [...groups.values()].map(({ sha, runs: list }) => commitRuns(sha, list)).sort((a, b) => b.started.localeCompare(a.started));
}

function commitRuns(sha: string, runs: RunInfo[]): CommitRuns {

  const byName = new Map<string, WorkflowRun>();
  const newestFirst = [...runs].sort((a, b) => b.started.localeCompare(a.started));

  for (const run of newestFirst) {
    const name = run.name || 'CI';

    if (!byName.has(name)) {
      byName.set(name, { name, state: runState(run.state), started: run.started, url: run.url });
    }
  }

  const workflows = [...byName.values()].sort((a, b) => a.name.localeCompare(b.name));
  // Een run zonder eigen titel (een handmatige workflow) heet naar de workflow; het onderwerp van de commit staat bij een andere.
  const subject = runs.find((run) => run.title !== '' && run.title !== run.name)?.title ?? runs[0]?.title ?? '';

  return {
    sha,
    subject,
    refs: [...new Set(runs.map((run) => run.branch).filter((ref) => ref !== ''))],
    workflows,
    count: runs.length,
    state: worst(workflows.map((workflow) => workflow.state)),
    started: newestFirst[0]?.started ?? '',
  };
}

/** De stand van CI per branch en tag: de nieuwste commit met runs daar, de branches op volgorde van recentheid. */
export function lanesOf(groups: readonly CommitRuns[], limit = 4): Lane[] {

  const lanes = new Map<string, Lane>();

  for (const commit of groups) {
    for (const ref of commit.refs) {
      if (!lanes.has(ref)) {
        lanes.set(ref, { ref, state: commit.state, commit });
      }
    }
  }

  return [...lanes.values()].slice(0, limit);
}

/**
 * De commit die een mislukte commit weer groen maakte: de eerste latere commit op dezelfde branch waarop de workflows die
 * faalden slaagden. `null` als die er (nog) niet is.
 */
export function fixedBy(groups: readonly CommitRuns[], failed: CommitRuns): CommitRuns | null {

  const names = failed.workflows.filter((workflow) => workflow.state === 'failed').map((workflow) => workflow.name);
  const index = groups.indexOf(failed);

  if (names.length === 0 || index <= 0) {
    return null;
  }

  // De groepen staan nieuwste eerst: van net na de mislukte terug naar nu.
  for (let i = index - 1; i >= 0; i--) {
    const later = groups[i];

    if (!later.refs.some((ref) => failed.refs.includes(ref))) {
      continue;
    }

    const states = names.map((name) => later.workflows.find((workflow) => workflow.name === name)?.state);

    if (states.every((state) => state === 'passed')) {
      return later;
    }
  }

  return null;
}

/** Sinds wanneer `ref` groen is: het begin van de oudste commit in de reeks geslaagde commits bovenaan. */
export function greenSince(groups: readonly CommitRuns[], ref: string): string {

  let since = '';

  for (const commit of groups.filter((group) => group.refs.includes(ref))) {
    if (commit.state !== 'passed') {
      break;
    }

    since = commit.workflows.reduce((oldest, workflow) => (oldest === '' || workflow.started < oldest ? workflow.started : oldest), '');
  }

  return since;
}

/** De stand van een run zoals de backend hem geeft, met alles wat geen oordeel is als `none`. */
export function runState(state: string): RunState {

  return state === 'failed' || state === 'running' || state === 'passed' ? state : 'none';
}

function worst(states: readonly RunState[]): RunState {

  for (const state of ['failed', 'running', 'passed'] as const) {
    if (states.includes(state)) {
      return state;
    }
  }

  return 'none';
}

/** Een tijd van de forge kort: "13:21" vandaag, anders "23 Nov 13:21". Leeg als er geen is. */
export function shortTime(iso: string, now: Date = new Date()): string {

  const date = new Date(iso);

  if (iso === '' || Number.isNaN(date.getTime())) {
    return '';
  }

  const time = date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });

  return date.toDateString() === now.toDateString() ? time : `${date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${time}`;
}
