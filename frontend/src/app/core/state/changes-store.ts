import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { changedLinesBetween, changedLinesOfHunk, LineRange } from '../../shared/diff/diff-rows';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, ChangeKind, ConflictKind, DiffArea, FileDiff, IgnoreReason, IgnoreResult, IgnoreScope, ImagePair, FileStatus, Head, LineSelection, Status } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { Latest } from './latest';
import { ActionState } from './action-state';

/** Wat er met gekozen regels kan. */
export type LineAction = 'stage' | 'unstage' | 'discard';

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
  private readonly action = new ActionState();
  private readonly selectionState = signal<Selection | null>(null);
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly preferences = inject(DiffPreferences);
  private readonly diffLoadingState = signal(false);
  private readonly diffErrorState = signal<AppError | null>(null);
  private readonly linesState = signal<ReadonlySet<string>>(new Set());

  /** De laatst aangeklikte regel, voor Shift-klik. */
  private anchor: string | null = null;

  /** De root van de geopende repository; verandert niet als alleen HEAD verandert. */
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  private pending: Promise<void> | null = null;
  private again = false;
  private readonly diffRequest = new Latest();

  /** De laatst opgehaalde status, of `null` zolang er geen is. */
  readonly status = this.statusState.asReadonly();
  /** Waarom de status niet opgehaald kon worden. */
  readonly error = this.errorState.asReadonly();
  /** Waarom de laatste actie (stagen, weggooien, ...) mislukte. */
  readonly actionError = this.action.error;
  /** Of er een actie loopt. */
  readonly busy = this.action.busy;
  readonly selection = this.selectionState.asReadonly();
  readonly diff = this.diffState.asReadonly();
  /** Bij een gewijzigde afbeelding: voor en na. */
  readonly images = this.imagesState.asReadonly();
  readonly diffLoading = this.diffLoadingState.asReadonly();
  readonly diffError = this.diffErrorState.asReadonly();
  /** Gekozen regels in de getoonde diff, als "hunk:regel". */
  readonly lines = this.linesState.asReadonly();

  /**
   * Of regels kiezen kan in de getoonde diff. Niet bij een conflict, een binair of te groot
   * bestand, niet bij een gestagede hernoeming (die diff gaat over twee paden), en niet als
   * witruimte genegeerd wordt (die diff past niet als patch). Een submodule heeft geen regels, en
   * van een LFS-pointer is maar een deel stagen zinloos.
   */
  readonly linesSelectable = computed(() => {
    const selection = this.selectionState();
    const file = this.selectedFile();
    const diff = this.diffState();

    if (selection === null || file === null || diff === null || selection.area === 'conflicted') {
      return false;
    }

    if (diff.binary || diff.tooLarge || diff.hunks.length === 0 || diff.lfs !== null || this.preferences.ignoreWhitespace()) {
      return false;
    }

    return !(selection.area === 'staged' && file.origPath !== '');
  });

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

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => void this.loadDiff());
    });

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
    this.clearLines();
    void this.loadDiff();
  }

  /** Kiest een regel of haalt hem uit de keuze; met extend alle gewijzigde regels vanaf de vorige klik. */
  toggleLine(key: string, extend: boolean): void {

    const diff = this.diffState();

    if (diff === null || !this.linesSelectable()) {
      return;
    }

    const next = new Set(this.linesState());

    if (extend && this.anchor !== null) {
      changedLinesBetween(diff, this.anchor, key).forEach((k) => next.add(k));
    } else if (next.has(key)) {
      next.delete(key);
    } else {
      next.add(key);
    }

    this.anchor = key;
    this.linesState.set(next);
  }

  /** Wist de gekozen regels. */
  clearLines(): void {

    this.anchor = null;
    this.linesState.set(new Set());
  }

  /**
   * Staget, unstaget of gooit de gekozen regels weg; met `hunk` alle wijzigingen van die hunk.
   * Bij weggooien gaat de huidige versie van het bestand eerst naar de prullenbak.
   */
  applyLines(action: LineAction, hunk?: number): Promise<boolean> {

    const file = this.selectedFile();
    const diff = this.diffState();

    if (file === null || diff === null) {
      return Promise.resolve(false);
    }

    const keys = hunk === undefined ? [...this.linesState()] : changedLinesOfHunk(diff, hunk);
    const selection = toSelection(diff, keys);

    if (selection.length === 0) {
      return Promise.resolve(false);
    }

    return this.act(async (root) => {
      switch (action) {
        case 'stage':
          await this.backend.stageLines(root, file.path, selection);
          break;
        case 'unstage':
          await this.backend.unstageLines(root, file.path, selection);
          break;
        case 'discard':
          await this.backend.discardLines(root, file.path, selection);
          break;
      }

      this.clearLines();
    });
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

  /** De regels voor .gitignore voor dit bestand, per bereik. Een bereik dat niet kan (geen extensie, geen map), ontbreekt. */
  async ignoreOptions(path: string): Promise<IgnoreOption[]> {

    const scopes = [IgnoreScope.IgnoreFile, IgnoreScope.IgnoreExtension, IgnoreScope.IgnoreName, IgnoreScope.IgnoreFolder];
    const options = await Promise.all(
      scopes.map(async (scope) => {
        try {
          return { scope, pattern: await this.backend.ignorePattern(path, scope) };
        } catch {
          return null;
        }
      }),
    );

    return options.filter((option) => option !== null);
  }

  /** Zet een regel voor `path` in .gitignore; `null` als het niet lukte (de reden staat in `actionError`). */
  async ignore(path: string, scope: IgnoreScope): Promise<IgnoreResult | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.ignoreFile(root, path, scope), { after: () => this.refresh() });

    return result.ok ? result.value : null;
  }

  /** Haalt bestanden uit de index, zodat git ze niet meer volgt; ze blijven in de werkmap. */
  stopTracking(paths: string[]): Promise<boolean> {

    return this.act((root) => this.backend.stopTracking(root, paths));
  }

  /** Welke regel `path` negeert, of `null` als het opvragen niet lukte. */
  async whyIgnored(path: string): Promise<IgnoreReason | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.whyIgnored(root, path));

    return result.ok ? result.value : null;
  }

  /** Verbergt de fout van de laatste actie. */
  dismissActionError(): void {

    this.action.clear();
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
    this.action.clear();
    this.selectionState.set(null);
    this.diffState.set(null);
    this.diffErrorState.set(null);
    this.diffRequest.invalidate();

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
    this.updateHead(root, status.head);
    this.reconcileSelection();
    await this.loadDiff();
  }

  private updateHead(root: string, head: Head): void {

    const current = this.repositories.tabs().find((tab) => tab.root === root)?.head;

    if (current?.branch !== head.branch || current.commit !== head.commit || current.detached !== head.detached || current.unborn !== head.unborn) {
      this.repositories.updateHead(root, head);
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

    const isCurrent = this.diffRequest.next();
    const root = this.root();
    const selection = this.selectionState();
    const file = this.selectedFile();

    // Een bestand met een conflict krijgt geen diff maar de merge-editor; zie ConflictStore.
    if (root === null || selection === null || file === null || selection.area === 'conflicted') {
      this.diffState.set(null);
      this.diffErrorState.set(null);
      this.diffLoadingState.set(false);

      return;
    }

    this.diffLoadingState.set(true);

    try {
      const origPath = selection.area === 'staged' ? file.origPath : '';
      const area = diffArea(file, selection.area);
      const diff = await this.backend.diff(root, file.path, origPath, area, this.preferences.ignoreWhitespace());
      const images = (diff.binary || diff.lfs !== null) && isImagePath(file.path) ? await this.backend.images(root, file.path, origPath, area).catch(() => null) : null;

      if (isCurrent()) {
        // Een verversing (focus, repo:changed) mag de gekozen regels niet weggooien zolang ze nog
        // op dezelfde plek staan.
        if (!sameShape(this.diffState(), diff)) {
          this.clearLines();
        }

        this.diffState.set(diff);
        this.imagesState.set(images);
        this.diffErrorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.clearLines();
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

  /**
   * Rekent regels van de index om naar HEAD, voor "History of these lines" bij een verwijderde regel in een
   * ongestagede diff van een bestand met ook gestagede wijzigingen. `null` als dat niet kan: de regels zijn
   * zelf gestaged en hebben nog geen geschiedenis; de reden staat dan in `actionError`.
   */
  async indexLinesAtHead(path: string, range: LineRange): Promise<LineRange | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.indexLinesAtHead(root, path, range.start, range.end));

    return result.ok ? { start: result.value.start, end: result.value.end } : null;
  }

  private async act(action: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    const result = await this.action.run(() => action(root), { after: () => this.refresh() });

    return result.ok;
  }
}

/** Een mogelijke regel voor .gitignore: het bereik en de regel zelf. */
export interface IgnoreOption {
  scope: IgnoreScope;
  pattern: string;
}

/** Gelijk genoeg om gekozen regels te houden: dezelfde hunks met even veel regels. */
function sameShape(a: FileDiff | null, b: FileDiff): boolean {

  return a !== null && a.hunks.length === b.hunks.length && a.hunks.every((hunk, i) => hunk.header === b.hunks[i].header && hunk.lines.length === b.hunks[i].lines.length);
}

/** Groepeert sleutels "hunk:regel" per hunk, met de kop van die hunk ter controle in de backend. */
export function toSelection(diff: FileDiff, keys: readonly string[]): LineSelection[] {

  const byHunk = new Map<number, number[]>();

  for (const key of keys) {
    const [hunk, line] = key.split(':').map(Number);

    if (diff.hunks[hunk] !== undefined) {
      byHunk.set(hunk, [...(byHunk.get(hunk) ?? []), line]);
    }
  }

  return [...byHunk.entries()]
    .sort(([a], [b]) => a - b)
    .map(([hunk, lines]) => ({ hunk, header: diff.hunks[hunk].header, lines: lines.sort((a, b) => a - b) }));
}

function diffArea(file: FileStatus, area: Area): DiffArea {

  if (area === 'staged') {
    return DiffArea.AreaStaged;
  }

  return file.unstaged === ChangeKind.ChangeUntracked ? DiffArea.AreaUntracked : DiffArea.AreaUnstaged;
}
