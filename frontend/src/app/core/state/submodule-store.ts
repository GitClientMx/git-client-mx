import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from './action-state';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, LFSStatus, Submodule, SubmoduleRequest } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';
import { SyncStore } from './sync-store';
import { ToastStore } from './toast-store';

/**
 * De submodules van de geopende repository, en of die Git LFS gebruikt zonder dat git-lfs er is.
 *
 * De lijst ververst als de status ververst: bij `repository:changed` en als het venster de focus krijgt.
 * Een commit ín een submodule meldt de watcher niet (die volgt alleen `.git` zelf), maar wie in
 * een terminal commit, komt daarna terug in het venster. Zonder `.gitmodules` start de backend geen
 * git, dus dat kost bijna niets. LFS kijkt de store alleen na bij het openen, of met `checkLfs`.
 */
@Injectable({ providedIn: 'root' })
export class SubmoduleStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly sync = inject(SyncStore);

  private readonly listState = signal<Submodule[]>([]);
  private readonly errorState = signal<AppError | null>(null);
  private readonly lfsState = signal<LFSStatus | null>(null);
  private readonly listRequest = new Latest();
  private readonly lfsRequest = new Latest();
  private readonly syncAction = ActionState.toasting(inject(ToastStore));
  private readonly removeAction = ActionState.toasting(inject(ToastStore));

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De submodules op het eerste niveau, op pad. */
  readonly list = this.listState.asReadonly();
  /** Waarom de lijst niet opgehaald kon worden. */
  readonly error = this.errorState.asReadonly();
  /** Of de repository Git LFS gebruikt en git-lfs er is; `null` zolang het niet bekend is. */
  readonly lfs = this.lfsState.asReadonly();
  /** De repository gebruikt Git LFS, maar git-lfs is niet geïnstalleerd. */
  readonly lfsMissing = computed(() => {
    const lfs = this.lfsState();

    return lfs !== null && lfs.used && !lfs.installed;
  });
  /** De repository gebruikt Git LFS en git-lfs is er: dan zijn er locks, push en pull voor LFS. */
  readonly lfsAvailable = computed(() => {
    const lfs = this.lfsState();

    return lfs !== null && lfs.used && lfs.installed;
  });
  /** Een submodule heeft in .gitmodules een ander adres dan in de config; `submodule sync` zet het over. */
  readonly urlsChanged = computed(() => this.listState().some((module) => module.gitmodulesUrl !== ''));
  /** Of er een synchronisatie loopt; dan kan bijwerken niet. */
  readonly busy = this.sync.busy;
  /** Of `submodule sync` loopt. */
  readonly syncingUrls = this.syncAction.busy;
  /** Of er een submodule verwijderd wordt. */
  readonly removing = this.removeAction.busy;

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.listState.set([]);
        this.errorState.set(null);
        this.lfsState.set(null);
        this.syncAction.clear();
        this.removeAction.clear();
        void this.checkLfs(root);
      });
    });

    // Na elke verversing van de status, en dus ook na het openen.
    effect(() => {
      this.changes.refreshed();
      const root = this.root();

      untracked(() => void this.load(root));
    });
  }

  /** Haalt de lijst opnieuw op. */
  refresh(): Promise<void> {

    return this.load(this.root());
  }

  /** Kijkt opnieuw of de repository Git LFS gebruikt en of git-lfs er is, bijvoorbeeld na installeren. */
  async checkLfs(root = this.root()): Promise<void> {

    const isCurrent = this.lfsRequest.next();

    if (root === null) {
      return;
    }

    try {
      const lfs = await this.backend.lfsStatus(root);

      if (isCurrent()) {
        this.lfsState.set(lfs);
      }
    } catch {
      // Zonder antwoord geen melding; de diff toont een pointer toch als LFS-object.
    }
  }

  /**
   * Initialiseert en werkt de submodules op `paths` bij (allemaal bij een lege lijst), als
   * synchronisatie: met de voortgang en een fout in de balk bovenaan.
   */
  update(paths: string[]): Promise<boolean> {

    // Na afloop ververst de status, en daarmee deze lijst.
    return this.sync.updateSubmodules(paths);
  }

  /** Voegt een submodule toe; voortgang en fouten staan in de balk bovenaan. */
  add(request: SubmoduleRequest): Promise<boolean> {

    return this.sync.addSubmodule(request);
  }

  /** Haalt de submodule op `path` weg, klaar om te committen. */
  async remove(path: string): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    const result = await this.removeAction.run(() => this.backend.removeSubmodule(root, path), { after: () => this.changes.refresh() });

    return result.ok;
  }

  /**
   * Zet het adres van de submodules op `paths` (allemaal bij een lege lijst) uit `.gitmodules` in de
   * config (`git submodule sync`), voor als dat adres gewijzigd is. Zonder netwerk; daarna ververst de lijst.
   */
  async syncUrls(paths: string[]): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    const result = await this.syncAction.run(() => this.backend.syncSubmodules(root, paths), { after: () => this.load(root) });

    return result.ok;
  }

  /** Opent de submodule als eigen repository, in een nieuwe tab. */
  open(module: Submodule): Promise<boolean> {

    return this.repositories.open(module.root);
  }

  private async load(root: string | null): Promise<void> {

    const isCurrent = this.listRequest.next();

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.submodules(root);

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
}
