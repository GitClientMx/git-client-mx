import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, FileDiff, OperationKind, Stash, StashFile } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { DiffPreferences } from '../../shared/diff/diff-preferences';

/** Hoe een actie afliep die na het opbergen opnieuw geprobeerd wordt. */
export type RetryOutcome = 'done' | 'conflict' | 'failed';

/** Een actie die mislukte omdat lokale wijzigingen in de weg stonden, om opnieuw te proberen. */
export interface Retry {
  /** Wat de actie doet, zoals "wisselen naar feature". */
  label: string;
  run: () => Promise<RetryOutcome>;
}

/** Een stash die de app voor een actie maakte en nog terug moet. */
export interface PendingStash {
  stash: Stash;
  label: string;
}

/** De titel van een stash: het eigen bericht, of anders de branch. */
export function stashTitle(stash: Stash): string {

  return stash.auto ? `Wijzigingen op ${stash.branch || 'een losse HEAD'}` : stash.message;
}

/**
 * De stashes van de geopende repository: de lijst, de gekozen stash met bestanden en diff, en
 * opbergen, toepassen en weggooien.
 *
 * Ook het opbergen en opnieuw proberen: weigert git te wisselen, mergen, rebasen of pullen omdat
 * lokale wijzigingen in de weg staan, dan biedt de store die actie hier aan (`offer`). Opnieuw
 * proberen bergt de wijzigingen op, doet de actie en zet ze terug. Stopt de actie voor conflicten,
 * dan blijft de stash klaarstaan (`pending`) tot de gebruiker hem terugzet.
 */
@Injectable({ providedIn: 'root' })
export class StashStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly listState = signal<Stash[] | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedHash = signal<string | null>(null);
  private readonly filesState = signal<StashFile[] | null>(null);
  private readonly filesErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<StashFile | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);
  private readonly busyState = signal(false);
  private readonly actionErrorState = signal<AppError | null>(null);
  private readonly noticeState = signal<string | null>(null);
  private readonly retryState = signal<Retry | null>(null);
  private readonly pendingState = signal<PendingStash | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private request = 0;
  private detailRequest = 0;

  /** De stashes, de nieuwste eerst. */
  readonly stashes = computed(() => this.listState() ?? []);
  readonly loaded = computed(() => this.listState() !== null);
  readonly error = this.errorState.asReadonly();
  readonly selected = computed(() => this.stashes().find((stash) => stash.hash === this.selectedHash()) ?? null);
  readonly files = this.filesState.asReadonly();
  readonly filesError = this.filesErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();
  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.actionErrorState.asReadonly();
  /** Een korte melding over wat er gebeurde, zoals na opnieuw proberen. */
  readonly notice = this.noticeState.asReadonly();
  /** De actie die opnieuw kan na opbergen, of `null`. */
  readonly retry = this.retryState.asReadonly();
  /** De stash die nog terug moet na een actie die voor conflicten stopte. */
  readonly pending = this.pendingState.asReadonly();
  /** Of er een merge, rebase of andere bewerking loopt; terugzetten kan dan niet. */
  readonly operationRunning = computed(() => (this.changes.status()?.operation.kind ?? OperationKind.OperationNone) !== OperationKind.OperationNone);

  constructor() {

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => {
        const file = this.selectedFileState();

        if (file !== null) {
          this.selectFile(file);
        }
      });
    });

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.reset();
          void this.load();
        });
      }
    });

    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.root()) {
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(stopListening);

    if (lastRoot !== null) {
      void this.load();
    }
  }

  /** Haalt de lijst (opnieuw) op; de gekozen stash blijft gekozen als hij er nog is. */
  async load(): Promise<void> {

    const root = this.root();
    const request = ++this.request;

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.stashes(root);

      if (request !== this.request) {
        return;
      }

      this.listState.set(list);
      this.errorState.set(null);

      if (!list.some((stash) => stash.hash === this.selectedHash())) {
        this.select(list[0]?.hash ?? null);
      }

      // Weggegooid of teruggezet buiten de app om: niets meer om op te wachten.
      const pending = this.pendingState();

      if (pending !== null && !list.some((stash) => stash.hash === pending.stash.hash)) {
        this.pendingState.set(null);
      }
    } catch (error) {
      if (request === this.request) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Kiest een stash en laadt zijn bestanden; de eerste wordt gekozen. */
  select(hash: string | null): void {

    const root = this.root();
    const request = ++this.detailRequest;

    this.selectedHash.set(hash);
    this.filesState.set(null);
    this.filesErrorState.set(null);
    this.selectedFileState.set(null);
    this.diffState.set(null);
    this.diffErrorState.set(null);

    if (root === null || hash === null) {
      return;
    }

    this.backend.stashFiles(root, hash).then(
      (files) => {
        if (request === this.detailRequest) {
          this.filesState.set(files);

          if (files.length > 0) {
            this.selectFile(files[0]);
          }
        }
      },
      (error: unknown) => {
        if (request === this.detailRequest) {
          this.filesErrorState.set(toAppError(error));
        }
      },
    );
  }

  /** Kiest een bestand in de gekozen stash en laadt de diff. */
  selectFile(file: StashFile): void {

    const root = this.root();
    const hash = this.selectedHash();
    const request = this.detailRequest;

    this.selectedFileState.set(file);
    this.diffLoadingState.set(true);
    this.diffErrorState.set(null);

    if (root === null || hash === null) {
      return;
    }

    this.backend.stashDiff(root, hash, file.path, file.origPath, file.untracked, this.preferences.ignoreWhitespace()).then(
      (diff) => {
        if (request === this.detailRequest && this.selectedFileState() === file) {
          this.diffState.set(diff);
          this.diffLoadingState.set(false);
        }
      },
      (error: unknown) => {
        if (request === this.detailRequest && this.selectedFileState() === file) {
          this.diffState.set(null);
          this.diffErrorState.set(toAppError(error));
          this.diffLoadingState.set(false);
        }
      },
    );
  }

  /** Bergt de lokale wijzigingen op; met untracked ook de niet-gevolgde bestanden. */
  async push(message: string, untrackedFiles: boolean): Promise<Stash | null> {

    const result: { stash: Stash | null } = { stash: null };

    await this.act(async (root) => {
      result.stash = await this.backend.stashPush(root, message, untrackedFiles);
    });

    if (result.stash !== null) {
      this.select(result.stash.hash);
    }

    return result.stash;
  }

  /** Zet een stash terug; met pop wordt hij daarna weggegooid. Bij conflicten blijft hij bewaard. */
  async apply(stash: Stash, pop: boolean): Promise<RetryOutcome> {

    const outcome = await this.applyStash(stash, pop);

    if (outcome === 'done') {
      this.noticeState.set(`${pop ? 'Teruggezet en weggegooid' : 'Teruggezet'}: ${stashTitle(stash)}.`);
    }

    return outcome;
  }

  /** Gooit een stash weg. */
  drop(stash: Stash): Promise<boolean> {

    return this.act((root) => this.backend.stashDrop(root, stash.index, stash.hash));
  }

  /** Biedt een actie aan die mislukte omdat lokale wijzigingen in de weg stonden. */
  offer(label: string, run: () => Promise<RetryOutcome>): void {

    this.retryState.set({ label, run });
  }

  /**
   * Bergt de lokale wijzigingen op, doet de aangeboden actie opnieuw en zet ze terug. Stopt de
   * actie voor conflicten, dan blijft de stash klaarstaan; mislukt hij, dan gaan de wijzigingen
   * meteen terug.
   */
  async retryWithStash(): Promise<RetryOutcome> {

    const retry = this.retryState();
    const root = this.root();

    if (retry === null || root === null || this.busyState()) {
      return 'failed';
    }

    this.retryState.set(null);
    this.noticeState.set(null);

    // Met de niet-gevolgde bestanden: ook die kunnen in de weg staan.
    const stash = await this.push(`Opgeborgen voor ${retry.label}`, true);

    if (stash === null) {
      return 'failed';
    }

    const outcome = await retry.run();

    switch (outcome) {
      case 'done': {
        const back = await this.applyStash(stash, true);

        if (back === 'done') {
          this.noticeState.set(`Opgeborgen, ${retry.label} gelukt, en je wijzigingen zijn terug.`);
        }

        return back === 'done' ? 'done' : 'conflict';
      }
      case 'conflict':
        this.pendingState.set({ stash, label: retry.label });

        return 'conflict';
      default:
        // De actie lukte ook zo niet: de wijzigingen meteen terug, en de fout van de actie blijft staan.
        await this.applyStash(stash, true);

        return 'failed';
    }
  }

  /** Zet de stash terug die na een gestopte actie klaarstaat. */
  async restorePending(): Promise<RetryOutcome> {

    const pending = this.pendingState();

    if (pending === null) {
      return 'failed';
    }

    await this.load();

    const current = this.stashes().find((stash) => stash.hash === pending.stash.hash);

    if (current === undefined) {
      this.pendingState.set(null);

      return 'failed';
    }

    return this.apply(current, true);
  }

  /** Laat de klaarstaande stash staan; hij blijft in de lijst. */
  forgetPending(): void {

    this.pendingState.set(null);
  }

  dismissActionError(): void {

    this.actionErrorState.set(null);
  }

  dismissNotice(): void {

    this.noticeState.set(null);
  }

  private async applyStash(stash: Stash, pop: boolean): Promise<RetryOutcome> {

    let conflict = false;
    const ok = await this.act(async (root) => {
      try {
        await this.backend.stashApply(root, stash.index, stash.hash, pop);
      } catch (error) {
        const appError = toAppError(error);

        if (appError.code !== 'conflict') {
          throw appError;
        }

        conflict = true;
      }
    });

    if (conflict) {
      this.noticeState.set('Terugzetten gaf conflicten. Los ze op bij Wijzigingen; de stash blijft bewaard tot je hem weggooit.');

      return 'conflict';
    }

    if (ok && this.pendingState()?.stash.hash === stash.hash) {
      this.pendingState.set(null);
    }

    return ok ? 'done' : 'failed';
  }

  private async act(action: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return false;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);

    try {
      await action(root);

      return true;
    } catch (error) {
      this.actionErrorState.set(toAppError(error));

      return false;
    } finally {
      this.busyState.set(false);
      await Promise.all([this.load(), this.changes.refresh()]);
    }
  }

  private reset(): void {

    this.request++;
    this.listState.set(null);
    this.errorState.set(null);
    this.actionErrorState.set(null);
    this.noticeState.set(null);
    this.retryState.set(null);
    this.pendingState.set(null);
    this.select(null);
  }
}
