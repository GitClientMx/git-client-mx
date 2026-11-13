import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, ChangeKind, ConflictKind, DiffArea, FileDiff, FileStatus, Head, Status } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** In welke lijst een bestand staat. Een bestand kan zowel gestaged als ongestaged zijn. */
export type Area = 'staged' | 'unstaged' | 'conflicted';

/** Het bestand waarvan de diff getoond wordt. */
export interface Selection {
  path: string;
  area: Area;
}

/**
 * De wijzigingen in de geopende repository: status, de selectie met zijn diff, en stagen,
 * unstagen en weggooien.
 *
 * De status ververst zichzelf als de backend `repo:changed` meldt (index, HEAD of refs
 * veranderd) en als het venster de focus krijgt; dat laatste vangt bewerkingen in de werkmap,
 * die de backend niet ziet.
 */
@Injectable({ providedIn: 'root' })
export class ChangesStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly statusState = signal<Status | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly actionErrorState = signal<AppError | null>(null);
  private readonly busyState = signal(false);
  private readonly selectionState = signal<Selection | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  /** De root van de geopende repository; verandert niet als alleen HEAD verandert. */
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  private pending: Promise<void> | null = null;
  private again = false;
  private diffRequest = 0;

  /** De laatst opgehaalde status, of `null` zolang er geen is. */
  readonly status = this.statusState.asReadonly();
  /** Waarom de status niet opgehaald kon worden. */
  readonly error = this.errorState.asReadonly();
  /** Waarom de laatste actie (stagen, weggooien, ...) mislukte. */
  readonly actionError = this.actionErrorState.asReadonly();
  /** Of er een actie loopt. */
  readonly busy = this.busyState.asReadonly();
  readonly selection = this.selectionState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();

  /** Bestanden met gestagede wijzigingen. */
  readonly staged = computed(() => this.files().filter((f) => f.conflict === ConflictKind.ConflictNone && f.staged !== ChangeKind.ChangeNone));
  /** Bestanden met ongestagede wijzigingen, inclusief niet-gevolgde. */
  readonly unstaged = computed(() => this.files().filter((f) => f.conflict === ConflictKind.ConflictNone && f.unstaged !== ChangeKind.ChangeNone));
  /** Bestanden met een conflict. */
  readonly conflicted = computed(() => this.files().filter((f) => f.conflict !== ConflictKind.ConflictNone));

  /** Het geselecteerde bestand, of `null`. */
  readonly selectedFile = computed(() => {
    const selection = this.selectionState();

    return selection === null ? null : (this.list(selection.area).find((f) => f.path === selection.path) ?? null);
  });

  private readonly files = computed(() => this.statusState()?.files ?? []);

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => this.reset(root));
    });

    const destroyRef = inject(DestroyRef);
    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.root()) {
        void this.refresh();
      }
    });
    const onFocus = (): void => {
      if (this.root() !== null) {
        void this.refresh();
      }
    };

    window.addEventListener('focus', onFocus);
    destroyRef.onDestroy(() => {
      stopListening();
      window.removeEventListener('focus', onFocus);
    });
  }

  /**
   * Haalt de status opnieuw op. Komen er tijdens het ophalen nieuwe verzoeken, dan volgt er
   * precies één extra ronde, in plaats van een rij gelijktijdige aanroepen.
   */
  refresh(): Promise<void> {

    if (this.pending !== null) {
      this.again = true;

      return this.pending;
    }

    this.pending = this.refreshUntilQuiet().finally(() => {
      this.pending = null;
    });

    return this.pending;
  }

  /** Toont de diff van een bestand. */
  select(selection: Selection | null): void {

    this.selectionState.set(selection);
    void this.loadDiff();
  }

  /** Zet bestanden in de index. */
  stage(paths: string[]): Promise<boolean> {

    return this.act((root) => this.backend.stage(root, paths));
  }

  /** Haalt bestanden uit de index. */
  unstage(paths: string[]): Promise<boolean> {

    return this.act((root) => this.backend.unstage(root, paths));
  }

  /** Gooit de ongestagede wijzigingen in bestanden weg; de inhoud gaat naar de prullenbak. */
  discard(paths: string[]): Promise<boolean> {

    return this.act((root) => this.backend.discard(root, paths));
  }

  /** Verbergt de fout van de laatste actie. */
  dismissActionError(): void {

    this.actionErrorState.set(null);
  }

  private list(area: Area): FileStatus[] {

    switch (area) {
      case 'staged':
        return this.staged();
      case 'unstaged':
        return this.unstaged();
      case 'conflicted':
        return this.conflicted();
    }
  }

  private reset(root: string | null): void {

    this.statusState.set(null);
    this.errorState.set(null);
    this.actionErrorState.set(null);
    this.selectionState.set(null);
    this.diffState.set(null);
    this.diffErrorState.set(null);
    this.diffRequest++;

    if (root !== null) {
      void this.refresh();
    }
  }

  private async refreshUntilQuiet(): Promise<void> {

    do {
      this.again = false;
      await this.loadStatus();
    } while (this.again);
  }

  private async loadStatus(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    let status: Status;

    try {
      status = await this.backend.status(root);
    } catch (error) {
      if (root === this.root()) {
        this.errorState.set(toAppError(error));
      }

      return;
    }

    // Intussen een andere repository geopend: deze status hoort er niet meer bij.
    if (root !== this.root()) {
      return;
    }

    this.statusState.set(status);
    this.errorState.set(null);
    this.updateHead(status.head);
    this.reconcileSelection();
    await this.loadDiff();
  }

  private updateHead(head: Head): void {

    const current = this.repositories.repository()?.head;

    if (current?.branch !== head.branch || current.commit !== head.commit || current.detached !== head.detached || current.unborn !== head.unborn) {
      this.repositories.updateHead(head);
    }
  }

  /**
   * Houdt de selectie geldig na een nieuwe status. Een bestand dat net gestaged is, blijft
   * geselecteerd in de andere lijst; zonder selectie wordt het eerste bestand gekozen.
   */
  private reconcileSelection(): void {

    const selection = this.selectionState();

    if (selection !== null && this.list(selection.area).some((f) => f.path === selection.path)) {
      return;
    }

    if (selection !== null) {
      for (const area of ['unstaged', 'staged', 'conflicted'] as const) {
        if (this.list(area).some((f) => f.path === selection.path)) {
          this.selectionState.set({ path: selection.path, area });

          return;
        }
      }
    }

    const first = (['unstaged', 'staged', 'conflicted'] as const).map((area) => ({ area, file: this.list(area)[0] })).find((entry) => entry.file !== undefined);

    this.selectionState.set(first === undefined ? null : { path: first.file.path, area: first.area });
  }

  private async loadDiff(): Promise<void> {

    const request = ++this.diffRequest;
    const root = this.root();
    const selection = this.selectionState();
    const file = this.selectedFile();

    // Conflicten krijgen in git een gecombineerde diff; die tonen we pas in M5.
    if (root === null || selection === null || file === null || selection.area === 'conflicted') {
      this.diffState.set(null);
      this.diffErrorState.set(null);
      this.diffLoadingState.set(false);

      return;
    }

    this.diffLoadingState.set(true);

    try {
      const diff = await this.backend.diff(root, file.path, selection.area === 'staged' ? file.origPath : '', diffArea(file, selection.area));

      if (request === this.diffRequest) {
        this.diffState.set(diff);
        this.diffErrorState.set(null);
      }
    } catch (error) {
      if (request === this.diffRequest) {
        this.diffState.set(null);
        this.diffErrorState.set(toAppError(error));
      }
    } finally {
      if (request === this.diffRequest) {
        this.diffLoadingState.set(false);
      }
    }
  }

  private async act(action: (root: string) => Promise<void>): Promise<boolean> {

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
      this.actionErrorState.set(toAppError(error));

      return false;
    } finally {
      this.busyState.set(false);
      await this.refresh();
    }
  }
}

function diffArea(file: FileStatus, area: Area): DiffArea {

  if (area === 'staged') {
    return DiffArea.AreaStaged;
  }

  return file.unstaged === ChangeKind.ChangeUntracked ? DiffArea.AreaUntracked : DiffArea.AreaUnstaged;
}
