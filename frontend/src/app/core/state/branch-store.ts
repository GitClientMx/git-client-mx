import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, BranchInfo, BranchList, ResetMode, TagInfo } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { StashStore } from './stash-store';
import { Latest } from './latest';

/**
 * Branches, tags en remotes van de geopende repository, en de acties erop.
 *
 * Laadt pas als de weergave voor het eerst getoond wordt, en ververst daarna bij `repo:changed`
 * (fetch, commit en wisselen veranderen allemaal refs).
 */
@Injectable({ providedIn: 'root' })
export class BranchStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly stash = inject(StashStore);

  private readonly listState = signal<BranchList | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly actionErrorState = signal<AppError | null>(null);
  private readonly busyState = signal(false);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private activated = false;
  private readonly request = new Latest();

  readonly error = this.errorState.asReadonly();
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.actionErrorState.asReadonly();
  /** Of er een actie loopt. */
  readonly busy = this.busyState.asReadonly();
  readonly loaded = computed(() => this.listState() !== null);

  readonly local = computed<BranchInfo[]>(() => this.listState()?.branches.filter((b) => !b.remote) ?? []);
  readonly remote = computed<BranchInfo[]>(() => this.listState()?.branches.filter((b) => b.remote) ?? []);
  readonly tags = computed<TagInfo[]>(() => this.listState()?.tags ?? []);
  readonly remotes = computed<string[]>(() => this.listState()?.remotes ?? []);

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.reset());
      }
    });

    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.root() && this.activated) {
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  /** Laadt de branches als dat nog niet gebeurd is; de weergave roept dit aan bij het tonen. */
  activate(): void {

    if (!this.activated) {
      this.activated = true;
      void this.load();
    }
  }

  /** Haalt de lijst (opnieuw) op. */
  async load(): Promise<void> {

    const root = this.root();
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.branches(root);

      if (isCurrent()) {
        this.listState.set(list);
        this.errorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Wisselt naar een lokale branch. */
  switchTo(name: string): Promise<boolean> {

    return this.act((root) => this.backend.switchBranch(root, name), `switching to ${name}`);
  }

  /** Wisselt naar een remote branch, via een lokale branch die hem volgt. */
  checkoutRemote(remoteBranch: string): Promise<boolean> {

    return this.act(async (root) => {
      await this.backend.checkoutRemote(root, remoteBranch);
    }, `switching to ${remoteBranch}`);
  }

  /** Maakt een branch op startPoint (leeg is HEAD) en wisselt er met checkout naartoe. */
  create(name: string, startPoint: string, checkout: boolean): Promise<boolean> {

    return this.act((root) => this.backend.createBranch(root, name, startPoint, checkout), checkout ? `switching to ${name}` : undefined);
  }

  /** Zet HEAD los op een commit. */
  checkoutCommit(hash: string): Promise<boolean> {

    return this.act((root) => this.backend.checkoutCommit(root, hash), `the checkout of ${hash.slice(0, 7)}`);
  }

  /** Zet de huidige branch op een commit. */
  resetTo(hash: string, mode: ResetMode): Promise<boolean> {

    return this.act((root) => this.backend.reset(root, hash, mode));
  }

  /** Maakt een lichte tag op een commit. */
  createTag(name: string, hash: string): Promise<boolean> {

    return this.act((root) => this.backend.createTag(root, name, hash));
  }

  /** Hernoemt een lokale branch. */
  rename(from: string, to: string): Promise<boolean> {

    return this.act((root) => this.backend.renameBranch(root, from, to));
  }

  /**
   * Verwijdert een lokale branch.
   *
   * @returns `not_merged` als de branch commits heeft die nergens anders staan; de weergave kan
   * dan vragen of het toch moet (met force).
   */
  async delete(name: string, force: boolean): Promise<'ok' | 'not_merged' | 'failed'> {

    let notMerged = false;
    const ok = await this.act(async (root) => {
      try {
        await this.backend.deleteBranch(root, name, force);
      } catch (error) {
        const appError = toAppError(error);

        if (appError.code === 'not_merged') {
          notMerged = true;

          return;
        }

        throw appError;
      }
    });

    if (notMerged) {
      return 'not_merged';
    }

    return ok ? 'ok' : 'failed';
  }

  /** Verbergt de fout van de laatste actie. */
  dismissActionError(): void {

    this.actionErrorState.set(null);
  }

  /**
   * Voert een actie uit. Met `label` kan hij na opbergen opnieuw (zie StashStore) als lokale
   * wijzigingen in de weg stonden.
   */
  private async act(action: (root: string) => Promise<void>, label?: string): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);

    try {
      await action(root);

      return true;
    } catch (error) {
      const appError = toAppError(error);

      this.actionErrorState.set(appError);

      if (appError.code === 'local_changes' && label !== undefined) {
        this.stash.offer(label, async () => ((await this.act(action, label)) ? 'done' : 'failed'));
      }

      return false;
    } finally {
      this.busyState.set(false);
      await this.load();
    }
  }

  private reset(): void {

    this.request.invalidate();
    this.activated = false;
    this.listState.set(null);
    this.errorState.set(null);
    this.actionErrorState.set(null);
  }
}
