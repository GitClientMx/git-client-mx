import { Injectable, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitMessage, Review } from '../wails/backend';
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
  private readonly suggestingState = signal(false);
  private readonly suggestErrorState = signal<AppError | null>(null);
  private readonly reviewingState = signal(false);

  /** Of er nu een commit gemaakt wordt; hooks kunnen even duren. */
  readonly committing = this.committingState.asReadonly();
  /** Waarom de laatste commit mislukte. */
  readonly error = this.errorState.asReadonly();
  /** Of Claude een bericht aan het bedenken is. */
  readonly suggesting = this.suggestingState.asReadonly();
  /** Waarom het laatste voorstel of de laatste review niet lukte. */
  readonly suggestError = this.suggestErrorState.asReadonly();
  /** Of Claude de gestagede wijzigingen aan het nakijken is. */
  readonly reviewing = this.reviewingState.asReadonly();

  /**
   * Maakt een commit van wat gestaged is, of past met `amend` de laatste aan.
   *
   * @returns of het gelukt is.
   */
  async commit(message: string, amend: boolean, skipHooks = false): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return false;
    }

    this.committingState.set(true);
    this.errorState.set(null);

    try {
      this.repositories.updateHead(await (skipHooks ? this.backend.commitSkippingHooks(root, message, amend) : this.backend.commit(root, message, amend)));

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

  /** Laat Claude een bericht voorstellen voor wat gestaged is; `null` als dat niet lukte. */
  async suggest(): Promise<CommitMessage | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.suggestingState()) {
      return null;
    }

    this.suggestingState.set(true);
    this.suggestErrorState.set(null);

    try {
      return await this.backend.suggestCommitMessage(root);
    } catch (error) {
      this.suggestErrorState.set(toAppError(error));

      return null;
    } finally {
      this.suggestingState.set(false);
    }
  }

  /** Laat Claude de gestagede wijzigingen nakijken; `null` als dat niet lukte. */
  async review(): Promise<Review | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.reviewingState()) {
      return null;
    }

    this.reviewingState.set(true);
    this.suggestErrorState.set(null);

    try {
      return await this.backend.reviewStaged(root);
    } catch (error) {
      this.suggestErrorState.set(toAppError(error));

      return null;
    } finally {
      this.reviewingState.set(false);
    }
  }

  /** Verbergt de fout van de laatste commit. */
  dismissError(): void {

    this.errorState.set(null);
  }
}
