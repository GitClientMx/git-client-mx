import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitFile, FileDiff, WorktreeInfo, WorktreeList } from '../wails/backend';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { RepositoryStore } from './repository-store';

/**
 * Hoe vaak de cockpit opnieuw kijkt zolang hij open is, in milliseconden. Commits van agents
 * meldt de watcher meteen (ze raken refs/heads), maar wijzigingen die nog niet gecommit zijn niet.
 */
export const WORKTREE_POLL_MS = 5000;

/**
 * De worktrees van de geopende repository voor de agent-cockpit: de lijst, vergeleken met de
 * branch van de tab, en van de gekozen worktree de bestanden en de diff tegenover die basis.
 *
 * De lijst laadt bij elke repository; opnieuw kijken op een vaste tijd (`watch`) doet hij alleen
 * zolang de weergave open is.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly listState = signal<WorktreeList | null>(null);
  private readonly loadedAtState = signal(new Date());
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedPath = signal<string | null>(null);
  private readonly filesState = signal<CommitFile[] | null>(null);
  private readonly filesErrorState = signal<AppError | null>(null);
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private request = 0;
  private detailRequest = 0;
  private loading = false;
  /** De commit waarvoor de bestanden van de gekozen worktree geladen zijn. */
  private filesHead: string | null = null;
  private watchers = 0;
  private timer: ReturnType<typeof setInterval> | undefined;

  /** De worktrees; de hoofdwerkmap eerst. */
  readonly worktrees = computed(() => this.listState()?.worktrees ?? []);
  /** De branch van de tab, waar alles tegen vergeleken wordt; leeg als HEAD detached is. */
  readonly base = computed(() => this.listState()?.base ?? '');
  readonly loaded = computed(() => this.listState() !== null);
  /** Wanneer de lijst het laatst geladen is: het "nu" voor "4 min ago". */
  readonly loadedAt = this.loadedAtState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De andere worktrees dan die in deze tab: het getal op het tabblad. */
  readonly others = computed(() => this.worktrees().filter((worktree) => !worktree.current));
  /** Of er worktrees zijn waarvan de map weg is. */
  readonly prunable = computed(() => this.worktrees().some((worktree) => worktree.prunable));
  readonly selected = computed(() => this.worktrees().find((worktree) => worktree.path === this.selectedPath()) ?? null);
  readonly files = this.filesState.asReadonly();
  readonly filesError = this.filesErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();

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

    const destroyRef = inject(DestroyRef);
    const stopChanged = this.backend.onRepositoryChanged((root) => {
      if (root === this.root()) {
        void this.load();
      }
    });
    // Een agent meldt zijn status: altijd opnieuw laden, de melding kan bij elke tab horen.
    const stopStatus = this.backend.onWorktreeStatus(() => void this.load());

    destroyRef.onDestroy(() => {
      stopChanged();
      stopStatus();
      clearInterval(this.timer);
    });

    if (lastRoot !== null) {
      void this.load();
    }
  }

  /**
   * Kijkt elke WORKTREE_POLL_MS opnieuw, tot de teruggegeven functie wordt aangeroepen. Voor de
   * weergave zolang die open is; ook meteen een keer.
   */
  watch(): () => void {

    this.watchers++;

    if (this.timer === undefined) {
      this.timer = setInterval(() => void this.load(), WORKTREE_POLL_MS);
    }

    void this.load();

    let stopped = false;

    return () => {
      if (stopped) {
        return;
      }

      stopped = true;
      this.watchers--;

      if (this.watchers === 0) {
        clearInterval(this.timer);
        this.timer = undefined;
      }
    };
  }

  /** Haalt de lijst (opnieuw) op; de gekozen worktree blijft gekozen als hij er nog is. */
  async load(): Promise<void> {

    const root = this.root();

    // Loopt er al een, dan komt die net zo goed met de nieuwste stand.
    if (root === null || this.loading) {
      return;
    }

    const request = ++this.request;

    this.loading = true;

    try {
      const list = await this.backend.worktrees(root);

      if (request !== this.request) {
        return;
      }

      this.listState.set(list);
      this.loadedAtState.set(new Date());
      this.errorState.set(null);
      this.keepSelection(list.worktrees);
    } catch (error) {
      if (request === this.request) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      this.loading = false;
    }
  }

  /**
   * Kiest een worktree en laadt wat zijn branch veranderde. Het bestand `keepFile` blijft gekozen
   * als het er nog bij hoort; anders wordt het het eerste.
   */
  select(path: string | null, keepFile: string | null = null): void {

    const root = this.root();
    const request = ++this.detailRequest;
    const worktree = this.worktrees().find((item) => item.path === path) ?? null;

    this.selectedPath.set(path);
    this.filesState.set(null);
    this.filesErrorState.set(null);
    this.selectedFileState.set(null);
    this.diffState.set(null);
    this.diffErrorState.set(null);
    this.filesHead = worktree?.head ?? null;

    // De worktree van deze tab is de basis zelf; zonder commits valt er niets te vergelijken.
    if (root === null || worktree === null || worktree.current || worktree.head === '') {
      this.filesState.set(worktree === null ? null : []);

      return;
    }

    this.backend.worktreeFiles(root, worktree.path).then(
      (files) => {
        if (request === this.detailRequest) {
          this.filesState.set(files);

          const file = files.find((item) => item.path === keepFile) ?? files.at(0);

          if (file !== undefined) {
            this.selectFile(file);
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

  /** Kiest een bestand van de gekozen worktree en laadt de diff. */
  selectFile(file: CommitFile): void {

    const root = this.root();
    const path = this.selectedPath();
    const request = this.detailRequest;

    this.selectedFileState.set(file);
    this.diffLoadingState.set(true);
    this.diffErrorState.set(null);

    if (root === null || path === null) {
      return;
    }

    this.backend.worktreeDiff(root, path, file.path, file.origPath, this.preferences.ignoreWhitespace()).then(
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

  /**
   * Na het laden: de gekozen worktree blijft gekozen, en zijn bestanden komen opnieuw als zijn
   * branch verschoof. Is er nog niets gekozen, dan de eerste agent, of anders de eerste andere.
   */
  private keepSelection(worktrees: WorktreeInfo[]): void {

    const current = worktrees.find((worktree) => worktree.path === this.selectedPath());

    if (current === undefined) {
      const first = worktrees.find((worktree) => worktree.agent) ?? worktrees.find((worktree) => !worktree.current);

      this.select(first?.path ?? null);

      return;
    }

    if (current.head !== this.filesHead) {
      this.select(current.path, this.selectedFileState()?.path ?? null);
    }
  }

  private reset(): void {

    this.request++;
    this.loading = false;
    this.listState.set(null);
    this.errorState.set(null);
    this.select(null);
  }
}
