import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitDetails, CommitFile, FileDiff, ImagePair, Snapshot, SnapshotReason } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** Hoe lang de backend snapshots bewaart (SnapshotDays in internal/services/snapshots.go). */
export const SNAPSHOT_DAYS = 7;
/** Om de hoeveel minuten de backend een snapshot maakt van een open repository (SnapshotMinutes). */
export const SNAPSHOT_MINUTES = 10;

const REASONS: Record<SnapshotReason, string> = {
  [SnapshotReason.$zero]: 'Snapshot',
  [SnapshotReason.SnapshotInterval]: `Automatic, every ${SNAPSHOT_MINUTES} minutes`,
  [SnapshotReason.SnapshotOpen]: 'When the repository was opened',
  [SnapshotReason.SnapshotManual]: 'Taken by hand',
  [SnapshotReason.SnapshotReset]: 'Before a hard reset',
  [SnapshotReason.SnapshotDiscard]: 'Before discarding changes',
  [SnapshotReason.SnapshotSwitch]: 'Before switching',
  [SnapshotReason.SnapshotRebase]: 'Before an interactive rebase',
  [SnapshotReason.SnapshotRestore]: 'Before restoring a snapshot',
  [SnapshotReason.SnapshotRemoveWorktree]: 'Before removing the worktree',
  [SnapshotReason.SnapshotPrompt]: 'Before a prompt to the agent',
  [SnapshotReason.SnapshotBisectRepro]: 'Before a bisect with a script',
  [SnapshotReason.SnapshotApply]: 'Before applying a patch',
  [SnapshotReason.SnapshotHandover]: 'Before a handover to another agent',
  [SnapshotReason.SnapshotMergeTool]: 'Before a merge tool',
};

/** Waarom de app de snapshot maakte, voor de gebruiker. */
export function snapshotReason(snapshot: Snapshot): string {

  return REASONS[snapshot.reason] ?? REASONS[SnapshotReason.$zero];
}

/** Van welke worktree de snapshot is: "this worktree", of de naam van de map. */
export function snapshotWorktree(snapshot: Snapshot): string {

  if (snapshot.current) {
    return 'this worktree';
  }

  return snapshot.worktree.split(/[\\/]/).filter((part) => part !== '').pop() ?? 'another worktree';
}

/**
 * Het vangnet: snapshots van ongecommit werk, ook niet-gevolgde bestanden. De backend maakt ze vóór
 * een actie die werk kan weggooien en elke paar minuten zolang de repository open is; deze store
 * toont ze, met per snapshot de bestanden en de diff, en zet er een terug.
 *
 * Laadt pas als de lijst voor het eerst getoond wordt, en ververst daarna bij `repo:changed`: een
 * nieuwe snapshot verandert een ref in de .git-map.
 */
@Injectable({ providedIn: 'root' })
export class SnapshotStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly snapshotsState = signal<Snapshot[] | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly onlyCurrentState = signal(false);
  private readonly selectedHashState = signal<string | null>(null);
  private readonly detailsState = signal<CommitDetails | null>(null);
  private readonly detailsErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);
  private readonly busyState = signal(false);
  private readonly actionErrorState = signal<AppError | null>(null);
  private readonly noticeState = signal<string | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly listRequest = new Latest();
  private readonly detailsRequest = new Latest();
  private readonly diffRequest = new Latest();
  private activated = false;

  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly onlyCurrent = this.onlyCurrentState.asReadonly();
  readonly details = this.detailsState.asReadonly();
  readonly detailsError = this.detailsErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  readonly images = this.imagesState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();
  /** Er loopt een Take of Restore. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste Take of Restore niet lukte; bij snapshot_conflict staan de paden in `detail`. */
  readonly actionError = this.actionErrorState.asReadonly();
  /** Wat de laatste Take of Restore deed. */
  readonly notice = this.noticeState.asReadonly();

  readonly loaded = computed(() => this.snapshotsState() !== null);
  /** Alle snapshots, de nieuwste eerst. */
  readonly snapshots = computed(() => this.snapshotsState() ?? []);
  /** Er zijn snapshots van meer dan één worktree: dan heeft het filter zin. */
  readonly severalWorktrees = computed(() => new Set(this.snapshots().map((snapshot) => snapshot.worktree)).size > 1);
  /** De snapshots die het filter doorlaat. */
  readonly shown = computed(() => (this.onlyCurrentState() ? this.snapshots().filter((snapshot) => snapshot.current) : this.snapshots()));
  readonly selected = computed(() => {
    const hash = this.selectedHashState();

    return hash === null ? null : (this.snapshots().find((snapshot) => snapshot.hash === hash) ?? null);
  });

  constructor() {

    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => void this.loadDiff());
    });

    // Bij een andere repository opnieuw beginnen; de eerste keer is het dezelfde.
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
        void this.reload();
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  /** Laadt de snapshots als dat nog niet gebeurd is; de weergave roept dit aan bij het tonen. */
  activate(): void {

    if (!this.activated) {
      this.activated = true;
      void this.reload();
    }
  }

  /** Haalt de snapshots opnieuw op. De gekozen snapshot blijft gekozen zolang hij in de lijst staat. */
  async reload(): Promise<void> {

    const root = this.root();
    const isCurrent = this.listRequest.next();

    if (root === null) {
      return;
    }

    this.loadingState.set(true);

    try {
      const snapshots = await this.backend.snapshots(root);

      if (!isCurrent()) {
        return;
      }

      this.snapshotsState.set(snapshots);
      this.errorState.set(null);

      if (this.selectedHashState() !== null && this.selected() === null) {
        this.select(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }

  /** Toont alleen de snapshots van de geopende worktree, of weer alle. */
  setOnlyCurrent(onlyCurrent: boolean): void {

    this.onlyCurrentState.set(onlyCurrent);
  }

  /** Kiest een snapshot en laadt zijn bestanden. */
  select(snapshot: Snapshot | null): void {

    const hash = snapshot?.hash ?? null;

    if (hash === this.selectedHashState() && (hash === null || this.detailsState() !== null)) {
      return;
    }

    this.selectedHashState.set(hash);
    void this.loadDetails(hash);
  }

  /** Kiest een bestand van de gekozen snapshot en laadt de diff ervan. */
  selectFile(file: CommitFile | null): void {

    this.selectedFileState.set(file);
    void this.loadDiff();
  }

  /** Maakt nu een snapshot van de werkmap. */
  async take(): Promise<void> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);
    this.noticeState.set(null);

    try {
      const made = await this.backend.takeSnapshot(root);

      // Eerst de lijst, dan de melding: anders zegt hij "taken" terwijl de lijst nog leeg is.
      await this.reload();
      this.noticeState.set(made ? 'Snapshot taken.' : 'Nothing new to save: there is no uncommitted work, or it is the same as in the last snapshot.');
    } catch (error) {
      this.actionErrorState.set(toAppError(error));
    } finally {
      this.busyState.set(false);
    }
  }

  /**
   * Zet de bestanden van snapshot terug in de werkmap. De backend bewaart eerst de huidige stand, en
   * weigert als dat eigen werk zou overschrijven; daarna kan het terug met Undo.
   */
  async restore(snapshot: Snapshot): Promise<void> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);
    this.noticeState.set(null);

    try {
      const restored = await this.backend.restoreSnapshot(root, snapshot.hash);

      // De werkmap is veranderd; daarna biedt Undo het terugdraaien aan.
      await Promise.all([this.changes.refresh(), this.reload()]);
      this.noticeState.set(restoredText(restored));
    } catch (error) {
      this.actionErrorState.set(toAppError(error));
    } finally {
      this.busyState.set(false);
    }
  }

  /**
   * Spoelt de worktree van snapshot terug naar het punt van die snapshot (zie Backend.rewindSnapshot):
   * ook wat de agent sindsdien veranderde of toevoegde. De backend bewaart eerst de huidige stand, en
   * daarna kan het terug met Undo. De bevestiging vraagt de aanroeper.
   */
  async rewind(snapshot: Snapshot): Promise<void> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);
    this.noticeState.set(null);

    try {
      const restored = await this.backend.rewindSnapshot(root, snapshot.worktree, snapshot.hash);

      await Promise.all([this.changes.refresh(), this.reload()]);
      this.noticeState.set(
        restored.length === 0 ? 'Nothing to rewind: the files are already as they were then.' : `Rewound ${restored.length} ${restored.length === 1 ? 'file' : 'files'}.`,
      );
    } catch (error) {
      this.actionErrorState.set(toAppError(error));
    } finally {
      this.busyState.set(false);
    }
  }

  /** Gooit een snapshot weg (de bevestiging vraagt het paneel) en ververst de lijst. */
  async delete(snapshot: Snapshot): Promise<void> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);
    this.noticeState.set(null);

    try {
      await this.backend.deleteSnapshot(root, snapshot.hash);
      await this.reload();
      this.noticeState.set('The snapshot was deleted.');
    } catch (error) {
      this.actionErrorState.set(toAppError(error));
    } finally {
      this.busyState.set(false);
    }
  }

  dismissActionError(): void {

    this.actionErrorState.set(null);
  }

  dismissNotice(): void {

    this.noticeState.set(null);
  }

  private async loadDetails(hash: string | null): Promise<void> {

    const root = this.root();
    const isCurrent = this.detailsRequest.next();

    this.detailsState.set(null);
    this.detailsErrorState.set(null);
    this.selectFile(null);

    if (hash === null || root === null) {
      return;
    }

    try {
      const details = await this.backend.commitDetails(root, hash);

      if (isCurrent()) {
        this.detailsState.set(details);
        this.selectFile(details.files[0] ?? null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.detailsErrorState.set(toAppError(error));
      }
    }
  }

  private async loadDiff(): Promise<void> {

    const isCurrent = this.diffRequest.next();
    const root = this.root();
    const hash = this.detailsState()?.hash ?? null;
    const file = this.selectedFileState();

    if (root === null || hash === null || file === null) {
      this.diffState.set(null);
      this.imagesState.set(null);
      this.diffErrorState.set(null);
      this.diffLoadingState.set(false);

      return;
    }

    this.diffLoadingState.set(true);

    try {
      const diff = await this.backend.commitDiff(root, hash, file.path, file.origPath, this.preferences.ignoreWhitespace());
      const images = (diff.binary || diff.lfs !== null) && isImagePath(file.path) ? await this.backend.commitImages(root, hash, file.path, file.origPath).catch(() => null) : null;

      if (isCurrent()) {
        this.diffState.set(diff);
        this.imagesState.set(images);
        this.diffErrorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.diffState.set(null);
        this.imagesState.set(null);
        this.diffErrorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.diffLoadingState.set(false);
      }
    }
  }

  private reset(): void {

    this.listRequest.invalidate();
    this.activated = false;
    this.snapshotsState.set(null);
    this.errorState.set(null);
    this.loadingState.set(false);
    this.onlyCurrentState.set(false);
    this.actionErrorState.set(null);
    this.noticeState.set(null);
    this.select(null);
  }
}

/** Wat Restore deed, in een zin. */
function restoredText(restored: string[]): string {

  if (restored.length === 0) {
    return 'Nothing to restore: your working tree already has these files as they were in the snapshot.';
  }

  const files = restored.length === 1 ? `"${restored[0]}"` : `${restored.length} files`;

  return `Restored ${files}. Undo puts back what was there before.`;
}
