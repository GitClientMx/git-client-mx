import { Injectable } from '@angular/core';
import { RepoChanged } from '@bindings/events';
import { DialogService } from '@bindings/git-client-mx/internal/desktop';
import {
  ChangesService,
  CommitDetails,
  CommitService,
  DiffArea,
  FileDiff,
  GitInfo,
  Head,
  HistoryQuery,
  HistoryService,
  LogPage,
  RecentRepository,
  Repository,
  RepositoryService,
  Status,
  SystemService,
} from '@bindings/git-client-mx/internal/services';
import { Events, Window } from '@wailsio/runtime';

import { toAppError } from './app-error';

export type {
  CommitDetails,
  CommitFile,
  DiffLine,
  FileDiff,
  FileStatus,
  GitInfo,
  GraphEdge,
  GraphRow,
  Head,
  HistoryQuery,
  Hunk,
  LogEntry,
  LogPage,
  RecentRepository,
  Ref,
  Repository,
  Status,
} from '@bindings/git-client-mx/internal/services';
export { ChangeKind, ConflictKind, DiffArea, EdgeKind, LineKind, RefKind } from '@bindings/git-client-mx/internal/services';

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
