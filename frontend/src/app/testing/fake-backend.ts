import { Provider } from '@angular/core';
import { Mock } from 'vitest';

import {
  AcrossRepository,
  AgentCleanup,
  CleanupBlock,
  AgentState,
  AskpassRequest,
  AssistantEventData,
  AssistantStatus,
  ScheduleOverview,
  ScheduleRecord,
  SmallThings,
  Backend,
  BackendEvent,
  BackendEventName,
  BackendEvents,
  BisectRun,
  BranchList,
  GitFlowSettings,
  ChangeKind,
  CommitDetails,
  CommitFile,
  CompareMode,
  Comparison,
  ConfirmRequest,
  ConflictFile,
  ConflictIntents,
  BackportStatus,
  ConflictKind,
  DossierCommit,
  EdgeKind,
  EndpointStatus,
  FailedPick,
  FailedPickKind,
  FileDiff,
  FileStatus,
  GitInfo,
  GroupFetchProgress,
  Head,
  IdentityInfo,
  LastCall,
  LessonEvent,
  LessonList,
  PromptPreview,
  LogEntry,
  LogPage,
  Login,
  LoginProblem,
  Logins,
  LocalThread,
  LocalThreadStatus,
  Handover,
  HandoverSummary,
  AgentNote,
  NoteSuggestion,
  MergeDossier,
  RoundDiffResult,
  RoundSource,
  MergeOutlookKind,
  PreviewOutcome,
  MergeQueueList,
  MoveResult,
  Operation,
  OperationKind,
  OperationState,
  PromptState,
  PullOutcome,
  QueueItem,
  QueueState,
  ReviewState,
  ReleaseBump,
  RequestAbilities,
  RequestInfo,
  Repository,
  ShowRequest,
  SSHKey,
  SSHKeys,
  Stash,
  StashFile,
  Status,
  SyncProgress,
  ScaffoldProgress,
  Terminal,
  TerminalExit,
  TerminalPrompt,
  UpdateRelease,
  UpdateStatus,
  VoiceStatus,
  WorktreeGroup,
  WorktreeInfo,
  WorktreeList,
} from '../core/wails/backend';
import { noBisect } from './bisect-fixture';
import { PROJECT_CATALOG, projectPlan } from './fake-project';
import { healthReport, maintenanceStatus, sparseTree } from './fake-health';
import { diffHotspots, hotspotReport } from './fake-hotspots';
import { tour, tourMapStatus, tourProposal } from './fake-tour';
import { lazyMocks } from './lazy-mocks';
import { signingInfo, signingPlan } from './fake-signing';
import { rebaseCommit, rebasePlan } from './rebase-fixture';
import { noStructure } from './structure-fixture';

/** Een handler van Backend.on voor event E. */
type EventHandler<E extends BackendEventName> = (data: BackendEvents[E]) => void;

/** Methodes van Backend die een gewone vi.fn() zijn. */
type Mocked = { [K in keyof Backend]: Mock<Backend[K]> };

/** Een Backend waarvan elke methode een vi.fn() is, plus een manier om events te sturen. */
export type FakeBackend = Mocked & Emitters;

/** De events die een test zelf kan sturen. */
type Emitters = {
  /** Doet alsof de Go-kant `repository:changed` meldt. */
  emitRepositoryChanged(root: string): void;
  /** Speelt na dat het gevolgde bestand op schijf veranderde. */
  emitFileChanged(root: string, path: string): void;
  /** Doet alsof de Go-kant `forge:changed` meldt. */
  emitForgeChanged(root: string): void;
  /** Doet alsof de Go-kant `group:fetch-progress` meldt. */
  emitGroupFetch(progress: GroupFetchProgress): void;
  /** Doet alsof de Go-kant `sync:progress` meldt. */
  emitSyncProgress(progress: SyncProgress): void;
  /** Doet alsof de wizard New project voortgang meldt. */
  emitScaffoldProgress(progress: ScaffoldProgress): void;
  /** Doet alsof git via askpass iets vraagt. */
  emitAskpassRequest(request: AskpassRequest): void;
  /** Doet alsof een MCP-client om bevestiging vraagt. */
  emitMcpConfirm(request: ConfirmRequest): void;
  /** Doet alsof een vraag van een MCP-client verlopen is. */
  emitMcpConfirmClosed(id: string): void;
  /** Doet alsof een MCP-client de app iets laat tonen. */
  emitMcpShow(request: ShowRequest): void;
  /** Doet alsof een MCP-client een tool aanriep. */
  emitMcpActivity(call: LastCall): void;
  /** Doet alsof een gesprek met Claude een event stuurt. */
  emitAssistantEvent(event: Partial<AssistantEventData> & Pick<AssistantEventData, 'conversation' | 'type'>): void;
  /** Doet alsof een agent via MCP zijn status meldt. */
  emitWorktreeStatus(path: string): void;
  /** Doet alsof een ronde van de agent in de worktree op `path` begon of een uitslag kreeg. */
  emitAgentRound(path: string): void;
  emitAppError(path: string): void;
  /** Doet alsof de gebruiker een element aanwees in de draaiende app van de worktree op `path`. */
  emitPointedElement(path: string): void;
  /** Doet alsof een agent een notitie voorstelde. */
  emitNoteSuggested(root: string): void;
  /** Doet alsof Claude Code in een terminal in de app `text` schrijft. */
  emitTerminalOutput(id: string, text: string): void;
  /** Doet alsof Claude Code in een terminal in de app stopt. */
  emitTerminalExited(exit: TerminalExit): void;
  /** Doet alsof een hook van Claude Code de stand van een terminal veranderde. */
  emitTerminalPrompt(change: TerminalPrompt): void;
  /** Doet alsof de merge-wachtrij van de repository met deze hoofdwerkmap veranderde. */
  emitMergeQueue(main: string): void;
  /** Doet alsof de semantische controle van de repository met deze hoofdwerkmap veranderde. */
  emitSemantic(main: string): void;
  /** Doet alsof de automatische bisect van een repository voortgang meldt. */
  emitBisectRun(root: string, run: BisectRun): void;
  /** Doet alsof de zoektocht met een script van `root` veranderde. */
  emitRepro(root: string): void;
  /** Doet alsof de mutatiecheck van `root` veranderde. */
  emitMutationCheck(root: string): void;
  /** Doet alsof er een map aan de draaiende app gegeven is (`launch:open`). */
  emitLaunchOpen(): void;
  /** Doet alsof het instellingenbestand kapot was en opzijgezet is (`settings:quarantined`). */
  emitSettingsQuarantined(): void;
  /** Doet alsof de scheduler een uitkomst meldt. */
  emitScheduleStarted(record: ScheduleRecord): void;
};

/** De stand van de scheduler: aan, niets gepland en nog niets gebeurd. */
export function scheduleOverview(overrides: Partial<ScheduleOverview> = {}): ScheduleOverview {

  return { enabled: true, paused: false, running: 0, max: 2, upcoming: [], blocked: [], history: [], ...overrides };
}

/** Een agent-branch in de merge-wachtrij, standaard klaar om te mergen. */
export function queueItem(name: string, overrides: Partial<QueueItem> = {}): QueueItem {

  return {
    path: `${REPOSITORY.root}\\.claude\\worktrees\\${name}`,
    name,
    branch: `agent/${name}`,
    state: QueueState.QueueReady,
    head: 'a'.repeat(40),
    base: HEAD.commit,
    merge: 'b'.repeat(40),
    message: `Merge branch 'agent/${name}'`,
    conflicts: [],
    test: null,
    review: null,
    reviewState: ReviewState.ReviewNone,
    reviewMs: 0,
    skippedRetestAfter: '',
    failures: 0,
    waitsUntil: '',
    quickTest: null,
    coverage: null,
    adversary: null,
    smells: [],
    error: '',
    queuedAt: new Date('2026-11-18T09:00:00Z'),
    startedAt: new Date('2026-11-18T09:00:00Z'),
    rounds: 1,
    roundTips: [],
    feedback: '',
    autoSent: 0,
    behind: [],
    ...overrides,
  };
}

/** Een notitie in het gedeelde notitieblok van agents (nice 82). */
export function agentNote(overrides: Partial<AgentNote> = {}): AgentNote {

  return {
    id: 'n1',
    topic: 'Integration tests',
    text: 'Start the db with make db-up first.',
    agent: 'Claude Code',
    byUser: false,
    created: new Date('2026-11-20T10:00:00Z'),
    updated: new Date('2026-11-21T10:00:00Z'),
    ...overrides,
  };
}

/** Een notitie die een agent voorstelde. */
export function noteSuggestion(overrides: Partial<NoteSuggestion> = {}): NoteSuggestion {

  return { id: 's1', topic: 'Build', text: 'Run task build first.', agent: 'Claude Code', created: new Date('2026-11-21T10:00:00Z'), ...overrides };
}

/** Een lokaal gesprek van de gebruiker bij een branch (nice 65). */
export function localThread(overrides: Partial<LocalThread> = {}): LocalThread {

  return {
    id: 't1',
    path: 'internal/a.go',
    line: 12,
    endLine: 0,
    side: 'new',
    code: 'return nil',
    commit: 'c'.repeat(40),
    body: 'Why not return the error?',
    created: new Date('2026-11-21T09:00:00Z'),
    sent: new Date(0),
    manual: '',
    replies: [],
    ...overrides,
  };
}

/** De stand van een lokaal gesprek (nice 65): standaard open. */
export function localStatus(overrides: Partial<LocalThreadStatus> = {}): LocalThreadStatus {

  return { id: 't1', state: 'open', auto: 'open', manual: false, commit: '', subject: '', reason: '', ...overrides };
}

/** De vergelijking met de vorige ronde als er geen vorige ronde is (nice 66). */
export function noRound(overrides: Partial<RoundDiffResult> = {}): RoundDiffResult {

  return { found: false, source: RoundSource.$zero, old: '', new: '', output: '', cut: false, same: 0, changed: 0, removed: 0, added: 0, matched: false, ...overrides };
}

/** Een overdrachtsnotitie voor de agent in de worktree op `path` (83). */
export function handover(path: string, overrides: Partial<Handover> = {}): Handover {

  const name = path.split(/[\\/]/).pop() ?? path;

  return {
    path,
    name,
    branch: `agent/${name}`,
    note: `# Handover from a previous agent\n\n## The task\n- Add rate limiting to the login\n\n## Commits so far\n- abc1234 Add the bucket`,
    sections: ['The task', 'Commits so far'],
    parts: [
      { title: 'The task', text: '- Add rate limiting to the login' },
      { title: 'Commits so far', text: '- abc1234 Add the bucket' },
    ],
    truncated: false,
    ...overrides,
  };
}

/** De samenvatting van Claude bij een overdracht (83): wat gedaan is en wat al geprobeerd is. */
export function handoverSummary(overrides: Partial<HandoverSummary> = {}): HandoverSummary {

  return {
    done: ['Added the bucket.'],
    failing: [],
    tried: ['A global lock.'],
    text: '## Summary by Claude (check it against the code)\nDone:\n- Added the bucket.\nAlready tried:\n- A global lock.',
    ...overrides,
  };
}

/** Het merge-dossier van een agent-branch: twee commits met een vraag, en wat de agent meldde. */
export function mergeDossier(name: string, overrides: Partial<MergeDossier> = {}): MergeDossier {

  const commit = (hash: string, subject: string, intent: boolean): DossierCommit => ({
    hash: hash.repeat(40),
    subject,
    authorName: 'Claude',
    authorTime: new Date('2026-11-18T09:00:00Z'),
    intent,
  });

  return {
    path: `${REPOSITORY.root}\\.claude\\worktrees\\${name}`,
    name,
    branch: `agent/${name}`,
    base: 'main',
    baseCommit: HEAD.commit,
    head: 'a'.repeat(40),
    commits: [commit('1', 'Add a token bucket', true), commit('2', 'Test the bucket', false)],
    more: 0,
    requests: [{ request: 'Add rate limiting to the login', approaches: ['A token bucket per IP'], commits: ['1'.repeat(40)], inherited: false }],
    files: 2,
    insertions: 40,
    deletions: 3,
    status: { state: AgentState.AgentDone, message: 'Rate limiting works, tests pass', options: [], plan: [], step: 0, checks: [], at: new Date('2026-11-18T09:30:00Z') },
    queue: null,
    message: `Merge branch 'agent/${name}': Add rate limiting to the login\n\nWhy:\n- Add rate limiting to the login`,
    customMessage: false,
    scope: { named: [], outside: [] },
    hotspots: { files: [], high: 0 },
    ...overrides,
  };
}

/** De merge-wachtrij met deze items, op main; met `extra` bijvoorbeeld een test in WSL. */
export function mergeQueueList(items: QueueItem[] = [], testCommand = '', autoFeedback = 0, extra: Partial<MergeQueueList> = {}): MergeQueueList {

  return {
    base: 'main', testCommand, testEnvironment: { wsl: false, distro: '', declined: false }, wslSupported: false, autoFeedback, skipRetest: false, nightOnly: false, testRound: '', speculativeDepth: 1,
    secretSmell: true, quickRound: false, items, ...extra,
  };
}

/** De gebeurtenissen van de leerlus (de nieuwste eerst), met de kandidaat-regels daaruit. */
export function lessonList(events: LessonEvent[] = [], candidates: LessonList['candidates'] = [], rules: LessonList['rules'] = []): LessonList {

  return { events, notes: events, candidates, rules };
}

/** Wat er bij de agent van `terminal()` op te ruimen valt: zijn worktree, zonder los werk. */
export function agentCleanup(overrides: Partial<AgentCleanup> = {}): AgentCleanup {

  return {
    name: 'one',
    root: REPOSITORY.root,
    path: `${REPOSITORY.root}\\.claude\\worktrees\\one`,
    branch: 'agent/one',
    base: 'main',
    changed: 0,
    ahead: 0,
    tabs: [],
    blocked: CleanupBlock.CleanupAllowed,
    ...overrides,
  };
}

/** Een terminal in de app met een lopende Claude Code. */
export function terminal(overrides: Partial<Terminal> = {}): Terminal {

  return {
    id: 'terminal-1',
    title: 'one',
    path: `${REPOSITORY.root}\\.claude\\worktrees\\one`,
    running: true,
    exitCode: 0,
    prompt: PromptState.PromptUnknown,
    command: '',
    url: '',
    shell: false,
    ...overrides,
  };
}

/** Een repository op de pagina Across repositories: schoon, met een forge zonder meldingen en niets dat aandacht vraagt. */
export function acrossRepository(path: string, overrides: Partial<AcrossRepository> = {}): AcrossRepository {

  return {
    path,
    name: path.split(/[\\/]/).pop() ?? path,
    problem: '',
    local: { branch: 'main', detached: false, changes: 0, upstream: 'origin/main', ahead: 0, behind: 0 },
    forge: { reason: '', host: 'forge.example', name: 'pull request', user: 'sam', base: 'main', ci: null, review: [], mine: [], issues: [] },
    ...overrides,
  };
}

/** Een operatie die direct afloopt met `value`, of afwijst met `error`. */
export function operation<T>(value: T, error?: Error): Operation<T> {

  const result = error === undefined ? Promise.resolve(value) : Promise.reject(error);

  // Klaargezet en pas later afgewacht: zonder dit meldt Vitest een onafgehandelde afwijzing.
  result.catch(() => undefined);

  return { result, cancel: vi.fn() };
}

/** Een branchlijst met main (huidig, volgt origin/main, die 1 commit achter is), feature (2 commits eigen werk) en origin/main. */
export function branchList(): BranchList {

  const base = {
    commit: 'a'.repeat(40),
    upstream: '',
    upstreamGone: false,
    ahead: 0,
    behind: 0,
    subject: 'Laatste commit',
    commitTime: new Date('2026-11-13T12:00:00Z'),
    baseAhead: 0,
    baseBehind: 0,
    sameChange: false,
  };

  return {
    branches: [
      { ...base, name: 'main', remote: false, current: true, upstream: 'origin/main', ahead: 1, behind: 2 },
      { ...base, name: 'feature', remote: false, current: false, commit: 'c'.repeat(40), baseAhead: 2, baseBehind: 1 },
      { ...base, name: 'origin/main', remote: true, current: false, commit: 'd'.repeat(40), baseBehind: 1 },
    ],
    tags: [{ name: 'v1.0', commit: 'b'.repeat(40), subject: 'Release', commitTime: new Date('2026-11-13T12:00:00Z'), annotated: false, signed: '' }],
    remotes: ['origin'],
  };
}

/** Een git die gevonden is en nieuw genoeg is. */
export const GIT_INFO: GitInfo = { path: 'C:\\Program Files\\Git\\cmd\\git.exe', version: '2.54.0.windows.1', supported: true, minimum: '2.40.0' };

/** HEAD op branch main. */
export const HEAD: Head = { branch: 'main', commit: '0123456789abcdef0123456789abcdef01234567', detached: false, unborn: false };

/** Een geslaagde verhuizing van een remote. */
export const MOVED: MoveResult = {
  address: 'https://codeberg.org/me/app.git', created: true, existed: false, branches: 2, tags: 1, rejected: [], switched: true, problem: '',
};

/** Een repository op branch main. */
export const REPOSITORY: Repository = { root: 'C:\\projects\\demo', name: 'demo', head: HEAD, untrustedConfig: [] };

/** Een gewijzigd bestand; `overrides` vult de rest in. */
export function file(path: string, overrides: Partial<FileStatus> = {}): FileStatus {

  return {
    path,
    origPath: '',
    staged: ChangeKind.ChangeNone,
    unstaged: ChangeKind.ChangeNone,
    conflict: ConflictKind.ConflictNone,
    submodule: false,
    submoduleCommit: false,
    submoduleModified: false,
    submoduleUntracked: false,
    ...overrides,
  };
}

/** De git-flow-configuratie van een repository: ingesteld met de standaardwaarden, met een versietag "v". */
export function gitFlowSettings(overrides: Partial<GitFlowSettings> = {}): GitFlowSettings {

  return {
    configured: true, master: 'main', develop: 'develop', feature: 'feature/', bugfix: 'bugfix/', release: 'release/', hotfix: 'hotfix/', support: 'support/',
    versionTag: 'v', developExists: true, ...overrides,
  };
}

/** Geen merge, rebase of andere bewerking bezig. */
export const NO_OPERATION: OperationState = {
  kind: OperationKind.OperationNone,
  branch: '',
  ours: '',
  theirs: '',
  commit: '',
  subject: '',
  step: 0,
  total: 0,
  message: '',
  interactive: false,
  edit: false,
};

/** Een lopende bewerking; standaard een merge van feature in main. */
export function runningOperation(overrides: Partial<OperationState> = {}): OperationState {

  return {
    kind: OperationKind.OperationMerge,
    branch: 'main',
    ours: 'main',
    theirs: 'feature',
    commit: 'f'.repeat(40),
    subject: 'Werk op feature',
    step: 0,
    total: 0,
    message: "Merge branch 'feature'",
    interactive: false,
    edit: false,
    ...overrides,
  };
}

/** Een revert zonder mislukte ondertekening: een lege hash, zoals de backend dat zegt. */
export function failedPick(overrides: Partial<FailedPick> = {}): FailedPick {

  return { kind: FailedPickKind.$zero, hash: '', subject: '', ...overrides };
}

/** Een status met de gegeven bestanden. */
export function status(files: FileStatus[], head: Head = HEAD, operation: OperationState = NO_OPERATION): Status {

  return { head, upstream: '', ahead: 0, behind: 0, files, operation };
}

/** Geen intentie aan geen van beide kanten, zoals ConflictService.Intents het geeft zonder notes, opdracht of bericht. */
export function noIntents(): ConflictIntents {

  return { ours: { entries: [], more: 0 }, theirs: { entries: [], more: 0 } };
}

/** Een tekstbestand met één conflict, zoals ConflictService.File het geeft. */
export function conflictFile(path = 'a.txt', overrides: Partial<ConflictFile> = {}): ConflictFile {

  return {
    path,
    kind: ConflictKind.ConflictBothModified,
    base: { exists: true, text: 'een\ntwee\ndrie\n' },
    ours: { exists: true, text: 'een\ntwee van main\ndrie\n' },
    theirs: { exists: true, text: 'een\nTWEE van feature\ndrie\n' },
    oursLabel: 'main',
    theirsLabel: 'feature',
    binary: false,
    tooLarge: false,
    editable: true,
    merged: 'een\n<<<<<<< main\ntwee van main\n||||||| basis\ntwee\n=======\nTWEE van feature\n>>>>>>> feature\ndrie\n',
    conflicts: 1,
    crlf: false,
    remembered: false,
    rememberedText: '',
    ...overrides,
  };
}

/** Een commit in de log, met een rechte graph in baan 0. */
export function entry(hash: string, overrides: Partial<LogEntry> = {}): LogEntry {

  return {
    hash,
    parents: [],
    authorName: 'Ann',
    authorEmail: 'ann@example.invalid',
    authorTime: new Date('2026-11-13T12:00:00Z'),
    subject: `Commit ${hash}`,
    refs: [],
    graph: { column: 0, color: 0, width: 1, edges: [{ from: 0, to: 0, kind: EdgeKind.EdgeThrough, color: 0 }] },
    origin: null,
    ...overrides,
  };
}

/** Een pagina van de log. */
export function page(entries: LogEntry[], hasMore = false): LogPage {

  return { entries, hasMore, graph: true };
}

/** Wat de forge via de app toelaat: standaard niets. */
export function requestAbilities(overrides: Partial<RequestAbilities> = {}): RequestAbilities {

  return { supported: false, hasToken: false, name: 'pull request', where: '', merge: false, comment: false, approve: false, requestChanges: false, lineComment: false, limits: [], ...overrides };
}

/** De stand van een pull request: standaard geen forge en geen request. */
export function requestInfo(overrides: Partial<RequestInfo> = {}): RequestInfo {

  return {
    supported: false,
    found: false,
    name: 'pull request',
    number: 0,
    url: '',
    title: '',
    state: '',
    draft: false,
    author: '',
    head: '',
    base: '',
    reviewers: [],
    comments: 0,
    headSha: '',
    where: '',
    mergeable: '',
    ci: '',
    ...overrides,
  };
}

/**
 * Een vergelijking van main (A) met feature (B): twee commits alleen in feature, één alleen in
 * main, en één bestand dat feature toevoegde sinds de merge-base.
 */
export function comparison(overrides: Partial<Comparison> = {}): Comparison {

  const base = 'c'.repeat(40);

  return {
    a: { rev: 'main', hash: 'a'.repeat(40) },
    b: { rev: 'feature', hash: 'f'.repeat(40) },
    mergeBase: base,
    onlyB: 2,
    onlyA: 1,
    onlyBCommits: { entries: [entry('f2'), entry('f1')], hasMore: false, graph: false },
    onlyACommits: { entries: [entry('m1')], hasMore: false, graph: false },
    mode: CompareMode.CompareMergeBase,
    from: base,
    files: [{ path: 'f.txt', origPath: '', change: ChangeKind.ChangeAdded, lines: { added: 2, deleted: 0 } }],
    moreFiles: 0,
    insertions: 2,
    deletions: 0,
    ...overrides,
  };
}

/** De details van een commit met één gewijzigd bestand. */
export function details(
  hash: string,
  files: CommitFile[] = [{ path: 'a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null }],
): CommitDetails {

  return {
    hash,
    parents: [],
    authorName: 'Ann',
    authorEmail: 'ann@example.invalid',
    authorTime: new Date('2026-11-13T12:00:00Z'),
    committerName: 'Ann',
    committerEmail: 'ann@example.invalid',
    commitTime: new Date('2026-11-13T12:00:00Z'),
    subject: `Commit ${hash}`,
    body: '',
    refs: [],
    files,
    intent: '',
    origin: null,
  };
}

/** Het MCP-endpoint, uit, zonder acties. */
export function endpointStatus(overrides: Partial<EndpointStatus> = {}): EndpointStatus {

  return {
    canCopy: true,
    enabled: false,
    running: false,
    port: 39218,
    url: 'http://127.0.0.1:39218/mcp',
    problem: '',
    detail: '',
    lastCall: null,
    tools: ['get_state', 'get_status', 'stage_files', 'push'],
    groups: { stage_files: 'stage', commit: 'commit', push: 'sync', fetch: 'sync', create_issue: 'issues' },
    actions: {
      stage: false,
      commit: false,
      branches: false,
      sync: false,
      stash: false,
      history: false,
      undo: false,
      snapshots: false,
      notes: false,
      issues: false,
      rebase: false,
      merge: false,
      operation: false,
      refs: false,
      forge: false,
      bisect: false,
      agents: false,
    },
    repositories: true,
    clients: [],
    ...overrides,
  };
}

/** Wie de kleine dingen doet; elke functie volgt `provider`, tenzij `functions` iets anders zegt. */
export function smallThings(overrides: Partial<SmallThings> = {}): SmallThings {

  const provider = overrides.provider ?? 'claude';

  return {
    provider,
    endpoint: 'http://127.0.0.1:11434',
    model: '',
    remote: false,
    remoteConfirmed: false,
    host: '127.0.0.1:11434',
    hasKey: false,
    functions: [
      { name: 'commit_message', label: 'Commit message', provider },
      { name: 'branch_title', label: 'Branch title', provider },
      { name: 'task_label', label: 'Task label', provider },
    ],
    clouds: [
      { id: 'mistral', name: 'Mistral', host: 'api.mistral.ai', keyUrl: 'https://console.mistral.ai/api-keys', hasKey: false, model: '' },
      { id: 'gemini', name: 'Google Gemini', host: 'generativelanguage.googleapis.com', keyUrl: 'https://aistudio.google.com/apikey', hasKey: false, model: '' },
      { id: 'openai', name: 'OpenAI', host: 'api.openai.com', keyUrl: 'https://platform.openai.com/api-keys', hasKey: false, model: '' },
    ],
    ...overrides,
  };
}

/** De assistent met een sleutel en Opus. */
export function assistantStatus(overrides: Partial<AssistantStatus> = {}): AssistantStatus {

  return {
    hasKey: true,
    model: 'claude-opus-5-5',
    models: [
      { id: 'claude-opus-5-5', name: 'Claude Opus 5.5' },
      { id: 'claude-sonnet-5-5', name: 'Claude Sonnet 5.5' },
    ],
    smallThings: smallThings(),
    actions: {
      stage: true,
      commit: true,
      branches: true,
      sync: true,
      stash: true,
      history: true,
      undo: true,
      snapshots: true,
      notes: true,
      issues: false,
      rebase: true,
      merge: true,
      operation: false,
      refs: false,
      forge: false,
      bisect: false,
      agents: true,
    },
    heavy: { provider: 'claude', model: '' },
    ...overrides,
  };
}

/** Een release-build van 0.1.0 die vanzelf naar updates zoekt. */
export function updateStatus(overrides: Partial<UpdateStatus> = {}): UpdateStatus {

  return { version: '0.1.0', supported: true, automatic: true, ...overrides };
}

/** Dicteren kan, maar de spraakherkenning is nog niet geïnstalleerd. */
export function voiceStatus(overrides: Partial<VoiceStatus> = {}): VoiceStatus {

  // Wie alleen zegt dat het geïnstalleerd is, bedoelt het snelle model.
  const fastInstalled = overrides.fastInstalled ?? overrides.installed ?? false;

  return { supported: true, installed: false, fastInstalled, accurateInstalled: false, installing: false, done: 0, total: 0, ...overrides };
}

/** Release 0.2.0 met een installer. */
export function updateRelease(overrides: Partial<UpdateRelease> = {}): UpdateRelease {

  return {
    version: '0.2.0',
    name: 'Versie 0.2.0',
    notes: '- Sneller openen',
    url: 'https://codeberg.org/iemand/git-client-mx/releases/tag/v0.2.0',
    published: new Date('2026-11-14T10:00:00Z'),
    installer: { name: 'git-client-mx-amd64-installer.exe', size: 30_000_000, url: 'https://codeberg.org/attachments/1' },
    checksums: { name: 'SHA256SUMS', size: 100, url: 'https://codeberg.org/attachments/2' },
    signature: { name: 'SHA256SUMS.sig', size: 100, url: 'https://codeberg.org/attachments/3' },
    ...overrides,
  };
}

/** Een stash op main met een eigen bericht; `overrides` vult de rest in. */
export function stash(overrides: Partial<Stash> = {}): Stash {

  return {
    index: 0,
    hash: 'c'.repeat(40),
    time: new Date('2026-11-14T09:00:00Z'),
    branch: 'main',
    message: 'Werk op main',
    auto: false,
    untracked: false,
    ...overrides,
  };
}

/** De bestanden van een stash: één gewijzigd, één niet gevolgd. */
export const STASH_FILES: StashFile[] = [
  { path: 'a.txt', origPath: '', change: ChangeKind.ChangeModified, untracked: false, lines: null },
  { path: 'nieuw.txt', origPath: '', change: ChangeKind.ChangeUntracked, untracked: true, lines: null },
];

/** Een login bij een host, standaard jan bij github.com. */
export function login(overrides: Partial<Login> = {}): Login {

  return { id: 'git:https://github.com', url: 'https://github.com', host: 'github.com', username: 'jan', oauth: false, updated: new Date(2026, 10, 1), ...overrides };
}

/** De logins met de Git Credential Manager: jan bij github.com en een login via de browser bij codeberg.org. */
export function logins(overrides: Partial<Logins> = {}): Logins {

  return {
    helpers: ['manager'],
    manager: true,
    problem: LoginProblem.LoginProblemNone,
    logins: [login(), login({ id: 'git:https://codeberg.org', url: 'https://codeberg.org', host: 'codeberg.org', username: 'OAUTH_USER', oauth: true })],
    gitVersion: '2.54.0.windows.1',
    outdated: false,
    ...overrides,
  };
}

/** Naam en adres: Jan globaal, niets eigens in de repository. */
export function identityInfo(overrides: Partial<IdentityInfo> = {}): IdentityInfo {

  const global = { name: 'Jan', email: 'jan@example.invalid' };

  return { global, local: { name: '', email: '' }, effective: global, nameScope: 'global', emailScope: 'global', ...overrides };
}

/** Een SSH-sleutel, standaard id_ed25519 zonder passphrase. */
export function sshKey(overrides: Partial<SSHKey> = {}): SSHKey {

  return {
    name: 'id_ed25519',
    type: 'ssh-ed25519',
    bits: 0,
    fingerprint: 'SHA256:abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG',
    comment: 'jan@example.invalid',
    publicKey: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample jan@example.invalid',
    hasPrivate: true,
    encrypted: false,
    default: true,
    hosts: [],
    ...overrides,
  };
}

/** De map met SSH-sleutels, met één sleutel. */
export function sshKeys(keys: SSHKey[] = [sshKey()]): SSHKeys {

  return { dir: 'C:\\Users\\jan\\.ssh', keys };
}

/** Een diff zonder hunks. */
export const EMPTY_DIFF: FileDiff = { oldPath: '', newPath: '', binary: false, tooLarge: false, oldMode: '', newMode: '', hunks: [], submodule: null, lfs: null };

/** Een worktree; standaard de hoofdwerkmap van REPOSITORY, die in de tab open is. */
export function worktree(overrides: Partial<WorktreeInfo> = {}): WorktreeInfo {

  return {
    path: REPOSITORY.root,
    name: REPOSITORY.name,
    branch: 'main',
    head: HEAD.commit,
    detached: false,
    main: true,
    current: true,
    agent: false,
    cli: '',
    agentModel: '',
    safetyNet: '',
    locked: false,
    lockReason: '',
    prunable: false,
    ahead: 0,
    behind: 0,
    changed: 0,
    lastActivity: new Date('2026-11-18T09:00:00Z'),
    subject: 'Laatste commit',
    commitTime: new Date('2026-11-18T09:00:00Z'),
    group: '',
    attempt: 0,
    stat: null,
    conflicts: [],
    overlaps: [],
    editing: [],
    status: null,
    stuck: null,
    boundaries: [],
    parent: '',
    parentName: '',
    parentPending: false,
    contained: false,
    ...overrides,
  };
}

/** Een agent-worktree `.claude/worktrees/<name>` op branch agent/<name>, met een eigen commit. */
export function agentWorktree(name: string, overrides: Partial<WorktreeInfo> = {}): WorktreeInfo {

  return worktree({
    path: `${REPOSITORY.root}\\.claude\\worktrees\\${name}`,
    name,
    branch: `agent/${name}`,
    head: 'c'.repeat(40),
    main: false,
    current: false,
    agent: true,
    ahead: 1,
    subject: `Werk van ${name}`,
    ...overrides,
  });
}

/** De worktrees van REPOSITORY, vergeleken met main; standaard alleen de hoofdwerkmap. */
export function worktreeList(worktrees: WorktreeInfo[] = [worktree()]): WorktreeList {

  return { base: 'main', baseCommit: HEAD.commit, worktrees, groups: [] };
}

/**
 * Een opdracht met `attempts` pogingen (Best-of-N): de groep en zijn worktrees `<name>-1` tot en
 * met `-N`, elk met een eigen commit. `overrides` geldt per poging, op volgorde.
 */
export function attemptGroup(
  name: string,
  attempts: number,
  overrides: Partial<WorktreeInfo>[] = [],
): { group: WorktreeGroup; worktrees: WorktreeInfo[] } {

  const worktrees = Array.from({ length: attempts }, (_, index) => agentWorktree(`${name}-${index + 1}`, {
    group: name,
    attempt: index + 1,
    stat: { files: 1, added: 10, deleted: 2 },
    ...overrides[index],
  }));
  const group: WorktreeGroup = {
    name,
    task: `Do ${name}`,
    created: new Date('2026-11-18T08:00:00Z'),
    attempts,
    paths: worktrees.map((worktree) => worktree.path),
  };

  return { group, worktrees };
}

/** Een preview van wat naar Claude gaat, voor de functies die er één hebben (nice 72). */
function fakePreview(id: string, name: string, label: string): PromptPreview {

  return {
    prompt: { id, function: name, label, model: 'claude-haiku-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Instructions.', parts: [] },
    confirm: false,
  };
}

/** Een schone backport zonder branch of testuitslag, voor de standaardantwoorden van backportRun en backportRunMany. */
function cleanBackport(target: string): Awaited<ReturnType<Backend['backportRun']>> {

  return { status: BackportStatus.BackportClean, target, branch: '', picked: [], skipped: [], failedCommit: '', files: [], worktree: '', tip: '', test: null, testError: '', error: '' };
}

/**
 * Maakt een FakeBackend met standaardantwoorden: git gevonden, de gebruiker annuleert de
 * mapkiezer, en alles verder lukt met een lege werkmap.
 */
export function createFakeBackend(): FakeBackend {

  const outputListeners = new Set<(id: string, data: Uint8Array) => void>();
  // Per event de handlers. De lijst kent het type van de data niet per naam; listen en send houden naam en data bij elkaar.
  const handlers = new Map<BackendEventName, Set<EventHandler<BackendEventName>>>();

  // listen is Backend.on: onthoudt de handler, zodat een test het event kan sturen.
  function listen<E extends BackendEventName>(event: E, handler: (data: BackendEvents[E]) => void): () => void {

    const set = handlers.get(event) ?? new Set<EventHandler<BackendEventName>>();
    const stored = handler as EventHandler<BackendEventName>;

    handlers.set(event, set);
    set.add(stored);

    return () => set.delete(stored);
  }

  // send doet alsof de Go-kant het event stuurt.
  function send<E extends BackendEventName>(event: E, data: BackendEvents[E]): void {

    handlers.get(event)?.forEach((handler) => handler(data));
  }


  return lazyMocks<Mocked, Emitters>({
    mergeQueue: () => vi.fn<Backend['mergeQueue']>(() => Promise.resolve(mergeQueueList())),
    enqueueMerge: () => vi.fn<Backend['enqueueMerge']>().mockResolvedValue(undefined),
    dequeueMerge: () => vi.fn<Backend['dequeueMerge']>().mockResolvedValue(undefined),
    rejectMerge: () => vi.fn<Backend['rejectMerge']>().mockResolvedValue(undefined),
    noteQueueRound: () => vi.fn<Backend['noteQueueRound']>().mockResolvedValue(undefined),
    lessons: () => vi.fn<Backend['lessons']>(() => Promise.resolve(lessonList())),
    removeLesson: () => vi.fn<Backend['removeLesson']>().mockResolvedValue(undefined),
    adoptRule: () => vi.fn<Backend['adoptRule']>().mockResolvedValue(undefined),
    ruleDiff: () => vi.fn<Backend['ruleDiff']>((_root, rule) => Promise.resolve({ file: 'CLAUDE.md', rule, diff: '--- a/CLAUDE.md' })),
    suggestRules: () => vi.fn<Backend['suggestRules']>().mockResolvedValue({ file: 'CLAUDE.md', rule: '', diff: '' }),
    retryMerge: () => vi.fn<Backend['retryMerge']>().mockResolvedValue(undefined),
    landMergeAnyway: () => vi.fn<Backend['landMergeAnyway']>().mockResolvedValue(undefined),
    landMerge: () => vi.fn<Backend['landMerge']>().mockResolvedValue(undefined),
    setMergeMessage: () => vi.fn<Backend['setMergeMessage']>().mockResolvedValue(undefined),
    mergeDossier: () => vi.fn<Backend['mergeDossier']>((_root, path) => Promise.resolve(mergeDossier(path.split('\\').pop() ?? path))),
    handoverNote: () => vi.fn<Backend['handoverNote']>((_root, path) => Promise.resolve(handover(path))),
    handoverSnapshot: () => vi.fn<Backend['handoverSnapshot']>().mockResolvedValue(true),
    suggestMergeMessage: () => vi.fn<Backend['suggestMergeMessage']>().mockResolvedValue("Merge branch 'agent/one': rate limiting for the login\n\nSuggested by Claude."),
    savedDossierScope: () => vi.fn<Backend['savedDossierScope']>().mockResolvedValue(null),
    noteScopeRejection: () => vi.fn<Backend['noteScopeRejection']>().mockResolvedValue(undefined),
    checkDossierScope: () => vi.fn<Backend['checkDossierScope']>().mockResolvedValue({ summary: 'Stays within the request.', belongs: [], outside: [] }),
    testsForFile: () => vi.fn<Backend['testsForFile']>().mockResolvedValue({ tests: [], more: 0, command: '', unrunnable: 0 }),
    relatedTests: () => vi.fn<Backend['relatedTests']>().mockResolvedValue({ tests: [], more: 0, command: '', unrunnable: 0 }),
    runRelatedTests: () => vi.fn<Backend['runRelatedTests']>().mockRejectedValue(new Error('runRelatedTests is not mocked')),
    mutationStatus: () => vi.fn<Backend['mutationStatus']>().mockResolvedValue(null),
    startMutationCheck: () => vi.fn<Backend['startMutationCheck']>().mockResolvedValue(undefined),
    cancelMutationCheck: () => vi.fn<Backend['cancelMutationCheck']>().mockResolvedValue(undefined),
    sendMutations: () => vi.fn<Backend['sendMutations']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    startAdversary: () => vi.fn<Backend['startAdversary']>().mockRejectedValue(new Error('startAdversary is not mocked')),
    adversaryState: () => vi.fn<Backend['adversaryState']>().mockResolvedValue({
      phase: 'idle', started: new Date(0), status: null, result: null, restored: false, head: '', current: false, proposal: '',
    }),
    proposeAdversaryTest: () => vi.fn<Backend['proposeAdversaryTest']>().mockResolvedValue({ branch: 'adversary/one', commit: 'c'.repeat(40) }),
    finishAdversary: () => vi.fn<Backend['finishAdversary']>().mockRejectedValue(new Error('finishAdversary is not mocked')),
    discardAdversary: () => vi.fn<Backend['discardAdversary']>().mockResolvedValue(undefined),
    routines: () => vi.fn<Backend['routines']>().mockResolvedValue({ routines: [], maxOpen: 3, open: 0, removed: [] }),
    runRoutine: () => vi.fn<Backend['runRoutine']>().mockRejectedValue(new Error('runRoutine is not mocked')),
    editRoutine: () => vi.fn<Backend['editRoutine']>().mockResolvedValue(undefined),
    markRoutineDefaultSeen: () => vi.fn<Backend['markRoutineDefaultSeen']>().mockResolvedValue(undefined),
    pauseRoutine: () => vi.fn<Backend['pauseRoutine']>().mockResolvedValue(undefined),
    resumeRoutine: () => vi.fn<Backend['resumeRoutine']>().mockResolvedValue(undefined),
    addRoutine: () => vi.fn<Backend['addRoutine']>().mockResolvedValue('r1'),
    removeRoutine: () => vi.fn<Backend['removeRoutine']>().mockResolvedValue(undefined),
    restoreRoutine: () => vi.fn<Backend['restoreRoutine']>().mockResolvedValue(undefined),
    setRoutineSchedule: () => vi.fn<Backend['setRoutineSchedule']>().mockResolvedValue(undefined),
    setRoutineLimit: () => vi.fn<Backend['setRoutineLimit']>().mockResolvedValue(undefined),
    taskQueue: () => vi.fn<Backend['taskQueue']>().mockResolvedValue([]),
    addTask: () => vi.fn<Backend['addTask']>().mockRejectedValue(new Error('addTask is not mocked')),
    editTask: () => vi.fn<Backend['editTask']>().mockResolvedValue(undefined),
    removeTask: () => vi.fn<Backend['removeTask']>().mockResolvedValue(undefined),
    moveTask: () => vi.fn<Backend['moveTask']>().mockResolvedValue(undefined),
    startQueuedTask: () => vi.fn<Backend['startQueuedTask']>().mockRejectedValue(new Error('startQueuedTask is not mocked')),
    rewindSnapshot: () => vi.fn<Backend['rewindSnapshot']>().mockResolvedValue([]),
    backToGreen: () => vi.fn<Backend['backToGreen']>().mockResolvedValue([]),
    agentRounds: () => vi.fn<Backend['agentRounds']>().mockResolvedValue([]),
    roundShot: () => vi.fn<Backend['roundShot']>().mockResolvedValue(''),
    roundTestsOn: () => vi.fn<Backend['roundTestsOn']>().mockResolvedValue(false),
    roundTestCommand: () => vi.fn<Backend['roundTestCommand']>().mockResolvedValue({ command: '', wsl: false, distro: '', queueCommand: '', queueWSL: false, wslSupported: false }),
    setRoundTestCommand: () => vi.fn<Backend['setRoundTestCommand']>().mockResolvedValue(undefined),
    setRoundTests: () => vi.fn<Backend['setRoundTests']>().mockResolvedValue(undefined),
    testRound: () => vi.fn<Backend['testRound']>().mockResolvedValue(undefined),
    sendRoundFailure: () => vi.fn<Backend['sendRoundFailure']>().mockResolvedValue({ prompt: '', terminal: '', sent: false }),
    sendCiFailure: () => vi.fn<Backend['sendCiFailure']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    commitCiFailure: () => vi.fn<Backend['commitCiFailure']>().mockRejectedValue(new Error('commitCiFailure is not mocked')),
    sendQueueFeedback: () => vi.fn<Backend['sendQueueFeedback']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    answerAgent: () => vi.fn<Backend['answerAgent']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    setTestCommand: () => vi.fn<Backend['setTestCommand']>().mockResolvedValue(undefined),
    setAutoFeedback: () => vi.fn<Backend['setAutoFeedback']>().mockResolvedValue(undefined),
    setSkipRetest: () => vi.fn<Backend['setSkipRetest']>().mockResolvedValue(undefined),
    scheduleLimits: () => vi.fn<Backend['scheduleLimits']>().mockResolvedValue({ maxAgents: 2, dailyCap: 12, window: { start: 23, end: 6 }, nightStarts: 2, publishByItself: false }),
    setScheduleLimits: () => vi.fn<Backend['setScheduleLimits']>().mockResolvedValue(undefined),
    scheduleOverview: () => vi.fn<Backend['scheduleOverview']>().mockResolvedValue(scheduleOverview()),
    setTestRoundMode: () => vi.fn<Backend['setTestRoundMode']>().mockResolvedValue(undefined),
    setNightOnly: () => vi.fn<Backend['setNightOnly']>().mockResolvedValue(undefined),
    testNow: () => vi.fn<Backend['testNow']>().mockResolvedValue(undefined),
    setSpeculativeDepth: () => vi.fn<Backend['setSpeculativeDepth']>().mockResolvedValue(undefined),
    setSecretSmell: () => vi.fn<Backend['setSecretSmell']>().mockResolvedValue(undefined),
    packageCheckPlan: () => vi.fn<Backend['packageCheckPlan']>().mockResolvedValue({ merge: '', names: [], omitted: 0 }),
    packageFacts: () => vi.fn<Backend['packageFacts']>(),
    vulnerabilityCheck: () => vi.fn<Backend['vulnerabilityCheck']>(),
    downloadVulnerabilityDatabase: () => vi.fn<Backend['downloadVulnerabilityDatabase']>().mockResolvedValue(undefined),
    deleteVulnerabilityDatabases: () => vi.fn<Backend['deleteVulnerabilityDatabases']>().mockResolvedValue(undefined),
    setQuickRound: () => vi.fn<Backend['setQuickRound']>().mockResolvedValue(undefined),
    coverageReports: () => vi.fn<Backend['coverageReports']>().mockResolvedValue([]),
    setCoverageReports: () => vi.fn<Backend['setCoverageReports']>().mockResolvedValue(undefined),
    sendCoverage: () => vi.fn<Backend['sendCoverage']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    setTestEnvironment: () => vi.fn<Backend['setTestEnvironment']>().mockResolvedValue(undefined),
    wslDistributions: () => vi.fn<Backend['wslDistributions']>().mockResolvedValue([]),
    suggestTestCommand: () => vi.fn<Backend['suggestTestCommand']>().mockResolvedValue({ command: '', from: [] }),
    agentBoundaries: () => vi.fn<Backend['agentBoundaries']>().mockResolvedValue([]),
    saveAgentBoundaries: () => vi.fn<Backend['saveAgentBoundaries']>((_root, boundaries) => Promise.resolve(boundaries)),
    semanticConflicts: () => vi.fn<Backend['semanticConflicts']>().mockResolvedValue({ command: '', withTests: false, warnings: [], checking: false, pairs: 0, skipped: 0 }),
    sendSemanticFeedback: () => vi.fn<Backend['sendSemanticFeedback']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    stopSemanticCheck: () => vi.fn<Backend['stopSemanticCheck']>().mockResolvedValue(undefined),
    setBuildCommand: () => vi.fn<Backend['setBuildCommand']>().mockResolvedValue(undefined),
    suggestBuildCommand: () => vi.fn<Backend['suggestBuildCommand']>().mockResolvedValue(''),
    setBuildWithTests: () => vi.fn<Backend['setBuildWithTests']>().mockResolvedValue(undefined),
    worktrees: () => vi.fn<Backend['worktrees']>(() => Promise.resolve(worktreeList())),
    worktreeFiles: () => vi.fn<Backend['worktreeFiles']>().mockResolvedValue([]),
    worktreeDiff: () => vi.fn<Backend['worktreeDiff']>().mockResolvedValue(EMPTY_DIFF),
    worktreeUncommitted: () => vi.fn<Backend['worktreeUncommitted']>().mockResolvedValue([]),
    worktreeUncommittedDiff: () => vi.fn<Backend['worktreeUncommittedDiff']>().mockResolvedValue(EMPTY_DIFF),
    createWorktree: () => vi.fn<Backend['createWorktree']>((_root, name) => Promise.resolve(`${REPOSITORY.root}\\.claude\\worktrees\\${name}`)),
    removeWorktree: () => vi.fn<Backend['removeWorktree']>().mockResolvedValue(undefined),
    pruneWorktrees: () => vi.fn<Backend['pruneWorktrees']>().mockResolvedValue(undefined),
    moveWorktree: () => vi.fn<Backend['moveWorktree']>().mockResolvedValue(undefined),
    repairWorktrees: () => vi.fn<Backend['repairWorktrees']>().mockResolvedValue(undefined),
    startAgent: () => vi.fn<Backend['startAgent']>().mockResolvedValue(undefined),
    dismissStuck: () => vi.fn<Backend['dismissStuck']>().mockResolvedValue(undefined),
    openInClaudeDesktop: () => vi.fn<Backend['openInClaudeDesktop']>().mockResolvedValue(undefined),
    startAgentInApp: () => vi.fn<Backend['startAgentInApp']>((_root, path) => Promise.resolve(terminal({ path, title: path.split('\\').pop() ?? path }))),
    startShellInApp: () => vi.fn<Backend['startShellInApp']>((root) => Promise.resolve(terminal({ path: root, title: 'Terminal', shell: true }))),
    createAgents: () => vi.fn<Backend['createAgents']>((_root, request) => Promise.resolve(request.attempts === 1
      ? [`${REPOSITORY.root}\\.claude\\worktrees\\${request.name}`]
      : Array.from({ length: request.attempts }, (_, index) => `${REPOSITORY.root}\\.claude\\worktrees\\${request.name}-${index + 1}`))),
    startTask: () => vi.fn<Backend['startTask']>().mockResolvedValue(undefined),
    agentClis: () => vi.fn<Backend['agentClis']>().mockResolvedValue([
      { id: 'claude', name: 'Claude Code', models: ['fable', 'opus', 'sonnet', 'haiku'], installed: true },
      { id: 'vibe', name: 'Mistral Vibe', models: ['mistral-medium', 'mistral-large-4'], installed: true },
      { id: 'gemini', name: 'Gemini CLI', models: ['auto', 'pro', 'flash'], installed: false },
    ]),
    // Een eigen id per worktree: met meer pogingen start de app meer terminals tegelijk.
    startTaskInApp: () => vi.fn<Backend['startTaskInApp']>((_root, path) => {
      const title = path.split('\\').pop() ?? path;

      return Promise.resolve(terminal({ id: `terminal-${title}`, path, title }));
    }),
    pickAttempt: () => vi.fn<Backend['pickAttempt']>().mockResolvedValue([]),
    terminals: () => vi.fn<Backend['terminals']>().mockResolvedValue([]),
    sendChecks: () => vi.fn<Backend['sendChecks']>().mockResolvedValue({ prompt: '', terminal: '', sent: false }),
    safetyNet: () => vi.fn<Backend['safetyNet']>().mockResolvedValue({ needed: false, ecosystems: [], task: '' }),
    allowAppCode: () => vi.fn<Backend['allowAppCode']>().mockResolvedValue(undefined),
    safetyNetCommand: () => vi.fn<Backend['safetyNetCommand']>().mockResolvedValue({ command: '', from: [], reports: [] }),
    appErrors: () => vi.fn<Backend['appErrors']>().mockResolvedValue({
      terminal: '', command: '', running: false, errors: [], watching: false, canWatch: false, watchProblem: '',
    }),
    clearAppErrors: () => vi.fn<Backend['clearAppErrors']>().mockResolvedValue(undefined),
    watchAppPage: () => vi.fn<Backend['watchAppPage']>().mockResolvedValue(undefined),
    sendAppErrors: () => vi.fn<Backend['sendAppErrors']>().mockResolvedValue({ prompt: '', terminal: '', sent: false }),
    pointedElements: () => vi.fn<Backend['pointedElements']>().mockResolvedValue({ can: false, why: '', pointing: false, problem: '', elements: [] }),
    pointAt: () => vi.fn<Backend['pointAt']>().mockResolvedValue(undefined),
    stopPointing: () => vi.fn<Backend['stopPointing']>().mockResolvedValue(undefined),
    forgetPointed: () => vi.fn<Backend['forgetPointed']>().mockResolvedValue(undefined),
    sendPointed: () => vi.fn<Backend['sendPointed']>().mockResolvedValue({ prompt: '', terminal: '', sent: false }),
    worktreeSetup: () => vi.fn<Backend['worktreeSetup']>().mockResolvedValue({ files: [], command: '', run: '', url: '' }),
    worktreeScreenshots: () => vi.fn<Backend['worktreeScreenshots']>(),
    worktreeSetupFile: () => vi.fn<Backend['worktreeSetupFile']>().mockResolvedValue(''),
    setWorktreeSetup: () => vi.fn<Backend['setWorktreeSetup']>().mockResolvedValue(undefined),
    prepareWorktree: () => vi.fn<Backend['prepareWorktree']>((_root, path) => Promise.resolve(terminal({ path, command: 'npm ci' }))),
    waitForSetup: () => vi.fn<Backend['waitForSetup']>().mockResolvedValue(undefined),
    tryWorktree: () => vi.fn<Backend['tryWorktree']>((_root, path) => Promise.resolve(terminal({ path, command: 'npm start' }))),
    terminalBacklog: () => vi.fn<Backend['terminalBacklog']>().mockResolvedValue(new Uint8Array()),
    writeTerminal: () => vi.fn<Backend['writeTerminal']>().mockResolvedValue(undefined),
    resizeTerminal: () => vi.fn<Backend['resizeTerminal']>().mockResolvedValue(undefined),
    closeTerminal: () => vi.fn<Backend['closeTerminal']>().mockResolvedValue(undefined),
    agentCleanup: () => vi.fn<Backend['agentCleanup']>().mockResolvedValue(agentCleanup({ name: '' })),
    cleanUpAgent: () => vi.fn<Backend['cleanUpAgent']>().mockResolvedValue(undefined),
    on: () => vi.fn<Backend['on']>(listen),
    onTerminalOutput: () => vi.fn<Backend['onTerminalOutput']>((handler) => {
      outputListeners.add(handler);

      return () => outputListeners.delete(handler);
    }),
    branches: () => vi.fn<Backend['branches']>(() => Promise.resolve(branchList())),
    switchBranch: () => vi.fn<Backend['switchBranch']>().mockResolvedValue(undefined),
    checkoutRemote: () => vi.fn<Backend['checkoutRemote']>((_root, remote) => Promise.resolve(remote.split('/').slice(1).join('/'))),
    createBranch: () => vi.fn<Backend['createBranch']>().mockResolvedValue(undefined),
    renameBranch: () => vi.fn<Backend['renameBranch']>().mockResolvedValue(undefined),
    checkoutCommit: () => vi.fn<Backend['checkoutCommit']>().mockResolvedValue(undefined),
    reset: () => vi.fn<Backend['reset']>().mockResolvedValue(undefined),
    createTag: () => vi.fn<Backend['createTag']>().mockResolvedValue(undefined),
    signTag: () => vi.fn<Backend['signTag']>().mockResolvedValue(undefined),
    deleteTag: () => vi.fn<Backend['deleteTag']>().mockResolvedValue(undefined),
    pushTag: () => vi.fn<Backend['pushTag']>().mockResolvedValue(undefined),
    remoteTag: () => vi.fn<Backend['remoteTag']>().mockResolvedValue({ object: 'c'.repeat(40), commit: 'c'.repeat(40), same: true }),
    deleteRemoteTag: () => vi.fn<Backend['deleteRemoteTag']>().mockResolvedValue(undefined),
    tagDetails: () => vi.fn<Backend['tagDetails']>((_root, name) =>
      Promise.resolve({
        name,
        commit: 'b'.repeat(40),
        subject: 'Release',
        annotated: false,
        signed: '',
        message: '',
        taggerName: '',
        taggerEmail: '',
        taggerTime: new Date(0),
      }),
    ),
    cherryPick: () => vi.fn<Backend['cherryPick']>().mockResolvedValue(undefined),
    revert: () => vi.fn<Backend['revert']>().mockResolvedValue(undefined),
    mergeParents: () =>
      vi.fn<Backend['mergeParents']>().mockResolvedValue([
        { number: 1, hash: 'a'.repeat(40), subject: 'Op main' },
        { number: 2, hash: 'b'.repeat(40), subject: 'Op feature' },
      ]),
    cherryPickMerge: () => vi.fn<Backend['cherryPickMerge']>().mockResolvedValue(undefined),
    revertMerge: () => vi.fn<Backend['revertMerge']>().mockResolvedValue(undefined),
    failedPick: () => vi.fn<Backend['failedPick']>().mockResolvedValue(failedPick()),
    discardFailedPick: () => vi.fn<Backend['discardFailedPick']>().mockResolvedValue(undefined),
    retryFailedPick: () => vi.fn<Backend['retryFailedPick']>().mockResolvedValue(undefined),
    deleteBranch: () => vi.fn<Backend['deleteBranch']>().mockResolvedValue(undefined),
    deleteRemoteBranch: () => vi.fn<Backend['deleteRemoteBranch']>().mockResolvedValue(undefined),
    cleanupPlan: () => vi.fn<Backend['cleanupPlan']>().mockResolvedValue({ base: 'main', branches: [], inWorktrees: 0 }),
    deleteBranches: () => vi.fn<Backend['deleteBranches']>().mockResolvedValue({ deleted: [], failed: [] }),
    fetch: () => vi.fn<Backend['fetch']>(() => operation(undefined)),
    fetchRemote: () => vi.fn<Backend['fetchRemote']>(() => operation(undefined)),
    fetchInBackground: () => vi.fn<Backend['fetchInBackground']>().mockResolvedValue({ fetched: true, offline: [], untrusted: false }),
    pull: () => vi.fn<Backend['pull']>(() => operation(PullOutcome.PullFastForward)),
    push: () => vi.fn<Backend['push']>(() => operation(undefined)),
    outgoing: () => vi.fn<Backend['outgoing']>().mockResolvedValue({
      branch: 'main',
      upstream: 'origin/main',
      remote: 'origin',
      base: '',
      behind: 0,
      commits: [],
      truncated: false,
      files: [],
      added: 0,
      deleted: 0,
      secrets: [],
      secretsPartial: false,
    }),
    pushUpTo: () => vi.fn<Backend['pushUpTo']>(() => operation(undefined)),
    forcePushPlan: () => vi.fn<Backend['forcePushPlan']>(() => operation({
      branch: 'main',
      upstream: 'origin/main',
      head: 'a'.repeat(40),
      expect: 'b'.repeat(40),
      ahead: 0,
      dropped: [],
      truncated: false,
      defaultBranch: false,
    })),
    forcePush: () => vi.fn<Backend['forcePush']>(() => operation(undefined)),
    pushTo: () => vi.fn<Backend['pushTo']>(() => operation(undefined)),
    answerAskpass: () => vi.fn<Backend['answerAskpass']>().mockResolvedValue(undefined),
    logins: () => vi.fn<Backend['logins']>(() => Promise.resolve(logins())),
    saveLogin: () => vi.fn<Backend['saveLogin']>().mockResolvedValue(undefined),
    signIn: () => vi.fn<Backend['signIn']>(() => operation('jan')),
    removeLogin: () => vi.fn<Backend['removeLogin']>().mockResolvedValue(undefined),
    forgetLogin: () => vi.fn<Backend['forgetLogin']>().mockResolvedValue(undefined),
    identity: () => vi.fn<Backend['identity']>(() => Promise.resolve(identityInfo())),
    setIdentity: () => vi.fn<Backend['setIdentity']>(() => Promise.resolve(identityInfo())),
    sshKeys: () => vi.fn<Backend['sshKeys']>(() => Promise.resolve(sshKeys())),
    generateSshKey: () => vi.fn<Backend['generateSshKey']>((name, comment) => Promise.resolve(sshKey({ name, comment, default: false }))),
    removeSshKey: () => vi.fn<Backend['removeSshKey']>().mockResolvedValue(undefined),
    watchActivity: () => vi.fn<Backend['watchActivity']>().mockResolvedValue(undefined),
    unwatchActivity: () => vi.fn<Backend['unwatchActivity']>().mockResolvedValue(undefined),
    boostActivity: () => vi.fn<Backend['boostActivity']>().mockResolvedValue(undefined),
    acrossMembers: () => vi.fn<Backend['acrossMembers']>().mockResolvedValue([]),
    acrossRepository: () => vi.fn<Backend['acrossRepository']>((_group, path) => Promise.resolve(acrossRepository(path))),
    acrossLocal: () => vi.fn<Backend['acrossLocal']>((_group, path) => Promise.resolve(acrossRepository(path))),
    acrossRemotes: () => vi.fn<Backend['acrossRemotes']>().mockResolvedValue([]),
    acrossSetRemoteUrl: () => vi.fn<Backend['acrossSetRemoteUrl']>().mockResolvedValue(undefined),
    acrossFetchRemote: () => vi.fn<Backend['acrossFetchRemote']>().mockResolvedValue(undefined),
    acrossSetDefaultRemote: () => vi.fn<Backend['acrossSetDefaultRemote']>().mockResolvedValue(undefined),
    acrossMoveRemote: () => vi.fn<Backend['acrossMoveRemote']>().mockResolvedValue(MOVED),
    groups: () => vi.fn<Backend['groups']>().mockResolvedValue([]),
    createGroup: () => vi.fn<Backend['createGroup']>().mockResolvedValue(undefined),
    renameGroup: () => vi.fn<Backend['renameGroup']>().mockResolvedValue(undefined),
    deleteGroup: () => vi.fn<Backend['deleteGroup']>().mockResolvedValue(undefined),
    addGroupFolder: () => vi.fn<Backend['addGroupFolder']>().mockResolvedValue(undefined),
    removeGroupFolder: () => vi.fn<Backend['removeGroupFolder']>().mockResolvedValue(undefined),
    fetchGroup: () => vi.fn<Backend['fetchGroup']>((name) => operation({ group: name, results: [], fetched: 0, failed: 0, skipped: 0 })),
    mcpStatus: () => vi.fn<Backend['mcpStatus']>(() => Promise.resolve(endpointStatus())),
    saveMcp: () => vi.fn<Backend['saveMcp']>((enabled, port) => Promise.resolve(endpointStatus({ enabled, running: enabled, port, url: `http://127.0.0.1:${port}/mcp` }))),
    saveMcpActions: () => vi.fn<Backend['saveMcpActions']>((actions) => Promise.resolve(endpointStatus({ actions }))),
    saveMcpRepositories: () => vi.fn<Backend['saveMcpRepositories']>((repositories) => Promise.resolve(endpointStatus({ repositories }))),
    setMcpApproval: () => vi.fn<Backend['setMcpApproval']>((client, approval) => Promise.resolve(endpointStatus({
      clients: [{ name: client, seen: true, canAsk: true, approval, ownToken: approval === 'trust', usesOwnToken: false }],
    }))),
    renewMcpToken: () => vi.fn<Backend['renewMcpToken']>(() => Promise.resolve(endpointStatus())),
    copyMcpConfig: () => vi.fn<Backend['copyMcpConfig']>().mockResolvedValue(undefined),
    mcpAuditLog: () => vi.fn<Backend['mcpAuditLog']>().mockResolvedValue([]),
    answerMcp: () => vi.fn<Backend['answerMcp']>().mockResolvedValue(undefined),
    reportGuiState: () => vi.fn<Backend['reportGuiState']>().mockResolvedValue(undefined),
    assistantStatus: () => vi.fn<Backend['assistantStatus']>(() => Promise.resolve(assistantStatus())),
    saveAssistantKey: () => vi.fn<Backend['saveAssistantKey']>(() => Promise.resolve(assistantStatus())),
    removeAssistantKey: () => vi.fn<Backend['removeAssistantKey']>(() => Promise.resolve(assistantStatus({ hasKey: false }))),
    saveAssistantModel: () => vi.fn<Backend['saveAssistantModel']>((model) => Promise.resolve(assistantStatus({ model }))),
    saveAssistantActions: () => vi.fn<Backend['saveAssistantActions']>((actions) => Promise.resolve(assistantStatus({ actions }))),
    savedConversations: () => vi.fn<Backend['savedConversations']>().mockResolvedValue([]),
    savedConversation: () => vi.fn<Backend['savedConversation']>().mockResolvedValue({ id: 'g1', repository: '/repo', title: '', created: new Date(0), updated: new Date(0), entries: [] }),
    deleteSavedConversation: () => vi.fn<Backend['deleteSavedConversation']>().mockResolvedValue(undefined),
    deleteSavedConversations: () => vi.fn<Backend['deleteSavedConversations']>().mockResolvedValue(undefined),
    transcriptStatus: () => vi.fn<Backend['transcriptStatus']>().mockResolvedValue({ enabled: false, count: 0 }),
    setTranscriptCopying: () => vi.fn<Backend['setTranscriptCopying']>((enabled) => Promise.resolve({ enabled, count: 0 })),
    transcriptExcerpt: () => vi.fn<Backend['transcriptExcerpt']>().mockResolvedValue(null),
    deleteTranscriptExcerpt: () => vi.fn<Backend['deleteTranscriptExcerpt']>().mockResolvedValue(undefined),
    deleteTranscriptExcerpts: () => vi.fn<Backend['deleteTranscriptExcerpts']>().mockResolvedValue({ enabled: false, count: 0 }),
    startAssistant: () => vi.fn<Backend['startAssistant']>().mockResolvedValue('gesprek-1'),
    askAssistant: () => vi.fn<Backend['askAssistant']>().mockResolvedValue(undefined),
    decideAssistant: () => vi.fn<Backend['decideAssistant']>().mockResolvedValue(undefined),
    stopAssistant: () => vi.fn<Backend['stopAssistant']>().mockResolvedValue(undefined),
    closeAssistant: () => vi.fn<Backend['closeAssistant']>().mockResolvedValue(undefined),
    suggestResolution: () => vi.fn<Backend['suggestResolution']>().mockResolvedValue([]),
    reviewStaged: () => vi.fn<Backend['reviewStaged']>().mockResolvedValue({ summary: '', findings: [], smells: [] }),
    saveSmallThings: () => vi.fn<Backend['saveSmallThings']>((provider, endpoint, model, confirmRemote) =>
      Promise.resolve(
        assistantStatus({ smallThings: smallThings({ provider, endpoint, model, remoteConfirmed: confirmRemote, host: endpoint.replace(/^https?:\/\//, '') }) }),
      ),
    ),
    saveSmallFunction: () => vi.fn<Backend['saveSmallFunction']>((name, provider) => {
      const base = smallThings();

      return Promise.resolve(
        assistantStatus({
          smallThings: { ...base, functions: base.functions.map((f) => (f.name === name ? { ...f, provider: provider || base.provider } : f)) },
        }),
      );
    }),
    saveLocalKey: () => vi.fn<Backend['saveLocalKey']>((key) => Promise.resolve(assistantStatus({ smallThings: smallThings({ hasKey: key !== '' }) }))),
    saveCloudKey: () => vi.fn<Backend['saveCloudKey']>((provider, key) => {
      const base = smallThings();

      return Promise.resolve(
        assistantStatus({ smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === provider ? { ...c, hasKey: key !== '' } : c)) } }),
      );
    }),
    saveHeavy: () => vi.fn<Backend['saveHeavy']>((provider, model) => Promise.resolve(assistantStatus({ heavy: { provider, model } }))),
    cloudModels: () => vi.fn<Backend['cloudModels']>().mockResolvedValue(['mistral-large-latest', 'mistral-small-latest']),
    saveCloudModel: () => vi.fn<Backend['saveCloudModel']>((provider, model) => {
      const base = smallThings();

      return Promise.resolve(
        assistantStatus({ smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === provider ? { ...c, hasKey: true, model } : c)) } }),
      );
    }),
    resolveApproval: () => vi.fn<Backend['resolveApproval']>().mockResolvedValue(undefined),
    suggestBranchTitle: () => vi.fn<Backend['suggestBranchTitle']>().mockResolvedValue({ title: 'Fix the retry logic', slug: 'fix-the-retry-logic', provider: 'claude', model: 'claude-haiku-5-5' }),
    previewBranchTitle: () => vi.fn<Backend['previewBranchTitle']>().mockResolvedValue(fakePreview('p6', 'branch_title', 'branch title')),
    sendBranchTitle: () => vi.fn<Backend['sendBranchTitle']>().mockResolvedValue({ title: 'Fix the retry logic', slug: 'fix-the-retry-logic', provider: 'claude', model: 'claude-haiku-5-5' }),
    suggestTaskLabel: () => vi.fn<Backend['suggestTaskLabel']>().mockResolvedValue({ label: 'Remember the session', provider: 'claude', model: 'claude-haiku-5-5' }),
    previewTaskLabel: () => vi.fn<Backend['previewTaskLabel']>().mockResolvedValue(fakePreview('p7', 'task_label', 'task label')),
    sendTaskLabel: () => vi.fn<Backend['sendTaskLabel']>().mockResolvedValue({ label: 'Remember the session', provider: 'claude', model: 'claude-haiku-5-5' }),
    suggestCommitMessage: () => vi.fn<Backend['suggestCommitMessage']>().mockResolvedValue({ summary: 'Voorstel', description: '', provider: 'claude', model: 'claude-haiku-5-5' }),
    previewCommitMessage: () => vi.fn<Backend['previewCommitMessage']>().mockResolvedValue({
      prompt: {
        id: 'p1', function: 'commit_message', label: 'commit message', model: 'claude-haiku-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false,
        system: 'Write a message.', parts: [],
      },
      confirm: false,
    }),
    sendCommitMessage: () => vi.fn<Backend['sendCommitMessage']>().mockResolvedValue({ summary: 'Voorstel', description: '', provider: 'claude', model: 'claude-haiku-5-5' }),
    previewFileReasons: () => vi.fn<Backend['previewFileReasons']>().mockResolvedValue({
      prompt: {
        id: 'p2', function: 'file_reasons', label: 'why each file is in the diff', model: 'claude-haiku-5-5',
        provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Say why.', parts: [],
      },
      confirm: false,
    }),
    sendFileReasons: () => vi.fn<Backend['sendFileReasons']>().mockResolvedValue({ reasons: [] }),
    previewReview: () => vi.fn<Backend['previewReview']>().mockResolvedValue(fakePreview('p3', 'review', 'review of the staged changes')),
    sendReview: () => vi.fn<Backend['sendReview']>().mockResolvedValue({ summary: '', findings: [], smells: [] }),
    previewResolution: () => vi.fn<Backend['previewResolution']>().mockResolvedValue(fakePreview('p4', 'resolve', 'conflict resolution')),
    sendResolution: () => vi.fn<Backend['sendResolution']>().mockResolvedValue([]),
    previewRules: () => vi.fn<Backend['previewRules']>().mockResolvedValue(fakePreview('p5', 'rules', 'rules for CLAUDE.md')),
    sendRules: () => vi.fn<Backend['sendRules']>().mockResolvedValue({ file: 'CLAUDE.md', rule: '', diff: '' }),
    discardPreview: () => vi.fn<Backend['discardPreview']>().mockResolvedValue(undefined),
    confirmBeforeSending: () => vi.fn<Backend['confirmBeforeSending']>().mockResolvedValue(false),
    setConfirmBeforeSending: () => vi.fn<Backend['setConfirmBeforeSending']>().mockResolvedValue(undefined),
    restore: () => vi.fn<Backend['restore']>().mockResolvedValue(undefined),
    gitInfo: () => vi.fn<Backend['gitInfo']>().mockResolvedValue(GIT_INFO),
    notices: () => vi.fn<Backend['notices']>().mockResolvedValue([]),
    setNotice: () => vi.fn<Backend['setNotice']>().mockResolvedValue(undefined),
    takeLaunchPath: () => vi.fn<Backend['takeLaunchPath']>().mockResolvedValue(''),
    takeSettingsWarning: () => vi.fn<Backend['takeSettingsWarning']>().mockResolvedValue(''),
    ignorePattern: () => vi.fn<Backend['ignorePattern']>((path, scope) => Promise.resolve(`${scope}:${path}`)),
    ignoreFile: () => vi.fn<Backend['ignoreFile']>((_root, _path, scope) => Promise.resolve({ pattern: `${scope}`, added: true, tracked: [] })),
    stopTracking: () => vi.fn<Backend['stopTracking']>().mockResolvedValue(undefined),
    skipWorktree: () => vi.fn<Backend['skipWorktree']>().mockResolvedValue(undefined),
    trackAgain: () => vi.fn<Backend['trackAgain']>().mockResolvedValue(undefined),
    skippedFiles: () => vi.fn<Backend['skippedFiles']>().mockResolvedValue([]),
    replacements: () => vi.fn<Backend['replacements']>().mockResolvedValue([]),
    replaceCommit: () => vi.fn<Backend['replaceCommit']>().mockResolvedValue(undefined),
    removeReplacement: () => vi.fn<Backend['removeReplacement']>().mockResolvedValue(undefined),
    whyIgnored: () => vi.fn<Backend['whyIgnored']>().mockResolvedValue({ ignored: false, source: '', line: 0, pattern: '', tracked: false }),
    commitSkippingHooks: () => vi.fn<Backend['commitSkippingHooks']>().mockResolvedValue(HEAD),
    getPatch: () => vi.fn<Backend['getPatch']>().mockResolvedValue({ text: 'diff --git a/a b/a\n', lossy: false, name: 'x.patch', empty: false }),
    saveArchive: () => vi.fn<Backend['saveArchive']>().mockResolvedValue(undefined),
    saveBundle: () => vi.fn<Backend['saveBundle']>().mockResolvedValue(undefined),
    savePatch: () => vi.fn<Backend['savePatch']>().mockResolvedValue(undefined),
    chooseOpenFile: () => vi.fn<Backend['chooseOpenFile']>().mockResolvedValue(null),
    previewPatch: () => vi.fn<Backend['previewPatch']>().mockResolvedValue({
      files: [{ path: 'a.txt', oldPath: '', added: 2, deleted: 1, binary: false }],
      added: 2,
      deleted: 1,
      mailbox: false,
      subject: '',
      author: '',
      applies: true,
      canThreeWay: false,
      problem: '',
    }),
    applyPatch: () => vi.fn<Backend['applyPatch']>().mockResolvedValue({ files: [], committed: false, conflicts: [] }),
    listConfig: () => vi.fn<Backend['listConfig']>().mockResolvedValue({ lines: [] }),
    chooseSaveFile: () => vi.fn<Backend['chooseSaveFile']>().mockResolvedValue(null),
    rememberResolutions: () => vi.fn<Backend['rememberResolutions']>().mockResolvedValue(false),
    setRememberResolutions: () => vi.fn<Backend['setRememberResolutions']>().mockResolvedValue(undefined),
    forgetResolution: () => vi.fn<Backend['forgetResolution']>().mockResolvedValue(undefined),
    browseTree: () => vi.fn<Backend['browseTree']>().mockResolvedValue({ hash: '', dir: '', entries: [] }),
    openInEditor: () => vi.fn<Backend['openInEditor']>().mockResolvedValue(undefined),
    openWorkingFile: () => vi.fn<Backend['openWorkingFile']>().mockResolvedValue(undefined),
    deleteWorkingPath: () => vi.fn<Backend['deleteWorkingPath']>().mockResolvedValue(undefined),
    createFile: () => vi.fn<Backend['createFile']>().mockResolvedValue(undefined),
    showInExplorer: () => vi.fn<Backend['showInExplorer']>().mockResolvedValue(undefined),
    openTerminalWindow: () => vi.fn<Backend['openTerminalWindow']>().mockResolvedValue(undefined),
    openTerminalInApp: () => vi.fn<Backend['openTerminalInApp']>((root) => Promise.resolve(terminal({ path: root, title: 'Terminal', shell: true }))),
    openDiffTool: () => vi.fn<Backend['openDiffTool']>().mockResolvedValue(undefined),
    openMergeTool: () => vi.fn<Backend['openMergeTool']>().mockResolvedValue({ changed: false, text: '', markersLeft: false }),
    browseInfo: () => vi.fn<Backend['browseInfo']>().mockResolvedValue({
      latest: true,
      branch: 'main',
      behind: 0,
      commit: { hash: '', subject: '', when: new Date('2026-11-20T10:00:00Z') },
      commits: [],
      total: 0,
      since: 0,
      added: 0,
      deleted: 0,
    }),
    restoreFile: () => vi.fn<Backend['restoreFile']>().mockResolvedValue(undefined),
    saveFileCopy: () => vi.fn<Backend['saveFileCopy']>().mockResolvedValue(undefined),
    browseFile: () => vi.fn<Backend['browseFile']>().mockResolvedValue({ hash: '', path: '', size: 0, text: '', binary: false, tooLarge: false }),
    workingFile: () => vi.fn<Backend['workingFile']>().mockResolvedValue({ path: '', text: '', version: '', binary: false, tooLarge: false }),
    browseImage: () => vi.fn<Backend['browseImage']>().mockResolvedValue({ dataUrl: '', mime: 'image/png', size: 0, tooLarge: false, lfsMissing: false }),
    workingImage: () => vi.fn<Backend['workingImage']>().mockResolvedValue({ dataUrl: '', mime: 'image/png', size: 0, tooLarge: false, lfsMissing: false }),
    saveFile: () => vi.fn<Backend['saveFile']>().mockResolvedValue({ path: '', text: '', version: '', binary: false, tooLarge: false }),
    searchFiles: () => vi.fn<Backend['searchFiles']>(() => operation({ matches: [], files: [], searched: 1, skipped: [], truncated: false })),
    searchContext: () => vi.fn<Backend['searchContext']>().mockResolvedValue({ lines: [], last: null, uncommitted: false }),
    commandLog: () => vi.fn<Backend['commandLog']>().mockResolvedValue([]),
    clearCommandLog: () => vi.fn<Backend['clearCommandLog']>().mockResolvedValue(undefined),
    configRisks: () => vi.fn<Backend['configRisks']>().mockResolvedValue([]),
    trustConfig: () => vi.fn<Backend['trustConfig']>().mockResolvedValue(undefined),
    openRepository: () => vi.fn<Backend['openRepository']>().mockResolvedValue(REPOSITORY),
    closeRepository: () => vi.fn<Backend['closeRepository']>().mockResolvedValue(undefined),
    remoteUrl: () => vi.fn<Backend['remoteUrl']>().mockResolvedValue(''),
    recentRepositories: () => vi.fn<Backend['recentRepositories']>().mockResolvedValue([]),
    forgetRecentRepository: () => vi.fn<Backend['forgetRecentRepository']>().mockResolvedValue(undefined),
    cloneRepository: () => vi.fn<Backend['cloneRepository']>((_url, parent, name) => operation(`${parent}\\${name}`)),
    initRepository: () => vi.fn<Backend['initRepository']>((parent, name) => Promise.resolve(`${parent}\\${name}`)),
    defaultBranch: () => vi.fn<Backend['defaultBranch']>().mockResolvedValue('main'),
    projectCatalog: () => vi.fn<Backend['projectCatalog']>().mockResolvedValue(PROJECT_CATALOG),
    checkTools: () => vi.fn<Backend['checkTools']>((ids) => Promise.resolve(ids.map((id) => ({ id, found: true, version: `${id} 1.0` })))),
    planProject: () => vi.fn<Backend['planProject']>((request) => Promise.resolve(projectPlan(request))),
    createProject: () => vi.fn<Backend['createProject']>((request) => operation({ dest: `${request.parent}\\${request.name}`, warnings: [], kept: [] })),
    starterTemplates: () => vi.fn<Backend['starterTemplates']>().mockResolvedValue({
      gitignores: [{ id: 'Go', name: 'Go' }, { id: 'Node', name: 'Node' }],
      licenses: [{ id: 'MIT', name: 'MIT' }, { id: 'GPL-3.0', name: 'GPL 3.0' }],
      holder: 'Ann Example',
    }),
    submodules: () => vi.fn<Backend['submodules']>().mockResolvedValue([]),
    submoduleRange: () => vi.fn<Backend['submoduleRange']>().mockResolvedValue({ missing: false, added: [], addedMore: false, removed: [], removedMore: false }),
    updateSubmodules: () => vi.fn<Backend['updateSubmodules']>(() => operation(undefined)),
    subtree: () => vi.fn<Backend['subtree']>(() => operation(undefined)),
    lfsStatus: () => vi.fn<Backend['lfsStatus']>().mockResolvedValue({ used: false, installed: true, version: 'git-lfs/3.7.1' }),
    lfsLocks: () => vi.fn<Backend['lfsLocks']>().mockResolvedValue({ locks: [], ownershipKnown: true }),
    lfsLock: () => vi.fn<Backend['lfsLock']>().mockResolvedValue(undefined),
    lfsPush: () => vi.fn<Backend['lfsPush']>().mockResolvedValue(undefined),
    lfsLockable: () => vi.fn<Backend['lfsLockable']>().mockResolvedValue({ files: [], truncated: false }),
    addSubmodule: () => vi.fn<Backend['addSubmodule']>(() => operation(undefined)),
    removeSubmodule: () => vi.fn<Backend['removeSubmodule']>().mockResolvedValue(undefined),
    lfsPatterns: () => vi.fn<Backend['lfsPatterns']>().mockResolvedValue([]),
    checkIntegrity: () => vi.fn<Backend['checkIntegrity']>(() => operation({ ok: true, lines: [], truncated: false })),
    lfsTrack: () => vi.fn<Backend['lfsTrack']>().mockResolvedValue(undefined),
    lfsUntrack: () => vi.fn<Backend['lfsUntrack']>().mockResolvedValue(undefined),
    shallow: () => vi.fn<Backend['shallow']>().mockResolvedValue(false),
    deepen: () => vi.fn<Backend['deepen']>(() => operation(undefined)),
    commitSignedOff: () => vi.fn<Backend['commitSignedOff']>().mockResolvedValue(REPOSITORY.head),
    mergeFavoring: () => vi.fn<Backend['mergeFavoring']>().mockResolvedValue(undefined),
    syncSubmodules: () => vi.fn<Backend['syncSubmodules']>().mockResolvedValue(undefined),
    lfsUnlock: () => vi.fn<Backend['lfsUnlock']>().mockResolvedValue(undefined),
    status: () => vi.fn<Backend['status']>().mockResolvedValue(status([])),
    stage: () => vi.fn<Backend['stage']>().mockResolvedValue(undefined),
    unstage: () => vi.fn<Backend['unstage']>().mockResolvedValue(undefined),
    discard: () => vi.fn<Backend['discard']>().mockResolvedValue(undefined),
    stageLines: () => vi.fn<Backend['stageLines']>().mockResolvedValue(undefined),
    unstageLines: () => vi.fn<Backend['unstageLines']>().mockResolvedValue(undefined),
    discardLines: () => vi.fn<Backend['discardLines']>().mockResolvedValue(undefined),
    merge: () => vi.fn<Backend['merge']>().mockResolvedValue(undefined),
    squashMessage: () => vi.fn<Backend['squashMessage']>().mockResolvedValue('Squash merge feature'),
    squashMerge: () => vi.fn<Backend['squashMerge']>().mockResolvedValue(undefined),
    gitFlowConfig: () => vi.fn<Backend['gitFlowConfig']>().mockResolvedValue(gitFlowSettings()),
    gitFlowInit: () => vi.fn<Backend['gitFlowInit']>().mockResolvedValue(undefined),
    gitFlowStart: () => vi.fn<Backend['gitFlowStart']>((_root, kind, name) => Promise.resolve(`${kind}/${name}`)),
    gitFlowFinish: () => vi.fn<Backend['gitFlowFinish']>().mockResolvedValue({ conflict: false, done: [], remaining: [] }),
    fixupPlan: () => vi.fn<Backend['fixupPlan']>().mockResolvedValue({ head: 'h'.repeat(40), candidates: [], suggested: '' }),
    fixup: () => vi.fn<Backend['fixup']>().mockResolvedValue(undefined),
    absorbPlan: () => vi.fn<Backend['absorbPlan']>().mockResolvedValue({ head: 'h'.repeat(40), hunks: [] }),
    absorb: () => vi.fn<Backend['absorb']>().mockResolvedValue(undefined),
    chainRebasePlan: () => vi.fn<Backend['chainRebasePlan']>().mockResolvedValue({
      branch: 'agent/b', parent: 'agent/a', base: 'main', head: 'h'.repeat(40), commits: [], blockers: [],
    }),
    chainRebase: () => vi.fn<Backend['chainRebase']>().mockResolvedValue(undefined),
    stackPlan: () => vi.fn<Backend['stackPlan']>().mockResolvedValue({
      supported: true, hasToken: true, name: 'pull request', where: 'codeberg.org/team/app', main: 'main', mode: 'Ordinary pull requests.', steps: [], blockers: [], key: '',
    }),
    applyStack: () => vi.fn<Backend['applyStack']>().mockResolvedValue({ name: 'pull request', where: 'codeberg.org/team/app', steps: [], failed: false, message: '', warnings: [] }),
    predictMerge: () => vi.fn<Backend['predictMerge']>().mockResolvedValue({ kind: MergeOutlookKind.MergeClean, files: [] }),
    preview: () => vi
      .fn<Backend['preview']>()
      .mockResolvedValue({ outcome: PreviewOutcome.OutcomeNothing, branch: 'main', base: '', tip: '', commits: [], more: 0, leaving: [], files: [], skipped: 0, reason: '' }),
    mergeWithMessage: () => vi.fn<Backend['mergeWithMessage']>().mockResolvedValue(undefined),
    rebase: () => vi.fn<Backend['rebase']>().mockResolvedValue(undefined),
    continueOperation: () => vi.fn<Backend['continueOperation']>().mockResolvedValue(undefined),
    abortOperation: () => vi.fn<Backend['abortOperation']>().mockResolvedValue(undefined),
    skipOperation: () => vi.fn<Backend['skipOperation']>().mockResolvedValue(undefined),
    rebasePlan: () => vi.fn<Backend['rebasePlan']>((_root, from) => Promise.resolve(rebasePlan({ commits: [rebaseCommit({ hash: from })] }))),
    interactiveRebase: () => vi.fn<Backend['interactiveRebase']>().mockResolvedValue(undefined),
    splitPlan: () => vi.fn<Backend['splitPlan']>().mockRejectedValue(new Error('splitPlan is not mocked')),
    splitCommits: () => vi.fn<Backend['splitCommits']>().mockResolvedValue(undefined),
    bisectState: () => vi.fn<Backend['bisectState']>(() => Promise.resolve(noBisect())),
    startBisect: () => vi.fn<Backend['startBisect']>().mockResolvedValue(undefined),
    markBisect: () => vi.fn<Backend['markBisect']>().mockResolvedValue(undefined),
    runBisect: () => vi.fn<Backend['runBisect']>().mockResolvedValue(undefined),
    cancelBisectRun: () => vi.fn<Backend['cancelBisectRun']>().mockResolvedValue(undefined),
    stopBisect: () => vi.fn<Backend['stopBisect']>().mockResolvedValue(undefined),
    bisectLog: () => vi.fn<Backend['bisectLog']>().mockResolvedValue('git bisect start'),
    replayBisect: () => vi.fn<Backend['replayBisect']>().mockResolvedValue(undefined),
    reproStatus: () => vi.fn<Backend['reproStatus']>().mockResolvedValue(null),
    runRepro: () => vi.fn<Backend['runRepro']>().mockResolvedValue(undefined),
    cancelRepro: () => vi.fn<Backend['cancelRepro']>().mockResolvedValue(undefined),
    dismissRepro: () => vi.fn<Backend['dismissRepro']>().mockResolvedValue(undefined),
    startReproWriter: () => vi.fn<Backend['startReproWriter']>().mockRejectedValue(new Error('startReproWriter is not mocked')),
    reproWriterState: () => vi.fn<Backend['reproWriterState']>().mockResolvedValue({ phase: 'idle', started: new Date(0), bad: '', good: '', status: null, result: null }),
    finishReproWriter: () => vi.fn<Backend['finishReproWriter']>().mockRejectedValue(new Error('finishReproWriter is not mocked')),
    discardReproWriter: () => vi.fn<Backend['discardReproWriter']>().mockResolvedValue(undefined),
    undoList: () => vi.fn<Backend['undoList']>().mockResolvedValue([]),
    undo: () => vi.fn<Backend['undo']>().mockResolvedValue(undefined),
    redoList: () => vi.fn<Backend['redoList']>().mockResolvedValue([]),
    redo: () => vi.fn<Backend['redo']>().mockResolvedValue(undefined),
    stashes: () => vi.fn<Backend['stashes']>().mockResolvedValue([]),
    stashFiles: () => vi.fn<Backend['stashFiles']>().mockResolvedValue(STASH_FILES),
    stashDiff: () => vi.fn<Backend['stashDiff']>().mockResolvedValue(EMPTY_DIFF),
    stashPush: () => vi.fn<Backend['stashPush']>((_root, message) => Promise.resolve(stash({ message }))),
    stashPushPaths: () => vi.fn<Backend['stashPushPaths']>((_root, message) => Promise.resolve(stash({ message }))),
    stashPushLines: () => vi.fn<Backend['stashPushLines']>((_root, message) => Promise.resolve(stash({ message }))),
    stashBranch: () => vi.fn<Backend['stashBranch']>().mockResolvedValue(undefined),
    createOrphanBranch: () => vi.fn<Backend['createOrphanBranch']>().mockResolvedValue(undefined),
    stashApply: () => vi.fn<Backend['stashApply']>().mockResolvedValue(undefined),
    stashDrop: () => vi.fn<Backend['stashDrop']>().mockResolvedValue(undefined),
    conflictFile: () => vi.fn<Backend['conflictFile']>((_root, path) => Promise.resolve(conflictFile(path))),
    conflictIntents: () => vi.fn<Backend['conflictIntents']>().mockResolvedValue(noIntents()),
    resolveConflict: () => vi.fn<Backend['resolveConflict']>().mockResolvedValue(undefined),
    saveConflict: () => vi.fn<Backend['saveConflict']>().mockResolvedValue(undefined),
    markResolved: () => vi.fn<Backend['markResolved']>().mockResolvedValue(undefined),
    diff: () => vi.fn<Backend['diff']>().mockResolvedValue(EMPTY_DIFF),
    releasePlan: () => vi.fn<Backend['releasePlan']>().mockResolvedValue({
      branch: 'main',
      commit: 'a'.repeat(40),
      previous: 'v1.0.0',
      since: 2,
      options: [
        { bump: ReleaseBump.BumpPatch, tag: 'v1.0.1' },
        { bump: ReleaseBump.BumpMinor, tag: 'v1.1.0' },
        { bump: ReleaseBump.BumpMajor, tag: 'v2.0.0' },
      ],
      notes: 'Wat er veranderd is sinds v1.0.0:\n\n- Add retries\n',
      notesWithQuestions: 'Wat er veranderd is sinds v1.0.0:\n\n- Add retries\n',
      questions: 0,
      shareNotes: false,
      published: true,
      ci: 'passed',
      dirty: false,
      remote: 'origin',
    }),
    createRelease: () => vi.fn<Backend['createRelease']>().mockResolvedValue({ tag: 'v1.1.0', commit: 'a'.repeat(40), remote: 'origin', warnings: [] }),
    provenanceRequestIncluded: () => vi.fn<Backend['provenanceRequestIncluded']>().mockResolvedValue(false),
    setProvenanceRequestIncluded: () => vi.fn<Backend['setProvenanceRequestIncluded']>().mockResolvedValue(undefined),
    agentShare: () => vi.fn<Backend['agentShare']>().mockResolvedValue({ dir: '', rows: [], lines: 0, agentLines: 0, written: 0, commits: 0, truncated: false }),
    askHistory: () => vi.fn<Backend['askHistory']>(() => operation({ answer: '', sources: [] })),
    previewSplit: () => vi.fn<Backend['previewSplit']>().mockResolvedValue({
      prompt: {
        id: 'p3', function: 'split', label: 'split into commits', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false,
        system: 'Split.', parts: [],
      },
      confirm: false,
    }),
    sendSplit: () => vi.fn<Backend['sendSplit']>(() => operation({ commits: [] })),
    previewSpec: () => vi.fn<Backend['previewSpec']>().mockResolvedValue({
      prompt: { id: 'p4', function: 'spec', label: 'spec', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Write a spec.', parts: [] },
      confirm: false,
    }),
    sendSpec: () => vi.fn<Backend['sendSpec']>(() => operation({ text: '# Spec: Dark mode\n\n## Acceptance criteria\n- A switch is in Settings', criteria: ['A switch is in Settings'] })),
    previewBrief: () => vi.fn<Backend['previewBrief']>().mockResolvedValue({
      prompt: { id: 'p6', function: 'brief', label: 'task', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Rewrite.', parts: [] },
      confirm: false,
    }),
    sendBrief: () => vi.fn<Backend['sendBrief']>(() => operation({ text: '**Goal**\nFix the parser' })),
    previewTasks: () => vi.fn<Backend['previewTasks']>().mockResolvedValue({
      prompt: { id: 'p5', function: 'tasks', label: 'tasks', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Split.', parts: [] },
      confirm: false,
    }),
    sendTasks: () => vi.fn<Backend['sendTasks']>(() => operation({ tasks: [{ title: 'Add the switch', task: 'Add a switch.', files: ['src/settings.ts'], after: [] }] })),
    planTasks: () => vi.fn<Backend['planTasks']>().mockResolvedValue({
      waves: [[1]],
      tasks: [{ files: [{ path: 'src/settings.ts', valid: true, kind: 'file', agents: [] }], wave: 1, unpredictable: false, unknown: [], cycle: false, blocked: [] }],
    }),
    previewStory: () => vi.fn<Backend['previewStory']>().mockResolvedValue({
      prompt: { id: 'p2', function: 'story', label: 'story', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Tell a story.', parts: [] },
      confirm: false,
    }),
    sendStory: () => vi.fn<Backend['sendStory']>(() => operation({ sentences: [] })),
    diagnostics: () => vi.fn<Backend['diagnostics']>().mockResolvedValue('Git Client MX diagnostics'),
    issueLinks: () => vi.fn<Backend['issueLinks']>().mockResolvedValue({ forgeUrl: '', trackers: [] }),
    remotes: () => vi.fn<Backend['remotes']>().mockResolvedValue([]),
    addRemote: () => vi.fn<Backend['addRemote']>().mockResolvedValue([]),
    renameRemote: () => vi.fn<Backend['renameRemote']>().mockResolvedValue([]),
    setRemoteUrl: () => vi.fn<Backend['setRemoteUrl']>().mockResolvedValue([]),
    removeRemote: () => vi.fn<Backend['removeRemote']>().mockResolvedValue([]),
    setRemotePushUrl: () => vi.fn<Backend['setRemotePushUrl']>().mockResolvedValue([]),
    checkRemote: () => vi.fn<Backend['checkRemote']>().mockResolvedValue({ reachable: true, branches: 3, defaultBranch: 'main', problem: '' }),
    followRemote: () => vi.fn<Backend['followRemote']>().mockResolvedValue(undefined),
    setDefaultRemote: () => vi.fn<Backend['setDefaultRemote']>().mockResolvedValue([]),
    moveRemote: () => vi.fn<Backend['moveRemote']>().mockResolvedValue(MOVED),
    issueDetails: () => vi.fn<Backend['issueDetails']>().mockResolvedValue({
      supported: false, found: false, number: 0, url: '', title: '', body: '', state: '', author: '', key: '', status: '', hidden: false,
    }),
    trackerDetails: () => vi.fn<Backend['trackerDetails']>().mockResolvedValue({
      supported: false, found: false, number: 0, url: '', title: '', body: '', state: '', author: '', key: '', status: '', hidden: false,
    }),
    saveIssueTrackers: () => vi.fn<Backend['saveIssueTrackers']>().mockImplementation((_root, trackers) => Promise.resolve(trackers)),
    pullRequestStatus: () => vi.fn<Backend['pullRequestStatus']>().mockResolvedValue(requestInfo()),
    mergeOptions: () => vi.fn<Backend['mergeOptions']>().mockResolvedValue({ supported: false, name: 'pull request', where: '', hasToken: false, methods: [], default: '', note: '' }),
    mergeRequest: () => vi.fn<Backend['mergeRequest']>().mockResolvedValue({ merged: true, sha: '', name: 'pull request' }),
    requestAbilities: () => vi.fn<Backend['requestAbilities']>().mockResolvedValue(requestAbilities()),
    commentOnRequest: () => vi.fn<Backend['commentOnRequest']>().mockResolvedValue({ id: '1', url: '', author: 'me', body: '', name: 'pull request' }),
    replyToThread: () => vi.fn<Backend['replyToThread']>().mockResolvedValue({ id: '1', url: '', author: 'me', body: '', name: 'pull request' }),
    reviewRequest: () => vi.fn<Backend['reviewRequest']>().mockResolvedValue({ verdict: 'approve', name: 'pull request', note: '' }),
    commentOnLine: () => vi.fn<Backend['commentOnLine']>().mockResolvedValue({ id: '1', url: '', author: 'me', body: '', name: 'pull request' }),
    deleteRequestBranch: () => vi.fn<Backend['deleteRequestBranch']>().mockResolvedValue(undefined),
    repositoryActivity: () => vi.fn<Backend['repositoryActivity']>().mockResolvedValue({
      supported: false, name: 'pull request', runs: [], issues: [], requests: [], reason: 'no-forge', running: false, host: '', hasToken: false, noIssues: false,
    }),
    reviewThreads: () => vi.fn<Backend['reviewThreads']>().mockResolvedValue({ supported: false, found: false, number: 0, url: '', name: 'pull request', threads: [] }),
    sendReviewComments: () => vi.fn<Backend['sendReviewComments']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    agentNotes: () => vi.fn<Backend['agentNotes']>().mockResolvedValue([]),
    agentNotesShared: () => vi.fn<Backend['agentNotesShared']>().mockResolvedValue(false),
    setAgentNotesShared: () => vi.fn<Backend['setAgentNotesShared']>().mockResolvedValue(undefined),
    addAgentNote: () => vi.fn<Backend['addAgentNote']>().mockResolvedValue(agentNote()),
    importClaudeMd: () => vi.fn<Backend['importClaudeMd']>().mockResolvedValue(agentNote()),
    updateAgentNote: () => vi.fn<Backend['updateAgentNote']>().mockResolvedValue(agentNote()),
    deleteAgentNote: () => vi.fn<Backend['deleteAgentNote']>().mockResolvedValue(undefined),
    noteSuggestions: () => vi.fn<Backend['noteSuggestions']>().mockResolvedValue([]),
    approveNoteSuggestions: () => vi.fn<Backend['approveNoteSuggestions']>().mockResolvedValue(undefined),
    dismissNoteSuggestions: () => vi.fn<Backend['dismissNoteSuggestions']>().mockResolvedValue(undefined),
    localReviewThreads: () => vi.fn<Backend['localReviewThreads']>().mockResolvedValue([]),
    addScreenshotComment: () => vi.fn<Backend['addScreenshotComment']>().mockResolvedValue(localThread()),
    addLocalReviewComment: () => vi.fn<Backend['addLocalReviewComment']>().mockResolvedValue(localThread()),
    deleteLocalReviewComment: () => vi.fn<Backend['deleteLocalReviewComment']>().mockResolvedValue(undefined),
    sendLocalReview: () => vi.fn<Backend['sendLocalReview']>().mockResolvedValue({ sent: false, terminal: '', prompt: '' }),
    localReviewStatuses: () => vi.fn<Backend['localReviewStatuses']>().mockResolvedValue([]),
    markLocalReview: () => vi.fn<Backend['markLocalReview']>().mockResolvedValue(undefined),
    roundDiff: () => vi.fn<Backend['roundDiff']>().mockResolvedValue(noRound()),
    roundDiffAgainst: () => vi.fn<Backend['roundDiffAgainst']>().mockResolvedValue(noRound()),
    compareTips: () => vi.fn<Backend['compareTips']>().mockResolvedValue(noRound()),
    readOrderOfRange: () => vi.fn<Backend['readOrderOfRange']>().mockResolvedValue({ entries: [], unread: 0 }),
    readOrderOfTree: () => vi.fn<Backend['readOrderOfTree']>().mockResolvedValue({ entries: [], unread: 0 }),
    setFileRead: () => vi.fn<Backend['setFileRead']>().mockResolvedValue(undefined),
    handBackConflict: () => vi.fn<Backend['handBackConflict']>().mockResolvedValue({ sent: false, terminal: '', prompt: 'Resolve the conflicts' }),
    keptOut: () => vi.fn<Backend['keptOut']>().mockResolvedValue([]),
    setKeptOut: () => vi.fn<Backend['setKeptOut']>().mockResolvedValue(undefined),
    scanSecrets: () => vi.fn<Backend['scanSecrets']>().mockResolvedValue({ findings: [], dismissed: 0, partial: false }),
    dismissSecrets: () => vi.fn<Backend['dismissSecrets']>().mockResolvedValue(undefined),
    restoreDismissedSecrets: () => vi.fn<Backend['restoreDismissedSecrets']>().mockResolvedValue(undefined),
    findSecretInHistory: () => vi.fn<Backend['findSecretInHistory']>().mockResolvedValue({ commits: [], truncated: false }),
    scanBranchSecrets: () => vi.fn<Backend['scanBranchSecrets']>().mockResolvedValue({ findings: [], dismissed: 0, partial: false }),
    findBranchSecretInHistory: () => vi.fn<Backend['findBranchSecretInHistory']>().mockResolvedValue({ commits: [], truncated: false }),
    pullRequestTemplate: () => vi.fn<Backend['pullRequestTemplate']>().mockResolvedValue(''),
    pullRequestSupport: () => vi.fn<Backend['pullRequestSupport']>().mockResolvedValue({ supported: false, name: 'pull request', host: '', hasToken: false }),
    createPullRequest: () => vi.fn<Backend['createPullRequest']>().mockResolvedValue({ url: 'https://forge.example/pulls/1', number: 1, name: 'pull request', existing: false, warnings: [] }),
    createIssue: () => vi.fn<Backend['createIssue']>().mockResolvedValue({ url: 'https://forge.example/issues/8', number: 8, assignee: 'me' }),
    closeIssue: () => vi.fn<Backend['closeIssue']>().mockImplementation((_root, number) => Promise.resolve({ url: `https://forge.example/issues/${number}`, number })),
    commentOnIssue: () => vi.fn<Backend['commentOnIssue']>().mockResolvedValue({ id: '1', url: 'https://forge.example/issues/7#c1', author: '', body: '', name: 'issue' }),
    lfsPull: () => vi.fn<Backend['lfsPull']>().mockResolvedValue(undefined),
    images: () => vi.fn<Backend['images']>().mockResolvedValue({ before: '', after: '', tooLarge: false, lfsMissing: false }),
    commitImages: () => vi.fn<Backend['commitImages']>().mockResolvedValue({ before: '', after: '', tooLarge: false, lfsMissing: false }),
    commit: () => vi.fn<Backend['commit']>().mockResolvedValue(HEAD),
    commitWithCoAuthors: () => vi.fn<Backend['commitWithCoAuthors']>().mockResolvedValue(HEAD),
    coAuthorSuggestions: () => vi.fn<Backend['coAuthorSuggestions']>().mockResolvedValue([]),
    commitTemplate: () => vi.fn<Backend['commitTemplate']>().mockResolvedValue(''),
    lastCommitMessage: () => vi.fn<Backend['lastCommitMessage']>().mockResolvedValue(''),
    graphView: () => vi.fn<Backend['graphView']>().mockResolvedValue({ hidden: [], pinned: [], only: [] }),
    setGraphView: () => vi.fn<Backend['setGraphView']>().mockResolvedValue(undefined),
    log: () => vi.fn<Backend['log']>().mockResolvedValue({ entries: [], hasMore: false, graph: true }),
    commitDetails: () => vi.fn<Backend['commitDetails']>((_root, hash) => Promise.resolve(details(hash))),
    contributions: () => vi.fn<Backend['contributions']>().mockResolvedValue({ days: {}, total: 0, email: '' }),
    contentMatches: () => vi.fn<Backend['contentMatches']>().mockResolvedValue([]),
    searchProgress: () => vi.fn<Backend['searchProgress']>().mockResolvedValue({ checked: 0, total: 0 }),
    commitDiff: () => vi.fn<Backend['commitDiff']>().mockResolvedValue(EMPTY_DIFF),
    compare: () => vi.fn<Backend['compare']>((_root, a, b, mode) => {
      const fixture = comparison();

      return Promise.resolve(comparison({ a: { ...fixture.a, rev: a }, b: { ...fixture.b, rev: b }, mode }));
    }),
    compareCommits: () => vi.fn<Backend['compareCommits']>().mockResolvedValue({ entries: [], hasMore: false, graph: false }),
    compareDiff: () => vi.fn<Backend['compareDiff']>().mockResolvedValue(EMPTY_DIFF),
    compareImages: () => vi.fn<Backend['compareImages']>().mockResolvedValue({ before: '', after: '', tooLarge: false, lfsMissing: false }),
    ciStatuses: () => vi.fn<Backend['ciStatuses']>().mockResolvedValue({}),
    ciCommitUrl: () => vi.fn<Backend['ciCommitUrl']>().mockResolvedValue(''),
    fileUrl: () => vi.fn<Backend['fileUrl']>().mockResolvedValue(''),
    signatures: () => vi.fn<Backend['signatures']>().mockResolvedValue({}),
    tagSignatures: () => vi.fn<Backend['tagSignatures']>().mockResolvedValue({}),
    signing: () => vi.fn<Backend['signing']>(() => Promise.resolve(signingInfo())),
    planSigning: () => vi.fn<Backend['planSigning']>(() => Promise.resolve(signingPlan())),
    applySigning: () => vi.fn<Backend['applySigning']>(() => Promise.resolve(signingInfo())),
    gpgKeys: () => vi.fn<Backend['gpgKeys']>().mockResolvedValue([]),
    signingKeySupport: () => vi.fn<Backend['signingKeySupport']>().mockResolvedValue({ supported: false, host: '', hasToken: false, page: '' }),
    addSigningKey: () => vi.fn<Backend['addSigningKey']>().mockResolvedValue({ host: 'git.example.org', existing: false, page: '' }),
    releasePage: () => vi.fn<Backend['releasePage']>().mockResolvedValue({ found: false, url: '', name: '', assets: 0, draft: false, prerelease: false }),
    forgeRepositories: () => vi.fn<Backend['forgeRepositories']>().mockResolvedValue([]),
    publishHosts: () => vi.fn<Backend['publishHosts']>().mockResolvedValue([]),
    publishOwners: () => vi.fn<Backend['publishOwners']>().mockResolvedValue([]),
    publishRepository: () => vi.fn<Backend['publishRepository']>().mockResolvedValue({
      name: 'me/app',
      url: 'https://forge.example/me/app',
      remoteUrl: 'https://forge.example/me/app.git',
      private: true,
      branch: 'main',
      created: true,
      remoteSet: true,
      pushed: true,
      pushError: '',
      added: [],
      skipped: [],
    }),
    linkRepository: () =>
      vi.fn<Backend['linkRepository']>().mockResolvedValue({
        name: 'me/app',
        remoteUrl: 'https://forge.example/me/app.git',
        fetched: true,
        fetchError: '',
        canPush: false,
        branch: 'main',
      }),
    forgeAccounts: () => vi.fn<Backend['forgeAccounts']>().mockResolvedValue([]),
    chooseForge: () => vi.fn<Backend['chooseForge']>().mockResolvedValue(undefined),
    setForgeToken: () => vi.fn<Backend['setForgeToken']>().mockResolvedValue(undefined),
    blame: () => vi.fn<Backend['blame']>((_root, path, rev) =>
      Promise.resolve({ path, rev, lines: [], commits: [], ignoreRevsFile: false, ignoredRevs: false, ignoreRevsProblem: '' }),
    ),
    lineHistoryProgress: () => vi.fn<Backend['lineHistoryProgress']>().mockResolvedValue({ found: 0 }),
    lineHistory: () => vi.fn<Backend['lineHistory']>(() => operation({ start: 0, end: 0, commits: [], more: false, uncommitted: false })),
    indexLinesAtHead: () => vi.fn<Backend['indexLinesAtHead']>((_root, _path, start, end) => Promise.resolve({ start, end })),
    reflog: () => vi.fn<Backend['reflog']>().mockResolvedValue({ entries: [], limited: false }),
    checkHealth: () => vi.fn<Backend['checkHealth']>(() => Promise.resolve(healthReport())),
    enableLongPaths: () => vi.fn<Backend['enableLongPaths']>().mockResolvedValue(undefined),
    maintenanceStatus: () => vi.fn<Backend['maintenanceStatus']>(() => Promise.resolve(maintenanceStatus())),
    setFSMonitor: () => vi.fn<Backend['setFSMonitor']>().mockResolvedValue(undefined),
    setUntrackedCache: () => vi.fn<Backend['setUntrackedCache']>().mockResolvedValue(undefined),
    startMaintenance: () => vi.fn<Backend['startMaintenance']>().mockResolvedValue(undefined),
    stopMaintenance: () => vi.fn<Backend['stopMaintenance']>().mockResolvedValue(undefined),
    optimise: () => vi.fn<Backend['optimise']>(() => operation(undefined)),
    sparseTree: () => vi.fn<Backend['sparseTree']>(() => operation(sparseTree())),
    setSparse: () => vi.fn<Backend['setSparse']>(() => operation(undefined)),
    disableSparse: () => vi.fn<Backend['disableSparse']>(() => operation(undefined)),
    isPartialClone: () => vi.fn<Backend['isPartialClone']>().mockResolvedValue(false),
    writeGitattributes: () => vi.fn<Backend['writeGitattributes']>().mockResolvedValue(undefined),
    autoCheckHealth: () => vi.fn<Backend['autoCheckHealth']>(() => operation({ skipped: false, report: healthReport() })),
    hotspots: () => vi.fn<Backend['hotspots']>(() => operation(hotspotReport())),
    diffHotspots: () => vi.fn<Backend['diffHotspots']>(() => Promise.resolve(diffHotspots())),
    repositoryTour: () => vi.fn<Backend['repositoryTour']>(() => operation(tour())),
    tourMapStatus: () => vi.fn<Backend['tourMapStatus']>().mockResolvedValue(tourMapStatus()),
    proposeTourMap: () => vi.fn<Backend['proposeTourMap']>(() => operation(tourProposal())),
    fileCoChange: () => vi.fn<Backend['fileCoChange']>().mockResolvedValue([]),
    previewTour: () => vi.fn<Backend['previewTour']>().mockResolvedValue({
      prompt: { id: 'p3', function: 'tour', label: 'tour', model: 'claude-opus-5-5', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Orient.', parts: [] },
      confirm: false,
    }),
    sendTour: () => vi.fn<Backend['sendTour']>(() => operation({ overview: '', folders: [] })),
    previewHandoverSummary: () => vi.fn<Backend['previewHandoverSummary']>().mockResolvedValue({
      prompt: {
        id: 'p4',
        function: 'handover',
        label: 'handover summary',
        model: 'claude-opus-5-5',
        provider: 'claude',
        destination: 'api.anthropic.com',
        remote: false,
        system: 'Summarize.',
        parts: [],
      },
      confirm: false,
    }),
    sendHandoverSummary: () => vi.fn<Backend['sendHandoverSummary']>().mockResolvedValue(handoverSummary()),
    summarizeHandover: () => vi.fn<Backend['summarizeHandover']>().mockResolvedValue(handoverSummary()),
    commitTwins: () => vi.fn<Backend['commitTwins']>().mockResolvedValue([]),
    backportTargets: () => vi.fn<Backend['backportTargets']>().mockResolvedValue([]),
    backportCheck: () => vi.fn<Backend['backportCheck']>((_root, target) => Promise.resolve({ target, commits: [] })),
    backportRun: () => vi.fn<Backend['backportRun']>((_root, request) => Promise.resolve(cleanBackport(request.target))),
    backportRunMany: () => vi.fn<Backend['backportRunMany']>((_root, request) => Promise.resolve(request.targets.map(cleanBackport))),
    backportPending: () => vi.fn<Backend['backportPending']>().mockResolvedValue([]),
    backportFinish: () => vi.fn<Backend['backportFinish']>().mockResolvedValue(undefined),
    backportAbort: () => vi.fn<Backend['backportAbort']>().mockResolvedValue(undefined),
    structureWorktree: () => vi.fn<Backend['structureWorktree']>(() => Promise.resolve(noStructure())),
    structureRange: () => vi.fn<Backend['structureRange']>(() => Promise.resolve(noStructure())),
    structureCommit: () => vi.fn<Backend['structureCommit']>(() => Promise.resolve(noStructure())),
    renormalize: () => vi.fn<Backend['renormalize']>().mockResolvedValue(0),
    snapshots: () => vi.fn<Backend['snapshots']>().mockResolvedValue([]),
    takeSnapshot: () => vi.fn<Backend['takeSnapshot']>().mockResolvedValue(true),
    restoreSnapshot: () => vi.fn<Backend['restoreSnapshot']>().mockResolvedValue([]),
    deleteSnapshot: () => vi.fn<Backend['deleteSnapshot']>().mockResolvedValue(undefined),
    autostartStatus: () => vi.fn<Backend['autostartStatus']>(() => Promise.resolve({ supported: true, enabled: false })),
    snapshotSettings: () => vi.fn<Backend['snapshotSettings']>(() => Promise.resolve({ intervalMinutes: 10, keepDays: 7 })),
    setSnapshotSettings: () => vi.fn<Backend['setSnapshotSettings']>().mockResolvedValue(undefined),
    setAutostart: () => vi.fn<Backend['setAutostart']>().mockResolvedValue(undefined),
    quitAvailable: () => vi.fn<Backend['quitAvailable']>().mockResolvedValue(false),
    quit: () => vi.fn<Backend['quit']>().mockResolvedValue(undefined),
    updateStatus: () => vi.fn<Backend['updateStatus']>(() => Promise.resolve(updateStatus())),
    setAutomaticUpdates: () => vi.fn<Backend['setAutomaticUpdates']>().mockResolvedValue(undefined),
    checkForUpdate: () => vi.fn<Backend['checkForUpdate']>().mockResolvedValue(null),
    installUpdate: () => vi.fn<Backend['installUpdate']>().mockResolvedValue(undefined),
    voiceStatus: () => vi.fn<Backend['voiceStatus']>(() => Promise.resolve(voiceStatus())),
    installVoice: () => vi.fn<Backend['installVoice']>().mockResolvedValue(undefined),
    removeVoice: () => vi.fn<Backend['removeVoice']>().mockResolvedValue(undefined),
    transcribe: () => vi.fn<Backend['transcribe']>().mockResolvedValue(''),
    openUrl: () => vi.fn<Backend['openUrl']>().mockResolvedValue(undefined),
    chooseDirectory: () => vi.fn<Backend['chooseDirectory']>().mockResolvedValue(null),
    setWindowTitle: () => vi.fn<Backend['setWindowTitle']>().mockResolvedValue(undefined),
    watchFile: () => vi.fn<Backend['watchFile']>().mockResolvedValue(undefined),
    unwatchFile: () => vi.fn<Backend['unwatchFile']>().mockResolvedValue(undefined),
  }, {
    emitLaunchOpen(): void {

      send(BackendEvent.LaunchOpen, undefined);
    },
    emitSettingsQuarantined(): void {

      send(BackendEvent.SettingsQuarantined, undefined);
    },
    emitScheduleStarted(record: ScheduleRecord): void {

      send(BackendEvent.ScheduleStarted, record);
    },
    emitMutationCheck(root: string): void {

      send(BackendEvent.MutationCheckChanged, root);
    },
    emitMergeQueue(main: string): void {

      send(BackendEvent.MergeQueueChanged, main);
    },
    emitSemantic(main: string): void {

      send(BackendEvent.SemanticConflictsChanged, main);
    },
    emitNoteSuggested(root: string): void {

      send(BackendEvent.NoteSuggested, root);
    },
    emitWorktreeStatus(path: string): void {

      send(BackendEvent.WorktreeStatus, path);
    },
    emitAgentRound(path: string): void {

      send(BackendEvent.AgentRoundChanged, path);
    },
    emitAppError(path: string): void {

      send(BackendEvent.AppErrorChanged, path);
    },
    emitPointedElement(path: string): void {

      send(BackendEvent.PointedElementChanged, path);
    },
    emitTerminalPrompt(change: TerminalPrompt): void {

      send(BackendEvent.TerminalPrompt, change);
    },
    emitTerminalOutput(id: string, text: string): void {

      const data = new TextEncoder().encode(text);

      outputListeners.forEach((listener) => listener(id, data));
    },
    emitTerminalExited(exit: TerminalExit): void {

      send(BackendEvent.TerminalExited, exit);
    },
    emitGroupFetch(progress: GroupFetchProgress): void {

      send(BackendEvent.GroupFetchProgress, progress);
    },
    emitForgeChanged(root: string): void {

      send(BackendEvent.ForgeChanged, { root });
    },
    emitSyncProgress(progress: SyncProgress): void {

      send(BackendEvent.SyncProgress, progress);
    },
    emitScaffoldProgress(progress: ScaffoldProgress): void {

      send(BackendEvent.ScaffoldProgress, progress);
    },
    emitAskpassRequest(request: AskpassRequest): void {

      send(BackendEvent.AskpassRequest, request);
    },
    emitMcpConfirm(request: ConfirmRequest): void {

      send(BackendEvent.McpConfirm, request);
    },
    emitMcpConfirmClosed(id: string): void {

      send(BackendEvent.McpConfirmClosed, id);
    },
    emitMcpShow(request: ShowRequest): void {

      send(BackendEvent.McpShow, request);
    },
    emitMcpActivity(call: LastCall): void {

      send(BackendEvent.McpActivity, call);
    },
    emitAssistantEvent(event): void {

      const full: AssistantEventData = {
        text: '',
        command: null,
        plan: null,
        confirm: null,
        restorePoint: null,
        problem: '',
        detail: '',
        inputTokens: 0,
        cachedTokens: 0,
        outputTokens: 0,
        approval: null,
        ...event,
      };

      send(BackendEvent.AssistantEvent, full);
    },
    emitRepro(root: string): void {

      send(BackendEvent.BisectReproChanged, root);
    },
    emitBisectRun(root: string, run: BisectRun): void {

      send(BackendEvent.BisectRunChanged, { root, run });
    },
    emitFileChanged(root: string, path: string): void {

      send(BackendEvent.BrowseFileChanged, { root, path });
    },
    emitRepositoryChanged(root: string): void {

      send(BackendEvent.RepositoryChanged, root);
    },
  });
}

/** Een provider die de echte Backend door `fake` vervangt. */
export function provideFakeBackend(fake: FakeBackend): Provider {

  return { provide: Backend, useValue: fake };
}
