import { Injectable } from '@angular/core';
import { AskpassRequest as AskpassRequestEvent, RepoChanged, SyncProgress as SyncProgressEvent } from '@bindings/events';
import { DialogService } from '@bindings/git-client-mx/internal/desktop';
import {
  AskpassRequest,
  AskpassService,
  BranchList,
  BranchService,
  ChangesService,
  CommitDetails,
  CommitService,
  ConflictFile,
  ConflictResolution,
  ConflictService,
  DiffArea,
  FileDiff,
  GitInfo,
  Head,
  HistoryQuery,
  HistoryService,
  LineSelection,
  LogPage,
  OperationService,
  PullOutcome,
  PullStrategy,
  RecentRepository,
  Repository,
  RepositoryService,
  Status,
  SyncProgress,
  SyncService,
  SystemService,
} from '@bindings/git-client-mx/internal/services';
import { CancellablePromise, Events, Window } from '@wailsio/runtime';

import { toAppError } from './app-error';

export type {
  AskpassRequest,
  BranchInfo,
  BranchList,
  CommitDetails,
  CommitFile,
  ConflictFile,
  ConflictVersion,
  DiffLine,
  FileDiff,
  FileStatus,
  GitInfo,
  GraphEdge,
  GraphRow,
  Head,
  HistoryQuery,
  Hunk,
  LineSelection,
  LogEntry,
  LogPage,
  OperationState,
  RecentRepository,
  Ref,
  Repository,
  Status,
  SyncProgress,
  TagInfo,
} from '@bindings/git-client-mx/internal/services';
export {
  ChangeKind,
  ConflictKind,
  ConflictResolution,
  DiffArea,
  EdgeKind,
  LineKind,
  OperationKind,
  PullOutcome,
  PullStrategy,
  RefKind,
  SyncOperation,
} from '@bindings/git-client-mx/internal/services';

/** Een lopende aanroep die te annuleren is, zoals een fetch. Annuleren stopt ook git. */
export interface Operation<T> {
  result: Promise<T>;
  cancel(): void;
}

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

  /** Opent de werkmap waar `path` in ligt; `path` moet absoluut zijn. */
  openRepository(path: string): Promise<Repository> {

    return call(() => RepositoryService.Open(path));
  }

  /** Sluit de repository en stopt met volgen. */
  closeRepository(root: string): Promise<void> {

    return call(() => RepositoryService.Close(root));
  }

  /** De recente repositories, de laatst geopende eerst. */
  recentRepositories(): Promise<RecentRepository[]> {

    return call(() => RepositoryService.Recent());
  }

  /** Haalt een repository uit de recente lijst. */
  forgetRecentRepository(path: string): Promise<void> {

    return call(() => RepositoryService.ForgetRecent(path));
  }

  /** De status van de werkmap. */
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

  /** De diff van één bestand. */
  diff(root: string, path: string, origPath: string, area: DiffArea): Promise<FileDiff> {

    return call(() => ChangesService.Diff(root, path, origPath, area));
  }

  /** Maakt een commit (of past de laatste aan) en geeft de nieuwe HEAD. */
  commit(root: string, message: string, amend: boolean): Promise<Head> {

    return call(() => CommitService.Commit(root, message, amend));
  }

  /** Het bericht van de laatste commit; leeg zonder commits. */
  lastCommitMessage(root: string): Promise<string> {

    return call(() => CommitService.LastMessage(root));
  }

  /** Een pagina van de historie, met graph als er niet gefilterd wordt. */
  log(root: string, query: HistoryQuery, offset: number, limit: number): Promise<LogPage> {

    return call(() => HistoryService.Log(root, query, offset, limit));
  }

  /** Een commit met volledig bericht en gewijzigde bestanden. */
  commitDetails(root: string, hash: string): Promise<CommitDetails> {

    return call(() => HistoryService.Commit(root, hash));
  }

  /** De diff van één bestand in een commit, ten opzichte van de eerste ouder. */
  commitDiff(root: string, hash: string, path: string, origPath: string): Promise<FileDiff> {

    return call(() => HistoryService.CommitDiff(root, hash, path, origPath));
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

  /** Hernoemt een lokale branch. */
  renameBranch(root: string, from: string, to: string): Promise<void> {

    return call(() => BranchService.Rename(root, from, to));
  }

  /** Verwijdert een lokale branch; zonder force alleen als hij nergens commits mee verliest. */
  deleteBranch(root: string, name: string, force: boolean): Promise<void> {

    return call(() => BranchService.Delete(root, name, force));
  }

  /** Haalt alle remotes op. */
  fetch(root: string): Operation<void> {

    return operation(() => SyncService.Fetch(root));
  }

  /** Haalt de upstream op en brengt de huidige branch bij. */
  pull(root: string, strategy: PullStrategy, remember: boolean): Operation<PullOutcome> {

    return operation(() => SyncService.Pull(root, strategy, remember));
  }

  /** Pusht de huidige branch. */
  push(root: string): Operation<void> {

    return operation(() => SyncService.Push(root));
  }

  /** Merget een branch, remote branch of tag in de huidige branch; met noFF altijd een merge-commit. */
  merge(root: string, ref: string, noFF: boolean): Promise<void> {

    return call(() => OperationService.Merge(root, ref, noFF));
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

  /** De versies van een bestand met een conflict, en de samenvoeging van git. */
  conflictFile(root: string, path: string): Promise<ConflictFile> {

    return call(() => ConflictService.File(root, path));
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

  /**
   * Roept `handler` aan bij elke voortgangsmelding van fetch, pull of push.
   *
   * @returns een functie die het luisteren stopt.
   */
  onSyncProgress(handler: (progress: SyncProgress) => void): () => void {

    return Events.On(SyncProgressEvent, (event) => handler(event.data));
  }

  /**
   * Roept `handler` aan als git de gebruiker iets vraagt, zoals een wachtwoord.
   *
   * @returns een functie die het luisteren stopt.
   */
  onAskpassRequest(handler: (request: AskpassRequest) => void): () => void {

    return Events.On(AskpassRequestEvent, (event) => handler(event.data));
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

  /**
   * Roept `handler` aan als de git-metadata van een geopende repository verandert.
   *
   * @returns een functie die het luisteren stopt.
   */
  onRepositoryChanged(handler: (root: string) => void): () => void {

    return Events.On(RepoChanged, (event) => handler(event.data));
  }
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
