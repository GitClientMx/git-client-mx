import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, LineSelection, OperationKind, Stash, StashFile } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { Latest } from './latest';
import { ActionState } from './action-state';
import { ToastStore } from './toast-store';
import { whenRepositoryChanged } from './when-repository-changed';
import { onRepositoryChange } from './on-repository-change';
import { DiffLoader } from './diff-loader';

/** Hoe een actie afliep die na het opbergen opnieuw geprobeerd wordt. */
export type RetryOutcome = 'done' | 'conflict' | 'failed';

/** Een actie die mislukte omdat lokale wijzigingen in de weg stonden, om opnieuw te proberen. */
export interface Retry {
  /** Wat de actie doet, zoals "switching to feature". */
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

  return stash.auto ? `Changes on ${stash.branch || 'a detached HEAD'}` : stash.message;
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
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly listState = signal<Stash[] | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedHash = signal<string | null>(null);
  private readonly filesState = signal<StashFile[] | null>(null);
  private readonly filesErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<StashFile | null>(null);
  private readonly pane = new DiffLoader();
  private readonly action = new ActionState();
  private readonly retryState = signal<Retry | null>(null);
  private readonly pendingState = signal<PendingStash | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();
  private readonly detailRequest = new Latest();

  /** De stashes, de nieuwste eerst. */
  readonly stashes = computed(() => this.listState() ?? []);
  readonly loaded = computed(() => this.listState() !== null);
  readonly error = this.errorState.asReadonly();
  readonly selected = computed(() => this.stashes().find((stash) => stash.hash === this.selectedHash()) ?? null);
  readonly files = this.filesState.asReadonly();
  readonly filesError = this.filesErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.pane.diff;
  readonly diffLoading = this.pane.loading;
  readonly diffError = this.pane.error;
  readonly busy = this.action.busy;
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.action.error;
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

    onRepositoryChange(this.root, () => {
      this.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    whenRepositoryChanged(this.root, () => this.load());
  }

  /** Haalt de lijst (opnieuw) op; de gekozen stash blijft gekozen als hij er nog is. */
  async load(): Promise<void> {

    const root = this.root();
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.stashes(root);

      if (!isCurrent()) {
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
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Kiest een stash en laadt zijn bestanden; de eerste wordt gekozen. */
  select(hash: string | null): void {

    const root = this.root();
    const isCurrent = this.detailRequest.next();

    this.selectedHash.set(hash);
    this.filesState.set(null);
    this.filesErrorState.set(null);
    this.selectedFileState.set(null);
    this.pane.clear();

    if (root === null || hash === null) {
      return;
    }

    this.backend.stashFiles(root, hash).then(
      (files) => {
        if (isCurrent()) {
          this.filesState.set(files);

          if (files.length > 0) {
            this.selectFile(files[0]);
          }
        }
      },
      (error: unknown) => {
        if (isCurrent()) {
          this.filesErrorState.set(toAppError(error));
        }
      },
    );
  }

  /** Kiest een bestand in de gekozen stash en laadt de diff. */
  selectFile(file: StashFile): void {

    const root = this.root();
    const hash = this.selectedHash();

    this.selectedFileState.set(file);

    if (root === null || hash === null) {
      this.pane.clear();

      return;
    }

    void this.pane.load(async () => ({ diff: await this.backend.stashDiff(root, hash, file.path, file.origPath, file.untracked, this.preferences.ignoreWhitespace()), images: null }));
  }

  /** Bergt de lokale wijzigingen op; met untracked ook de niet-gevolgde bestanden. */
  async push(message: string, untrackedFiles: boolean): Promise<Stash | null> {

    return this.stashed((root) => this.backend.stashPush(root, message, untrackedFiles));
  }

  /** Bergt alleen de wijzigingen van `paths` op; de rest blijft staan. */
  async pushPaths(message: string, paths: string[]): Promise<Stash | null> {

    return this.stashed((root) => this.backend.stashPushPaths(root, message, paths));
  }

  /** Bergt alleen de gekozen ongestagede regels van `path` op. */
  async pushLines(message: string, path: string, selection: LineSelection[]): Promise<Stash | null> {

    return this.stashed((root) => this.backend.stashPushLines(root, message, path, selection));
  }

  /** Doet een stash-actie en kiest de nieuwe stash. */
  private async stashed(push: (root: string) => Promise<Stash>): Promise<Stash | null> {

    const result: { stash: Stash | null } = { stash: null };

    await this.act(async (root) => {
      result.stash = await push(root);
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
      this.toasts.success(`${pop ? 'Popped' : 'Applied'}: ${stashTitle(stash)}.`);
    }

    return outcome;
  }

  /** Maakt een branch van de stash en gaat erheen; de stash verdwijnt dan uit de lijst. */
  branchFrom(stash: Stash, name: string): Promise<boolean> {

    return this.act((root) => this.backend.stashBranch(root, stash.index, stash.hash, name));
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

    if (retry === null || root === null || this.action.busy()) {
      return 'failed';
    }

    this.retryState.set(null);

    // Met de niet-gevolgde bestanden: ook die kunnen in de weg staan.
    const stash = await this.push(`Stashed before ${retry.label}`, true);

    if (stash === null) {
      return 'failed';
    }

    const outcome = await retry.run();

    switch (outcome) {
      case 'done': {
        const back = await this.applyStash(stash, true);

        if (back === 'done') {
          this.toasts.success(`Stashed, ${retry.label} succeeded, and your changes are back.`);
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

    this.action.clear();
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
      this.toasts.error('Applying the stash caused conflicts. Resolve them in Changes; the stash is kept until you drop it.');

      return 'conflict';
    }

    if (ok && this.pendingState()?.stash.hash === stash.hash) {
      this.pendingState.set(null);
    }

    return ok ? 'done' : 'failed';
  }

  private async act(action: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => action(root), { after: () => Promise.all([this.load(), this.changes.refresh()]) });

    return result.ok;
  }

  private reset(): void {

    this.request.invalidate();
    this.listState.set(null);
    this.errorState.set(null);
    this.action.reset();
    this.retryState.set(null);
    this.pendingState.set(null);
    this.select(null);
  }
}
