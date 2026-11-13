import { Injectable, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';

/**
 * Commits maken in de geopende repository.
 */
@Injectable({ providedIn: 'root' })
export class CommitStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);

  private readonly committingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);

  /** Of er nu een commit gemaakt wordt; hooks kunnen even duren. */
  readonly committing = this.committingState.asReadonly();
  /** Waarom de laatste commit mislukte. */
  readonly error = this.errorState.asReadonly();

  /**
   * Maakt een commit van wat gestaged is, of past met `amend` de laatste aan.
   *
   * @returns of het gelukt is.
   */
  async commit(message: string, amend: boolean): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return false;
    }

    this.committingState.set(true);
    this.errorState.set(null);

    try {
      this.repositories.updateHead(await this.backend.commit(root, message, amend));

      return true;
    } catch (error) {
      this.errorState.set(toAppError(error));

      return false;
    } finally {
      this.committingState.set(false);
      await this.changes.refresh();
    }
  }

  /** Het bericht van de laatste commit, om een amend mee te beginnen; leeg als er geen is. */
  async lastMessage(): Promise<string> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return '';
    }

    try {
      return await this.backend.lastCommitMessage(root);
    } catch {
      return '';
    }
  }

  /** Verbergt de fout van de laatste commit. */
  dismissError(): void {

    this.errorState.set(null);
  }
}
