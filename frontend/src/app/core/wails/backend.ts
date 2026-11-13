import { Injectable } from '@angular/core';
import { DialogService } from '@bindings/git-client-mx/internal/desktop';
import { GitInfo, Repository, RepositoryService, SystemService } from '@bindings/git-client-mx/internal/services';
import { Window } from '@wailsio/runtime';

import { toAppError } from './app-error';

export type { GitInfo, Head, Repository } from '@bindings/git-client-mx/internal/services';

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

async function call<T>(run: () => PromiseLike<T>): Promise<T> {

  try {
    return await run();
  } catch (error) {
    throw toAppError(error);
  }
}
