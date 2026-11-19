import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitDetails, CommitFile, FileDiff, ImagePair, Reflog, ReflogEntry } from '../wails/backend';
import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** Hoeveel dagen de backend terugkijkt (ReflogDays in internal/services/reflog.go). */
export const REFLOG_DAYS = 30;
/** Hoeveel regels de backend hoogstens geeft (MaxReflogEntries). */
export const MAX_REFLOG_ENTRIES = 500;

/** De tabs van Lost & found: de reflog, of de snapshots van ongecommit werk (zie SnapshotStore). */
export type LostFoundTab = 'reflog' | 'snapshots';

/**
 * Een regel uit de reflog, uniek genoeg om hem na een verversing terug te vinden: dezelfde commit
 * staat vaak meer dan eens in de reflog (een commit, en later een checkout of reset ernaartoe).
 */
export function reflogKey(entry: ReflogEntry): string {

  return `${entry.ref}\u0000${entry.hash}\u0000${new Date(entry.time).getTime()}`;
}

/**
 * Waarom de ref hier kwam, in de woorden van git: "commit (amend)", "reset: moving to HEAD~1",
 * "checkout: moving from main to feature". Bij een commit is de rest het onderwerp, en dat staat er
 * al; een regel zonder bericht (zoals na `git update-ref`) heet "updated". Een volledige hash (zoals
 * na een reset vanuit de app) wordt kort, zoals overal in de app.
 */
export function reflogReason(entry: ReflogEntry): string {

  const message = entry.message.replace(/\b([0-9a-f]{7})[0-9a-f]{33}\b/g, '$1');

  if (entry.action === '') {
    return message || 'updated';
  }

  if (entry.action.startsWith('commit') || message === '') {
    return entry.action;
  }

  return `${entry.action}: ${message}`;
}

/**
 * Lost & found: de reflog van HEAD en de lokale branches, met de commits die op geen branch of tag
 * meer staan. Te filteren op ref en op alleen de verloren commits. De gekozen regel toont zijn
 * commit met bestanden en diff, zoals in Historie.
 *
 * Laadt pas als de weergave voor het eerst getoond wordt, en ververst daarna bij `repo:changed`:
 * ook een reset of checkout in de terminal komt zo vanzelf in de lijst.
 */
@Injectable({ providedIn: 'root' })
export class LostFoundStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly reflogState = signal<Reflog | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly refState = signal('');
  private readonly onlyLostState = signal(false);
  private readonly selectedKeyState = signal<string | null>(null);
  private readonly detailsState = signal<CommitDetails | null>(null);
  private readonly detailsErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly listRequest = new Latest();
  private readonly detailsRequest = new Latest();
  private readonly diffRequest = new Latest();
  private activated = false;

  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly onlyLost = this.onlyLostState.asReadonly();
  readonly details = this.detailsState.asReadonly();
  readonly detailsError = this.detailsErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  readonly images = this.imagesState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();

  /** De tab die Lost & found toont; blijft staan als je even naar een andere weergave gaat. */
  readonly tab = signal<LostFoundTab>('reflog');

  readonly loaded = computed(() => this.reflogState() !== null);
  /** Alle regels, de nieuwste eerst. */
  readonly entries = computed(() => this.reflogState()?.entries ?? []);
  /** Er waren meer regels dan de backend geeft; de oudste ontbreken. */
  readonly limited = computed(() => this.reflogState()?.limited ?? false);
  /** De refs in de lijst: HEAD eerst, dan de branches op naam. */
  readonly refs = computed(() => {
    const names = [...new Set(this.entries().map((entry) => entry.ref))];

    return names.sort((a, b) => (a === 'HEAD' ? -1 : b === 'HEAD' ? 1 : a.localeCompare(b)));
  });
  /** Het filter op ref; leeg is alle refs. Een ref die niet meer in de lijst staat, filtert niet. */
  readonly ref = computed(() => (this.refs().includes(this.refState()) ? this.refState() : ''));
  /** Hoeveel verschillende commits verloren zijn. */
  readonly lostCount = computed(() => new Set(this.entries().filter((entry) => entry.lost).map((entry) => entry.hash)).size);
  /** De regels die het filter doorlaat. */
  readonly shown = computed(() => {
    const ref = this.ref();
    const onlyLost = this.onlyLostState();

    return this.entries().filter((entry) => (ref === '' || entry.ref === ref) && (!onlyLost || entry.lost));
  });
  readonly selected = computed(() => {
    const key = this.selectedKeyState();

    return key === null ? null : (this.entries().find((entry) => reflogKey(entry) === key) ?? null);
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

  /** Laadt de reflog als dat nog niet gebeurd is; de weergave roept dit aan bij het tonen. */
  activate(): void {

    if (!this.activated) {
      this.activated = true;
      void this.reload();
    }
  }

  /** Haalt de reflog opnieuw op. De gekozen regel blijft gekozen zolang hij in de lijst staat. */
  async reload(): Promise<void> {

    const root = this.root();
    const isCurrent = this.listRequest.next();

    if (root === null) {
      return;
    }

    this.loadingState.set(true);

    try {
      const reflog = await this.backend.reflog(root);

      if (!isCurrent()) {
        return;
      }

      this.reflogState.set(reflog);
      this.errorState.set(null);

      if (this.selectedKeyState() !== null && this.selected() === null) {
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

  /** Toont alleen de regels van deze ref; leeg is alle refs. */
  setRef(ref: string): void {

    this.refState.set(ref);
  }

  /** Toont alleen de regels met een verloren commit, of weer alles. */
  setOnlyLost(onlyLost: boolean): void {

    this.onlyLostState.set(onlyLost);
  }

  /** Kiest een regel en laadt zijn commit; een andere regel met dezelfde commit laadt niets opnieuw. */
  select(entry: ReflogEntry | null): void {

    const before = this.selected()?.hash ?? null;

    this.selectedKeyState.set(entry === null ? null : reflogKey(entry));

    if (entry?.hash !== before || (entry !== null && this.detailsState() === null)) {
      void this.loadDetails(entry?.hash ?? null);
    }
  }

  /** Kiest een bestand in de commit van de gekozen regel en laadt de diff ervan. */
  selectFile(file: CommitFile | null): void {

    this.selectedFileState.set(file);
    void this.loadDiff();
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
    this.reflogState.set(null);
    this.errorState.set(null);
    this.loadingState.set(false);
    this.refState.set('');
    this.select(null);
  }
}
