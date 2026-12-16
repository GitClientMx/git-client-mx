import { AgentState, ChangeKind, ConflictKind, OperationKind, QueueItem, QueueState, Status, WorktreeInfo } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { DossierKind, DossierTone } from '../../shared/dossier/dossier-kind';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { operationTexts } from '../operation/operation-bar';
import { Landing, NO_LANDING } from '../../core/state/landing-store';
import { notInBase, openRequest, requestLabel, unpushed, workSteps } from './work-evidence';
import { shortNames } from '../../shared/paths';
import { ReviewRound } from '../review/review-round';

/**
 * Waar een rij van de werkbak heen gaat: een route, en de worktree die daar gekozen moet zijn. Bij het
 * review-dossier gaat de worktree mee in de URL; bij de cockpit wordt hij daar gekozen.
 */
export interface DossierTarget {
  route: string;
  /** Het pad van de worktree om te kiezen in de cockpit; `null` als het niet om een agent gaat. */
  worktree: string | null;
}

/** Een dossier waar de gebruiker aan zet is: een rij onder Your turn. */
export interface DossierItem {
  /** Uniek in de lijst, voor `track`. */
  id: string;
  kind: DossierKind;
  title: string;
  /** Eén regel uitleg: het bericht van de agent, of wat er speelt. */
  detail: string;
  /** Een korte waarschuwing naast de titel, zoals "Agent is paused"; leeg als er niets is. */
  note: string;
  noteTone: DossierTone;
  steps: DossierStep[];
  /** Sinds wanneer het zo is; `null` als dat niet bekend is. */
  since: Date | null;
  target: DossierTarget;
}

/** Een agent die bezig is en niets van de gebruiker nodig heeft. */
export interface WorkingAgent {
  id: string;
  name: string;
  /** Wat hij doet, zoals "Working" of "Testing in the merge queue". */
  label: string;
  /** Het bericht van de agent of zijn laatste commit; leeg als er niets is. */
  detail: string;
  tone: DossierTone;
  since: Date | null;
  worktree: string;
  /** Het plan dat de agent meldde (report_status), en de stap waar hij is (vanaf 1); leeg en 0 zonder plan. */
  plan: string[];
  step: number;
  /** Commits op zijn branch en gewijzigde bestanden in zijn worktree, voor de regel onder de naam. */
  commits: number;
  changed: number;
}

/** De werkbak: eerst wat de gebruiker moet doen, dan wat er loopt. */
export interface DossierOverview {
  yourTurn: DossierItem[];
  working: WorkingAgent[];
}

/** Waar de werkbak uit bestaat: wat de stores van de cockpit, de wachtrij en Changes al weten. */
export interface DossierSources {
  worktrees: readonly WorktreeInfo[];
  queue: readonly QueueItem[];
  status: Status | null;
  /** De branch waar agents in landen, zoals "main". */
  base: string;
  /** Waar eigen werk landt: de hoofdbranch, wat er nog niet in zit, en de pull request (core/state/landing-store). */
  landing?: Landing;
  /** De review-ronde per agent-branch (uit de eigen opmerkingen); een branch zonder opmerkingen ontbreekt. */
  rounds?: ReadonlyMap<string, ReviewRound>;
}

/** Wat bovenaan staat: hoe lager, hoe meer werk erop wacht (docs/ONTWIKKELEN.md, De werkbak). */
type Rank = 'blocked' | DossierKind;

const RANK_ORDER: Record<Rank, number> = { blocked: 0, question: 1, conflict: 2, review: 3, work: 4, restore: 5 };

const OPERATION_LABELS: Partial<Record<OperationKind, string>> = {
  [OperationKind.OperationMerge]: 'Merge',
  [OperationKind.OperationRebase]: 'Rebase',
  [OperationKind.OperationCherryPick]: 'Cherry-pick',
  [OperationKind.OperationRevert]: 'Revert',
  [OperationKind.OperationApply]: 'Applying patches',
};

/** Het review-dossier (fase 2); de worktree gaat mee als `?worktree=`. */
export const REVIEW_DOSSIER = '/dossiers/review';
/** Het Your work-dossier (fase 3). */
export const WORK_DOSSIER = '/dossiers/work';
/** Het conflict-dossier (fase 4): de lopende bewerking in de werkmap van deze tab. */
export const CONFLICT_DOSSIER = '/dossiers/conflict';
/** Het question-dossier (fase 5); de worktree gaat mee als `?worktree=`. */
export const QUESTION_DOSSIER = '/dossiers/question';

/**
 * Welke dossiers er zijn, uit de gegevens die de app al heeft. Een agent die iets vraagt of vastzit
 * gaat voor alles; daarna een conflict, een agent die klaar is, en eigen werk. Binnen een groep het
 * oudste eerst. Bisect telt niet mee: dat heeft zijn eigen balk.
 */
export function buildDossiers(sources: DossierSources): DossierOverview {

  const turns: { rank: Rank; item: DossierItem }[] = [];
  const working: WorkingAgent[] = [];
  const queued = new Map(sources.queue.map((item) => [item.path, item]));
  const asking = new Set<string>();

  for (const worktree of sources.worktrees) {
    if (worktree.current) {
      continue;
    }

    const state = worktree.status?.state ?? AgentState.$zero;

    if (state === AgentState.AgentWaiting || state === AgentState.AgentBlocked) {
      asking.add(worktree.path);
      turns.push({ rank: state === AgentState.AgentBlocked ? 'blocked' : 'question', item: questionItem(worktree, state === AgentState.AgentBlocked) });
    } else if (queued.has(worktree.path)) {
      // De wachtrij zegt meer dan de worktree; hieronder.
    } else if (state === AgentState.AgentWorking || (worktree.agent && worktree.locked && worktree.status === null)) {
      working.push(workingAgent(worktree, state === AgentState.AgentWorking ? 'Working' : 'Running'));
    } else if ((worktree.agent || state === AgentState.AgentDone) && worktree.ahead > 0 && !worktree.contained) {
      turns.push({ rank: 'review', item: reviewItem(worktree, sources.base, sources.rounds?.get(worktree.branch) ?? null) });
    }
  }

  const byPath = new Map(sources.worktrees.map((worktree) => [worktree.path, worktree]));

  for (const item of sources.queue) {
    if (asking.has(item.path)) {
      continue;
    }

    const worktree = byPath.get(item.path) ?? null;
    const fixing = worktree?.status?.state === AgentState.AgentWorking;

    switch (item.state) {
      case QueueState.QueueConflict:
        turns.push({ rank: 'conflict', item: queueConflictItem(item, sources.base) });
        break;
      case QueueState.QueueReady:
        turns.push({ rank: 'review', item: queueReviewItem(item, worktree, false) });
        break;
      case QueueState.QueueFailed:
        if (fixing && worktree !== null) {
          working.push(workingAgent(worktree, 'Fixing failed tests'));
        } else {
          turns.push({ rank: 'review', item: queueReviewItem(item, worktree, true) });
        }

        break;
      case QueueState.QueueTesting:
        working.push(queuedAgent(item, worktree, 'Testing in the merge queue'));
        break;
      default:
        working.push(queuedAgent(item, worktree, 'Waiting in the merge queue'));
    }
  }

  const current = sources.worktrees.find((worktree) => worktree.current) ?? null;
  const own = ownItem(sources.status, current, sources.landing ?? NO_LANDING);

  if (own !== null) {
    turns.push(own);
  }

  turns.sort((a, b) => RANK_ORDER[a.rank] - RANK_ORDER[b.rank] || time(a.item.since) - time(b.item.since));
  working.sort((a, b) => time(a.since) - time(b.since));

  return { yourTurn: turns.map((turn) => turn.item), working };
}

/** De cockpit: waar een melding heen gaat als er voor die agent geen dossier is. */
export const WORKTREES_VIEW = '/worktrees';

/**
 * Waar een klik op een melding van het besturingssysteem heen gaat: het dossier dat bij de stand van de
 * agent hoort (vraag of vastgelopen: question; klaar of in de wachtrij: review), anders de cockpit.
 * `worktree` is het pad dat daar in de URL (`?worktree=`) meegaat, of `null` als het de cockpit is.
 */
export function attentionTarget(path: string, sources: DossierSources): { route: string; worktree: string | null } {

  const item = path === '' ? undefined : buildDossiers(sources).yourTurn.find((turn) => turn.target.worktree === path);

  return item === undefined ? { route: WORKTREES_VIEW, worktree: null } : item.target;
}

/**
 * Of de app naar het question-dossier springt als een agent een vraag stelt. Niet als er een dialoog open staat (daar is de
 * gebruiker midden in iets) en niet vanuit een ander question-dossier (daar schrijft hij misschien een antwoord); de vraag
 * staat dan onder Your turn. Ook niet voor een agent van een andere repository dan de open tab: het dossier kent die agent
 * niet en zou "This agent is gone" zeggen. `url` is waar de gebruiker nu is, `openDialogs` hoeveel dialogen er open staan,
 * `path` de worktree van de agent en `worktrees` die van de open repository.
 */
export function jumpsToQuestion(url: string, openDialogs: number, path: string, worktrees: readonly Pick<WorktreeInfo, 'path'>[]): boolean {

  return openDialogs === 0 && !url.startsWith(QUESTION_DOSSIER) && worktrees.some((worktree) => worktree.path === path);
}

/** Een agent die wacht op een antwoord of vastzit. */
function questionItem(worktree: WorktreeInfo, blocked: boolean): DossierItem {

  const message = worktree.status?.message.trim() ?? '';

  return {
    id: `question:${worktree.path}`,
    kind: 'question',
    title: blocked ? `${worktree.name} is stuck` : `${worktree.name} needs an answer`,
    detail: message !== '' ? message : blocked ? 'The agent cannot continue without help' : 'The agent is waiting for an answer or an approval',
    note: blocked ? 'Agent is blocked' : 'Agent is paused',
    noteTone: blocked ? 'danger' : 'warning',
    steps: [step('Working', 'done'), step('Asks you', 'current'), step('Continues', 'todo'), step('You review', 'todo')],
    since: known(worktree.status?.at),
    target: { route: QUESTION_DOSSIER, worktree: worktree.path },
  };
}

/**
 * Een agent met eigen commits die nog niet in de wachtrij staat. Met een review-ronde: kwam de agent na je opmerkingen
 * terug, dan is het een nieuwe ronde (`again`, met hoeveel er afgehandeld is); kwam hij nog niet terug, dan wacht je op hem.
 */
function reviewItem(worktree: WorktreeInfo, base: string, round: ReviewRound | null): DossierItem {

  const conflicts = worktree.conflicts.length;
  const overlap = worktree.overlaps[0];
  const waiting = round !== null && round.lastSent !== null && !round.back && round.unsent.length === 0;
  let note = '';
  let noteTone: DossierTone = 'warning';

  if (conflicts > 0) {
    note = `Conflicts with ${base} in ${plural(conflicts, 'file')}`;
    noteTone = 'danger';
  } else if (overlap !== undefined) {
    note = `Overlaps with ${overlap.name}`;
  } else if (waiting) {
    note = 'Comments sent, no new commits yet';
  }

  const again = round !== null && round.back;

  return {
    id: `review:${worktree.path}`,
    kind: 'review',
    title: again ? `Review ${worktree.name} again` : `Review ${worktree.name}`,
    detail: again ? `${round.addressed} of ${plural(round.sent, 'comment')} addressed` : worktree.status?.message.trim() || worktree.subject,
    note,
    noteTone,
    steps: [
      step('Asked', 'done'),
      step('Built', 'done'),
      step('Tested', 'skipped', 'Not in the merge queue yet, so nothing tested it'),
      step('You review', 'current'),
      step('Merged', 'todo'),
    ],
    since: known(worktree.status?.at) ?? known(worktree.commitTime),
    target: { route: REVIEW_DOSSIER, worktree: worktree.path },
  };
}

/** Een agent-branch die klaar is in de wachtrij, of waarvan de tests daar faalden. */
function queueReviewItem(item: QueueItem, worktree: WorktreeInfo | null, failed: boolean): DossierItem {

  const tested = item.test === null ? step('Tested', 'skipped', 'The merge queue has no test command') : step('Tested', failed ? 'current' : 'done');
  const remarks = item.review?.findings.length ?? 0;
  const smells = item.smells.length;
  const extras = [remarks > 0 ? plural(remarks, 'review remark') : '', smells > 0 ? plural(smells, 'smell') : ''].filter((text) => text !== '');

  return {
    id: `queue:${item.path}`,
    kind: 'review',
    title: failed ? `${item.name} failed in the merge queue` : `Review ${item.name}`,
    detail: worktree?.subject || firstLine(item.message),
    note: failed ? 'Tests failed' : listText(extras),
    noteTone: failed ? 'danger' : 'warning',
    steps: [step('Asked', 'done'), step('Built', 'done'), tested, step('You review', failed ? 'todo' : 'current'), step('Merged', 'todo')],
    since: known(item.queuedAt),
    target: { route: REVIEW_DOSSIER, worktree: item.path },
  };
}

/** Een agent-branch die de wachtrij niet in de basis kan zetten. */
function queueConflictItem(item: QueueItem, base: string): DossierItem {

  const shown = shortNames(item.conflicts);

  // De merge-trein: achter een voorganger is het conflict voorlopig, en niet per se met de basis.
  const behind = item.behind.join(' and ');
  const against = behind === '' ? ` with ${base}` : '';

  return {
    id: `queue-conflict:${item.path}`,
    kind: 'conflict',
    title: behind === '' ? `${item.name} can’t enter ${base}` : `${item.name} conflicts on top of ${behind}`,
    detail: item.conflicts.length > 0 ? `Conflicts${against} in ${listText(shown)}` : `Conflicts${against}`,
    note: behind === '' ? 'Merge queue stopped' : `Not final until ${behind} lands`,
    noteTone: behind === '' ? 'danger' : 'warning',
    steps: [step('Started', 'done'), step('Resolve', 'current'), step('Test', 'todo'), step('In main', 'todo', `Lands in ${base}`)],
    since: known(item.queuedAt),
    target: { route: REVIEW_DOSSIER, worktree: item.path },
  };
}

/** Een agent in de wachtrij die wacht of getest wordt. */
function queuedAgent(item: QueueItem, worktree: WorktreeInfo | null, label: string): WorkingAgent {

  return {
    id: `queue:${item.path}`,
    name: item.name,
    label,
    detail: worktree?.subject ?? '',
    tone: 'accent',
    since: known(item.queuedAt),
    worktree: item.path,
    plan: [],
    step: 0,
    commits: worktree?.ahead ?? 0,
    changed: worktree?.changed ?? 0,
  };
}

/** Een agent die bezig is. */
function workingAgent(worktree: WorktreeInfo, label: string): WorkingAgent {

  const message = worktree.status?.message.trim() ?? '';

  return {
    id: `working:${worktree.path}`,
    name: worktree.name,
    label,
    detail: message !== '' ? message : worktree.changed > 0 ? `${plural(worktree.changed, 'file')} changed so far` : worktree.subject,
    tone: label === 'Fixing failed tests' ? 'danger' : 'accent',
    since: known(worktree.status?.at) ?? known(worktree.lastActivity),
    worktree: worktree.path,
    plan: worktree.status?.plan ?? [],
    step: worktree.status?.step ?? 0,
    commits: worktree.ahead,
    changed: worktree.changed,
  };
}

/**
 * Het werk in de werkmap van deze tab: een lopende bewerking (met of zonder conflicten), anders
 * wijzigingen die niet gecommit zijn, anders commits die nog op geen remote staan, anders (op een eigen
 * branch) commits die nog niet in de basis zitten.
 */
function ownItem(status: Status | null, current: WorktreeInfo | null, landing: Landing): { rank: Rank; item: DossierItem } | null {

  if (status === null) {
    return null;
  }

  const branch = status.head.detached || status.head.branch === '' ? '' : status.head.branch;
  const conflicted = status.files.filter((file) => file.conflict !== ConflictKind.ConflictNone).length;
  const label = OPERATION_LABELS[status.operation.kind];

  if (label !== undefined) {
    const subject = status.operation.subject.trim();

    return {
      rank: 'conflict',
      item: {
        id: 'operation',
        kind: 'conflict',
        // Dezelfde kop als de operatiebalk en het dossier: "Merging agent/x into main".
        title: operationTexts(status.operation).title,
        detail: [conflicted > 0 ? `${plural(conflicted, 'file')} with a conflict` : 'All conflicts resolved', subject].filter((text) => text !== '').join(' · '),
        note: conflicted > 0 ? 'Stopped on a conflict' : 'Ready to finish',
        noteTone: conflicted > 0 ? 'danger' : 'success',
        steps: [step('Started', 'done'), step('Resolve', conflicted > 0 ? 'current' : 'done'), step('Finish', conflicted > 0 ? 'todo' : 'current')],
        since: null,
        target: { route: CONFLICT_DOSSIER, worktree: null },
      },
    };
  }

  if (status.operation.kind !== OperationKind.OperationNone) {
    // Bisect: dat heeft zijn eigen balk.
    return null;
  }

  const changed = status.files.filter((file) => file.conflict === ConflictKind.ConflictNone);
  const staged = changed.filter((file) => file.staged !== ChangeKind.ChangeNone).length;
  const clash = current?.editing[0];
  const where = branch === '' ? 'Your work' : `Your work on ${branch}`;

  if (changed.length > 0) {
    const detail = `${plural(changed.length, 'changed file')}, not committed yet`;

    return {
      rank: 'work',
      item: {
        id: 'work',
        kind: 'work',
        title: where,
        detail: staged > 0 ? `${detail} · ${staged} staged` : detail,
        note: clash === undefined ? '' : `Clash ahead with ${clash.name}`,
        noteTone: 'warning',
        steps: workSteps(status, landing),
        since: known(current?.lastActivity),
        target: { route: WORK_DOSSIER, worktree: null },
      },
    };
  }

  const base = landing.base;
  const pending = unpushed(status, landing);
  const toBase = notInBase(status, landing);
  const request = openRequest(landing);

  if (pending > 0) {
    const published = status.upstream !== '';

    return {
      rank: 'work',
      item: {
        id: 'work',
        kind: 'work',
        title: published ? `${plural(pending, 'commit')} not pushed` : `${plural(pending, 'commit')} not on a remote`,
        detail: published ? `${where} · ahead of ${status.upstream}` : `${where} · not published yet`,
        note: status.behind > 0 ? `${plural(status.behind, 'commit')} to pull first` : toBase > 0 ? `Not in ${base} yet` : '',
        noteTone: status.behind > 0 ? 'warning' : 'accent',
        steps: workSteps(status, landing),
        since: known(current?.commitTime),
        target: { route: WORK_DOSSIER, worktree: null },
      },
    };
  }

  if (toBase > 0 && request !== null) {
    const conflicts = request.mergeable === 'conflicts';

    return {
      rank: 'work',
      item: {
        id: 'work',
        kind: 'work',
        title: `${requestLabel(request)} is ${request.draft ? 'a draft' : 'open'}`,
        detail: `${branch} → ${request.base} · ${request.title}`,
        note: conflicts ? 'Has conflicts' : request.draft ? 'Draft' : 'In review',
        noteTone: conflicts ? 'danger' : 'muted',
        steps: workSteps(status, landing),
        since: known(current?.commitTime),
        target: { route: WORK_DOSSIER, worktree: null },
      },
    };
  }

  if (toBase > 0) {
    return {
      rank: 'work',
      item: {
        id: 'work',
        kind: 'work',
        title: `${branch} is not in ${base} yet`,
        detail: `${plural(toBase, 'commit')} · pushed to ${status.upstream}`,
        note: 'Merge to finish',
        noteTone: 'accent',
        steps: workSteps(status, landing),
        since: known(current?.commitTime),
        target: { route: WORK_DOSSIER, worktree: null },
      },
    };
  }

  return null;
}

/** Een tijd die git echt gaf; de nulwaarde van Go (jaar 1) betekent: niet bekend. */
function known(date: Date | null | undefined): Date | null {

  return date instanceof Date && date.getFullYear() > 1970 ? date : null;
}

/** Om op te sorteren: onbekend achteraan. */
function time(date: Date | null): number {

  return date === null ? Number.MAX_SAFE_INTEGER : date.getTime();
}

/** De eerste regel van een bericht. */
function firstLine(text: string): string {

  return text.split('\n', 1)[0].trim();
}
