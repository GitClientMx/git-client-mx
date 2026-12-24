import { Injectable } from '@angular/core';
import { TerminalOutput as TerminalOutputEvent } from '@bindings/events';
import {
  BlockResolution,
  BranchTitle,
  CommitMessage,
  TaskLabel,
  PromptPreview,
  FileReasons,
  HistoryAnswer,
  Story,
  SplitSuggestion,
  BriefDraft,
  SpecDraft,
  SpecRequest,
  TaskProposal,
  HandoverSummary,
  TourSummary,
  Service as AssistantService,
  Status as AssistantStatus,
  Review,
  RuleSuggestion,
  Trouble,
} from '@bindings/git-client-mx/internal/assistant';
import { Conversation as SavedConversation, Excerpt as TranscriptExcerpt, Summary as ConversationSummary } from '@bindings/git-client-mx/internal/chatlog';
import { DialogService } from '@bindings/git-client-mx/internal/desktop';
import { CommandEntry } from '@bindings/git-client-mx/internal/git';
import { CIState } from '@bindings/git-client-mx/internal/forge';
import { AuditEntry, EndpointService, EndpointStatus, GuiState } from '@bindings/git-client-mx/internal/mcp';
import {
  AcrossRepository,
  AcrossService,
  AdversaryService,
  AdversaryProposal,
  AdversaryState,
  AskpassService,
  AutostartService,
  QuitService,
  AttentionKind,
  AttentionSetting,
  AutostartStatus,
  BackgroundFetch,
  BisectRepro,
  BisectReproService,
  BisectService,
  BisectState,
  BisectVerdict,
  Blame,
  BlameOptions,
  AgentShare,
  BoundaryService,
  LessonList,
  LessonService,
  BranchList,
  CleanupPlan,
  CleanupResult,
  CloneOptions,
  BranchService,
  BrowseService,
  ChangesService,
  CloneService,
  CoAuthor,
  CommitDetails,
  Contributions,
  CommitFile,
  CommitService,
  CompareMode,
  Comparison,
  ConflictFile,
  ConflictIntents,
  ConflictResolution,
  ConflictService,
  DiffSide,
  DiffToolService,
  MergeToolResult,
  CIFeedbackService,
  StackService,
  ReviewFeedbackService,
  LocalReviewService,
  NotesService,
  ReadOrderService,
  KeptOutService,
  ConflictHandBackService,
  SecretService,
  CredentialService,
  DiffArea,
  DossierService,
  MutationService,
  HandoverService,
  FeedbackDelivery,
  CIFailureReport,
  Handover,
  DiagnosticsService,
  ForgeService,
  Group,
  GroupFetch,
  GroupService,
  GitFlowFinish,
  GitFlowService,
  GitFlowSettings,
  FileDiff,
  FileSearch,
  BrowseInfo,
  FileContent,
  WorkingContent,
  ImageContent,
  FileSearchOptions,
  FailedPick,
  ForgeAccount,
  ForgeRepository,
  GitInfo,
  GPGKey,
  Head,
  AutoHealth,
  HealthReport,
  HealthService,
  IntegrityReport,
  ReplacementInfo,
  MaintenanceStatus,
  SparseTree,
  DiffHotspots,
  HotspotQuery,
  HotspotReport,
  HotspotService,
  Tour,
  TourCoFile,
  TourMapStatus,
  TourProposal,
  TourQuery,
  TourService,
  Twin,
  TwinService,
  BackportCheck,
  BackportManyRequest,
  BackportRequest,
  BackportResult,
  BackportService,
  BackportTarget,
  PendingBackport,
  Structure,
  StructureService,
  IgnoreReason,
  IgnoreResult,
  IgnoreScope,
  GraphView,
  HistoryQuery,
  HistoryService,
  IssueDetails,
  IssueLinks,
  IssueService,
  LaunchService,
  SettingsWarningService,
  Remote,
  RemoteCheck,
  MoveInput,
  MoveResult,
  RemoteService,
  IssueTracker,
  IdentityInfo,
  IdentityScope,
  IdentityService,
  ImagePair,
  LFSLockable,
  LFSLocks,
  LFSService,
  LFSStatus,
  LineHistory,
  LineHistoryQuery,
  LineProgress,
  LineSelection,
  LineSpan,
  Logins,
  LogPage,
  SearchProgress,
  SearchContext,
  MergeDossier,
  MutationRun,
  AgentRound,
  AppErrors,
  RoundService,
  RoundTestSetup,
  RelatedTestRun,
  RelatedTests,
  SavedScopeCheck,
  ScopeCheck,
  MergeQueue as MergeQueueService,
  AbsorbPlan,
  ChainRebasePlan,
  StackOutcome,
  StackPlan,
  FixupPlan,
  MergeOptionsInfo,
  MergeOutcome,
  MergeOutlook,
  MergeParent,
  MergeQueueList,
  ApplyOptions,
  ApplyPreview,
  ApplyResult,
  ConfigReport,
  ConfigService,
  Patch,
  PatchInput,
  PatchService,
  ProvenanceService,
  PatchSource,
  NoticeService,
  NewAgents,
  SafetyNetOffer,
  SafetyNetSetup,
  PointedElements,
  AgentCLI,
  OperationService,
  PublishHost,
  PublishInput,
  PublishOwner,
  PublishResult,
  LinkResult,
  PullOutcome,
  PullStrategy,
  RebasePlan,
  SplitPlan,
  SplitRequest,
  ReproWriterService,
  ReproWriterState,
  RoutineList,
  RoutineService,
  ScheduleLimits,
  ScheduleOverview,
  ScheduleOverviewService,
  ScheduleSettingsService,
  StartedTask,
  TaskInput,
  TaskQueueService,
  TreeListing,
  RebaseRequest,
  RecentRepository,
  Reflog,
  Repository,
  RiskyConfig,
  RepositoryService,
  ResetMode,
  SSHKeyService,
  SSHKeys,
  Signature,
  SigningInfo,
  SigningKeyResult,
  SigningKeySupport,
  SigningPlan,
  SigningRequest,
  SearchService,
  SigningService,
  Snapshot,
  SnapshotService,
  SnapshotSettings,
  Stash,
  StashFile,
  StashService,
  Submodule,
  SubmoduleRange,
  SubmoduleRequest,
  SubtreeRequest,
  SubmoduleService,
  Status,
  SyncService,
  SystemService,
  ReleasePageInfo,
  ReleasePlan,
  ReleaseRequest,
  ReleaseResult,
  ReleaseService,
  IssueInput,
  IssueResult,
  PullRequestInput,
  PostedComment,
  PullRequestResult,
  RequestAbilities,
  ReviewOutcome,
  PullRequestSupport,
  StarterFiles,
  StarterTemplates,
  ScaffoldService,
  ProjectRequest,
  ProjectPlan,
  ProjectResult,
  ProjectCatalog,
  ToolStatus,
  RequestInfo,
  RepositoryActivity,
  ReviewThreads,
  LocalThread,
  LocalThreadStatus,
  AgentNote,
  NoteSuggestion,
  ReadOrder,
  RoundDiffResult,
  SecretHistory,
  ForcePushPlan,
  Outgoing,
  SecretScan,
  TagDetails,
  TagOnRemote,
  TagRequest,
  Terminal,
  TerminalService,
  TestSuggestion,
  UndoItem,
  UndoService,
  SemanticReport,
  SemanticService,
  UpdateService,
  UpdateStatus,
  VoiceService,
  VoiceStatus,
  WorktreeList,
  PlannedTask,
  TaskPlan,
  WorktreeRemoval,
  WorktreeService,
  TranscriptService,
  TranscriptStatus,
  AgentCleanup,
} from '@bindings/git-client-mx/internal/services';
import type { FailedCheck, ShotMark, Shots } from '@bindings/git-client-mx/internal/services';
export type { RouteShots, ShotMark, Shots } from '@bindings/git-client-mx/internal/services';
export type { AgentRound, RoundCommit, RoundTestSetup } from '@bindings/git-client-mx/internal/services';
export type { AppError, AppErrors } from '@bindings/git-client-mx/internal/services';
/** Een nieuwe agent zoals de frontend hem vraagt: `safetyNet` alleen voor een testvangnet (119). */
export type NewAgentsRequest = Omit<NewAgents, 'safetyNet' | 'agents'> & Partial<Pick<NewAgents, 'safetyNet' | 'agents'>>;
export { Language as FaultLanguage } from '@bindings/git-client-mx/internal/toolchain';
import { AgentBoundary, MCPActions, QueuedTask, TestEnvironment, WorktreeSetup } from '@bindings/git-client-mx/internal/settings';
import { Key as SSHKey } from '@bindings/git-client-mx/internal/sshkeys';
import { Release as UpdateRelease } from '@bindings/git-client-mx/internal/update';
import { Browser, CancellablePromise, Events, Window } from '@wailsio/runtime';

// De namen van de events van de backend, zoals `BackendEvent.WorktreeStatus`: gegenereerd uit de registratie in Go
// (internal/events/wails). Luisteren gaat met `Backend.on`.
export * as BackendEvent from '@bindings/events';

/** De events van de backend op naam, met het type van hun data. Wails vult dit aan uit dezelfde registratie. */
export type BackendEvents = Events.CustomEvents;

/** De naam van een event van de backend. */
export type BackendEventName = keyof BackendEvents;

import { toAppError } from './app-error';
import { checkedWebUrl } from './web-url';

export type {
  AcrossRepository,
  AdversaryCheck,
  AdversaryFile,
  AdversaryResult,
  AdversaryRunResult,
  AdversaryProposal,
  AdversaryState,
  AgentShare,
  AgentStatus,
  Origin,
  ShareRow,
  AttentionSetting,
  AutostartStatus,
  BackgroundFetch,
  BisectCommit,
  BisectRepro,
  BisectRun,
  BisectRunStep,
  BisectState,
  Blame,
  BlameCommit,
  BlameLine,
  BlameOptions,
  BoundaryFile,
  BranchInfo,
  BranchList,
  CleanupBranch,
  CleanupPlan,
  CleanupResult,
  CloneOptions,
  CoAuthor,
  CommitDetails,
  Contributions,
  CommitFile,
  CompareSide,
  Comparison,
  ConflictFile,
  DiffSide,
  MergeToolResult,
  ConflictIntent,
  ConflictIntents,
  ConflictVersion,
  DiffLine,
  DiffStat,
  DossierCommit,
  DossierRequest,
  CIFailureReport,
  FeedbackDelivery,
  Handover,
  FileDiff,
  FileMatch,
  FileSearch,
  BrowseInfo,
  PathCommit,
  FileContent,
  WorkingContent,
  ImageContent,
  FileSearchOptions,
  FileStatus,
  ForgeAccount,
  ForgeRepository,
  GitInfo,
  GPGKey,
  GraphEdge,
  GraphRow,
  Head,
  AutoHealth,
  HealthReport,
  IntegrityReport,
  ReplacementInfo,
  MaintenanceStatus,
  SparseTree,
  DiffHotspots,
  Hotspot,
  HotspotQuery,
  HotspotReport,
  HotspotThresholds,
  Tour,
  TourCoFile,
  TourDir,
  TourMapStatus,
  TourPair,
  TourProposal,
  TourPerson,
  TourQuery,
  Twin,
  BackportCheck,
  BackportCommit,
  BackportManyRequest,
  BackportRequest,
  BackportResult,
  BackportTarget,
  PendingBackport,
  Structure,
  StructureBlock,
  StructureFunction,
  StructureLines,
  StructureMove,
  StructureSpan,
  IgnoreReason,
  IgnoreResult,
  GraphView,
  HistoryQuery,
  Hunk,
  Identity,
  IssueDetails,
  IssueLinks,
  IssueTracker,
  Remote,
  RemoteCheck,
  MoveInput,
  MoveResult,
  IdentityInfo,
  ImagePair,
  LFSDiff,
  LFSLockInfo,
  LFSLockable,
  LFSLocks,
  LFSObject,
  LFSStatus,
  LineCommit,
  LineHistory,
  LineHistoryQuery,
  LineProgress,
  LineSelection,
  LineSpan,
  LogEntry,
  Login,
  Logins,
  LogPage,
  SearchProgress,
  SearchContext,
  FileCount,
  ContextLine,
  LineChange,
  MergeDossier,
  MutationResult,
  MutationRun,
  AbsorbHunk,
  AbsorbPlan,
  ChainRebasePlan,
  StackOutcome,
  StackPlan,
  StackStep,
  StackStepResult,
  FixupPlan,
  MergeOptionsInfo,
  MergeOutcome,
  MergeOutlook,
  MergeParent,
  ApplyOptions,
  ApplyPreview,
  ApplyResult,
  ConfigLine,
  ConfigReport,
  Patch,
  PatchFile,
  PatchInput,
  PatchSource,
  LessonCandidate,
  LessonList,
  Rule,
  MergeQueueList,
  NewAgents,
  SafetyNetOffer,
  SafetyNetSetup,
  PointedElement,
  PointedElements,
  PointSource,
  AgentCLI,
  AgentChoice,
  OperationState,
  FailedPick,
  GitFlowFinish,
  GitFlowSettings,
  QueueCoverage,
  QueueFinding,
  QueueItem,
  QueueReview,
  QueueSmell,
  QueueSmellVerdict,
  QueueTest,
  RelatedTest,
  RelatedTestRun,
  RelatedTests,
  SavedScopeCheck,
  ScopeCheck,
  ScopeFile,
  ScopeItem,
  TestReason,
  RebaseCommit,
  RebasePlan,
  SideIntents,
  SplitPlan,
  SplitCommit,
  SplitRequest,
  ReproWriterResult,
  ReproWriterState,
  RemovedRoutine,
  RoutineInfo,
  RoutineList,
  RoutineService,
  ScheduleForecast,
  ScheduleLimits,
  ScheduleOverview,
  ScheduleOverviewService,
  ScheduleSettingsService,
  ScheduleRecord,
  StartedTask,
  TaskInput,
  TaskQueueService,
  TreeItem,
  TreeListing,
  SplitUnit,
  RebaseRequest,
  RebaseStep,
  RecentRepository,
  Ref,
  Reflog,
  ReflogEntry,
  Repository,
  RiskyConfig,
  SSHKeys,
  Signature,
  SigningConfig,
  SigningInfo,
  SigningKeyResult,
  SigningKeySupport,
  SigningPlan,
  SigningRequest,
  Snapshot,
  SnapshotSettings,
  Stash,
  StashFile,
  Status,
  Submodule,
  SubmoduleDiff,
  SubmoduleRange,
  SubmoduleRequest,
  SubtreeRequest,
  TagDetails,
  TagOnRemote,
  TagInfo,
  ReleasePageInfo,
  ReleasePlan,
  ReleaseRequest,
  ReleaseResult,
  IssueInput,
  IssueResult,
  PullRequestInput,
  PostedComment,
  PullRequestResult,
  RequestAbilities,
  ReviewOutcome,
  PullRequestSupport,
  StarterFiles,
  StarterTemplate,
  StarterTemplates,
  ProjectRequest,
  ProjectPlan,
  ProjectStep,
  ProjectEntry,
  ProjectResult,
  ProjectCatalog,
  ToolStatus,
  RequestInfo,
  RepositoryActivity,
  RunInfo,
  IssueItem,
  RequestItem,
  Group,
  GroupFolder,
  GroupFetch,
  GroupFetchResult,
  ReviewThread,
  ReviewThreads,
  LocalThread,
  LocalThreadStatus,
  AgentNote,
  NoteSuggestion,
  ReadEntry,
  ReadOrder,
  RoundDiffResult,
  ForcePushCommit,
  ForcePushPlan,
  Outgoing,
  OutgoingCommit,
  OutgoingFile,
  SecretFinding,
  SecretHistory,
  SecretScan,
  SemanticReport,
  SemanticSide,
  SemanticWarning,
  TagRequest,
  Terminal,
  TerminalPrompt,
  TestSuggestion,
  UndoItem,
  UpdateStatus,
  VoiceStatus,
  WorktreeGroup,
  WorktreeInfo,
  WorktreeList,
  PlannedTask,
  TaskPlan,
  WorktreeOverlap,
  WorktreeRemoval,
  AgentCleanup,
} from '@bindings/git-client-mx/internal/services';
export type { Release as UpdateRelease } from '@bindings/git-client-mx/internal/update';
export type { CommandEntry } from '@bindings/git-client-mx/internal/git';
export { CIState } from '@bindings/git-client-mx/internal/forge';
export { AttentionKind, CleanupBlock, IgnoreScope, MergeOutlookKind, PatchKind, RiskLevel } from '@bindings/git-client-mx/internal/services';

import type { ActionPreview, PreviewRequest } from '@bindings/git-client-mx/internal/services';
export type { ActionPreview, PreviewRequest, ShadowCommit } from '@bindings/git-client-mx/internal/services';
export { PreviewKind, PreviewOutcome, PreviewState } from '@bindings/git-client-mx/internal/services';

/** De CI-status per commit-hash; een commit zonder status staat er niet in. */
/** Het ritme van een routine: alleen op verzoek, dagelijks (`daily@09:30` na een vast tijdstip), of na elke merge in de hoofdbranch. */
export type RoutineSchedule = '' | 'daily' | `daily@${string}` | 'after_merge';

export type CiStatuses = Partial<Record<string, CIState>>;
/** De handtekening per commit-hash; een commit zonder handtekening staat er niet in. */
export type Signatures = Partial<Record<string, Signature>>;
export type { AuditEntry, ClientChoice, EndpointStatus, FileSelection, GuiState } from '@bindings/git-client-mx/internal/mcp';

/** Waar een actie van een MCP-client bevestigd wordt (mcp.ApprovalApp, ApprovalAsk, ApprovalTrust). */
export type Approval = 'app' | 'ask' | 'trust';

/** De soorten client waarvoor de app een configuratie maakt (ClientClaudeCode en ClientClaudeDesktop in internal/mcp/config.go). */
export type McpConfigKind = 'claudeCode' | 'claudeDesktop' | 'vibe' | 'gemini' | 'codex';
export type { AskpassRequest, ConfirmRequest, GroupFetchProgress, LastCall, ShowRequest, SyncProgress, TerminalExit } from '@bindings/git-client-mx/internal/events';
export { SyncOperation } from '@bindings/git-client-mx/internal/events';
export type { ScaffoldProgress } from '@bindings/git-client-mx/internal/events';
export { ScaffoldState } from '@bindings/git-client-mx/internal/events';
export type { Choice as RecipeChoice, Extra as ProjectExtra, Forge as ProjectForge, Recipe, Tool as ProjectTool } from '@bindings/git-client-mx/internal/scaffold';
export { Goal as ProjectGoal } from '@bindings/git-client-mx/internal/scaffold';
export type {
  AgentBoundary,
  LessonEvent,
  MCPActions,
  QueuedTask,
  TestEnvironment,
  WorktreeSetup,
} from '@bindings/git-client-mx/internal/settings';
export type { Key as SSHKey } from '@bindings/git-client-mx/internal/sshkeys';
import type { Ecosystem as PackageEcosystem, Facts as PackageFacts } from '@bindings/git-client-mx/internal/registry';
import type { PackageCheckPlan, VulnerabilityReport } from '@bindings/git-client-mx/internal/services';
export type { Advisory as VulnerabilityAdvisory, Database as VulnerabilityDatabase } from '@bindings/git-client-mx/internal/osv';
export type { VulnerabilityPackage, VulnerabilityReport } from '@bindings/git-client-mx/internal/services';
export type { Facts as PackageFacts } from '@bindings/git-client-mx/internal/registry';
export type { PackageCheckName, PackageCheckPlan } from '@bindings/git-client-mx/internal/services';
export { Ecosystem as PackageEcosystem, Scripts as PackageScripts, Status as PackageStatus } from '@bindings/git-client-mx/internal/registry';
export type {
  BlockResolution,
  BranchTitle,
  CommitMessage,
  TaskLabel,
  PromptPart,
  PromptPreview,
  FileReasons,
  HistoryAnswer,
  HistorySource,
  Story,
  SplitSuggestion,
  SpecDraft,
  SpecRequest,
  TaskProposal,
  StorySentence,
  TourFolderNote,
  HandoverSummary,
  TourSummary,
  Command as AssistantCommand,
  Confirmation as AssistantConfirmation,
  Event as AssistantEventData,
  Model as AssistantModel,
  Plan as AssistantPlan,
  PlanStep as AssistantPlanStep,
  Status as AssistantStatus,
  SmallThings,
  SmallFunction,
  CloudStatus,
  Finding,
  RestorePoint,
  Review,
  RuleSuggestion,
  Trouble,
} from '@bindings/git-client-mx/internal/assistant';
export { Conversation as SavedConversation, Excerpt as TranscriptExcerpt, Summary as ConversationSummary } from '@bindings/git-client-mx/internal/chatlog';
export { TranscriptStatus } from '@bindings/git-client-mx/internal/services';
export { Class as CommandClass, Severity } from '@bindings/git-client-mx/internal/assistant';
export {
  AgentState,
  BisectPhase,
  BisectVerdict,
  ReproPhase,
  BlameMoves,
  ChangeKind,
  CompareMode,
  ConflictKind,
  ConflictResolution,
  BackportPendingState,
  BackportStatus,
  DiffArea,
  EdgeKind,
  FailedPickKind,
  RoundSource,
  IdentityScope,
  LineKind,
  LoginProblem,
  OperationKind,
  PublishHost,
  PublishInput,
  PublishOwner,
  PublishResult,
  LinkResult,
  PullOutcome,
  PromptState,
  PullStrategy,
  QueueState,
  ReviewState,
  ReleaseBump,
  RebaseAction,
  RefKind,
  ReservedProblem,
  ResetMode,
  SignatureReason,
  SignatureState,
  SigningAction,
  SigningMethod,
  SigningScope,
  ReadGroup,
  ScopeReason,
  SmellKind,
  SnapshotReason,
  RoundState,
  AppErrorKind,
  SubmoduleState,
  SubtreeAction,
  UndoKind,
} from '@bindings/git-client-mx/internal/services';

/** Het forge-deel van een repository op de pagina Across repositories. */
export type AcrossForge = AcrossRepository['forge'];

/** De lokale stand van een repository op de pagina Across repositories. */
export type AcrossLocal = NonNullable<AcrossRepository['local']>;

/** Een lopende aanroep die te annuleren is, zoals een fetch. Annuleren stopt ook git. */
export interface Operation<T> {
  result: Promise<T>;
  cancel(): void;
}

/** Geen sjablonen bij een nieuwe repository. */
const NO_STARTER_FILES: StarterFiles = { gitignore: '', license: '', holder: '', year: 0 };

/**
 * De enige toegang tot de Go-backend. Components en stores praten met deze service, nooit
 * met de gegenereerde bindings: zo zijn ze te testen met een vervangende Backend, en elke
 * fout komt hier als AppError naar buiten.
 */
@Injectable({ providedIn: 'root' })
export class Backend {

  /** Zoekt git op en geeft de versie. */
  gitInfo(): Promise<GitInfo> {

    return call(() => SystemService.GitInfo());
  }

  /** De laatste aanroepen van git door de app, de nieuwste eerst (het commandolog). */
  commandLog(): Promise<CommandEntry[]> {

    return call(() => SystemService.CommandLog());
  }

  /** Maakt het commandolog leeg. */
  clearCommandLog(): Promise<void> {

    return call(() => SystemService.ClearCommandLog());
  }

  /** Per soort melding van het besturingssysteem of ze aan staat. */
  notices(): Promise<AttentionSetting[]> {

    return call(() => NoticeService.Notices());
  }

  /** Zet een soort melding aan of uit. */
  setNotice(kind: AttentionKind, enabled: boolean): Promise<void> {

    return call(() => NoticeService.SetNotice(kind, enabled));
  }

  /**
   * De map die de gebruiker de app via de commandoregel gaf (`git-client-mx .`), of `''`. Elke map komt één keer: daarna
   * is hij weg.
   */
  takeLaunchPath(): Promise<string> {

    return call(() => LaunchService.Take());
  }

  /**
   * De waarschuwing dat het instellingenbestand kapot was en opzijgezet is, of `''`. Elke waarschuwing komt één keer:
   * daarna is hij weg.
   */
  takeSettingsWarning(): Promise<string> {

    return call(() => SettingsWarningService.Take());
  }

  /** De bestanden en hunks van de commits van `from` tot HEAD, om over nieuwe commits te verdelen. */
  splitPlan(root: string, from: string): Promise<SplitPlan> {

    return call(() => OperationService.SplitPlan(root, from));
  }

  /**
   * Bouwt de tekst die naar Claude zou gaan voor een voorstel voor de verdeling van de commits vanaf `from` (ROADMAP 105).
   * `head` is de kop uit het plan; bij een gepushte commit is de fout `pushed_commits`.
   */
  previewSplit(root: string, from: string, head: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewSplit(root, from, head));
  }

  /** Verstuurt de geziene preview en geeft het gecontroleerde voorstel; er verandert niets in de repository. */
  sendSplit(root: string, id: string, excluded: string[]): Operation<SplitSuggestion> {

    return operation(() => AssistantService.SendSplit(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor een spec, of een herziening ervan (ROADMAP 101). */
  previewSpec(root: string, request: SpecRequest): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewSpec(root, request));
  }

  /** Verstuurt de geziene preview en geeft de gecontroleerde spec; er start niets en er verandert niets. */
  sendSpec(root: string, id: string, excluded: string[]): Operation<SpecDraft> {

    return operation(() => AssistantService.SendSpec(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan om een opdracht voor een agent uit te werken. */
  previewBrief(root: string, text: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewBrief(root, text));
  }

  /** Verstuurt de geziene preview en geeft de uitgewerkte opdracht; er start niets en er verandert niets. */
  sendBrief(root: string, id: string, excluded: string[]): Operation<BriefDraft> {

    return operation(() => AssistantService.SendBrief(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan om een spec in taken te splitsen (ROADMAP 101). */
  previewTasks(root: string, spec: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewTasks(root, spec));
  }

  /** Verstuurt de geziene preview en geeft de gecontroleerde taken; er start niets en er verandert niets. */
  sendTasks(root: string, id: string, excluded: string[]): Operation<TaskProposal> {

    return operation(() => AssistantService.SendTasks(root, id, excluded));
  }

  /** Deelt voorgestelde taken in golven zonder overlap in, en zegt wat er van de verwachte paden bestaat of bezet is. */
  planTasks(root: string, tasks: PlannedTask[]): Promise<TaskPlan> {

    return call(() => WorktreeService.PlanTasks(root, tasks));
  }

  /** Vervangt de commits van `request.from` tot HEAD door de verdeling; werkmap en index veranderen niet. */
  splitCommits(root: string, request: SplitRequest): Promise<void> {

    return call(() => OperationService.SplitCommits(root, request));
  }

  /** De rij opdrachten die klaarstaan voor agents, de eerstvolgende eerst. */
  taskQueue(root: string): Promise<QueuedTask[]> {

    return call(() => TaskQueueService.List(root));
  }

  /** Zet een opdracht onderaan de rij. */
  addTask(root: string, input: TaskInput): Promise<QueuedTask> {

    return call(() => TaskQueueService.Add(root, input));
  }

  /** Past een opdracht in de rij aan; hij blijft op zijn plaats. */
  editTask(root: string, id: string, input: TaskInput): Promise<void> {

    return call(() => TaskQueueService.Edit(root, id, input));
  }

  /** Schrapt een opdracht uit de rij. */
  removeTask(root: string, id: string): Promise<void> {

    return call(() => TaskQueueService.Remove(root, id));
  }

  /** Verschuift een opdracht `offset` plaatsen: negatief naar voren, positief naar achteren. */
  moveTask(root: string, id: string, offset: number): Promise<void> {

    return call(() => TaskQueueService.Move(root, id, offset));
  }

  /** Maakt de agent-worktrees voor een opdracht en haalt hem uit de rij; Claude Code starten doet de aanroeper. */
  startQueuedTask(root: string, id: string): Promise<StartedTask> {

    return call(() => TaskQueueService.Start(root, id));
  }

  /** Maakt de wegwerp-worktree van de tegenspeler (68) voor de branch op `path`; Claude Code starten doet de aanroeper. */
  startAdversary(root: string, path: string): Promise<StartedTask> {

    return call(() => AdversaryService.Start(root, path));
  }

  /** Waar de tegenspeler van de branch op `path` staat: niet gestart, bezig, of klaar met uitkomst. */
  adversaryState(root: string, path: string): Promise<AdversaryState> {

    return call(() => AdversaryService.State(root, path));
  }

  /** Controleert nu wat de tegenspeler bracht, ruimt zijn worktree op en geeft de uitkomst. */
  finishAdversary(root: string, path: string): Promise<AdversaryState> {

    return call(() => AdversaryService.Finish(root, path));
  }

  /** Stopt de tegenspeler en ruimt zijn worktree op, zonder uitkomst. */
  discardAdversary(root: string, path: string): Promise<void> {

    return call(() => AdversaryService.Discard(root, path));
  }

  /** Zet de test die de tegenspeler vond als commit op een nieuwe voorstel-branch (adversary/<naam>); de branch van de agent verandert niet. */
  proposeAdversaryTest(root: string, path: string): Promise<AdversaryProposal> {

    return call(() => AdversaryService.Propose(root, path));
  }

  /** De grenzen van de scheduler: agents tegelijk, starts per dag en het nachtvenster, met de standaard ingevuld. */
  scheduleLimits(): Promise<ScheduleLimits> {

    return call(() => ScheduleSettingsService.Limits());
  }

  /** Bewaart de grenzen van de scheduler; een waarde buiten zijn bereik wordt geweigerd. */
  setScheduleLimits(limits: ScheduleLimits): Promise<void> {

    return call(() => ScheduleSettingsService.SetLimits(limits));
  }

  /**
   * De stand van de scheduler: wat er loopt, wat er gepland is en wat er gebeurde. `root` is de open repository (leeg:
   * geen): alleen daarvan staat in `blocked` wat niet vanzelf start.
   */
  scheduleOverview(root: string): Promise<ScheduleOverview> {

    return call(() => ScheduleOverviewService.Overview(root));
  }

  /** De routines van de repository (80), de ingebouwde erbij, met of ze nu kunnen starten. */
  routines(root: string): Promise<RoutineList> {

    return call(() => RoutineService.List(root));
  }

  /** Maakt de agent-worktree voor een routine; Claude Code starten doet de aanroeper. */
  runRoutine(root: string, id: string): Promise<StartedTask> {

    return call(() => RoutineService.Run(root, id));
  }

  /** Past de titel en de opdracht van een routine aan. */
  editRoutine(root: string, id: string, title: string, task: string): Promise<void> {

    return call(() => RoutineService.Edit(root, id, title, task));
  }

  /** Onthoudt dat de gebruiker de nieuwe standaardtekst van een ingebouwde routine zag (`newDefault`); de opdracht blijft. */
  markRoutineDefaultSeen(root: string, id: string): Promise<void> {

    return call(() => RoutineService.MarkDefaultSeen(root, id));
  }

  /** Pauzeert een routine. */
  pauseRoutine(root: string, id: string): Promise<void> {

    return call(() => RoutineService.Pause(root, id));
  }

  /** Hervat een routine, met een schone lei voor de afwijzingen. */
  resumeRoutine(root: string, id: string): Promise<void> {

    return call(() => RoutineService.Resume(root, id));
  }

  /** Voegt een eigen routine toe en geeft zijn ID. */
  addRoutine(root: string, title: string, task: string, schedule: RoutineSchedule): Promise<string> {

    return call(() => RoutineService.Add(root, title, task, schedule));
  }

  /** Schrapt een routine, ook een ingebouwde (die komt terug met `restoreRoutine`); een routine met een open branch weigert. */
  removeRoutine(root: string, id: string): Promise<void> {

    return call(() => RoutineService.Remove(root, id));
  }

  /** Zet een geschrapte ingebouwde routine terug. */
  restoreRoutine(root: string, id: string): Promise<void> {

    return call(() => RoutineService.Restore(root, id));
  }

  /** Stelt het ritme van een routine in: op verzoek, dagelijks of na een merge. */
  setRoutineSchedule(root: string, id: string, schedule: RoutineSchedule): Promise<void> {

    return call(() => RoutineService.SetSchedule(root, id, schedule));
  }

  /** Stelt in hoeveel open routine-branches de repository hoogstens heeft. */
  setRoutineLimit(root: string, limit: number): Promise<void> {

    return call(() => RoutineService.SetMaxOpen(root, limit));
  }

  /** Opent de werkmap waar `path` in ligt; `path` moet absoluut zijn. */
  openRepository(path: string): Promise<Repository> {

    return call(() => RepositoryService.Open(path));
  }

  /** Vertrouwt de risicovolle instellingen (sshCommand, credential.helper, ...) zoals ze nu in de config van de repository staan. */
  configRisks(root: string): Promise<RiskyConfig[]> {

    return call(() => RepositoryService.ConfigRisks(root));
  }

  /** Vertrouwt de risicovolle instellingen zoals ze nu staan. */
  trustConfig(root: string): Promise<void> {

    return call(() => RepositoryService.TrustConfig(root));
  }

  /** Sluit de repository en stopt met volgen. */
  closeRepository(root: string): Promise<void> {

    return call(() => RepositoryService.Close(root));
  }

  /** Het adres van de remote van de repository, zonder wachtwoord of token; leeg zonder remote. */
  remoteUrl(root: string): Promise<string> {

    return call(() => RepositoryService.RemoteURL(root));
  }

  /** De recente repositories, de laatst geopende eerst. */
  recentRepositories(): Promise<RecentRepository[]> {

    return call(() => RepositoryService.Recent());
  }

  /** Haalt een repository uit de recente lijst. */
  forgetRecentRepository(path: string): Promise<void> {

    return call(() => RepositoryService.ForgetRecent(path));
  }

  /**
   * Kloont `url` naar de nieuwe map `name` in `parent`; geeft het pad van die map. Met `options.submodules`
   * ook de submodules (--recurse-submodules), met `blobless` een partial clone (--filter=blob:none) en met
   * `depth` een shallow clone (--depth). De voortgang komt via `onSyncProgress`, met operatie
   * clone. Afbreken ruimt op wat de app maakte.
   */
  cloneRepository(url: string, parent: string, name: string, options: CloneOptions): Operation<string> {

    return operation(() => CloneService.CloneWith(url, parent, name, options));
  }

  /**
   * Maakt een repository in de map `name` in `parent`, met `branch` als eerste branch; geeft het pad.
   * Een bestaande map mag, met zijn bestanden, als het nog geen repository is. `files` zijn de gekozen
   * sjablonen (`.gitignore`, licentie); een bestand dat er al staat, blijft zoals het is.
   */
  initRepository(parent: string, name: string, branch: string, files: StarterFiles = NO_STARTER_FILES): Promise<string> {

    return call(() => CloneService.InitWith(parent, name, branch, files));
  }

  /** De .gitignore-sjablonen en licenties van de app, en de naam uit git als voorstel voor de houder van de licentie. */
  starterTemplates(): Promise<StarterTemplates> {

    return call(() => CloneService.StarterTemplates());
  }

  /** De eerste branch voor een nieuwe repository: init.defaultBranch uit de config, of main. */
  defaultBranch(): Promise<string> {

    return call(() => CloneService.DefaultBranch());
  }

  /** De recepten, programma's, extra's en forges van de wizard New project. */
  projectCatalog(): Promise<ProjectCatalog> {

    return call(() => ScaffoldService.Catalog());
  }

  /** Kijkt welke programma's op deze computer staan; `fresh` vraagt het opnieuw in plaats van de uitkomst van zonet te geven. */
  checkTools(ids: string[], fresh: boolean): Promise<ToolStatus[]> {

    return call(() => ScaffoldService.CheckTools(ids, fresh));
  }

  /** Het plan voor een nieuw project: de stappen met hun commando's en de boom. Er gebeurt nog niets. */
  planProject(request: ProjectRequest): Promise<ProjectPlan> {

    return call(() => ScaffoldService.PlanProject(request));
  }

  /**
   * Maakt een nieuw project zoals `planProject` het liet zien; de voortgang komt als `BackendEvent.ScaffoldProgress`. Annuleren
   * stopt de lopende stap en haalt de map weg.
   */
  createProject(request: ProjectRequest): Operation<ProjectResult> {

    return operation(() => ScaffoldService.CreateProject(request));
  }

  /** Controleert met git fsck of alle objecten er zijn en kloppen; kan minuten duren. */
  checkIntegrity(root: string): Operation<IntegrityReport> {

    return operation(() => HealthService.CheckIntegrity(root));
  }

  /**
   * De gezondheidscontrole van de repository (de Windows-dokter): te lange paden, namen die alleen in
   * hoofdletters verschillen, namen die Windows niet toestaat, regeleinden en grote bestanden.
   */
  checkHealth(root: string): Promise<HealthReport> {

    return call(() => HealthService.Check(root));
  }

  /**
   * Hoe het onderhoud van de repository ervoor staat: `count-objects -v`, core.fsmonitor en
   * core.untrackedCache, `git maintenance` op de achtergrond, en of het een partial clone is.
   */
  maintenanceStatus(root: string): Promise<MaintenanceStatus> {

    return call(() => HealthService.Maintenance(root));
  }

  /** Zet core.fsmonitor aan of uit in de config van de repository, niet globaal. Kan ongedaan. */
  setFSMonitor(root: string, on: boolean): Promise<void> {

    return call(() => HealthService.SetFSMonitor(root, on));
  }

  /** Zet core.untrackedCache aan of uit in de config van de repository, niet globaal. Kan ongedaan. */
  setUntrackedCache(root: string, on: boolean): Promise<void> {

    return call(() => HealthService.SetUntrackedCache(root, on));
  }

  /**
   * `git maintenance start`: onderhoud op de achtergrond. Git zet een planning klaar voor alle
   * repositories met onderhoud; op Windows is dat een geplande taak. Kan ongedaan.
   */
  startMaintenance(root: string): Promise<void> {

    return call(() => HealthService.StartMaintenance(root));
  }

  /** Haalt de repository uit het onderhoud op de achtergrond; de planning gaat weg als hij de laatste was. Kan ongedaan. */
  stopMaintenance(root: string): Promise<void> {

    return call(() => HealthService.StopMaintenance(root));
  }

  /**
   * Draait één keer het onderhoud van git (commit-graph, losse objecten in een pack, packs
   * samenvoegen). Er wordt niets weggegooid. Kan minuten duren, daarom afbreekbaar.
   */
  optimise(root: string): Operation<void> {

    return operation(() => HealthService.Optimise(root));
  }

  /**
   * De mappen van HEAD en de sparse checkout zoals die nu is. In een partial clone kan het wachten zijn
   * op git: afbreekbaar.
   */
  sparseTree(root: string): Operation<SparseTree> {

    return operation(() => HealthService.SparseTree(root));
  }

  /** Checkt alleen `dirs` uit (`git sparse-checkout set --cone`), met alles daarin. Kan ongedaan; afbreekbaar. */
  setSparse(root: string, dirs: string[]): Operation<void> {

    return operation(() => HealthService.SetSparse(root, dirs));
  }

  /** Zet sparse checkout uit: alle bestanden komen terug. Kan ongedaan; afbreekbaar. */
  disableSparse(root: string): Operation<void> {

    return operation(() => HealthService.DisableSparse(root));
  }

  /** Of de repository een partial clone is: git haalt dan ontbrekende objecten op bij een blame of diff (wachten, geen fout). */
  isPartialClone(root: string): Promise<boolean> {

    return call(() => HealthService.IsPartialClone(root));
  }

  /** Zet core.longpaths aan in de config van de repository, niet globaal. */
  enableLongPaths(root: string): Promise<void> {

    return call(() => HealthService.EnableLongPaths(root));
  }

  /**
   * Schrijft `content` als .gitattributes in de werkmap, zonder te committen. `previous` is hoe de
   * controle hem zag; veranderde hij intussen, dan is de fout `health_stale`.
   */
  writeGitattributes(root: string, content: string, previous: string): Promise<void> {

    return call(() => HealthService.WriteGitattributes(root, content, previous));
  }

  /**
   * De gezondheidscontrole voor het openen van een repository, op de achtergrond: een grote
   * repository slaat hij over (`skipped`). Afbreekbaar.
   */
  autoCheckHealth(root: string): Operation<AutoHealth> {

    return operation(() => HealthService.AutoCheck(root));
  }

  /**
   * De hotspots van de repository: per bestand churn, auteurs en fixes uit `git log --numstat`, met een
   * risico-aanwijzing. Afbreekbaar; een grote geschiedenis kost tijd.
   */
  hotspots(root: string, query: HotspotQuery): Operation<HotspotReport> {

    return operation(() => HotspotService.Hotspots(root, query));
  }

  /** De Repository tour: een kaart van de mappen uit de geschiedenis (ROADMAP 79). Afbreekbaar; per HEAD onthouden. */
  repositoryTour(root: string, query: TourQuery): Operation<Tour> {

    return operation(() => TourService.Tour(root, query));
  }

  /** Of ARCHITECTURE.md een kaart van de app bevat en hoe oud die is (ROADMAP 79). Verandert niets. */
  tourMapStatus(root: string): Promise<TourMapStatus> {

    return call(() => TourService.MapStatus(root));
  }

  /** Het voorstel voor ARCHITECTURE.md als diff (ROADMAP 79); de app schrijft het bestand nooit zelf. Afbreekbaar. */
  proposeTourMap(root: string, query: TourQuery): Operation<TourProposal> {

    return operation(() => TourService.Propose(root, query));
  }

  /** De bestanden die vaak in dezelfde commits veranderden als `path` (ROADMAP 79), de meeste commits eerst. */
  fileCoChange(root: string, path: string): Promise<TourCoFile[]> {

    return call(() => TourService.FileCoChange(root, path));
  }

  /** Welke van `paths` hoog of middelhoog staan in de hotspots; voor het label in de diff. */
  diffHotspots(root: string, paths: string[]): Promise<DiffHotspots> {

    return call(() => HotspotService.DiffHotspots(root, paths));
  }

  /** De andere commits met dezelfde wijziging (patch-id) als `hash`: de tweeling na een cherry-pick of rebase (roadmap 85). */
  commitTwins(root: string, hash: string): Promise<Twin[]> {

    return call(() => TwinService.Twins(root, hash));
  }

  /** De takken waar een backport naartoe kan: lokale branches en release-achtige remotes (roadmap 86). */
  backportTargets(root: string): Promise<BackportTarget[]> {

    return call(() => BackportService.Targets(root));
  }

  /** Per commit: heeft de doeltak de wijziging al, en in welke branches zit de commit zelf. Verandert niets. */
  backportCheck(root: string, target: string, commits: string[]): Promise<BackportCheck> {

    return call(() => BackportService.Check(root, target, commits));
  }

  /** Cherry-pickt de commits op een nieuwe branch `backport/<doel>/<naam>` in een wegwerp-worktree. */
  backportRun(root: string, request: BackportRequest): Promise<BackportResult> {

    return call(() => BackportService.Run(root, request));
  }

  /** Dezelfde backport naar meerdere doeltakken, één voor één; met `test` ook het testcommando op elke schone branch. */
  backportRunMany(root: string, request: BackportManyRequest): Promise<BackportResult[]> {

    return call(() => BackportService.RunMany(root, request));
  }

  /** De achtergebleven backports van deze repository: worktrees met een conflict of een afgeronde pick (roadmap 86). */
  backportPending(root: string): Promise<PendingBackport[]> {

    return call(() => BackportService.Pending(root));
  }

  /** Rondt een opgeloste backport af: de worktree gaat weg, de branch blijft. */
  backportFinish(root: string, worktree: string): Promise<void> {

    return call(() => BackportService.Finish(root, worktree));
  }

  /** Breekt een backport af: de cherry-pick, de worktree en de branch gaan weg. */
  backportAbort(root: string, worktree: string): Promise<void> {

    return call(() => BackportService.Abort(root, worktree));
  }

  /** Wat git aan de gestagede of ongestagede wijzigingen herkent: verplaatste bestanden en blokken, en alleen witruimte (roadmap 84). */
  structureWorktree(root: string, staged: boolean): Promise<Structure> {

    return call(() => StructureService.Worktree(root, staged));
  }

  /** Dezelfde herkenning voor de wijzigingen tussen twee commits. */
  structureRange(root: string, from: string, to: string): Promise<Structure> {

    return call(() => StructureService.Range(root, from, to));
  }

  /** Dezelfde herkenning voor één commit, ten opzichte van zijn eerste ouder. */
  structureCommit(root: string, hash: string): Promise<Structure> {

    return call(() => StructureService.Commit(root, hash));
  }

  /**
   * `git add --renormalize .`: gevolgde bestanden opnieuw door de regels van .gitattributes, in de
   * index en zonder te committen. Geeft het aantal bestanden dat in de index veranderde.
   */
  renormalize(root: string): Promise<number> {

    return call(() => HealthService.Renormalize(root));
  }

  /** De status van de werkmap. */
  /**
   * De commits tussen `oldCommit` en `newCommit` in de submodule op `path`: wat de ene meer heeft dan de
   * andere. Alleen lezen; zonder uitgecheckte submodule of met een onbekende commit is `missing` gezet.
   */
  submoduleRange(root: string, path: string, oldCommit: string, newCommit: string): Promise<SubmoduleRange> {

    return call(() => SubmoduleService.Range(root, path, oldCommit, newCommit));
  }

  /** De submodules van `root` op het eerste niveau, met hun commits en toestand. */
  submodules(root: string): Promise<Submodule[]> {

    return call(() => SubmoduleService.List(root));
  }

  /**
   * Haalt de submodules op `paths` op (allemaal bij een lege lijst), initialiseert ze zo nodig en
   * zet ze op de vastgelegde commit. De voortgang komt via `onSyncProgress`, met operatie submodules.
   */
  updateSubmodules(root: string, paths: string[]): Operation<void> {

    return operation(() => SubmoduleService.Update(root, paths));
  }

  /**
   * Voegt een submodule toe en zet die met `.gitmodules` klaar om te committen. De voortgang komt via
   * `onSyncProgress`, met operatie submodules.
   */
  addSubmodule(root: string, request: SubmoduleRequest): Operation<void> {

    return operation(() => SubmoduleService.Add(root, request));
  }

  /** Voegt een repository als map toe, haalt zijn wijzigingen op of stuurt ze terug (git subtree). */
  subtree(root: string, request: SubtreeRequest): Operation<void> {

    return operation(() => SyncService.Subtree(root, request));
  }

  /** Haalt de submodule op `path` weg en zet dat klaar om te committen; zijn repository blijft in `.git/modules`. */
  removeSubmodule(root: string, path: string): Promise<void> {

    return call(() => SubmoduleService.Remove(root, path));
  }

  /**
   * Zet het adres van de submodules op `paths` (allemaal bij een lege lijst) uit `.gitmodules` in de
   * config en in hun remote (`git submodule sync`). Zonder netwerk.
   */
  syncSubmodules(root: string, paths: string[]): Promise<void> {

    return call(() => SubmoduleService.Sync(root, paths));
  }

  /** Of `root` Git LFS gebruikt, en of git-lfs geïnstalleerd is. */
  lfsStatus(root: string): Promise<LFSStatus> {

    return call(() => LFSService.Status(root));
  }

  /**
   * Haalt de LFS-bestanden van de huidige commit op en zet ze in de werkmap, in plaats van de
   * pointers (`git lfs pull`). Dat is een aanroep over het netwerk en kan lang duren.
   */
  lfsPull(root: string): Promise<void> {

    return call(() => LFSService.Pull(root));
  }

  /** De patronen die .gitattributes in de root aan Git LFS geeft. */
  lfsPatterns(root: string): Promise<string[]> {

    return call(() => LFSService.Patterns(root));
  }

  /** `git lfs track`; met `literal` is `pattern` een bestandsnaam. */
  lfsTrack(root: string, pattern: string, literal: boolean): Promise<void> {

    return call(() => LFSService.Track(root, pattern, literal));
  }

  /** Haalt `pattern` uit .gitattributes. */
  lfsUntrack(root: string, pattern: string): Promise<void> {

    return call(() => LFSService.Untrack(root, pattern));
  }

  /**
   * Stuurt de LFS-objecten van de huidige branch naar de LFS-server van zijn remote
   * (`git lfs push`). Dat is een aanroep over het netwerk en kan lang duren.
   */
  lfsPush(root: string): Promise<void> {

    return call(() => LFSService.Push(root));
  }

  /**
   * De lockable LFS-bestanden die alleen-lezen staan (git-lfs zet ze zo zolang ze niet vastliggen).
   * Goedkoop en zonder netwerk; wie een slot heeft, zit in `lfsLocks`.
   */
  lfsLockable(root: string): Promise<LFSLockable> {

    return call(() => LFSService.Lockable(root));
  }

  /**
   * De sloten (Git LFS locks) op de server van de remote. Dat is een aanroep over het netwerk, met
   * een eigen foutcode als de server er niet is of geen locks kent.
   */
  lfsLocks(root: string): Promise<LFSLocks> {

    return call(() => LFSService.Locks(root));
  }

  /** Legt een slot op een bestand: een pad in de repository. */
  lfsLock(root: string, path: string): Promise<void> {

    return call(() => LFSService.Lock(root, path));
  }

  /**
   * Heft een slot op. Zonder `force` weigert het een bestand met ongecommitte wijzigingen
   * (`lfs_unlock_uncommitted`) en een slot van een ander; met `force` gaat het toch.
   */
  lfsUnlock(root: string, id: string, force: boolean): Promise<void> {

    return call(() => LFSService.Unlock(root, id, force));
  }

  status(root: string): Promise<Status> {

    return call(() => ChangesService.Status(root));
  }

  /** Zet wijzigingen in de index. */
  stage(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.Stage(root, paths));
  }

  /** Haalt wijzigingen uit de index. */
  unstage(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.Unstage(root, paths));
  }

  /** Zet gekozen regels van één bestand in de index. */
  stageLines(root: string, path: string, selection: LineSelection[]): Promise<void> {

    return call(() => ChangesService.StageLines(root, path, selection));
  }

  /** Haalt gekozen regels van één bestand uit de index. */
  unstageLines(root: string, path: string, selection: LineSelection[]): Promise<void> {

    return call(() => ChangesService.UnstageLines(root, path, selection));
  }

  /** Zet gekozen regels in de werkmap terug; een kopie van het bestand gaat eerst naar de prullenbak. */
  discardLines(root: string, path: string, selection: LineSelection[]): Promise<void> {

    return call(() => ChangesService.DiscardLines(root, path, selection));
  }

  /** Gooit ongestagede wijzigingen weg; de huidige inhoud gaat naar de prullenbak. */
  discard(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.Discard(root, paths));
  }

  /** De diff van één bestand; met ignoreWhitespace zonder verschillen in witruimte. */
  diff(root: string, path: string, origPath: string, area: DiffArea, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => ChangesService.Diff(root, path, origPath, area, ignoreWhitespace));
  }

  /** Een gewijzigde afbeelding voor en na, als data-URL. */
  images(root: string, path: string, origPath: string, area: DiffArea): Promise<ImagePair> {

    return call(() => ChangesService.Images(root, path, origPath, area));
  }

  /** De regel voor .gitignore die `path` negeert, voor het gekozen bereik; zonder iets te veranderen. */
  ignorePattern(path: string, scope: IgnoreScope): Promise<string> {

    return call(() => ChangesService.IgnorePattern(path, scope));
  }

  /** Zet een regel voor `path` onderaan .gitignore. Gevolgde bestanden die de regel zou negeren, staan in `tracked`. */
  ignoreFile(root: string, path: string, scope: IgnoreScope): Promise<IgnoreResult> {

    return call(() => ChangesService.Ignore(root, path, scope));
  }

  /** De vervangingen van commits (refs/replace). */
  replacements(root: string): Promise<ReplacementInfo[]> {

    return call(() => CommitService.Replacements(root));
  }

  /** Laat git de commit `replacement` tonen waar `original` staat. */
  replaceCommit(root: string, original: string, replacement: string): Promise<void> {

    return call(() => CommitService.Replace(root, original, replacement));
  }

  /** Haalt de vervanging van `original` weg. */
  removeReplacement(root: string, original: string): Promise<void> {

    return call(() => CommitService.RemoveReplacement(root, original));
  }

  /** Haalt bestanden uit de index zonder ze te verwijderen (git rm --cached). */
  stopTracking(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.StopTracking(root, paths));
  }

  /** Negeert lokale wijzigingen in gevolgde bestanden (skip-worktree). */
  skipWorktree(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.SkipWorktree(root, paths));
  }

  /** Laat git de wijzigingen in deze bestanden weer zien. */
  trackAgain(root: string, paths: string[]): Promise<void> {

    return call(() => ChangesService.TrackAgain(root, paths));
  }

  /** De bestanden waarvan git de lokale wijzigingen nu negeert. */
  skippedFiles(root: string): Promise<string[]> {

    return call(() => ChangesService.SkippedFiles(root));
  }

  /** Welke regel uit welk bestand `path` negeert (git check-ignore -v), en of het bestand toch gevolgd wordt. */
  whyIgnored(root: string, path: string): Promise<IgnoreReason> {

    return call(() => ChangesService.WhyIgnored(root, path));
  }

  /** Als commit, maar zonder de hooks pre-commit en commit-msg (git commit --no-verify). */
  commitSkippingHooks(root: string, message: string, amend: boolean): Promise<Head> {

    return call(() => CommitService.CommitSkippingHooks(root, message, amend));
  }

  /** Maakt een commit (of past de laatste aan) en geeft de nieuwe HEAD. */
  commit(root: string, message: string, amend: boolean): Promise<Head> {

    return call(() => CommitService.Commit(root, message, amend));
  }

  /** Als commit, met voor elke mede-auteur een trailer Co-authored-by; `skipHooks` slaat de hooks over. */
  commitWithCoAuthors(root: string, message: string, amend: boolean, skipHooks: boolean, coAuthors: CoAuthor[]): Promise<Head> {

    return call(() => CommitService.CommitWithCoAuthors(root, message, amend, skipHooks, coAuthors));
  }

  /** Als commitWithCoAuthors, met de regel Signed-off-by van de gebruiker (--signoff). */
  commitSignedOff(root: string, message: string, amend: boolean, skipHooks: boolean, coAuthors: CoAuthor[]): Promise<Head> {

    return call(() => CommitService.CommitSignedOff(root, message, amend, skipHooks, coAuthors));
  }

  /** De auteurs uit de recente geschiedenis (git shortlog -sne), zonder de gebruiker zelf, als suggestie voor mede-auteurs. */
  coAuthorSuggestions(root: string): Promise<CoAuthor[]> {

    return call(() => CommitService.CoAuthorSuggestions(root));
  }

  /** Het commitsjabloon (commit.template); leeg als er geen is. */
  commitTemplate(root: string): Promise<string> {

    return call(() => CommitService.Template(root));
  }

  /** Het bericht van de laatste commit; leeg zonder commits. */
  lastCommitMessage(root: string): Promise<string> {

    return call(() => CommitService.LastMessage(root));
  }

  /**
   * Een pagina van de historie, met graph als er niet gefilterd wordt. Met signal is hij af te
   * breken, zoals een trage zoekopdracht in de wijzigingen; dat stopt ook git.
   */
  log(root: string, query: HistoryQuery, offset: number, limit: number, signal?: AbortSignal): Promise<LogPage> {

    const promise = HistoryService.Log(root, query, offset, limit);

    return call(() => (signal === undefined ? promise : promise.cancelOn(signal)));
  }

  /** Welke branches Historie in deze repository verbergt en vastpint, als volledige refnamen. */
  graphView(root: string): Promise<GraphView> {

    return call(() => HistoryService.GraphView(root));
  }

  /** Bewaart welke branches Historie verbergt en vastpint. */
  setGraphView(root: string, view: GraphView): Promise<void> {

    return call(() => HistoryService.SetGraphView(root, view));
  }

  /** De bestanden in een commit waarvan de wijziging past bij een zoekopdracht in de inhoud (HistoryQuery.content). */
  contentMatches(root: string, hash: string, content: string, regex: boolean): Promise<string[]> {

    return call(() => HistoryService.ContentMatches(root, hash, content, regex));
  }

  /** Hoe ver de laatste zoekopdracht in de wijzigingen (HistoryQuery.content) van deze repository is; git zelf geeft geen voortgang. */
  searchProgress(root: string): Promise<SearchProgress> {

    return call(() => HistoryService.SearchProgress(root));
  }

  /** De commits van de gebruiker per dag in het laatste jaar, voor de grafiek op Dossiers; lokaal, zonder de forge. */
  contributions(root: string): Promise<Contributions> {

    return call(() => HistoryService.Contributions(root));
  }

  /** Een commit met volledig bericht en gewijzigde bestanden. */
  commitDetails(root: string, hash: string): Promise<CommitDetails> {

    return call(() => HistoryService.Commit(root, hash));
  }

  /** De diff van één bestand in een commit, ten opzichte van de eerste ouder. */
  commitDiff(root: string, hash: string, path: string, origPath: string, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => HistoryService.CommitDiff(root, hash, path, origPath, ignoreWhitespace));
  }

  /** Een afbeelding voor en na een commit, als data-URL. */
  commitImages(root: string, hash: string, path: string, origPath: string): Promise<ImagePair> {

    return call(() => HistoryService.CommitImages(root, hash, path, origPath));
  }

  /**
   * Vergelijkt twee revisies (branch, tag of hash): de commits aan beide kanten met hun eerste
   * pagina, de merge-base en de gewijzigde bestanden. Met signal af te breken; dat stopt ook git.
   */
  compare(root: string, a: string, b: string, mode: CompareMode, signal?: AbortSignal): Promise<Comparison> {

    const promise = HistoryService.Compare(root, a, b, mode);

    return call(() => (signal === undefined ? promise : promise.cancelOn(signal)));
  }

  /** Een volgende pagina van een vergelijking: wat in `to` zit en niet in `from`, met de hashes uit compare. */
  compareCommits(root: string, from: string, to: string, offset: number, limit: number): Promise<LogPage> {

    return call(() => HistoryService.CompareCommits(root, from, to, offset, limit));
  }

  /** De diff van één bestand tussen twee commits van een vergelijking (`from` en B). */
  compareDiff(root: string, from: string, to: string, path: string, origPath: string, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => HistoryService.CompareDiff(root, from, to, path, origPath, ignoreWhitespace));
  }

  /** Een afbeelding in de twee commits van een vergelijking, als data-URL. */
  compareImages(root: string, from: string, to: string, path: string, origPath: string): Promise<ImagePair> {

    return call(() => HistoryService.CompareImages(root, from, to, path, origPath));
  }

  /**
   * Per regel wie hem het laatst veranderde: op commit rev, of met een lege rev in de werkmap. Met
   * de keuzes uit de toolbar: commits uit `.git-blame-ignore-revs` overslaan, verplaatste regels volgen.
   */
  blame(root: string, path: string, rev: string, options: BlameOptions): Promise<Blame> {

    return call(() => HistoryService.BlameWith(root, path, rev, options));
  }

  /** De mappen en bestanden direct in map `dir` van commit `hash` (volledige hash; `''` is de root). */
  browseTree(root: string, hash: string, dir: string): Promise<TreeListing> {

    return call(() => BrowseService.List(root, hash, dir));
  }

  /** Een bestand zoals het in commit `hash` stond; een binair of te groot bestand komt zonder tekst. */
  browseFile(root: string, hash: string, path: string): Promise<FileContent> {

    return call(() => BrowseService.File(root, hash, path));
  }

  /** Een bestand zoals het nu in de werkmap staat, om te bewerken. */
  workingFile(root: string, path: string): Promise<WorkingContent> {

    return call(() => BrowseService.WorkingFile(root, path));
  }

  /** Een afbeelding zoals ze in commit `hash` stond, als data-URL. */
  browseImage(root: string, hash: string, path: string): Promise<ImageContent> {

    return call(() => BrowseService.Image(root, hash, path));
  }

  /** Een afbeelding zoals ze nu in de werkmap staat, als data-URL. */
  workingImage(root: string, path: string): Promise<ImageContent> {

    return call(() => BrowseService.WorkingImage(root, path));
  }

  /** Schrijft `text` naar de werkmap, als het bestand nog `version` is; anders `stale_file`. */
  saveFile(root: string, path: string, text: string, version: string): Promise<WorkingContent> {

    return call(() => BrowseService.SaveFile(root, path, text, version));
  }

  /** Volgt een bestand in de werkmap, tot `unwatchFile` of een volgende `watchFile`; zie `onFileChanged`. */
  watchFile(root: string, path: string): Promise<void> {

    return call(() => BrowseService.WatchFile(root, path));
  }

  unwatchFile(root: string, path: string): Promise<void> {

    return call(() => BrowseService.UnwatchFile(root, path));
  }

  /**
   * Opent een bestand zoals het in commit `hash` stond als alleen-lezen kopie in de editor van de gebruiker. `editor` is de
   * commandoregel uit de instellingen; leeg opent het programma dat het systeem voor dit bestandstype kent.
   */
  openInEditor(root: string, hash: string, path: string, editor: string): Promise<void> {

    return call(() => BrowseService.OpenInEditor(root, hash, path, editor));
  }

  /** Opent bestand `path` uit de werkmap in de editor van de gebruiker: het echte bestand, om te bewerken. */
  openWorkingFile(root: string, path: string, editor: string): Promise<void> {

    return call(() => BrowseService.OpenWorkingFile(root, path, editor));
  }

  /**
   * Zet bestand of map `path` van de werkmap in de prullenbak. Git ziet het daarna als verwijderd bij Changes; stagen en
   * committen doet de gebruiker zelf.
   */
  deleteWorkingPath(root: string, path: string): Promise<void> {

    return call(() => BrowseService.Delete(root, path));
  }

  /**
   * Maakt een leeg bestand `name` in de map `dir` van de werkmap (`''` is de root); `name` mag een relatief pad zijn.
   * Het pad moet binnen de projectmap blijven en mag niet al bestaan. Git ziet het daarna als nieuw bestand bij Changes.
   */
  createFile(root: string, dir: string, name: string): Promise<void> {

    return call(() => BrowseService.CreateFile(root, dir, name));
  }

  /** Toont `path` in Verkenner (`''` is de root): een map wordt geopend, een bestand komt gemarkeerd in zijn map. */
  showInExplorer(root: string, path: string): Promise<void> {

    return call(() => BrowseService.ShowInExplorer(root, path));
  }

  /** Opent een terminalvenster buiten de app in `path` (`''` is de root); bij een bestand in zijn map. */
  openTerminalWindow(root: string, path: string): Promise<void> {

    return call(() => BrowseService.OpenTerminalWindow(root, path));
  }

  /** Opent een gewone shell in `path` (`''` is de root) in een terminal in de app zelf; bij een bestand in zijn map. */
  openTerminalInApp(root: string, path: string): Promise<Terminal> {

    return call(() => BrowseService.OpenTerminalInApp(root, path));
  }

  /**
   * Opent beide kanten van een bestand als alleen-lezen kopie in de diff-tool. `tool` is de commandoregel uit de instellingen, met
   * de plaatshouders {local} (oud) en {remote} (nieuw). Een kant met een leeg `path` is een leeg bestand; `rev` ':' is de index en
   * leeg de werkmap.
   */
  openDiffTool(root: string, tool: string, old: DiffSide, updated: DiffSide): Promise<void> {

    return call(() => DiffToolService.OpenDiff(root, tool, old, updated));
  }

  /**
   * Lost een conflict op in de merge-tool uit de instellingen (met {base}, {local}, {remote} en {merged}) en wacht tot de tool
   * sluit. Het bestand verandert niet: bewaar het resultaat met `saveConflict` als de gebruiker het wil gebruiken.
   */
  openMergeTool(root: string, tool: string, path: string): Promise<MergeToolResult> {

    return call(() => DiffToolService.OpenMerge(root, tool, path));
  }

  /** Waar commit `hash` staat ten opzichte van HEAD, en de laatste commits van `item` (een bestand of map; `''` is alles). */
  browseInfo(root: string, hash: string, item: string): Promise<BrowseInfo> {

    return call(() => BrowseService.Info(root, hash, item));
  }

  /** Zet bestand `path` in de werkmap terug zoals het in commit `hash` stond; ongedaan te maken. */
  restoreFile(root: string, hash: string, path: string): Promise<void> {

    return call(() => BrowseService.Restore(root, hash, path));
  }

  /** Schrijft bestand `path` zoals het in commit `hash` stond naar `file` (uit de opslaan-dialoog). */
  saveFileCopy(root: string, hash: string, path: string, file: string): Promise<void> {

    return call(() => BrowseService.SaveCopy(root, hash, path, file));
  }

  /**
   * Zoekt in de bestanden van de repository van `root`, of met `options.all` ook in de andere open en recente
   * repositories (git grep); afbreekbaar.
   */
  searchFiles(root: string, options: FileSearchOptions): Operation<FileSearch> {

    return operation(() => SearchService.Files(root, options));
  }

  /** De regels rond een treffer in zijn bestand (in de werkmap van `repository`), met wie die regel het laatst veranderde. */
  searchContext(root: string, repository: string, path: string, line: number): Promise<SearchContext> {

    return call(() => SearchService.Context(root, repository, path, line));
  }

  /** De commits die precies deze regels of deze functie veranderden (`git log -L`); afbreekbaar, want dat kan duren. */
  lineHistory(root: string, query: LineHistoryQuery): Operation<LineHistory> {

    return operation(() => HistoryService.LineHistory(root, query));
  }

  /** Hoeveel commits de laatste `lineHistory` van deze repository tot nu toe vond; git geeft geen totaal, dus alleen deze teller. */
  lineHistoryProgress(root: string): Promise<LineProgress> {

    return call(() => HistoryService.LineHistoryProgress(root));
  }

  /**
   * Regels van een bestand zoals ze in de index staan, omgerekend naar HEAD: voor de geschiedenis van een
   * verwijderde regel in een ongestagede diff van een bestand met ook gestagede wijzigingen. Een regel die
   * zelf gestaged is, heeft er geen en geeft `not_found`.
   */
  indexLinesAtHead(root: string, path: string, start: number, end: number): Promise<LineSpan> {

    return call(() => HistoryService.IndexLinesAtHead(root, path, start, end));
  }

  /** Lost & found: waar HEAD en de lokale branches de laatste tijd stonden, met de verloren commits. */
  reflog(root: string): Promise<Reflog> {

    return call(() => HistoryService.Reflog(root));
  }

  /** Het vangnet: de snapshots van ongecommit werk van alle worktrees, de nieuwste eerst. */
  snapshots(root: string): Promise<Snapshot[]> {

    return call(() => SnapshotService.List(root));
  }

  /** Maakt nu een snapshot van de werkmap; onwaar als er niets nieuws te bewaren was. */
  takeSnapshot(root: string): Promise<boolean> {

    return call(() => SnapshotService.Take(root));
  }

  /**
   * Spoelt de bestanden van de worktree terug naar een snapshot van vóór een opdracht aan de agent:
   * wat sindsdien veranderde gaat terug, wat erbij kwam gaat weg. Commits blijven staan; is HEAD
   * sindsdien verschoven, dan is de fout rewind_head_moved. Geeft de paden die terugkwamen.
   */
  rewindSnapshot(root: string, worktree: string, hash: string): Promise<string[]> {

    return call(() => SnapshotService.Rewind(root, worktree, hash));
  }

  /**
   * Zet de bestanden van een snapshot terug in de werkmap, na eerst de huidige stand te bewaren.
   * Zou dat eigen werk overschrijven, dan is de fout snapshot_conflict met de paden. Geeft de
   * paden die terugkwamen.
   */
  restoreSnapshot(root: string, hash: string): Promise<string[]> {

    return call(() => SnapshotService.Restore(root, hash));
  }

  /**
   * Terug naar de stand van een groene ronde (115): `hash` is de snapshot van die ronde. Committe de agent sindsdien, dan gaat de
   * branch eerst terug (reset mixed, in Ongedaan maken), maar nooit over een commit die al op een remote staat (green_published).
   * Geeft de paden die terugkwamen.
   */
  backToGreen(root: string, worktree: string, hash: string): Promise<string[]> {

    return call(() => SnapshotService.BackToGreen(root, worktree, hash));
  }

  /** Gooit één snapshot weg; dat kan niet ongedaan gemaakt worden. */
  deleteSnapshot(root: string, hash: string): Promise<void> {

    return call(() => SnapshotService.Delete(root, hash));
  }

  /** Hoe vaak de app een snapshot maakt (minuten) en hoe lang hij hem bewaart (dagen). */
  snapshotSettings(): Promise<SnapshotSettings> {

    return call(() => SnapshotService.Settings());
  }

  /** Bewaart het interval (1 tot 120 minuten) en de bewaartijd (1 tot 90 dagen). */
  setSnapshotSettings(intervalMinutes: number, keepDays: number): Promise<void> {

    return call(() => SnapshotService.SetSettings(intervalMinutes, keepDays));
  }

  /**
   * De CI-status van commits (volledige hashes), van de forge achter de remote. Alleen commits met
   * een status staan erin; zonder forge, verbinding of toegang is het antwoord leeg.
   */
  ciStatuses(root: string, hashes: string[]): Promise<CiStatuses> {

    return call(() => ForgeService.CIStatuses(root, hashes));
  }

  /** De pagina op de forge met de CI van een gepubliceerde commit; leeg zonder forge die de app kent. */
  ciCommitUrl(root: string, hash: string): Promise<string> {

    return call(() => ForgeService.CommitURL(root, hash));
  }

  /** De pagina op de forge van een bestand of map zoals het in commit `hash` stond; leeg zonder forge die de app kent. */
  fileUrl(root: string, hash: string, item: string, folder: boolean): Promise<string> {

    return call(() => ForgeService.FileURL(root, hash, item, folder));
  }

  /**
   * Het diagnosepakket als tekst, voor de repository van `root` als dat een open repository is (anders `''`). Geen paden,
   * namen of tokens; de gebruiker leest het en verstuurt het zelf.
   */
  diagnostics(root: string): Promise<string> {

    return call(() => DiagnosticsService.Report(root));
  }

  /** De sjablonen om verwijzingen als `#123` en `PROJ-45` klikbaar te maken: die van de forge en de ingestelde trackers. */
  issueLinks(root: string): Promise<IssueLinks> {

    return call(() => IssueService.Links(root));
  }

  /** Leest een issue bij de forge van de remote (GitHub, GitLab, Forgejo of Codeberg): titel, stand en beschrijving. */
  issueDetails(root: string, number: number): Promise<IssueDetails> {

    return call(() => IssueService.Details(root, number));
  }

  /** Leest een issue bij een tracker buiten de forge (Jira of Linear, met de sleutel uit de kluis): titel, stand en beschrijving. */
  trackerDetails(root: string, key: string): Promise<IssueDetails> {

    return call(() => IssueService.TrackerDetails(root, key));
  }

  /** De remotes van de repository met hun adressen (zonder wachtwoord of token), op naam. */
  remotes(root: string): Promise<Remote[]> {

    return call(() => RemoteService.List(root));
  }

  /** Voegt een remote toe, zonder iets op te halen; geeft de lijst daarna. */
  addRemote(root: string, name: string, address: string): Promise<Remote[]> {

    return call(() => RemoteService.Add(root, name, address));
  }

  /** Hernoemt een remote, met zijn remote branches en upstreams; geeft de lijst daarna. */
  renameRemote(root: string, oldName: string, newName: string): Promise<Remote[]> {

    return call(() => RemoteService.Rename(root, oldName, newName));
  }

  /** Wijzigt het adres van een remote; geeft de lijst daarna. */
  setRemoteUrl(root: string, name: string, address: string): Promise<Remote[]> {

    return call(() => RemoteService.SetURL(root, name, address));
  }

  /** Maakt een remote de standaard voor branches zonder upstream; leeg haalt de standaard weg. Geeft de lijst daarna. */
  setDefaultRemote(root: string, name: string): Promise<Remote[]> {

    return call(() => RemoteService.SetDefault(root, name));
  }

  /**
   * Verhuist een remote naar een andere host: aanmaken (met het token), alles pushen zonder te forceren, en pas dan het adres
   * omzetten. Wat onderweg misgaat staat in `problem`, met wat er al gebeurd was.
   */
  moveRemote(root: string, input: MoveInput): Promise<MoveResult> {

    return call(() => ForgeService.MoveRemote(root, input));
  }

  /** Geeft een remote een eigen push-adres; leeg haalt het weg. Geeft de lijst daarna. */
  setRemotePushUrl(root: string, name: string, address: string): Promise<Remote[]> {

    return call(() => RemoteService.SetPushURL(root, name, address));
  }

  /**
   * Vraagt de server achter een adres welke branches er zijn en welke de standaard is (git ls-remote), zonder iets toe te
   * voegen of op te halen. Een server die niet antwoordt is geen fout: dan zegt `problem` waarom.
   */
  checkRemote(root: string, address: string): Promise<RemoteCheck> {

    return call(() => RemoteService.Check(root, address));
  }

  /** Laat een lokale branch een remote branch volgen, zoals main → upstream/main. */
  followRemote(root: string, branch: string, upstream: string): Promise<void> {

    return call(() => RemoteService.Follow(root, branch, upstream));
  }

  /** Verwijdert een remote met zijn remote branches en upstreams; geeft de lijst daarna. */
  removeRemote(root: string, name: string): Promise<Remote[]> {

    return call(() => RemoteService.Remove(root, name));
  }

  /** Bewaart de trackers van de repository in deze volgorde en geeft de lijst terug. */
  saveIssueTrackers(root: string, trackers: IssueTracker[]): Promise<IssueTracker[]> {

    return call(() => IssueService.SaveTrackers(root, trackers));
  }

  /** Het sjabloon voor een pull of merge request, gelezen uit de basis-branch; leeg zonder sjabloon. */
  pullRequestTemplate(root: string, base: string): Promise<string> {

    return call(() => ForgeService.PullRequestTemplate(root, base));
  }

  /** Of de forge achter de remote een pull of merge request kan maken, en hoe hij het noemt. */
  pullRequestSupport(root: string): Promise<PullRequestSupport> {

    return call(() => ForgeService.PullRequestSupport(root));
  }

  /**
   * De stand van de pull of merge request met `branch` als bron: titel, status, reviewers, checks en of hij te mergen is.
   * Alleen lezen; `supported` is onwaar bij een forge die de app niet kan lezen.
   */
  pullRequestStatus(root: string, branch: string): Promise<RequestInfo> {

    return call(() => ForgeService.PullRequestStatus(root, branch));
  }

  /**
   * De laatste runs van CI, en de open issues en pull requests, van de forge achter de remote. Alleen lezen. Een lijst kan leeg zijn
   * omdat er niets is of omdat de app er niet bij kan; `reason` zegt dan welk van de twee.
   */
  repositoryActivity(root: string): Promise<RepositoryActivity> {

    return call(() => ForgeService.RepositoryActivity(root));
  }

  /**
   * Laat de backend de forge achter de remote pollen en `onForgeChanged` melden als de runs, issues of pull requests
   * veranderen. Doet niets als er al een poller is: de aanroeper telt zelf wie meekijkt en roept `unwatchActivity` aan
   * als dat er niemand meer is.
   */
  watchActivity(root: string): Promise<void> {

    return call(() => ForgeService.WatchActivity(root));
  }

  /** Stopt de poller van `watchActivity`. */
  unwatchActivity(root: string): Promise<void> {

    return call(() => ForgeService.UnwatchActivity(root));
  }

  /** Laat de poller een tijd lang snel vragen, en nu meteen: na een push wil je weten wanneer de run begint. */
  boostActivity(root: string): Promise<void> {

    return call(() => ForgeService.BoostActivity(root));
  }

  /** Maakt een issue op de forge achter de remote: een titel en een beschrijving, de rest doet de forge. */
  createIssue(root: string, input: IssueInput): Promise<IssueResult> {

    return call(() => ForgeService.CreateIssue(root, input));
  }

  /** Sluit een issue op de forge achter de remote, met een reactie erbij als `comment` niet leeg is. */
  closeIssue(root: string, number: number, comment: string): Promise<IssueResult> {

    return call(() => ForgeService.CloseIssue(root, number, comment));
  }

  /** Zet een reactie in Markdown onder een issue op de forge achter de remote; labels en toewijzing blijven bij de forge. */
  commentOnIssue(root: string, number: number, body: string): Promise<PostedComment> {

    return call(() => ForgeService.CommentOnIssue(root, number, body));
  }

  /** Hoe de forge deze repository laat mergen: alleen de manieren die hij toestaat. Alleen lezen. */
  mergeOptions(root: string): Promise<MergeOptionsInfo> {

    return call(() => ForgeService.MergeOptions(root));
  }

  /**
   * Merget request `number` op de forge met `method` (`merge`, `squash` of `rebase`). `expectedSha` is de tip die de gebruiker zag. Vraag eerst om
   * een bevestiging: dit verandert de forge. Een weigering komt als `forge_rejected` met de reden in `detail`.
   */
  mergeRequest(root: string, number: number, method: string, expectedSha: string): Promise<MergeOutcome> {

    return call(() => ForgeService.MergeRequest(root, number, method, expectedSha));
  }

  /** Haalt de bronbranch van een gemergede request weg op de forge. */
  deleteRequestBranch(root: string, branch: string): Promise<void> {

    return call(() => ForgeService.DeleteRequestBranch(root, branch));
  }

  /** Wat de app op de forge achter de remote met een request kan doen, en wat de forge niet kan. Doet geen verzoek. */
  requestAbilities(root: string): Promise<RequestAbilities> {

    return call(() => ForgeService.RequestAbilities(root));
  }

  /** Zet een algemene reactie onder request `number` op de forge. Vraag eerst om een bevestiging: dit verandert de forge. */
  commentOnRequest(root: string, number: number, body: string): Promise<PostedComment> {

    return call(() => ForgeService.CommentOnRequest(root, number, body));
  }

  /** Antwoordt op gesprek `threadId` (zoals `reviewThreads` het gaf) van request `number` op de forge. Vraag eerst om een bevestiging. */
  replyToThread(root: string, number: number, threadId: string, body: string): Promise<PostedComment> {

    return call(() => ForgeService.ReplyToThread(root, number, threadId, body));
  }

  /**
   * Geeft een oordeel over request `number` op de forge: `approve` of `changes` (met een toelichting). `expectedSha` is de tip die de
   * gebruiker zag. Vraag eerst om een bevestiging. GitLab kent `changes` niet: dan komt `forge_rejected` met uitleg.
   */
  reviewRequest(root: string, number: number, verdict: string, body: string, expectedSha: string): Promise<ReviewOutcome> {

    return call(() => ForgeService.ReviewRequest(root, number, verdict, body, expectedSha));
  }

  /**
   * Zet een reactie bij de regels `line` tot en met `endLine` (0: één regel) van `path` in de diff van request `number`, aan de kant `side`
   * (`new` of `old`). `expectedSha` is de tip die de gebruiker zag. Vraag eerst om een bevestiging. Staat de regel niet in de diff van de
   * forge, dan komt `forge_rejected` met zijn reden.
   */
  commentOnLine(
    root: string,
    number: number,
    path: string,
    line: number,
    endLine: number,
    side: string,
    body: string,
    expectedSha: string,
  ): Promise<PostedComment> {

    return call(() => ForgeService.CommentOnLine(root, number, path, line, endLine, side, body, expectedSha));
  }

  /** Pusht de branch en maakt er bij de forge een pull of merge request van. */
  createPullRequest(root: string, input: PullRequestInput): Promise<PullRequestResult> {

    return call(() => ForgeService.CreatePullRequest(root, input));
  }

  /** Wat er bij Release… te kiezen valt: de volgende versies, de release-notes en of CI groen is. */
  releasePlan(root: string): Promise<ReleasePlan> {

    return call(() => ReleaseService.Plan(root));
  }

  /** Maakt de tag op HEAD en pusht hem naar de remote. */
  createRelease(root: string, request: ReleaseRequest): Promise<ReleaseResult> {

    return call(() => ReleaseService.Create(root, request));
  }

  /**
   * De handtekening van commits (volledige hashes); een commit zonder handtekening staat er niet in.
   * Alleen voor de commits in beeld: per ondertekende commit start git ssh-keygen of gpg.
   */
  signatures(root: string, hashes: string[]): Promise<Signatures> {

    return call(() => SigningService.Signatures(root, hashes));
  }

  /**
   * De handtekening van tags (op naam); een tag zonder handtekening staat er niet in. Per
   * ondertekende tag start git ssh-keygen of gpg.
   */
  tagSignatures(root: string, names: string[]): Promise<Signatures> {

    return call(() => SigningService.TagSignatures(root, names));
  }

  /** Branches, tags en remotes. */
  branches(root: string): Promise<BranchList> {

    return call(() => BranchService.List(root));
  }

  /** Wisselt naar een lokale branch. */
  switchBranch(root: string, name: string): Promise<void> {

    return call(() => BranchService.Switch(root, name));
  }

  /** Wisselt naar een remote branch via een lokale die hem volgt; geeft de naam daarvan. */
  checkoutRemote(root: string, remoteBranch: string): Promise<string> {

    return call(() => BranchService.CheckoutRemote(root, remoteBranch));
  }

  /** Maakt een branch op startPoint (leeg is HEAD), en wisselt er met checkout naartoe. */
  createBranch(root: string, name: string, startPoint: string, checkout: boolean): Promise<void> {

    return call(() => BranchService.Create(root, name, startPoint, checkout));
  }

  /** Zet HEAD los op een commit. */
  checkoutCommit(root: string, hash: string): Promise<void> {

    return call(() => BranchService.CheckoutCommit(root, hash));
  }

  /** Zet de huidige branch op een commit: soft, mixed of hard. */
  reset(root: string, hash: string, mode: ResetMode): Promise<void> {

    return call(() => BranchService.Reset(root, hash, mode));
  }

  /** Maakt een tag op een commit: licht, geannoteerd (met bericht) of ondertekend. */
  createTag(root: string, request: TagRequest): Promise<void> {

    return call(() => BranchService.CreateTag(root, request));
  }

  /** Verwijdert de lokale tag; op de remotes blijft hij staan. */
  deleteTag(root: string, name: string): Promise<void> {

    return call(() => BranchService.DeleteTag(root, name));
  }

  /** Pusht een tag naar `remote`, zonder een andere tag met die naam te overschrijven. */
  pushTag(root: string, remote: string, name: string): Promise<void> {

    return call(() => BranchService.PushTag(root, remote, name));
  }

  /** Vraagt `remote` waar de tag daar staat. */
  remoteTag(root: string, remote: string, name: string): Promise<TagOnRemote> {

    return call(() => BranchService.RemoteTag(root, remote, name));
  }

  /** Verwijdert de tag op `remote`, alleen als hij daar nog naar `expect` wijst. */
  deleteRemoteTag(root: string, remote: string, name: string, expect: string): Promise<void> {

    return call(() => BranchService.DeleteRemoteTag(root, remote, name, expect));
  }

  /** De details van een tag: commit, bericht en tagger. De handtekening staat bij tagSignatures. */
  tagDetails(root: string, name: string): Promise<TagDetails> {

    return call(() => BranchService.TagDetails(root, name));
  }

  /** Ondertekent een bestaande tag achteraf: de naam gaat naar een ondertekend tag-object op dezelfde commit. */
  signTag(root: string, name: string, message: string): Promise<void> {

    return call(() => BranchService.SignTag(root, name, message));
  }

  /** Hernoemt een lokale branch. */
  renameBranch(root: string, from: string, to: string): Promise<void> {

    return call(() => BranchService.Rename(root, from, to));
  }

  /** De lokale branches die weg kunnen: gemergede en die waarvan de remote weg is, met wat er verloren zou gaan. */
  cleanupPlan(root: string): Promise<CleanupPlan> {

    return call(() => BranchService.CleanupPlan(root));
  }

  /** Haalt de lokale branches weg, elk met zijn eigen Ongedaan maken; wat niet lukt, staat in `failed`. */
  deleteBranches(root: string, names: string[]): Promise<CleanupResult> {

    return call(() => BranchService.DeleteBranches(root, names));
  }

  /** Verwijdert een lokale branch; zonder force alleen als hij nergens commits mee verliest. */
  deleteBranch(root: string, name: string, force: boolean): Promise<void> {

    return call(() => BranchService.Delete(root, name, force));
  }

  /** Verwijdert branch `name` op `remote` (git push --delete); de remote-tracking branch gaat mee weg. */
  deleteRemoteBranch(root: string, remote: string, name: string): Promise<void> {

    return call(() => BranchService.DeleteRemote(root, remote, name));
  }

  /** Haalt alle remotes op. */
  fetch(root: string): Operation<void> {

    return operation(() => SyncService.Fetch(root));
  }

  /** Of `root` een shallow clone is. */
  shallow(root: string): Promise<boolean> {

    return call(() => SyncService.Shallow(root));
  }

  /** Haalt `depth` commits meer historie op, of met 0 alles. De voortgang is die van een fetch. */
  deepen(root: string, depth: number): Operation<void> {

    return operation(() => SyncService.Deepen(root, depth));
  }

  /** Haalt één remote op; remote branches die op de server weg zijn, gaan hier ook weg. */
  fetchRemote(root: string, remote: string): Operation<void> {

    return operation(() => SyncService.FetchRemote(root, remote));
  }

  /**
   * Haalt alle remotes op zonder iets te vragen, voor vanzelf ophalen. Een remote waarvan de server niet antwoordt,
   * staat in `offline` in plaats van een fout te geven; `fetched` is onwaar zonder remotes.
   */
  fetchInBackground(root: string): Promise<BackgroundFetch> {

    return call(() => SyncService.FetchInBackground(root));
  }

  /** Haalt de upstream op en brengt de huidige branch bij. */
  pull(root: string, strategy: PullStrategy, remember: boolean): Operation<PullOutcome> {

    return operation(() => SyncService.Pull(root, strategy, remember));
  }

  /** Pusht de huidige branch. */
  push(root: string): Operation<void> {

    return operation(() => SyncService.Push(root));
  }

  /** Wat er met een push van de huidige branch meegaat: de commits, de bestanden, en wat op een geheim lijkt. */
  outgoing(root: string): Promise<Outgoing> {

    return call(() => SyncService.Outgoing(root));
  }

  /** Pusht de huidige branch naar dezelfde naam op `remote`, zonder de upstream te veranderen. */
  pushTo(root: string, remote: string): Operation<void> {

    return operation(() => SyncService.PushTo(root, remote));
  }

  /** Haalt de remote op en zegt wat een force push van de huidige branch zou weggooien. */
  forcePushPlan(root: string): Operation<ForcePushPlan> {

    return operation(() => SyncService.ForcePushPlan(root));
  }

  /** Forceert de upstream naar `head`, alleen als de remote branch nog op `expect` staat. */
  forcePush(root: string, head: string, expect: string): Operation<void> {

    return operation(() => SyncService.ForcePush(root, head, expect));
  }

  /** Pusht de huidige branch tot en met commit `hash`; de commits erna blijven hier. */
  pushUpTo(root: string, hash: string): Operation<void> {

    return operation(() => SyncService.PushUpTo(root, hash));
  }

  /** Merget een branch, remote branch of tag in de huidige branch; met noFF altijd een merge-commit. */
  merge(root: string, ref: string, noFF: boolean): Promise<void> {

    return call(() => OperationService.Merge(root, ref, noFF));
  }

  /** Als merge, waarbij botsende regels van `side` komen: "ours" of "theirs" (-X). */
  mergeFavoring(root: string, ref: string, noFF: boolean, side: string): Promise<void> {

    return call(() => OperationService.MergeFavoring(root, ref, noFF, side));
  }

  /** Het voorgestelde bericht voor een squash merge van `ref` in `into`; leeg als er niets te mergen is. */
  squashMessage(root: string, ref: string, into: string): Promise<string> {

    return call(() => OperationService.SquashMessage(root, ref, into));
  }

  /** Zet alles van `ref` als één commit op de huidige branch. */
  squashMerge(root: string, ref: string, message: string): Promise<void> {

    return call(() => OperationService.SquashMerge(root, ref, message));
  }

  /** De commits waar de gestagede wijzigingen in kunnen opgaan, met de suggestie uit blame. */
  fixupPlan(root: string): Promise<FixupPlan> {

    return call(() => OperationService.FixupPlan(root));
  }

  /** Maakt van de gestagede wijzigingen een fixup! voor `target` en voegt hem samen met die commit. */
  fixup(root: string, target: string, head: string, allowPushed: boolean): Promise<void> {

    return call(() => OperationService.Fixup(root, target, head, allowPushed));
  }

  /** Per gestagede hunk de commit waarin hij opgaat, of waarom hij blijft staan. */
  absorbPlan(root: string): Promise<AbsorbPlan> {

    return call(() => OperationService.AbsorbPlan(root));
  }

  /** Neemt elke gestagede hunk op in de commit die zijn regels het laatst veranderde (fixup! en autosquash). */
  absorb(root: string, head: string, allowPushed: boolean): Promise<void> {

    return call(() => OperationService.Absorb(root, head, allowPushed));
  }

  /** Voorspelt wat een merge van `ref` in de huidige branch zou doen, zonder iets te veranderen. */
  predictMerge(root: string, ref: string): Promise<MergeOutlook> {

    return call(() => OperationService.PredictMerge(root, ref));
  }

  /** Wat een merge, rebase, cherry-pick of reset zou opleveren; verandert niets. */
  preview(root: string, request: PreviewRequest): Promise<ActionPreview> {

    return call(() => OperationService.Preview(root, request));
  }

  /** Merget een branch in de huidige branch met een merge-commit met dit bericht (Merge into in de cockpit). */
  mergeWithMessage(root: string, ref: string, message: string): Promise<void> {

    return call(() => OperationService.MergeWithMessage(root, ref, message));
  }

  /** Past een commit toe op de huidige branch. */
  cherryPick(root: string, hash: string): Promise<void> {

    return call(() => OperationService.CherryPick(root, hash));
  }

  /** Maakt een commit die een commit terugdraait. */
  revert(root: string, hash: string): Promise<void> {

    return call(() => OperationService.Revert(root, hash));
  }

  /** De ouders van een merge-commit, om er een te kiezen. */
  mergeParents(root: string, hash: string): Promise<MergeParent[]> {

    return call(() => OperationService.MergeParents(root, hash));
  }

  /** Past toe wat een merge-commit bracht tegenover ouder `mainline` (vanaf 1). */
  cherryPickMerge(root: string, hash: string, mainline: number): Promise<void> {

    return call(() => OperationService.CherryPickMerge(root, hash, mainline));
  }

  /** Draait terug wat een merge-commit bracht tegenover ouder `mainline`. */
  revertMerge(root: string, hash: string, mainline: number): Promise<void> {

    return call(() => OperationService.RevertMerge(root, hash, mainline));
  }

  /** De revert waarvan de ondertekening net mislukte en die gestaged staat; `hash` is leeg als er geen is. */
  failedPick(root: string): Promise<FailedPick> {

    return call(() => OperationService.FailedPick(root));
  }

  /** Gooit de gestagede wijzigingen van de mislukte revert weg. */
  discardFailedPick(root: string): Promise<void> {

    return call(() => OperationService.DiscardFailedPick(root));
  }

  /** Gooit ze weg en doet de revert opnieuw, voor als de ondertekening intussen werkt. */
  retryFailedPick(root: string): Promise<void> {

    return call(() => OperationService.RetryFailedPick(root));
  }

  /** De git-flow-configuratie van de repository, of het voorstel voor Init als die er niet is. */
  gitFlowConfig(root: string): Promise<GitFlowSettings> {

    return call(() => GitFlowService.Config(root));
  }

  /** Schrijft de gitflow.*-sleutels en maakt zo nodig de ontwikkelbranch. */
  gitFlowInit(root: string, settings: GitFlowSettings): Promise<void> {

    return call(() => GitFlowService.Init(root, settings));
  }

  /** Maakt een feature-, bugfix-, release- of hotfix-branch met een naam en wisselt ernaartoe; geeft de branchnaam. */
  gitFlowStart(root: string, kind: string, name: string): Promise<string> {

    return call(() => GitFlowService.Start(root, kind, name));
  }

  /** Rondt een git-flow-branch af; bij een conflict staat `conflict` aan en loopt de merge nog. */
  gitFlowFinish(root: string, branch: string, deleteBranch: boolean): Promise<GitFlowFinish> {

    return call(() => GitFlowService.Finish(root, branch, deleteBranch));
  }

  /** Bouwt de huidige branch opnieuw op bovenop een branch, remote branch of tag. */
  rebase(root: string, onto: string): Promise<void> {

    return call(() => OperationService.Rebase(root, onto));
  }

  /** Zet de lopende merge, rebase, cherry-pick of revert voort. */
  continueOperation(root: string): Promise<void> {

    return call(() => OperationService.Continue(root));
  }

  /** Breekt de lopende bewerking af. */
  abortOperation(root: string): Promise<void> {

    return call(() => OperationService.Abort(root));
  }

  /** Slaat de commit over waarbij een rebase, cherry-pick of revert stopte. */
  skipOperation(root: string): Promise<void> {

    return call(() => OperationService.Skip(root));
  }

  /** De commits van een commit tot HEAD, de oudste eerst, voor de editor van een interactieve rebase. */
  rebasePlan(root: string, from: string): Promise<RebasePlan> {

    return call(() => OperationService.InteractiveRebasePlan(root, from));
  }

  /** Start een interactieve rebase met de stappen uit de editor; stopt hij voor conflicten, dan is de fout `conflict`. */
  interactiveRebase(root: string, request: RebaseRequest): Promise<void> {

    return call(() => OperationService.InteractiveRebase(root, request));
  }

  /** De stand van de bisect; zonder bisect is `phase` leeg. */
  bisectState(root: string): Promise<BisectState> {

    return call(() => BisectService.State(root));
  }

  /** Begint een bisect met een foute en een goede commit (hash, branch of tag); één van beide mag leeg zijn. */
  startBisect(root: string, bad: string, good: string): Promise<void> {

    return call(() => BisectService.Start(root, bad, good));
  }

  /** Geeft een commit in de bisect een oordeel: good, bad of skip. */
  markBisect(root: string, verdict: BisectVerdict, commit: string): Promise<void> {

    return call(() => BisectService.Mark(root, verdict, commit));
  }

  /** Start de automatische bisect met het testcommando; de voortgang komt via `onBisectRun`. */
  runBisect(root: string): Promise<void> {

    return call(() => BisectService.Run(root));
  }

  /** Breekt de automatische bisect af; de bisect zelf loopt door. */
  cancelBisectRun(root: string): Promise<void> {

    return call(() => BisectService.CancelRun(root));
  }

  /** Het logboek van de bisect (`git bisect log`): de lopende, of anders het bewaarde van de laatste die je stopte. */
  bisectLog(root: string): Promise<string> {

    return call(() => BisectService.Log(root));
  }

  /** Speelt het bewaarde logboek van de laatste gestopte bisect opnieuw af. */
  replayBisect(root: string): Promise<void> {

    return call(() => BisectService.Replay(root));
  }

  /** Stopt de bisect en gaat terug naar waar hij begon. */
  stopBisect(root: string): Promise<void> {

    return call(() => BisectService.Stop(root));
  }

  /** De zoektocht met een script van de gebruiker (bisect met een reproductie) die loopt of het laatst liep; `null` als er geen is. */
  reproStatus(root: string): Promise<BisectRepro | null> {

    return call(() => BisectReproService.Status(root));
  }

  /**
   * Zoekt met `git bisect run` en een script de eerste foute commit, in een wegwerp-worktree. `confirmed` zegt dat de gebruiker het
   * script zag en weet dat het met zijn rechten draait; `keep` bewaart het scriptbestand.
   */
  runRepro(root: string, script: string, bad: string, good: string, confirmed: boolean, keep: boolean): Promise<void> {

    return call(() => BisectReproService.Run(root, script, bad, good, confirmed, keep));
  }

  /** Breekt de zoektocht met een script af. */
  cancelRepro(root: string): Promise<void> {

    return call(() => BisectReproService.Cancel(root));
  }

  /** Vergeet de uitkomst van de laatste zoektocht met een script. */
  dismissRepro(root: string): Promise<void> {

    return call(() => BisectReproService.Dismiss(root));
  }

  /** Maakt de wegwerp-worktree van de agent die een reproductie schrijft (77); Claude Code starten doet de aanroeper. `bad` leeg is HEAD. */
  startReproWriter(root: string, symptom: string, bad: string, good: string): Promise<StartedTask> {

    return call(() => ReproWriterService.Start(root, symptom, bad, good));
  }

  /** Waar de schrijver van de reproductie staat: niet gestart, bezig, of klaar met het script of een reden. */
  reproWriterState(root: string): Promise<ReproWriterState> {

    return call(() => ReproWriterService.State(root));
  }

  /** Leest nu het script uit de worktree van de agent en ruimt die op. */
  finishReproWriter(root: string): Promise<ReproWriterState> {

    return call(() => ReproWriterService.Finish(root));
  }

  /** Stopt de agent en ruimt zijn worktree op, zonder uitkomst. */
  discardReproWriter(root: string): Promise<void> {

    return call(() => ReproWriterService.Discard(root));
  }

  /** De stashes, de nieuwste eerst. */
  stashes(root: string): Promise<Stash[]> {

    return call(() => StashService.List(root));
  }

  /** De bestanden in een stash, de niet-gevolgde als laatste. */
  stashFiles(root: string, hash: string): Promise<StashFile[]> {

    return call(() => StashService.Files(root, hash));
  }

  /** De diff van één bestand in een stash; met untracked van een niet-gevolgd bestand. */
  stashDiff(root: string, hash: string, path: string, origPath: string, untracked: boolean, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => StashService.Diff(root, hash, path, origPath, untracked, ignoreWhitespace));
  }

  /** Bergt de lokale wijzigingen op, met untracked ook de niet-gevolgde bestanden. */
  stashPush(root: string, message: string, untracked: boolean): Promise<Stash> {

    return call(() => StashService.Push(root, message, untracked));
  }

  /** Een branch op de commit waarop de stash gemaakt is, met de stash erin; die verdwijnt uit de lijst. */
  stashBranch(root: string, index: number, hash: string, name: string): Promise<void> {

    return call(() => StashService.Branch(root, index, hash, name));
  }

  /** Een branch zonder geschiedenis; met `keepFiles` blijven de bestanden gestaged staan. */
  createOrphanBranch(root: string, name: string, keepFiles: boolean): Promise<void> {

    return call(() => BranchService.CreateOrphan(root, name, keepFiles));
  }

  /** Bergt alleen de gekozen ongestagede regels van `path` op. */
  stashPushLines(root: string, message: string, path: string, selection: LineSelection[]): Promise<Stash> {

    return call(() => StashService.PushLines(root, message, path, selection));
  }

  /** Bergt alleen de wijzigingen van `paths` op. */
  stashPushPaths(root: string, message: string, paths: string[]): Promise<Stash> {

    return call(() => StashService.PushPaths(root, message, paths));
  }

  /** Zet een stash terug; met pop wordt hij daarna weggegooid (niet bij conflicten). */
  stashApply(root: string, index: number, hash: string, pop: boolean): Promise<void> {

    return call(() => StashService.Apply(root, index, hash, pop));
  }

  /** Gooit een stash weg. */
  stashDrop(root: string, index: number, hash: string): Promise<void> {

    return call(() => StashService.Drop(root, index, hash));
  }

  /** De acties die ongedaan gemaakt kunnen worden, de nieuwste eerst. */
  undoList(root: string): Promise<UndoItem[]> {

    return call(() => UndoService.List(root));
  }

  /** Draait een actie terug; kan dat niet meer, dan is de fout undo_blocked met de reden. */
  undo(root: string, id: string): Promise<void> {

    return call(() => UndoService.Undo(root, id));
  }

  /** De ongedaan gemaakte acties die opnieuw gedaan kunnen worden, de laatst ongedaan gemaakte eerst. */
  redoList(root: string): Promise<UndoItem[]> {

    return call(() => UndoService.RedoList(root));
  }

  /** Doet een ongedaan gemaakte actie opnieuw; kan dat niet, dan is de fout redo_blocked met de reden. */
  redo(root: string, id: string): Promise<void> {

    return call(() => UndoService.Redo(root, id));
  }

  /** Zegt of git onthoudt hoe je conflicten oplost (rerere.enabled). */
  rememberResolutions(root: string): Promise<boolean> {

    return call(() => ConflictService.RememberResolutions(root));
  }

  /** Zet rerere.enabled in de config van deze repository aan of uit. */
  setRememberResolutions(root: string, enabled: boolean): Promise<void> {

    return call(() => ConflictService.SetRememberResolutions(root, enabled));
  }

  /** Vergeet de oplossing die git voor het conflict in `path` onthield, en zet de markeringen terug in het bestand. */
  forgetResolution(root: string, path: string): Promise<void> {

    return call(() => ConflictService.Forget(root, path));
  }

  /** De versies van een bestand met een conflict, en de samenvoeging van git. */
  conflictFile(root: string, path: string): Promise<ConflictFile> {

    return call(() => ConflictService.File(root, path));
  }

  /** Wat elke kant van de conflicten in `path` wilde: de intent-note, de opdracht van de agent of het commitbericht. */
  conflictIntents(root: string, path: string): Promise<ConflictIntents> {

    return call(() => ConflictService.Intents(root, path));
  }

  /** Lost een conflict op met een hele kant, of door het bestand te verwijderen. */
  resolveConflict(root: string, path: string, resolution: ConflictResolution): Promise<void> {

    return call(() => ConflictService.Resolve(root, path, resolution));
  }

  /** Lost een conflict op met de tekst uit de merge-editor. */
  saveConflict(root: string, path: string, text: string): Promise<void> {

    return call(() => ConflictService.Save(root, path, text));
  }

  /** Markeert een conflict als opgelost zoals het in de werkmap staat; zonder force niet met markeringen erin. */
  markResolved(root: string, path: string, force: boolean): Promise<void> {

    return call(() => ConflictService.MarkResolved(root, path, force));
  }

  /** Beantwoordt een vraag van git; ok onwaar betekent annuleren. */
  answerAskpass(id: string, answer: string, ok: boolean): Promise<void> {

    return call(() => AskpassService.Answer(id, answer, ok));
  }

  /** De credential helpers van git en de opgeslagen logins voor HTTP(S). */
  logins(): Promise<Logins> {

    return call(() => CredentialService.Logins());
  }

  /** Bewaart een gebruikersnaam met wachtwoord of token voor een host, via de credential helper. */
  saveLogin(url: string, username: string, secret: string): Promise<void> {

    return call(() => CredentialService.SaveLogin(url, username, secret));
  }

  /** Meldt aan bij een host zoals git dat zou doen (het venster van de Git Credential Manager, of askpass); geeft de gebruikersnaam. */
  signIn(url: string, username: string): Operation<string> {

    return operation(() => CredentialService.SignIn(url, username));
  }

  /** Verwijdert een opgeslagen login uit Windows Referentiebeheer. */
  removeLogin(id: string): Promise<void> {

    return call(() => CredentialService.RemoveLogin(id));
  }

  /** Laat git de login voor een remote vergeten, na een geweigerde login; de volgende keer vraagt git opnieuw. */
  forgetLogin(remote: string): Promise<void> {

    return call(() => CredentialService.Forget(remote));
  }

  /** Naam en e-mailadres voor commits: globaal, en met een root ook in die repository. */
  identity(root: string): Promise<IdentityInfo> {

    return call(() => IdentityService.Identity(root));
  }

  /** Zet naam en e-mailadres globaal of in de repository; leeg in de repository gebruikt weer de globale. */
  setIdentity(root: string, scope: IdentityScope, name: string, email: string): Promise<IdentityInfo> {

    return call(() => IdentityService.SetIdentity(root, scope, { name, email }));
  }

  /** Hoe commits ondertekend worden: globaal, en met een root ook in die repository. */
  signing(root: string): Promise<SigningInfo> {

    return call(() => SigningService.Signing(root));
  }

  /** Wat applySigning met dit verzoek in de git-config zou veranderen, zonder iets te veranderen. */
  planSigning(root: string, request: SigningRequest): Promise<SigningPlan> {

    return call(() => SigningService.PlanSigning(root, request));
  }

  /** De geheime sleutels van gpg (`openpgp`) of gpgsm (`x509`) waarmee git kan ondertekenen. */
  gpgKeys(format: string): Promise<GPGKey[]> {

    return call(() => SigningService.GPGKeys(format));
  }

  /** Of de forge achter de remote een signing key kan aannemen, en of de app er een token voor heeft. */
  signingKeySupport(root: string): Promise<SigningKeySupport> {

    return call(() => ForgeService.SigningKeySupport(root));
  }

  /** Zet de publieke SSH-sleutel (naam in ~/.ssh) als signing key bij de forge achter de remote. */
  addSigningKey(root: string, keyName: string): Promise<SigningKeyResult> {

    return call(() => ForgeService.AddSigningKey(root, keyName));
  }

  /** De release bij een tag zoals de forge hem toont; `found` is onwaar zolang er geen is. */
  releasePage(root: string, tag: string): Promise<ReleasePageInfo> {

    return call(() => ForgeService.ReleasePage(root, tag));
  }

  /** De repositories van de gebruiker bij de forge op een host, de laatst gebruikte eerst; om te klonen. */
  forgeRepositories(host: string): Promise<ForgeRepository[]> {

    return call(() => ForgeService.Repositories(host));
  }

  /** De hosts met een token in de kluis, voor Publish to…; `supported` zegt of de app er een repository kan aanmaken. */
  publishHosts(): Promise<PublishHost[]> {

    return call(() => ForgeService.PublishHosts());
  }

  /** De plekken waar de gebruiker bij een host een repository mag aanmaken: hijzelf eerst, dan zijn organisaties of groepen. */
  publishOwners(host: string): Promise<PublishOwner[]> {

    return call(() => ForgeService.PublishOwners(host));
  }

  /** Maakt de repository aan op de forge, zet origin en pusht de huidige branch. Een mislukte push is geen fout: zie `pushError`. */
  publishRepository(root: string, input: PublishInput): Promise<PublishResult> {

    return call(() => ForgeService.PublishRepository(root, input));
  }

  /** Koppelt een repository zonder remote aan een repository die al op de forge staat: zet origin en haalt de branches op. */
  linkRepository(root: string, host: string, name: string): Promise<LinkResult> {

    return call(() => ForgeService.LinkRepository(root, host, name));
  }

  /** De forge-hosts voor Instellingen: die van de geopende repository, onthouden en met een token. */
  forgeAccounts(root: string): Promise<ForgeAccount[]> {

    return call(() => ForgeService.ForgeAccounts(root));
  }

  /** Zet de forge van een host (github, gitlab of forgejo), of leeg voor automatisch herkennen. */
  chooseForge(host: string, kind: string): Promise<void> {

    return call(() => ForgeService.ChooseForge(host, kind));
  }

  /** Bewaart het token voor een host; leeg haalt het weg. Het token komt nooit terug. */
  setForgeToken(host: string, token: string): Promise<void> {

    return call(() => ForgeService.SetForgeToken(host, token));
  }

  /** Zet ondertekenen met een SSH-sleutel aan of uit, of maakt het allowed-signers-bestand van de app. */
  applySigning(root: string, request: SigningRequest): Promise<SigningInfo> {

    return call(() => SigningService.ApplySigning(root, request));
  }

  /** De worktrees van de repository, vergeleken met de branch van root: voor de agent-cockpit. */
  worktrees(root: string): Promise<WorktreeList> {

    return call(() => WorktreeService.List(root));
  }

  /** De bestanden die de branch van een worktree veranderde sinds hij van de basis afsplitste. */
  worktreeFiles(root: string, path: string): Promise<CommitFile[]> {

    return call(() => WorktreeService.Files(root, path));
  }

  /** De diff van één bestand uit `worktreeFiles`. */
  worktreeDiff(root: string, path: string, file: string, origPath: string, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => WorktreeService.Diff(root, path, file, origPath, ignoreWhitespace));
  }

  /** De bestanden in een worktree die nog niet gecommit zijn, ook gestaged en niet-gevolgd. */
  worktreeUncommitted(root: string, path: string): Promise<CommitFile[]> {

    return call(() => WorktreeService.Uncommitted(root, path));
  }

  /** De diff van één bestand uit `worktreeUncommitted`. */
  worktreeUncommittedDiff(root: string, path: string, file: string, origPath: string, ignoreWhitespace = false): Promise<FileDiff> {

    return call(() => WorktreeService.UncommittedDiff(root, path, file, origPath, ignoreWhitespace));
  }

  /** Maakt een agent-worktree `.claude/worktrees/<name>` op een nieuwe branch `agent/<name>`; geeft het pad. */
  createWorktree(root: string, name: string, base: string): Promise<string> {

    return call(() => WorktreeService.Create(root, name, base));
  }

  /** Haalt de melding "Looks stuck" van de agent in de worktree op `path` weg, omdat de gebruiker haar wegklikte. */
  dismissStuck(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.DismissStuck(root, path));
  }

  /** Haalt een worktree weg; met wijzigingen alleen met `force` (de map gaat dan naar de prullenbak). */
  removeWorktree(root: string, path: string, removal: WorktreeRemoval): Promise<void> {

    return call(() => WorktreeService.Remove(root, path, removal));
  }

  /** Ruimt de vermeldingen op van worktrees waarvan de map weg is. */
  pruneWorktrees(root: string): Promise<void> {

    return call(() => WorktreeService.Prune(root));
  }

  /** Verplaatst een gekoppelde werkmap naar een map die nog niet bestaat. */
  moveWorktree(root: string, path: string, to: string): Promise<void> {

    return call(() => WorktreeService.Move(root, path, to));
  }

  /** Herstelt de verwijzingen van de werkmappen; `moved` is de nieuwe plek van een verplaatste, of leeg. */
  repairWorktrees(root: string, moved: string): Promise<void> {

    return call(() => WorktreeService.Repair(root, moved));
  }

  /** Wat Rebase onto voor de agent-worktree op `path` zou doen, en of het nu kan. */
  chainRebasePlan(root: string, path: string): Promise<ChainRebasePlan> {

    return call(() => WorktreeService.ChainRebasePlan(root, path));
  }

  /** Speelt de eigen commits van de agent opnieuw af op de basis en wist de koppeling met de ouder. */
  chainRebase(root: string, path: string, head: string, allowPushed: boolean): Promise<void> {

    return call(() => WorktreeService.ChainRebase(root, path, head, allowPushed));
  }

  /**
   * Wat Open stacked pull requests voor de keten van de agent-worktree op `path` zou doen: welke requests, met welke basis,
   * welke van een geland request naar de basis omgezet worden. Leest alleen.
   */
  stackPlan(root: string, path: string): Promise<StackPlan> {

    return call(() => StackService.StackPlan(root, path));
  }

  /** Voert het plan uit van onder naar boven; `key` is de sleutel uit het plan. Stopt bij de eerste mislukking. */
  applyStack(root: string, path: string, key: string): Promise<StackOutcome> {

    return call(() => StackService.ApplyStack(root, path, key));
  }

  /** Opent een terminal met Claude Code in de worktree op `path`. */
  startAgent(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.StartAgent(root, path));
  }

  /**
   * Het antwoord van de gebruiker op de vraag van een agent (report_status met waiting): in zijn
   * terminal in de app als hij daar draait, anders alleen de tekst, voor het klembord.
   */
  answerAgent(root: string, path: string, answer: string): Promise<FeedbackDelivery> {

    return call(() => WorktreeService.Answer(root, path, answer));
  }

  /** De merge-wachtrij van de repository; een uitslag die niet meer klopt, begint opnieuw. */
  mergeQueue(root: string): Promise<MergeQueueList> {

    return call(() => MergeQueueService.List(root));
  }

  /** Zet de worktree op `path` achteraan in de merge-wachtrij. */
  enqueueMerge(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.Enqueue(root, path));
  }

  /** Haalt de worktree uit de merge-wachtrij; een lopende test stopt. */
  dequeueMerge(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.Remove(root, path));
  }

  /** Wijst de branch af: hij gaat uit de rij, en de reden (mag leeg zijn) wordt een gebeurtenis van de leerlus. */
  rejectMerge(root: string, path: string, reason: string): Promise<void> {

    return call(() => MergeQueueService.Reject(root, path, reason));
  }

  /** Noteert bij een herstelronde van de branch wat de agent verkeerd deed; de branch blijft in de rij. */
  noteQueueRound(root: string, path: string, note: string): Promise<void> {

    return call(() => MergeQueueService.NoteRound(root, path, note));
  }

  /** De gebeurtenissen van de leerlus van de repository, en de kandidaat-regels daaruit. */
  lessons(root: string): Promise<LessonList> {

    return call(() => LessonService.List(root));
  }

  /** Legt vast dat `rule` in CLAUDE.md kwam, uit de notitie met tekst `note` en id `event` (beide leeg: een eigen regel). */
  adoptRule(root: string, rule: string, note: string, event: string): Promise<void> {

    return call(() => LessonService.Adopt(root, rule, note, event));
  }

  ruleDiff(root: string, rule: string): Promise<RuleSuggestion> {

    return call(() => AssistantService.RuleDiff(root, rule));
  }

  /** Haalt één gebeurtenis van de leerlus weg. */
  removeLesson(root: string, id: string): Promise<void> {

    return call(() => LessonService.Remove(root, id));
  }

  /** Laat Claude regels voorstellen voor CLAUDE.md uit de herhalende gebeurtenissen; het antwoord is een diff, de app schrijft niets. */
  suggestRules(root: string, note: string): Promise<RuleSuggestion> {

    return call(() => AssistantService.SuggestRules(root, note));
  }

  /** Zet de worktree in de merge-wachtrij opnieuw klaar. */
  retryMerge(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.Retry(root, path));
  }

  /**
   * Geeft de agent in de worktree op `path` de opdracht om te herstellen wat de wachtrij vond: in
   * zijn terminal in de app als hij daar draait, anders alleen de opdracht, voor het klembord.
   */
  sendQueueFeedback(root: string, path: string): Promise<FeedbackDelivery> {

    return call(() => MergeQueueService.SendFeedback(root, path));
  }

  /** De gesprekken van de pull of merge request bij een branch: op een regel van de diff en onder de request. */
  reviewThreads(root: string, branch: string): Promise<ReviewThreads> {

    return call(() => ReviewFeedbackService.Threads(root, branch));
  }

  /** Geeft de agent in de worktree op `path` de gekozen gesprekken (hun kenmerken) als opdracht. */
  sendReviewComments(root: string, path: string, ids: string[]): Promise<FeedbackDelivery> {

    return call(() => ReviewFeedbackService.Send(root, path, ids));
  }

  /** De lokale gesprekken van de gebruiker bij een branch (nice 65), de oudste eerst. */
  localReviewThreads(root: string, branch: string): Promise<LocalThread[]> {

    return call(() => LocalReviewService.Threads(root, branch));
  }

  /** Bewaart commentaar bij de regels `line` tot en met `endLine` (0: één regel) van `path` in de diff van een branch. */
  addLocalReviewComment(
    root: string,
    branch: string,
    path: string,
    line: number,
    endLine: number,
    side: string,
    code: string,
    body: string,
  ): Promise<LocalThread> {

    return call(() => LocalReviewService.Add(root, branch, path, line, endLine, side, code, body));
  }

  /** Bewaart commentaar bij een gebied (alles nul: de hele foto) op een schermafbeelding van de route `page`. */
  addScreenshotComment(root: string, path: string, page: string, side: string, picture: string, mark: ShotMark, body: string): Promise<LocalThread> {

    return call(() => LocalReviewService.AddScreenshot(root, path, page, side, picture, mark, body));
  }

  /** Haalt een lokaal gesprek weg. */
  deleteLocalReviewComment(root: string, branch: string, id: string): Promise<void> {

    return call(() => LocalReviewService.Delete(root, branch, id));
  }

  /** De notities die agents in het gedeelde notitieblok van de repository schreven (nice 82), de laatst gewijzigde eerst. */
  agentNotes(root: string): Promise<AgentNote[]> {

    return call(() => NotesService.List(root));
  }

  /** Of een nieuwe agent de onderwerpen van het notitieblok in zijn eerste prompt krijgt; standaard niet. */
  agentNotesShared(root: string): Promise<boolean> {

    return call(() => NotesService.ShareWithAgents(root));
  }

  /** Zet aan of uit dat een nieuwe agent de onderwerpen van het notitieblok krijgt. Geldt voor agents die daarna starten. */
  setAgentNotesShared(root: string, on: boolean): Promise<void> {

    return call(() => NotesService.SetShareWithAgents(root, on));
  }

  /** Voegt een notitie van de gebruiker toe. */
  addAgentNote(root: string, topic: string, text: string): Promise<AgentNote> {

    return call(() => NotesService.Add(root, topic, text));
  }

  /** Leest het CLAUDE.md van de repository in als notitie "CLAUDE.md" (een tweede keer ververst het die notitie). */
  importClaudeMd(root: string): Promise<AgentNote> {

    return call(() => NotesService.ImportClaudeMD(root));
  }

  /** Bewaart een bewerkte notitie. */
  updateAgentNote(root: string, id: string, topic: string, text: string): Promise<AgentNote> {

    return call(() => NotesService.Update(root, id, topic, text));
  }

  /** Verwijdert een notitie. */
  deleteAgentNote(root: string, id: string): Promise<void> {

    return call(() => NotesService.Delete(root, id));
  }

  /** De notities die agents voorstelden en die op de gebruiker wachten, de oudste eerst. */
  noteSuggestions(root: string): Promise<NoteSuggestion[]> {

    return call(() => NotesService.Suggestions(root));
  }

  /** Maakt van deze voorstellen notities; passen ze niet allemaal, dan verandert er niets. */
  approveNoteSuggestions(root: string, ids: string[]): Promise<void> {

    return call(() => NotesService.Approve(root, ids));
  }

  /** Gooit deze voorstellen weg. */
  dismissNoteSuggestions(root: string, ids: string[]): Promise<void> {

    return call(() => NotesService.Dismiss(root, ids));
  }

  /** Geeft de agent in de worktree op `path` de gekozen lokale gesprekken als één opdracht. */
  sendLocalReview(root: string, path: string, ids: string[]): Promise<FeedbackDelivery> {

    return call(() => LocalReviewService.Send(root, path, ids));
  }

  /** De stand (open, addressed, unknown) van de lokale gesprekken bij een branch, in de volgorde van `localReviewThreads`. */
  localReviewStatuses(root: string, branch: string): Promise<LocalThreadStatus[]> {

    return call(() => LocalReviewService.Statuses(root, branch));
  }

  /** Zet de stand van een lokaal gesprek met de hand: `open` (Reopen) of `addressed`. */
  markLocalReview(root: string, branch: string, id: string, state: string): Promise<void> {

    return call(() => LocalReviewService.Mark(root, branch, id, state));
  }

  /** De branch van de worktree op `path` tegenover zijn vorige ronde, via `git range-diff` (nice 66). */
  roundDiff(root: string, path: string): Promise<RoundDiffResult> {

    return call(() => LocalReviewService.RoundDiff(root, path));
  }

  /** De branch van de worktree op `path` tegenover een gekozen eerdere ronde `old`, bijvoorbeeld uit de merge-wachtrij (nice 66). */
  roundDiffAgainst(root: string, path: string, old: string): Promise<RoundDiffResult> {

    return call(() => LocalReviewService.RoundDiffAgainst(root, path, old));
  }

  /** `git range-diff` tussen twee tips, elk vanaf zijn afsplitspunt: twee pogingen van best-of-N (nice 66). */
  compareTips(root: string, old: string, tip: string): Promise<RoundDiffResult> {

    return call(() => LocalReviewService.CompareTips(root, old, tip));
  }

  /** De bestanden van wat `head` veranderde sinds het afsplitspunt met `base`, in leesvolgorde, met de vinkjes van `branch` (nice 70). */
  readOrderOfRange(root: string, branch: string, base: string, head: string): Promise<ReadOrder> {

    return call(() => ReadOrderService.RangeOrder(root, branch, base, head));
  }

  /** De bestanden die verschillen tussen de commits `from` en `to` (Compare), in leesvolgorde, met de vinkjes van `branch`. */
  readOrderOfTree(root: string, branch: string, from: string, to: string): Promise<ReadOrder> {

    return call(() => ReadOrderService.TreeOrder(root, branch, from, to));
  }

  /** Zet het gelezen-vinkje van een bestand van `branch` aan of uit; `blob` is de versie die de gebruiker zag. */
  setFileRead(root: string, branch: string, path: string, blob: string, read: boolean): Promise<void> {

    return call(() => ReadOrderService.SetRead(root, branch, path, blob, read));
  }

  /**
   * Hand back to <agent>: geeft het conflict van de lopende merge, rebase, cherry-pick of revert in `root` als opdracht aan de agent in
   * die worktree. Draait Claude Code in een terminal van de app, dan zet Go de opdracht daar in; anders staat hij in `prompt`.
   */
  handBackConflict(root: string): Promise<FeedbackDelivery> {

    return call(() => ConflictHandBackService.HandBack(root));
  }

  /** De bestanden die de gebruiker in deze repository bewust buiten zijn commits houdt (Kept out), op pad gesorteerd. */
  keptOut(root: string): Promise<string[]> {

    return call(() => KeptOutService.List(root));
  }

  /** Zet een bestand op de lijst Kept out of haalt het eraf. */
  setKeptOut(root: string, path: string, kept: boolean): Promise<void> {

    return call(() => KeptOutService.Set(root, path, kept));
  }

  /** Zoekt geheimen in de gestagede diff (nice 73), zonder de regels die de gebruiker afzette. */
  scanSecrets(root: string): Promise<SecretScan> {

    return call(() => SecretService.Scan(root));
  }

  /** Zet de meldingen voor de regels met deze sleutels af, voor deze repository. */
  dismissSecrets(root: string, keys: string[]): Promise<void> {

    return call(() => SecretService.Dismiss(root, keys));
  }

  /** Haalt alle afgezette meldingen van deze repository terug. */
  restoreDismissedSecrets(root: string): Promise<void> {

    return call(() => SecretService.RestoreDismissed(root));
  }

  /** Scant de toegevoegde regels van de branch in de worktree op `path` (base...head) op geheimen; wijzigt niets. */
  scanBranchSecrets(root: string, path: string): Promise<SecretScan> {

    return call(() => SecretService.ScanBranch(root, path));
  }

  /** De commits waarin de waarde van een vondst van scanBranchSecrets voorkwam; de waarde blijft in de backend. */
  findBranchSecretInHistory(root: string, path: string, key: string): Promise<SecretHistory> {

    return call(() => SecretService.FindBranchInHistory(root, path, key));
  }

  /** De commits waarin de waarde van een vondst voorkwam of verdween (git log -S); de waarde blijft in de backend. */
  findSecretInHistory(root: string, key: string): Promise<SecretHistory> {

    return call(() => SecretService.FindInHistory(root, key));
  }

  /**
   * Geeft de agent in de worktree op `path` de log van de falende CI van zijn branch, als opdracht om
   * te herstellen: in zijn terminal in de app als hij daar draait, anders alleen de opdracht.
   */
  sendCiFailure(root: string, path: string): Promise<FeedbackDelivery> {

    return call(() => CIFeedbackService.Send(root, path));
  }

  /**
   * Wat er faalde in de CI van `commit` (op de branch of tag `ref`), met in `prompt` de opdracht voor een nieuwe agent die
   * het herstelt.
   */
  commitCiFailure(root: string, commit: string, ref: string): Promise<CIFailureReport> {

    return call(() => CIFeedbackService.CommitFailure(root, commit, ref));
  }

  /** Zet de geteste proef-merge in de basis: precies de commit die getest is. */
  landMerge(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.Land(root, path));
  }

  /** Zoals `landMerge`, ook als een tegenspeler een test vond die op deze branch faalt: de keuze van de gebruiker, na het dossier. */
  landMergeAnyway(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.LandAnyway(root, path));
  }

  /**
   * Kiest het merge-commitbericht van de worktree op `path` in de wachtrij; leeg laat de app het
   * voorstellen. Een ander bericht is een andere proef-merge: de tests draaien dan opnieuw.
   */
  setMergeMessage(root: string, path: string, message: string): Promise<void> {

    return call(() => MergeQueueService.SetMessage(root, path, message));
  }

  /** Het merge-dossier van de worktree op `path`: vragen, meldingen, commits en de uitslag in de wachtrij. */
  mergeDossier(root: string, path: string): Promise<MergeDossier> {

    return call(() => DossierService.Dossier(root, path));
  }

  /** De overdrachtsnotitie voor de agent in de worktree op `path`, uit wat de app weet (83); zonder Claude. */
  handoverNote(root: string, path: string): Promise<Handover> {

    return call(() => HandoverService.Note(root, path));
  }

  /** Maakt een snapshot van het ongecommitte werk in de worktree op `path`, vlak voordat een nieuwe agent het overneemt (83). Onwaar als er niets te bewaren was. */
  handoverSnapshot(root: string, path: string): Promise<boolean> {

    return call(() => HandoverService.Snapshot(root, path));
  }

  /** De rondes van de agent in de worktree op `path`, de nieuwste eerst: opdracht, commits en testuitslag na zijn beurt (115, 116). */
  agentRounds(root: string, path: string): Promise<AgentRound[]> {

    return call(() => RoundService.Rounds(root, path));
  }

  /** De schermfoto van ronde `id` als data-URL. */
  roundShot(root: string, path: string, id: string): Promise<string> {

    return call(() => RoundService.RoundShot(root, path, id));
  }

  /** Of de app in de repository van `root` na elke beurt van een agent de tests draait. */
  roundTestsOn(root: string): Promise<boolean> {

    return call(() => RoundService.RoundTestsOn(root));
  }

  /** Zet testen na elke beurt van een agent aan of uit, voor de repository van `root`. */
  setRoundTests(root: string, on: boolean): Promise<void> {

    return call(() => RoundService.SetRoundTests(root, on));
  }

  /** Het eigen testcommando voor de rondes in de repository van `root`, met wat er zonder draait. */
  roundTestCommand(root: string): Promise<RoundTestSetup> {

    return call(() => RoundService.RoundTestCommand(root));
  }

  /** Bewaart het eigen testcommando voor de rondes, en of het in WSL draait (in `distro`; leeg is de standaard). Leeg haalt het weg. */
  setRoundTestCommand(root: string, command: string, wsl: boolean, distro: string): Promise<void> {

    return call(() => RoundService.SetRoundTestCommand(root, command, wsl, distro));
  }

  /** Geeft de agent in de worktree op `path` de rode ronde `id`: commando, eind van de uitvoer en de laatste groene opdracht. */
  sendRoundFailure(root: string, path: string, id: string): Promise<FeedbackDelivery> {

    return call(() => RoundService.SendRoundFailure(root, path, id));
  }

  /** Draait nu een ronde voor de worktree op `path`, ook als testen na elke beurt uit staat. */
  testRound(root: string, path: string): Promise<void> {

    return call(() => RoundService.TestRound(root, path));
  }

  /** Laat Claude het merge-commitbericht schrijven uit het dossier van de worktree op `path`. */
  suggestMergeMessage(root: string, path: string): Promise<string> {

    return call(() => DossierService.SuggestMessage(root, path));
  }

  /** Laat Claude de opdracht van de worktree op `path` naast zijn diff leggen: wat hoorde erbij en wat niet. */
  checkDossierScope(root: string, path: string): Promise<ScopeCheck> {

    return call(() => DossierService.CheckScope(root, path));
  }

  /** Het laatste oordeel van Claude over de worktree op `path` dat de app bewaarde, of null als er geen is (67). Vraagt Claude niets. */
  savedDossierScope(root: string, path: string): Promise<SavedScopeCheck | null> {

    return call(() => DossierService.SavedScopeCheck(root, path));
  }

  /** Noteert bestanden die buiten de opdracht van `branch` vielen als afwijzing in de leerlus (62); `note` mag leeg zijn. */
  noteScopeRejection(root: string, branch: string, files: string[], note: string): Promise<void> {

    return call(() => LessonService.NoteScopeRejection(root, branch, files, note));
  }

  /** De tests die bij de diff van de worktree op `path` horen, met per test de reden (76). */
  relatedTests(root: string, path: string): Promise<RelatedTests> {

    return call(() => DossierService.RelatedTests(root, path));
  }

  /** De tests die bij één bestand horen (op naam, naast het bestand), voor het Get it back-dossier. */
  testsForFile(root: string, path: string): Promise<RelatedTests> {

    return call(() => DossierService.TestsForFile(root, path));
  }

  /** Draait de Go-tests uit `relatedTests` in de worktree: de snelle ronde, niet de volledige set. */
  runRelatedTests(root: string, path: string): Promise<RelatedTestRun> {

    return call(() => DossierService.RunRelatedTests(root, path));
  }

  /** De mutatiecheck van deze repository die loopt of het laatst liep (69); `null` als er geen is. */
  mutationStatus(root: string): Promise<MutationRun | null> {

    return call(() => MutationService.Status(root));
  }

  /** Begint de mutatiecheck voor de agent-branch in de worktree `path`, met hoogstens `limit` mutaties (0 is de standaard). */
  startMutationCheck(root: string, path: string, limit: number): Promise<void> {

    return call(() => MutationService.Start(root, path, limit));
  }

  /** Breekt de mutatiecheck af en ruimt de wegwerp-worktree op. */
  cancelMutationCheck(root: string): Promise<void> {

    return call(() => MutationService.Cancel(root));
  }

  /** Vraagt de agent in de worktree op `path` zijn tests sterker te maken voor de mutaties die ze overleefden. */
  sendMutations(root: string, path: string): Promise<FeedbackDelivery> {

    return call(() => MutationService.SendMutations(root, path));
  }

  /** Bewaart het testcommando van de merge-wachtrij voor deze repository; leeg is geen tests. */
  setTestCommand(root: string, command: string): Promise<void> {

    return call(() => MergeQueueService.SetTestCommand(root, command));
  }

  /**
   * Bewaart waar het testcommando van deze repository draait: in de shell van de app, of in WSL
   * (alleen op Windows), met een distributie of leeg voor de standaarddistributie.
   */
  setTestEnvironment(root: string, environment: TestEnvironment): Promise<void> {

    return call(() => MergeQueueService.SetTestEnvironment(root, environment));
  }

  /** De WSL-distributies op deze computer, voor de keuze waar de tests draaien; een fout zonder WSL. */
  wslDistributions(): Promise<string[]> {

    return call(() => MergeQueueService.WSLDistributions());
  }

  /** Hoe vaak de wachtrij een fout hoogstens vanzelf aan de agent doorgeeft; 0 is uit. */
  setAutoFeedback(root: string, attempts: number): Promise<void> {

    return call(() => MergeQueueService.SetAutoFeedback(root, attempts));
  }

  /** Of een klaar item na Land blijft staan als zijn merge schoon past en zijn bestanden niet overlappen. */
  setSkipRetest(root: string, skip: boolean): Promise<void> {

    return call(() => MergeQueueService.SetSkipRetest(root, skip));
  }

  /** Of de wachtrij alleen in het nachtvenster (standaard 23:00 tot 06:00, instelbaar) met testen begint. */
  setNightOnly(root: string, only: boolean): Promise<void> {

    return call(() => MergeQueueService.SetNightOnly(root, only));
  }

  /** Bewaart de geplande testronde op main: `''` (uit), `nightly` of `weekly`. */
  setTestRoundMode(root: string, mode: string): Promise<void> {

    return call(() => MergeQueueService.SetTestRoundMode(root, mode));
  }

  /** Laat het wachtende item op `path` nu beginnen, ook buiten het nachtvenster. */
  testNow(root: string, path: string): Promise<void> {

    return call(() => MergeQueueService.TestNow(root, path));
  }

  /** Hoeveel branches de wachtrij tegelijk test, elk op de proef-merge van de vorige (1 tot 3; 1 is uit). */
  setSpeculativeDepth(root: string, depth: number): Promise<void> {

    return call(() => MergeQueueService.SetSpeculativeDepth(root, depth));
  }

  /** Of de wachtrij een zekere vondst van de geheimenscan als smell "possible secret" meldt. */
  setSecretSmell(root: string, on: boolean): Promise<void> {

    return call(() => MergeQueueService.SetSecretSmell(root, on));
  }

  /** Welke nieuwe pakketten van de branch opgezocht kunnen worden, en waar elke naam heen zou gaan (104). Verstuurt niets. */
  packageCheckPlan(root: string, path: string): Promise<PackageCheckPlan> {

    return call(() => MergeQueueService.PackageCheckPlan(root, path));
  }

  /** Zoekt één pakket uit dat plan op in het publieke register; alleen na akkoord van de gebruiker. */
  packageFacts(path: string, merge: string, ecosystem: PackageEcosystem, name: string): Promise<PackageFacts> {

    return call(() => MergeQueueService.PackageFacts(path, merge, ecosystem, name));
  }

  /** Bekende kwetsbaarheden van wat de branch aan pakketten wijzigt, tegen de lokale database (104). Verstuurt niets. */
  vulnerabilityCheck(root: string, path: string): Promise<VulnerabilityReport> {

    return call(() => MergeQueueService.VulnerabilityCheck(root, path));
  }

  /** Haalt de openbare OSV-export van een ecosysteem op; alleen na een klik van de gebruiker. */
  downloadVulnerabilityDatabase(ecosystem: PackageEcosystem): Promise<void> {

    return call(() => MergeQueueService.DownloadVulnerabilityDatabase(ecosystem));
  }

  /** Wist de gedownloade database. */
  deleteVulnerabilityDatabases(): Promise<void> {

    return call(() => MergeQueueService.DeleteVulnerabilityDatabases());
  }

  /** Waar het testcommando van de wachtrij zijn dekkingsrapporten schrijft, vanaf de wortel van de repository (103). */
  coverageReports(root: string): Promise<string[]> {

    return call(() => MergeQueueService.CoverageReports(root));
  }

  /** Bewaart die paden in de app; een lege lijst zet de dekking uit. */
  setCoverageReports(root: string, reports: string[]): Promise<void> {

    return call(() => MergeQueueService.SetCoverageReports(root, reports));
  }

  /** Vraagt de agent in de worktree op `path` tests te schrijven voor de veranderde regels die geen test uitvoert. */
  sendCoverage(root: string, path: string): Promise<FeedbackDelivery> {

    return call(() => MergeQueueService.SendCoverage(root, path));
  }

  /** Of de wachtrij op een proef-merge eerst de Go-tests draait die bij de wijziging horen, vóór het volledige testcommando (76). */
  setQuickRound(root: string, on: boolean): Promise<void> {

    return call(() => MergeQueueService.SetQuickRound(root, on));
  }

  /** Een testcommando afgeleid uit composer.json, package.json en go.mod; alleen een voorstel. */
  suggestTestCommand(root: string): Promise<TestSuggestion> {

    return call(() => MergeQueueService.SuggestTestCommand(root));
  }

  /** De grenzen voor agents van de repository: paden waar een agent niet zonder akkoord aan komt, met de reden. */
  agentBoundaries(root: string): Promise<AgentBoundary[]> {

    return call(() => BoundaryService.List(root));
  }

  /** Bewaart de grenzen voor agents in deze volgorde; geeft ze terug zoals ze bewaard zijn. Leeg haalt ze weg. */
  saveAgentBoundaries(root: string, boundaries: AgentBoundary[]): Promise<AgentBoundary[]> {

    return call(() => BoundaryService.Save(root, boundaries));
  }

  /** De stand van de semantische controle van paren agent-branches; een aanroep start ook de controle van wat een nieuwe commit kreeg. */
  semanticConflicts(root: string): Promise<SemanticReport> {

    return call(() => SemanticService.List(root));
  }

  /** Geeft de agent op `path` de opdracht om de semantische botsing met de worktree op `other` te herstellen. */
  sendSemanticFeedback(root: string, path: string, other: string): Promise<FeedbackDelivery> {

    return call(() => SemanticService.SendFeedback(root, path, other));
  }

  /** Breekt de semantische controle af; ze begint pas opnieuw na een nieuwe commit. */
  stopSemanticCheck(root: string): Promise<void> {

    return call(() => SemanticService.Stop(root));
  }

  /** Kiest of de semantische controle na het controlecommando ook het testcommando van de merge-wachtrij draait. */
  setBuildWithTests(root: string, enabled: boolean): Promise<void> {

    return call(() => SemanticService.SetBuildWithTests(root, enabled));
  }

  /** Een voorstel voor het controlecommando uit de projectbestanden (go.mod, package.json, Cargo.toml); leeg als niets past. */
  suggestBuildCommand(root: string): Promise<string> {

    return call(() => SemanticService.SuggestBuildCommand(root));
  }

  /** Bewaart het controlecommando van de semantische controle voor deze repository; leeg zet de controle uit. */
  setBuildCommand(root: string, command: string): Promise<void> {

    return call(() => SemanticService.SetBuildCommand(root, command));
  }

  /** Start Claude Code in de worktree op `path`, in een terminal in de app zelf; geeft die terminal. */
  startAgentInApp(root: string, path: string): Promise<Terminal> {

    return call(() => WorktreeService.StartAgentInApp(root, path));
  }

  /**
   * Maakt de agent-worktrees voor een opdracht: één, of met meer pogingen `<name>-1` tot en met
   * `-N` als groep (Best-of-N). Alles of niets; geeft de paden op volgorde.
   */
  createAgents(root: string, request: NewAgentsRequest): Promise<string[]> {

    return call(() => WorktreeService.CreateAgents(root, { safetyNet: false, agents: [], ...request }));
  }

  /** Of de repository een testvangnet nodig heeft (119): een project, maar geen enkel testbestand; met de opdracht. */
  safetyNet(root: string): Promise<SafetyNetOffer> {

    return call(() => WorktreeService.SafetyNet(root));
  }

  /** Laat de testvangnet-agent in de worktree op `path` ook app-code veranderen. */
  allowAppCode(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.AllowAppCode(root, path));
  }

  /** Het testcommando dat de toolchain in de worktree op `path` herkent, met de dekkingsrapporten: een voorstel voor de merge queue. */
  safetyNetCommand(root: string, path: string): Promise<SafetyNetSetup> {

    return call(() => WorktreeService.SafetyNetCommand(root, path));
  }

  /** De agents die de app kan starten (Claude Code eerst), met hun modellen en of hun programma op het PATH staat. */
  agentClis(): Promise<AgentCLI[]> {

    return call(() => WorktreeService.AgentCLIs());
  }

  /** Als `startAgent`, met `task` als eerste prompt van Claude Code; als los argument, nooit via een shell. */
  startTask(root: string, path: string, task: string): Promise<void> {

    return call(() => WorktreeService.StartTask(root, path, task));
  }

  /** Opent een gewone shell in de map van de repository, in een terminal in de app: zonder Claude Code. */
  startShellInApp(root: string): Promise<Terminal> {

    return call(() => WorktreeService.StartShellInApp(root));
  }

  /** Als `startAgentInApp`, met `task` als eerste prompt van Claude Code. */
  startTaskInApp(root: string, path: string, task: string): Promise<Terminal> {

    return call(() => WorktreeService.StartTaskInApp(root, path, task));
  }

  /**
   * Kiest de poging op `path`: de andere pogingen van zijn groep gaan weg (ongecommit werk naar de
   * prullenbak, de branches terug te halen met Undo). Geeft de namen van wat wegging.
   */
  pickAttempt(root: string, path: string): Promise<string[]> {

    return call(() => WorktreeService.PickAttempt(root, path));
  }

  /** Hoe een worktree van deze repository klaargezet en geprobeerd wordt. */
  worktreeSetup(root: string): Promise<WorktreeSetup> {

    return call(() => WorktreeService.Setup(root));
  }

  setWorktreeSetup(root: string, setup: WorktreeSetup): Promise<void> {

    return call(() => WorktreeService.SetSetup(root, setup));
  }

  /** Het bestand waarin die instellingen, ook de testgegevens van de stappen, onversleuteld staan. */
  worktreeSetupFile(): Promise<string> {

    return call(() => WorktreeService.SetupFile());
  }

  /** Draait het setupcommando in de worktree op `path`, in een terminal in de app. */
  prepareWorktree(root: string, path: string): Promise<Terminal> {

    return call(() => WorktreeService.Prepare(root, path));
  }

  /** Wacht tot het setupcommando in de worktree op `path` klaar is, als het loopt. */
  waitForSetup(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.WaitForSetup(root, path));
  }

  /** Draait het startcommando in de worktree op `path`, in een terminal in de app. */
  tryWorktree(root: string, path: string): Promise<Terminal> {

    return call(() => WorktreeService.Try(root, path));
  }

  /** Schermbewijs: de hoofdwerkmap en de worktree op `path` draaien na elkaar en elk wordt gefotografeerd. */
  worktreeScreenshots(root: string, path: string, page: string): Promise<Shots> {

    return call(() => WorktreeService.Screenshots(root, path, page));
  }

  /** De fouten uit de uitvoer van het startcommando van de worktree op `path` (117): stacktraces en foutregels, zonder geheimen. */
  appErrors(root: string, path: string): Promise<AppErrors> {

    return call(() => WorktreeService.AppErrors(root, path));
  }

  /** Begint de foutenlijst van de worktree op `path` opnieuw: wat al in de uitvoer stond, telt niet meer. */
  clearAppErrors(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.ClearAppErrors(root, path));
  }

  /** Opent het adres van het startcommando van de worktree op `path` in een onzichtbare browser en volgt zijn console en netwerk. */
  watchAppPage(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.WatchAppPage(root, path));
  }

  /** Of er in de draaiende app van de worktree op `path` iets aan te wijzen is, of de app op een klik wacht, en wat al aangewezen is. */
  pointedElements(root: string, path: string): Promise<PointedElements> {

    return call(() => WorktreeService.PointedElements(root, path));
  }

  /** Zet de aanwijsmodus aan in het venster van de app; de klik komt later met `BackendEvent.PointedElementChanged`. */
  pointAt(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.PointAt(root, path));
  }

  /** Stopt het wachten op een klik in de worktree op `path`. */
  stopPointing(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.StopPointing(root, path));
  }

  /** Haalt het aangewezen element `id` weg, met zijn uitsnede. */
  forgetPointed(root: string, path: string, id: string): Promise<void> {

    return call(() => WorktreeService.ForgetPointed(root, path, id));
  }

  /** Geeft de agent het aangewezen element `id` met wat er anders moet, als zijn volgende opdracht. */
  sendPointed(root: string, path: string, id: string, request: string): Promise<FeedbackDelivery> {

    return call(() => WorktreeService.SendPointed(root, path, id, request));
  }

  /** Geeft de agent in de worktree op `path` de gekozen fouten uit de draaiende app, als zijn volgende opdracht. */
  sendAppErrors(root: string, path: string, ids: string[]): Promise<FeedbackDelivery> {

    return call(() => WorktreeService.SendAppErrors(root, path, ids));
  }

  /** Geeft de agent de controlestappen die niet klopten, met de opmerkingen. */
  sendChecks(root: string, path: string, failed: FailedCheck[]): Promise<FeedbackDelivery> {

    return call(() => WorktreeService.SendChecks(root, path, failed));
  }

  /** De terminals in de app, ook die waarin Claude Code al stopte. */
  terminals(): Promise<Terminal[]> {

    return call(() => TerminalService.List());
  }

  /** De laatste uitvoer van een terminal, om hem na herladen opnieuw op te bouwen. */
  async terminalBacklog(id: string): Promise<Uint8Array> {

    return decodeBase64(await call(() => TerminalService.Backlog(id)));
  }

  /** Geeft wat de gebruiker in de terminal typte aan Claude Code. */
  writeTerminal(id: string, data: string): Promise<void> {

    return call(() => TerminalService.Write(id, data));
  }

  /** Geeft de terminal een nieuwe maat in kolommen en rijen. */
  resizeTerminal(id: string, cols: number, rows: number): Promise<void> {

    return call(() => TerminalService.Resize(id, cols, rows));
  }

  /** Haalt een terminal weg; loopt Claude Code er nog, dan stopt die. */
  closeTerminal(id: string): Promise<void> {

    return call(() => TerminalService.Close(id));
  }

  /** Wat er op te ruimen valt als de terminal `id` sluit. */
  agentCleanup(id: string): Promise<AgentCleanup> {

    return call(() => WorktreeService.AgentCleanupFor(id));
  }

  /** Haalt de worktree en de branch van een agent weg, nadat zijn terminals gesloten zijn. */
  cleanUpAgent(seen: AgentCleanup): Promise<void> {

    return call(() => WorktreeService.CleanUpAgent(seen));
  }

  /**
   * Luistert naar een event van de backend: `handler` krijgt de data van het event. De namen staan in `BackendEvent`. Naam en type
   * van de data komen uit de registratie in Go (internal/events), dus een onbekende naam of een handler voor ander data is een typefout.
   *
   * @returns een functie die het luisteren stopt.
   */
  on<E extends BackendEventName>(event: E, handler: (data: BackendEvents[E]) => void): () => void {

    return Events.On(event, (received) => handler(received.data));
  }

  /**
   * Roept `handler` aan bij nieuwe uitvoer van een terminal: bytes met VT-escapecodes, voor xterm.js.
   *
   * @returns een functie die het luisteren stopt.
   */
  onTerminalOutput(handler: (id: string, data: Uint8Array) => void): () => void {

    return Events.On(TerminalOutputEvent, (event) => handler(event.data.id, decodeBase64(event.data.data)));
  }

  /** Opent in Claude Desktop een nieuwe Claude Code-sessie in de worktree op `path`; de app volgt die sessie niet. */
  openInClaudeDesktop(root: string, path: string): Promise<void> {

    return call(() => WorktreeService.OpenInClaudeDesktop(root, path));
  }

  /** De SSH-sleutels in ~/.ssh. */
  sshKeys(): Promise<SSHKeys> {

    return call(() => SSHKeyService.Keys());
  }

  /** Maakt een nieuwe ed25519-sleutel; een bestaande wordt nooit overschreven. */
  generateSshKey(name: string, comment: string, passphrase: string): Promise<SSHKey> {

    return call(() => SSHKeyService.Generate(name, comment, passphrase));
  }

  /** Zet een SSH-sleutel (privé en publiek) in de prullenbak. */
  removeSshKey(name: string): Promise<void> {

    return call(() => SSHKeyService.Remove(name));
  }

  /** De mappen van de groep, of met een lege naam de open tabs: de repositories die Across repositories toont. */
  acrossMembers(group: string): Promise<string[]> {

    return call(() => AcrossService.Members(group));
  }

  /**
   * De lokale stand en wat de forge zegt over jou voor één repository van de groep (of van de open tabs, bij een lege naam). Er lopen er
   * hoogstens een paar tegelijk. Met `refresh` vraagt de backend de forge opnieuw in plaats van de cache te gebruiken.
   */
  acrossRepository(group: string, path: string, refresh: boolean): Promise<AcrossRepository> {

    return call(() => AcrossService.Repository(group, path, refresh));
  }

  /** Alleen de lokale stand van één repository van de groep, zonder iets aan de forge te vragen: voor Repository groups. */
  acrossLocal(group: string, path: string): Promise<AcrossRepository> {

    return call(() => AcrossService.Local(group, path));
  }

  /** De remotes van één repository van de groep; leeg als de map geen repository (meer) is. */
  acrossRemotes(group: string, path: string): Promise<Remote[]> {

    return call(() => AcrossService.Remotes(group, path));
  }

  /** Wijzigt het adres van een remote van één repository van de groep. Er verandert niets op een forge. */
  acrossSetRemoteUrl(group: string, path: string, name: string, address: string): Promise<void> {

    return call(() => AcrossService.SetRemoteURL(group, path, name, address));
  }

  /** Maakt een remote de standaard van één repository van de groep; leeg haalt de standaard weg. */
  acrossSetDefaultRemote(group: string, path: string, name: string): Promise<void> {

    return call(() => AcrossService.SetDefaultRemote(group, path, name));
  }

  /** Verhuist een remote van één repository van de groep naar een andere host, zoals `moveRemote`. */
  acrossMoveRemote(group: string, path: string, input: MoveInput): Promise<MoveResult> {

    return call(() => AcrossService.MoveRemote(group, path, input));
  }

  /** Haalt een remote van één repository van de groep op, zonder iets te vragen. */
  acrossFetchRemote(group: string, path: string, name: string): Promise<void> {

    return call(() => AcrossService.FetchRemote(group, path, name));
  }

  /** De groepen repositories, met per map of hij nog een repository is. Een map die verdwenen is, blijft staan met status `missing`. */
  groups(): Promise<Group[]> {

    return call(() => GroupService.Groups());
  }

  /** Maakt een lege groep. */
  createGroup(name: string): Promise<void> {

    return call(() => GroupService.CreateGroup(name));
  }

  /** Geeft een groep een andere naam. */
  renameGroup(name: string, to: string): Promise<void> {

    return call(() => GroupService.RenameGroup(name, to));
  }

  /** Haalt een groep weg; de repositories zelf blijven staan. */
  deleteGroup(name: string): Promise<void> {

    return call(() => GroupService.DeleteGroup(name));
  }

  /** Zet de repository waar `path` in ligt in de groep. */
  addGroupFolder(name: string, path: string): Promise<void> {

    return call(() => GroupService.AddFolder(name, path));
  }

  /** Haalt een map uit de groep, ook als hij niet meer bestaat. */
  removeGroupFolder(name: string, path: string): Promise<void> {

    return call(() => GroupService.RemoveFolder(name, path));
  }

  /**
   * Haalt alle remotes van alle repositories in de groep op en geeft per repository de uitkomst. Een repository die mislukt stopt de rest
   * niet. De voortgang komt via `onGroupFetch`.
   */
  fetchGroup(name: string): Operation<GroupFetch> {

    return operation(() => GroupService.Fetch(name));
  }

  /** De stand van het MCP-endpoint. */
  mcpStatus(): Promise<EndpointStatus> {

    return call(() => EndpointService.Status());
  }

  /** Zet het MCP-endpoint aan of uit, op een poort. */
  saveMcp(enabled: boolean, port: number): Promise<EndpointStatus> {

    return call(() => EndpointService.Save(enabled, port));
  }

  /** Bewaart welke groepen acties een MCP-client mag vragen. */
  saveMcpActions(actions: MCPActions): Promise<EndpointStatus> {

    return call(() => EndpointService.SaveActions(actions));
  }

  /** Zet list_repositories aan of uit, de MCP-tool die de repositories van de gebruiker bij een forge toont. */
  saveMcpRepositories(on: boolean): Promise<EndpointStatus> {

    return call(() => EndpointService.SaveRepositories(on));
  }

  /**
   * Kiest waar een actie van een MCP-client bevestigd wordt: in de app, in de client zelf (ask), of met de eigen vraag van de client
   * (trust, behalve acties die niet terug te draaien zijn of iets op de forge zetten; alleen met het eigen token van de client).
   */
  setMcpApproval(client: string, approval: Approval): Promise<EndpointStatus> {

    return call(() => EndpointService.SetApproval(client, approval));
  }

  /** Maakt een nieuw token; clients met het oude moeten opnieuw ingesteld worden. */
  renewMcpToken(): Promise<EndpointStatus> {

    return call(() => EndpointService.RenewToken());
  }

  /**
   * Zet de configuratie voor een soort client (claudeCode of claudeDesktop) op het klembord: met het gedeelde token, of met `holder`, de
   * naam van een vertrouwde client, met diens eigen token.
   */
  copyMcpConfig(kind: McpConfigKind, holder = ''): Promise<void> {

    return call(() => EndpointService.CopyConfig(kind, holder));
  }

  /** De acties die MCP-clients vroegen, de nieuwste eerst. */
  mcpAuditLog(): Promise<AuditEntry[]> {

    return call(() => EndpointService.AuditLog());
  }

  /** Het antwoord op een bevestiging van een MCP-actie. */
  answerMcp(id: string, approved: boolean): Promise<void> {

    return call(() => EndpointService.Answer(id, approved));
  }

  /** Meldt wat de gebruiker ziet, voor de tools van het MCP-endpoint. */
  reportGuiState(state: GuiState): Promise<void> {

    return call(() => EndpointService.ReportState(state));
  }

  /** De bewaarde gesprekken met Claude waarin `query` voorkomt, de nieuwste eerst; leeg geeft ze alle. */
  savedConversations(query: string): Promise<ConversationSummary[]> {

    return call(() => AssistantService.SavedConversations(query));
  }

  savedConversation(id: string): Promise<SavedConversation> {

    return call(() => AssistantService.SavedConversation(id));
  }

  deleteSavedConversation(id: string): Promise<void> {

    return call(() => AssistantService.DeleteSavedConversation(id));
  }

  deleteSavedConversations(): Promise<void> {

    return call(() => AssistantService.DeleteSavedConversations());
  }

  /** Of de app gesprekken van Claude Code bij commits bewaart, en hoeveel er zijn. */
  transcriptStatus(): Promise<TranscriptStatus> {

    return call(() => TranscriptService.Status());
  }

  setTranscriptCopying(enabled: boolean): Promise<TranscriptStatus> {

    return call(() => TranscriptService.SetEnabled(enabled));
  }

  /** Het gesprek waarin `commit` ontstond, of `null`. */
  transcriptExcerpt(root: string, commit: string): Promise<TranscriptExcerpt | null> {

    return call(() => TranscriptService.Excerpt(root, commit));
  }

  deleteTranscriptExcerpt(commit: string): Promise<void> {

    return call(() => TranscriptService.Delete(commit));
  }

  deleteTranscriptExcerpts(): Promise<TranscriptStatus> {

    return call(() => TranscriptService.DeleteAll());
  }

  /** Of er een sleutel voor Claude is, en welk model. */
  assistantStatus(): Promise<AssistantStatus> {

    return call(() => AssistantService.Status());
  }

  /** Controleert de sleutel bij Anthropic en bewaart hem versleuteld. */
  saveAssistantKey(key: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveKey(key));
  }

  /** Haalt de sleutel weg. */
  removeAssistantKey(): Promise<AssistantStatus> {

    return call(() => AssistantService.RemoveKey());
  }

  /** Bewaart het model van Claude. */
  saveAssistantModel(model: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveModel(model));
  }

  /** Bewaart welke groepen acties van de app Claude als stap van een plan mag voorstellen. */
  saveAssistantActions(actions: MCPActions): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveActions(actions));
  }

  /** Bewaart wie de kleine dingen doet (Claude of een lokaal model); een eindpunt buiten deze computer vraagt `confirmRemote`. */
  saveSmallThings(provider: string, endpoint: string, model: string, confirmRemote: boolean): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveSmallThings(provider, endpoint, model, confirmRemote));
  }

  /** Bewaart wie één kleine functie doet ("claude", "local", of leeg om de standaard te volgen). */
  saveSmallFunction(name: string, provider: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveSmallFunction(name, provider));
  }

  /** Bewaart de sleutel van het lokale eindpunt in de kluis, nooit in de instellingen; leeg haalt hem weg. */
  saveLocalKey(key: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveLocalKey(key));
  }

  /** Controleert de sleutel van een aanbieder in de cloud (Mistral, Gemini, OpenAI) bij die aanbieder en bewaart hem in de kluis; leeg haalt hem weg. */
  saveCloudKey(provider: string, key: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveCloudKey(provider, key));
  }

  /** De chatmodellen die een aanbieder in de cloud nu aanbiedt; er moet een sleutel zijn. */
  cloudModels(provider: string): Promise<string[]> {

    return call(async () => (await AssistantService.CloudModels(provider)) ?? []);
  }

  /** Bewaart wie het zware werk doet: "claude", of een aanbieder in de cloud met een model. */
  saveHeavy(provider: string, model: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveHeavy(provider, model));
  }

  /** Bewaart het model van een aanbieder in de cloud; leeg haalt de keuze weg. */
  saveCloudModel(provider: string, model: string): Promise<AssistantStatus> {

    return call(() => AssistantService.SaveCloudModel(provider, model));
  }

  /** Antwoordt op een preview die de backend zelf liet zien (event `approval`): versturen, zonder de doorgestreepte onderdelen, of niet. */
  resolveApproval(id: string, send: boolean, excluded: string[]): Promise<void> {

    return call(() => AssistantService.ResolveApproval(id, send, excluded));
  }

  /** Laat een model een titel voor een branch voorstellen; zonder preview, dus niet met "eerst bevestigen" aan. */
  suggestBranchTitle(root: string): Promise<BranchTitle> {

    return call(() => AssistantService.SuggestBranchTitle(root));
  }

  /** Bouwt de tekst die naar het model zou gaan voor de titel van een branch. */
  previewBranchTitle(root: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewBranchTitle(root));
  }

  /** Verstuurt de geziene preview, zonder de doorgestreepte onderdelen, en geeft de titel. */
  sendBranchTitle(root: string, id: string, excluded: string[]): Promise<BranchTitle> {

    return call(() => AssistantService.SendBranchTitle(root, id, excluded));
  }

  /** Laat een model een label voor een taak voorstellen; zonder preview, dus niet met "eerst bevestigen" aan. */
  suggestTaskLabel(root: string, task: string): Promise<TaskLabel> {

    return call(() => AssistantService.SuggestTaskLabel(root, task));
  }

  /** Bouwt de tekst die naar het model zou gaan voor het label van een taak. */
  previewTaskLabel(root: string, task: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewTaskLabel(root, task));
  }

  /** Verstuurt de geziene preview, zonder de doorgestreepte onderdelen, en geeft het label. */
  sendTaskLabel(root: string, id: string, excluded: string[]): Promise<TaskLabel> {

    return call(() => AssistantService.SendTaskLabel(root, id, excluded));
  }

  /** Begint een gesprek over een open repository, eventueel vanuit een fout; geeft het id. */
  startAssistant(root: string, trouble: Trouble): Promise<string> {

    return call(() => AssistantService.Start(root, trouble));
  }

  /** Stelt een vraag; het antwoord komt via onAssistantEvent. */
  askAssistant(id: string, question: string): Promise<void> {

    return call(() => AssistantService.Ask(id, question));
  }

  /** Het antwoord op een plan of een bevestiging van Claude. */
  decideAssistant(id: string, request: string, approved: boolean, note: string): Promise<void> {

    return call(() => AssistantService.Decide(id, request, approved, note));
  }

  /** Breekt het antwoord af. */
  stopAssistant(id: string): Promise<void> {

    return call(() => AssistantService.Stop(id));
  }

  /** Sluit het gesprek. */
  closeAssistant(id: string): Promise<void> {

    return call(() => AssistantService.Close(id));
  }

  /** Laat Claude een commitbericht voorstellen voor wat gestaged is; de diff gaat naar Anthropic. */
  suggestCommitMessage(root: string): Promise<CommitMessage> {

    return call(() => AssistantService.SuggestCommitMessage(root));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor een commitbericht, na redactie, zonder iets te versturen. */
  previewCommitMessage(root: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewCommitMessage(root));
  }

  /** Verstuurt de geziene preview, zonder de doorgestreepte stukken, en geeft het voorgestelde bericht. */
  sendCommitMessage(root: string, id: string, excluded: string[]): Promise<CommitMessage> {

    return call(() => AssistantService.SendCommitMessage(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor een zin per bestand (nice 70); `mergeBase`: `from` is een basis, de diff loopt vanaf het afsplitspunt. */
  previewFileReasons(root: string, branch: string, from: string, to: string, mergeBase: boolean): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewFileReasons(root, branch, from, to, mergeBase));
  }

  /** Verstuurt de geziene preview van de zinnen per bestand, zonder de doorgestreepte stukken. */
  sendFileReasons(root: string, id: string, excluded: string[]): Promise<FileReasons> {

    return call(() => AssistantService.SendFileReasons(root, id, excluded));
  }

  /** Gooit een preview weg die niet verstuurd werd. */
  discardPreview(id: string): Promise<void> {

    return call(() => AssistantService.DiscardPreview(id));
  }

  /** Of de repository eerst wil zien en bevestigen wat er naar Claude gaat. */
  confirmBeforeSending(root: string): Promise<boolean> {

    return call(() => AssistantService.ConfirmBeforeSending(root));
  }

  /** Bewaart per repository of dat bevestigen eerst moet. */
  setConfirmBeforeSending(root: string, confirm: boolean): Promise<void> {

    return call(() => AssistantService.SetConfirmBeforeSending(root, confirm));
  }

  /** Laat Claude elk conflict in de tekst van de merge-editor oplossen; de tekst gaat naar Anthropic. */
  suggestResolution(root: string, path: string, text: string, ours: string, theirs: string): Promise<BlockResolution[]> {

    return call(() => AssistantService.SuggestResolution(root, path, text, ours, theirs));
  }

  /** Laat Claude de gestagede wijzigingen nakijken; de diff gaat naar Anthropic. */
  reviewStaged(root: string): Promise<Review> {

    return call(() => AssistantService.ReviewStaged(root));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor de review van de gestagede wijzigingen (nice 72). */
  previewReview(root: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewReview(root));
  }

  /** Verstuurt de geziene preview van de review, zonder de doorgestreepte stukken. */
  sendReview(root: string, id: string, excluded: string[]): Promise<Review> {

    return call(() => AssistantService.SendReview(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor een voorstel voor de conflicten in de tekst van de merge-editor. */
  previewResolution(root: string, path: string, text: string, ours: string, theirs: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewResolution(root, path, text, ours, theirs));
  }

  /** Verstuurt de geziene preview van het conflictvoorstel, zonder de doorgestreepte stukken. */
  sendResolution(root: string, id: string, excluded: string[]): Promise<BlockResolution[]> {

    return call(() => AssistantService.SendResolution(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan om een regel te formuleren. */
  previewRules(root: string, note: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewRules(root, note));
  }

  /** Verstuurt de geziene preview van een regel, zonder de doorgestreepte stukken. */
  sendRules(root: string, id: string, excluded: string[]): Promise<RuleSuggestion> {

    return call(() => AssistantService.SendRules(root, id, excluded));
  }

  /**
   * Laat Claude één vraag over de geschiedenis beantwoorden, met de commits die hij gebruikte. Alleen lezen; wat hij
   * leest gaat naar Anthropic. Afbreekbaar. Zonder commit als bron is de fout `assistant_no_sources`.
   */
  askHistory(root: string, question: string): Operation<HistoryAnswer> {

    return operation(() => AssistantService.AskHistory(root, question));
  }

  /**
   * Bouwt de tekst die naar Claude zou gaan voor het verhaal van een bestand (`path`, op `rev`) of van een branch (`base..rev`),
   * zonder iets te versturen (ROADMAP 78). Een bestand geeft `base` leeg; een branch geeft `path` leeg.
   */
  previewStory(root: string, path: string, rev: string, base: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewStory(root, path, rev, base));
  }

  /** Verstuurt de geziene preview van een verhaal, zonder de doorgestreepte commits; elke zin heeft commits als bron. */
  sendStory(root: string, id: string, excluded: string[]): Operation<Story> {

    return operation(() => AssistantService.SendStory(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor de samenvatting van de Repository tour, zonder iets te versturen (ROADMAP 79). */
  previewTour(root: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewTour(root));
  }

  /** Verstuurt de geziene preview van de tour, zonder de doorgestreepte mappen; mappen die niet in de kaart staan komen niet terug. */
  sendTour(root: string, id: string, excluded: string[]): Operation<TourSummary> {

    return operation(() => AssistantService.SendTour(root, id, excluded));
  }

  /** Bouwt de tekst die naar Claude zou gaan voor de samenvatting van de overdrachtsnotitie van de agent in de worktree op `path`, zonder iets te versturen (ROADMAP 83). */
  previewHandoverSummary(root: string, path: string): Promise<PromptPreview> {

    return call(() => AssistantService.PreviewHandoverSummary(root, path));
  }

  /** Verstuurt de geziene preview van de overdracht, zonder de doorgestreepte delen; Claude geeft wat gedaan is, wat faalt en wat al geprobeerd is. */
  sendHandoverSummary(root: string, id: string, excluded: string[]): Promise<HandoverSummary> {

    return call(() => AssistantService.SendHandoverSummary(root, id, excluded));
  }

  /** Vat de overdrachtsnotitie samen zonder preview; weigert met `assistant_confirm_required` als de repository om bevestiging vraagt. */
  summarizeHandover(root: string, path: string): Promise<HandoverSummary> {

    return call(() => AssistantService.SummarizeHandover(root, path));
  }

  /** Of de herkomst van een commit uit een agent-worktree ook de opdracht aan de agent bewaart. Standaard niet. */
  provenanceRequestIncluded(root: string): Promise<boolean> {

    return call(() => ProvenanceService.RequestIncluded(root));
  }

  /** Bewaart of de herkomst ook de opdracht bevat (zonder geheimen); alleen voor nieuwe herkomsten. */
  setProvenanceRequestIncluded(root: string, include: boolean): Promise<void> {

    return call(() => ProvenanceService.SetRequestIncluded(root, include));
  }

  /** Het aandeel van agents per bestand en map direct onder `dir` (leeg is de hele repository), met wat er nog van staat. */
  agentShare(root: string, dir: string): Promise<AgentShare> {

    return call(() => ProvenanceService.Share(root, dir));
  }

  /** Zet de repository terug naar een herstelpunt. */
  restore(root: string, id: string): Promise<void> {

    return call(() => AssistantService.Restore(root, id));
  }

  /** Of de app met Windows kan starten, en of dat aan staat. */
  autostartStatus(): Promise<AutostartStatus> {

    return call(() => AutostartService.Status());
  }

  /** Zet starten met Windows (in de tray) aan of uit. */
  setAutostart(enabled: boolean): Promise<void> {

    return call(() => AutostartService.SetEnabled(enabled));
  }

  /** Of het kruisje de app alleen in de tray verbergt, zodat er een knop om af te sluiten hoort. */
  quitAvailable(): Promise<boolean> {

    return call(() => QuitService.Available());
  }

  /** Sluit de app af, met alles wat erin draait. */
  quit(): Promise<void> {

    return call(() => QuitService.Quit());
  }

  /** De versie van de app, en of en hoe hij naar updates zoekt. */
  updateStatus(): Promise<UpdateStatus> {

    return call(() => UpdateService.Status());
  }

  /** Zet het vanzelf zoeken naar updates aan of uit. */
  setAutomaticUpdates(automatic: boolean): Promise<void> {

    return call(() => UpdateService.SetAutomatic(automatic));
  }

  /** Zoekt de nieuwste release; `null` als er geen nieuwere is dan deze app. */
  checkForUpdate(): Promise<UpdateRelease | null> {

    return call(() => UpdateService.Check());
  }

  /** Haalt de installer van de gevonden release op, controleert hem, start hem en sluit de app. */
  installUpdate(): Promise<void> {

    return call(() => UpdateService.Install());
  }

  /** Of dicteren kan, en of de spraakherkenning is geïnstalleerd of nu wordt opgehaald. */
  voiceStatus(): Promise<VoiceStatus> {

    return call(() => VoiceService.Status());
  }

  /**
   * Haalt de spraakherkenning op en controleert hem: het programma (als het er nog niet is) en het model van deze
   * kwaliteit, `fast` (190 MB) of `accurate` (574 MB). Duurt even; `voiceStatus` meldt de voortgang.
   */
  installVoice(quality: string): Promise<void> {

    return call(() => VoiceService.Install(quality));
  }

  /** Haalt de spraakherkenning weer weg. */
  removeVoice(): Promise<void> {

    return call(() => VoiceService.Remove());
  }

  /** Zet een opname (16 kHz mono 16 bit WAV, als base64) op de machine zelf om in tekst; leeg zonder spraak. */
  transcribe(wavBase64: string, language: string, quality: string): Promise<string> {

    return call(() => VoiceService.Transcribe(wavBase64, language, quality));
  }

  /** Opent een http(s)-adres in de browser van de gebruiker; elk ander schema weigert het met `invalid_argument`. */
  openUrl(url: string): Promise<void> {

    return call(async () => Browser.OpenURL(checkedWebUrl(url)));
  }

  /** Toont de opslaan-dialoog met `name` als voorstel; `null` als de gebruiker annuleert. */
  async chooseSaveFile(title: string, name: string): Promise<string | null> {

    const path = await call(() => DialogService.ChooseSaveFile(title, name));

    return path === '' ? null : path;
  }

  /** De patch van een commit, een bereik of de gestagede wijzigingen als tekst, om te kopiëren. */
  getPatch(root: string, source: PatchSource): Promise<Patch> {

    return call(() => PatchService.Get(root, source));
  }

  /** De bestanden van `rev` als archief; de extensie van `file` bepaalt het formaat. */
  saveArchive(root: string, rev: string, file: string): Promise<void> {

    return call(() => PatchService.SaveArchive(root, rev, file));
  }

  /** Geschiedenis als één bestand; een lege `ref` is alle branches en tags. */
  saveBundle(root: string, ref: string, file: string): Promise<void> {

    return call(() => PatchService.SaveBundle(root, ref, file));
  }

  /** Schrijft de patch byte voor byte naar `file` (uit de opslaan-dialoog). */
  savePatch(root: string, source: PatchSource, file: string): Promise<void> {

    return call(() => PatchService.Save(root, source, file));
  }

  /** Toont de open-dialoog voor een patchbestand; `null` als de gebruiker annuleert. */
  async chooseOpenFile(title: string): Promise<string | null> {

    const path = await call(() => DialogService.ChooseOpenFile(title));

    return path === '' ? null : path;
  }

  /** Zegt wat het toepassen van een patch zou doen, zonder iets te veranderen (git apply --check). */
  previewPatch(root: string, input: PatchInput, threeWay: boolean): Promise<ApplyPreview> {

    return call(() => PatchService.Preview(root, input, threeWay));
  }

  /** Past een patch toe, met een snapshot vooraf en een regel in Ongedaan maken. */
  applyPatch(root: string, input: PatchInput, options: ApplyOptions): Promise<ApplyResult> {

    return call(() => PatchService.Apply(root, input, options));
  }

  /** De config van de repository met per regel scope en bestand; geheimen zijn weggepoetst. */
  listConfig(root: string): Promise<ConfigReport> {

    return call(() => ConfigService.List(root));
  }

  /** Toont de mapkiezer; `null` als de gebruiker annuleert. */
  async chooseDirectory(title: string): Promise<string | null> {

    const path = await call(() => DialogService.ChooseDirectory(title));

    return path === '' ? null : path;
  }

  /** Zet de titel van het venster. */
  setWindowTitle(title: string): Promise<void> {

    return call(() => Window.SetTitle(title));
  }

}

/**
 * Zet base64 om naar bytes. Go stuurt `[]byte` als base64: een stuk uitvoer kan midden in een
 * UTF-8-teken ophouden, en xterm.js zet de bytes pas zelf om naar tekst.
 */
export function decodeBase64(text: string): Uint8Array {

  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);

  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }

  return bytes;
}

async function call<T>(run: () => PromiseLike<T>): Promise<T> {

  try {
    return await run();
  } catch (error) {
    throw toAppError(error);
  }
}

function operation<T>(run: () => CancellablePromise<T>): Operation<T> {

  const promise = run();

  return { result: call(() => promise), cancel: () => void promise.cancel() };
}
