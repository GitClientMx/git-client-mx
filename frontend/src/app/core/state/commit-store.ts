import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { readStored, writeStored } from '../../shared/storage';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, CoAuthor, CommitMessage, Head, PromptPreview, Review } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { SentGate, sendGated } from './prompt-gate';
import { RepositoryStore } from './repository-store';

/** Waaronder bewaard staat of commits in `root` een Signed-off-by krijgen. */
function signoffKey(root: string): string {

  return `commit-signoff:${root}`;
}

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
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly signoffChanges = signal(0);

  /** Of commits in de geopende repository een Signed-off-by-regel krijgen. */
  readonly signoff = computed(() => {
    // localStorage is geen signal; setSignoff telt dit op.
    this.signoffChanges();
    const root = this.root();

    return root !== null && readStored(signoffKey(root)) === 'true';
  });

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

  constructor() {

    // Een fout hoort bij de repository waarin hij ontstond; in een andere tab zegt hij niets.
    effect(() => {
      this.root();
      untracked(() => {
        this.errorState.set(null);
        this.suggestErrorState.set(null);
      });
    });
  }

  /** Of `root` nog de repository is die open staat; zo niet, dan is een antwoord of fout van daar te laat. */
  private isOpen(root: string): boolean {

    return this.root() === root;
  }

  /**
   * Maakt een commit van wat gestaged is, of past met `amend` de laatste aan.
   *
   * Met `coAuthors` komt elk als trailer Co-authored-by onder het bericht.
   *
   * @returns of het gelukt is.
   */
  async commit(message: string, amend: boolean, skipHooks = false, coAuthors: CoAuthor[] = []): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return false;
    }

    this.committingState.set(true);
    this.errorState.set(null);

    try {
      // De HEAD hoort bij de repository waarin gecommit werd, ook als de gebruiker intussen van tab wisselde.
      this.repositories.updateHead(root, await this.send(root, message, amend, skipHooks, coAuthors));

      return true;
    } catch (error) {
      if (this.isOpen(root)) {
        this.errorState.set(toAppError(error));
      }

      return false;
    } finally {
      this.committingState.set(false);

      // Een andere tab heeft zijn eigen verversing; de status van die tab hoeft hier niet mee.
      if (this.isOpen(root)) {
        await this.changes.refresh();
      }
    }
  }

  /** Zet Signed-off-by aan of uit voor de geopende repository; de keuze blijft bewaard. */
  setSignoff(on: boolean): void {

    const root = this.repositories.repository()?.root;

    if (root !== undefined) {
      writeStored(signoffKey(root), String(on));
      this.signoffChanges.update((count) => count + 1);
    }
  }

  private send(root: string, message: string, amend: boolean, skipHooks: boolean, coAuthors: CoAuthor[]): Promise<Head> {

    if (readStored(signoffKey(root)) === 'true') {
      return this.backend.commitSignedOff(root, message, amend, skipHooks, coAuthors);
    }

    if (coAuthors.length > 0) {
      return this.backend.commitWithCoAuthors(root, message, amend, skipHooks, coAuthors);
    }

    return skipHooks ? this.backend.commitSkippingHooks(root, message, amend) : this.backend.commit(root, message, amend);
  }

  /** Het commitsjabloon (commit.template) van deze repository; leeg als er geen is of het niet te lezen is. */
  async template(): Promise<string> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return '';
    }

    try {
      return await this.backend.commitTemplate(root);
    } catch {
      return '';
    }
  }

  /** De auteurs uit de recente geschiedenis, als suggestie voor mede-auteurs; leeg als dat niet lukt. */
  async coAuthorSuggestions(): Promise<CoAuthor[]> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return [];
    }

    try {
      return await this.backend.coAuthorSuggestions(root);
    } catch {
      return [];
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
      const message = await this.backend.suggestCommitMessage(root);

      return this.isOpen(root) ? message : null;
    } catch (error) {
      this.suggestFailed(root, error);

      return null;
    } finally {
      this.suggestingState.set(false);
    }
  }

  /** Of deze repository eerst wil zien en bevestigen wat er naar Claude gaat; zonder antwoord geldt de veilige kant. */
  async confirmBeforeSending(): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return false;
    }

    try {
      return await this.backend.confirmBeforeSending(root);
    } catch {
      return true;
    }
  }

  /** Bewaart per repository of de preview altijd eerst komt. */
  async setConfirmBeforeSending(confirm: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root !== undefined) {
      await this.backend.setConfirmBeforeSending(root, confirm);
    }
  }

  /** Bouwt de tekst die naar Claude zou gaan voor een commitbericht; `null` als dat niet lukte. */
  async preview(): Promise<PromptPreview | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.suggestingState()) {
      return null;
    }

    this.suggestErrorState.set(null);

    try {
      const preview = await this.backend.previewCommitMessage(root);

      return this.isOpen(root) ? preview : null;
    } catch (error) {
      this.suggestFailed(root, error);

      return null;
    }
  }

  /** Stuurt de geziene preview, zonder de doorgestreepte stukken; `null` als dat niet lukte. */
  async sendPreview(id: string, excluded: string[]): Promise<CommitMessage | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.suggestingState()) {
      return null;
    }

    this.suggestingState.set(true);
    this.suggestErrorState.set(null);

    try {
      const message = await this.backend.sendCommitMessage(root, id, excluded);

      return this.isOpen(root) ? message : null;
    } catch (error) {
      this.suggestFailed(root, error);

      return null;
    } finally {
      this.suggestingState.set(false);
    }
  }

  /** Gooit een preview weg die niet verstuurd werd. */
  async discardPreview(id: string): Promise<void> {

    try {
      await this.backend.discardPreview(id);
    } catch {
      // Een preview die blijft hangen verdwijnt vanzelf: de backend bewaart er maar een paar.
    }
  }

  /**
   * Laat Claude de gestagede wijzigingen nakijken; `null` als dat niet lukte of de gebruiker de preview annuleerde.
   * Vraagt de repository om bevestiging vooraf, dan gaat het via `gate` (het venster Show what is sent).
   */
  async review(gate?: SentGate): Promise<Review | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.reviewingState()) {
      return null;
    }

    this.reviewingState.set(true);
    this.suggestErrorState.set(null);

    try {
      return await sendGated(this.backend, root, gate, {
        preview: () => this.backend.previewReview(root),
        send: (id, excluded) => this.backend.sendReview(root, id, excluded),
        direct: () => this.backend.reviewStaged(root),
      });
    } catch (error) {
      this.suggestFailed(root, error);

      return null;
    } finally {
      this.reviewingState.set(false);
    }
  }

  private suggestFailed(root: string, error: unknown): void {

    if (this.isOpen(root)) {
      this.suggestErrorState.set(toAppError(error));
    }
  }

  /** Verbergt de fout van de laatste commit. */
  dismissError(): void {

    this.errorState.set(null);
  }
}
