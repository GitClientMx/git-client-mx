import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, CommitFile, FileDiff, Terminal, WorktreeInfo, WorktreeList } from '../wails/backend';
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
  private readonly busyState = signal(false);
  private readonly actionErrorState = signal<AppError | null>(null);
  private readonly noticeState = signal<string | null>(null);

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
  /** Of er een actie loopt, zoals een worktree maken of weghalen. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.actionErrorState.asReadonly();
  /** Een korte melding over wat er gebeurde. */
  readonly notice = this.noticeState.asReadonly();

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

  /**
   * Haalt de lijst (opnieuw) op; de gekozen worktree blijft gekozen als hij er nog is. Loopt er
   * al een, dan komt die net zo goed met de nieuwste stand; behalve met `force`, na een actie:
   * dan telt alleen deze.
   */
  async load(force = false): Promise<void> {

    const root = this.root();

    if (root === null || (this.loading && !force)) {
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
      if (request === this.request) {
        this.loading = false;
      }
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
   * Maakt een agent-worktree `.claude/worktrees/<name>` op een nieuwe branch `agent/<name>`, vanaf
   * de branch van de tab, en kiest hem.
   *
   * @returns het pad, of `null` als het mislukte (de reden staat in `actionError`).
   */
  async create(name: string): Promise<string | null> {

    let path: string | null = null;

    await this.act(async (root) => {
      path = await this.backend.createWorktree(root, name, '');
    });

    if (path !== null) {
      this.select(path);
      this.noticeState.set(`Created ${name} on agent/${name}.`);
    }

    return path;
  }

  /**
   * Haalt een worktree weg, en met `deleteBranch` ook zijn branch (terug te halen met Undo).
   * `force` gaat door ondanks wijzigingen die nog niet gecommit zijn (die gaan naar de
   * prullenbak) en verwijdert ook een branch die nog niet gemerged is.
   *
   * @returns `not_merged` als de worktree weg is maar de branch nog commits had die nergens
   *   anders staan; de weergave kan dan vragen of die toch weg mag.
   */
  async remove(worktree: WorktreeInfo, deleteBranch: boolean, force: boolean): Promise<'ok' | 'not_merged' | 'failed'> {

    let notMerged = false;
    const ok = await this.act(async (root) => {
      try {
        await this.backend.removeWorktree(root, worktree.path, { deleteBranch, force });
      } catch (error) {
        const appError = toAppError(error);

        if (appError.code !== 'not_merged') {
          throw appError;
        }

        notMerged = true;
      }
    });

    if (notMerged) {
      return 'not_merged';
    }

    if (ok) {
      this.noticeState.set(deleteBranch && worktree.branch !== '' ? `Removed ${worktree.name} and its branch ${worktree.branch}.` : `Removed ${worktree.name}.`);
    }

    return ok ? 'ok' : 'failed';
  }

  /** Verwijdert alleen een branch, na een worktree die al weg is (zie `remove`). */
  async deleteBranch(branch: string): Promise<boolean> {

    const ok = await this.act((root) => this.backend.deleteBranch(root, branch, true));

    if (ok) {
      this.noticeState.set(`Deleted the branch ${branch}. Undo brings it back.`);
    }

    return ok;
  }

  /** Ruimt de worktrees op waarvan de map weg is. */
  prune(): Promise<boolean> {

    return this.act((root) => this.backend.pruneWorktrees(root));
  }

  /** Opent een terminal met Claude Code in de worktree. */
  async startAgent(worktree: WorktreeInfo): Promise<boolean> {

    const ok = await this.act((root) => this.backend.startAgent(root, worktree.path), false);

    if (ok) {
      this.noticeState.set(`Started Claude Code in ${worktree.name}.`);
    }

    return ok;
  }

  /** Start Claude Code in de worktree, in een terminal in de app; geeft die terminal, of null bij een fout. */
  async startAgentInApp(worktree: WorktreeInfo): Promise<Terminal | null> {

    let terminal: Terminal | null = null;
    const ok = await this.act(async (root) => {
      terminal = await this.backend.startAgentInApp(root, worktree.path);
    }, false);

    return ok ? terminal : null;
  }

  /** Opent een Claude Code-sessie in Claude Desktop; die vraagt eerst of de map te vertrouwen is. */
  async openInClaudeDesktop(worktree: WorktreeInfo): Promise<boolean> {

    const ok = await this.act((root) => this.backend.openInClaudeDesktop(root, worktree.path), false);

    if (ok) {
      this.noticeState.set(`Opened ${worktree.name} in Claude Desktop. Confirm the folder there to start the session.`);
    }

    return ok;
  }

  dismissActionError(): void {

    this.actionErrorState.set(null);
  }

  dismissNotice(): void {

    this.noticeState.set(null);
  }

  /** Voert een actie uit; met `reload` daarna de lijst opnieuw. */
  private async act(action: (root: string) => Promise<void>, reload = true): Promise<boolean> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return false;
    }

    this.busyState.set(true);
    this.actionErrorState.set(null);
    this.noticeState.set(null);

    try {
      await action(root);

      return true;
    } catch (error) {
      this.actionErrorState.set(toAppError(error));

      return false;
    } finally {
      this.busyState.set(false);

      if (reload) {
        await this.load(true);
      }
    }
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
    this.actionErrorState.set(null);
    this.noticeState.set(null);
    this.select(null);
  }
}
