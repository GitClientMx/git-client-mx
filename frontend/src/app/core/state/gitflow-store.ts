import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, GitFlowFinish, GitFlowSettings } from '../wails/backend';
import { BranchStore } from './branch-store';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/**
 * De git-flow-configuratie van de geopende repository, en het starten en afronden van branches. Alles loopt over de
 * gewone acties van de backend (branch maken, wisselen, mergen, taggen); het programma `git flow` wordt nooit gestart.
 */
@Injectable({ providedIn: 'root' })
export class GitFlowStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly branches = inject(BranchStore);

  private readonly settingsState = signal<GitFlowSettings | null>(null);
  private readonly loadErrorState = signal<AppError | null>(null);
  private readonly action = ActionState.toasting(inject(ToastStore));
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De configuratie, of het voorstel als er geen is (zie `configured`); `null` zolang hij niet geladen is. */
  readonly settings = this.settingsState.asReadonly();
  /** Of de repository git-flow-sleutels heeft. */
  readonly configured = computed(() => this.settingsState()?.configured === true);
  /** Of er een actie loopt. */
  readonly busy = this.action.busy;
  /** Waarom de configuratie niet te lezen was, bijvoorbeeld een waarde die geen branchnaam is. */
  readonly loadError = this.loadErrorState.asReadonly();

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.settingsState.set(null);
          this.loadErrorState.set(null);
          this.action.clear();
        });
      }
    });
  }

  /** Leest de configuratie opnieuw; bij een fout (een ongeldige waarde) blijft hij leeg en staat de reden in `loadError`. */
  async load(): Promise<GitFlowSettings | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    try {
      const settings = await this.backend.gitFlowConfig(root);

      if (root === this.root()) {
        this.settingsState.set(settings);
        this.loadErrorState.set(null);
      }

      return settings;
    } catch (error) {
      if (root === this.root()) {
        this.settingsState.set(null);
        this.loadErrorState.set(toAppError(error));
      }

      return null;
    }
  }

  /** Schrijft de sleutels en maakt zo nodig de ontwikkelbranch. */
  async initialize(settings: GitFlowSettings): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    const result = await this.action.run(() => this.backend.gitFlowInit(root, settings));

    if (result.ok) {
      await this.load();
      await this.branches.load();
    }

    return result.ok;
  }

  /** Maakt de branch en wisselt ernaartoe; geeft de naam, of `null` als het niet lukte. */
  async start(kind: string, name: string): Promise<string | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.gitFlowStart(root, kind, name), { after: () => this.branches.load() });

    return result.ok ? result.value : null;
  }

  /** Rondt een branch af; `null` bij een fout. Een conflict is een uitkomst (`conflict`), geen fout. */
  async finish(branch: string, deleteBranch: boolean): Promise<GitFlowFinish | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.gitFlowFinish(root, branch, deleteBranch), { after: () => this.branches.load() });

    return result.ok ? result.value : null;
  }

  /** Verbergt waarom de configuratie niet te lezen was; de fout van een actie staat in een toast. */
  dismissError(): void {

    this.loadErrorState.set(null);
  }
}
