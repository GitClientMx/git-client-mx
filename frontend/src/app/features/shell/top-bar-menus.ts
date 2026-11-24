import { Injectable, signal } from '@angular/core';

/**
 * Laat de pull-downs in de top bar opengaan van buiten de knop: met een sneltoets (Ctrl+B, Ctrl+O) of vanuit de command
 * palette. Elke vraag hoogt een teller op; het menu kijkt naar zijn teller en gaat open.
 */
@Injectable({ providedIn: 'root' })
export class TopBarMenus {

  private readonly branchState = signal(0);
  private readonly repositoryState = signal(0);

  /** Hoe vaak het branch-menu gevraagd is; alleen de verandering telt. */
  readonly branch = this.branchState.asReadonly();
  /** Hoe vaak het repository-menu gevraagd is. */
  readonly repository = this.repositoryState.asReadonly();

  openBranch(): void {

    this.branchState.update((count) => count + 1);
  }

  openRepository(): void {

    this.repositoryState.update((count) => count + 1);
  }
}
