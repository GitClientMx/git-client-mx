import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { whenRepositoryChanged } from '../../core/state/when-repository-changed';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Remote } from '../../core/wails/backend';
import { describeErrorDetailed, describeRefusal } from '../../core/wails/error-messages';
import { publishRepository } from '../publish/publish-dialog';
import { addRemote } from './add-remote-dialog';
import { moveRemotes } from './move-remote-dialog';
import { confirmRemoveRemote } from './remove-remote-dialog';
import { RemoteFacts, factsOf, forgeOf, parseAddress, pushRemoteOf, removeImpact, remotesSentence, webAddress } from './remote-text';

/** Wat Save aan een remote verandert. */
export interface RemoteChange {
  name: string;
  url: string;
  /** Leeg: pushen naar hetzelfde adres. */
  pushUrl: string;
}

const NO_FACTS: RemoteFacts = { branches: 0, newest: null, trackedBy: [], onlyHere: [] };

/**
 * De remotes van de repository in de tab, voor de weergave Remotes (canvas D35): de lijst met adressen, wat er per remote van
 * afhangt, en toevoegen, wijzigen, ophalen en verwijderen. Hoort bij de pagina Repository: de kop en de weergave delen hem.
 */
@Injectable()
export class RemotesModel {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly branchStore = inject(BranchStore);
  private readonly sync = inject(SyncStore);
  private readonly dialog = inject(Dialog);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly tokenHosts = signal<ReadonlySet<string>>(new Set());
  private readonly listState = signal<Remote[]>([]);
  private readonly loadedState = signal(false);
  private readonly errorState = signal<string | null>(null);
  private readonly busyState = signal(false);
  private activated = false;
  private readonly tokensRequest = new Latest();

  readonly remotes = this.listState.asReadonly();
  readonly loaded = this.loadedState.asReadonly();
  /** Waarom de laatste wijziging niet lukte, als zin. */
  readonly error = this.errorState.asReadonly();
  readonly busy = computed(() => this.busyState() || this.sync.busy());

  private readonly branches = computed(() => [...this.branchStore.local(), ...this.branchStore.remote()]);

  /** De remote waar de huidige branch naartoe pusht. */
  readonly pushRemote = computed(() => pushRemoteOf(this.listState(), this.branches()));
  /** De zin onder de naam van de repository. */
  readonly sentence = computed(() => remotesSentence(this.listState(), this.pushRemote()));
  /** Per remote wat er hier van afhangt. */
  readonly facts = computed(() => {
    const names = this.listState().map((remote) => remote.name);

    return new Map(names.map((name) => [name, factsOf(name, this.branches(), names)]));
  });

  /** Of de branches al binnen zijn: tot dan zegt een remote zonder branches niets. */
  readonly branchesLoaded = this.branchStore.loaded;
  /** De huidige branch; leeg bij een losse HEAD of zonder commit. */
  readonly currentBranch = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined || head.detached || head.unborn ? '' : head.branch;
  });

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.listState.set([]);
        this.loadedState.set(false);
        this.errorState.set(null);
        void this.load(root);

        // De hosts met een token horen bij de repository: een andere kan andere forges hebben.
        if (this.activated) {
          this.tokenHosts.set(new Set());
          void this.loadTokens(root);
        }
      });
    });

    whenRepositoryChanged(this.root, (root) => this.load(root));
  }

  /** De weergave Remotes is te zien: haal ook de branches en de hosts met een token. */
  activate(): void {

    this.branchStore.activate();

    if (!this.activated) {
      this.activated = true;
      void this.loadTokens(this.root());
    }
  }

  factsOf(name: string): RemoteFacts {

    return this.facts().get(name) ?? NO_FACTS;
  }

  /** Of de app een token heeft voor de host van deze remote. */
  hasToken(remote: Remote): boolean {

    return this.tokenHosts().has(parseAddress(remote.url).host);
  }

  /** Opent Add remote; met `name` staat die naam al ingevuld (Add upstream). Geeft de naam van de nieuwe remote. */
  async add(name = ''): Promise<string | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const added = await addRemote(this.dialog, { root, remotes: this.listState(), branch: this.currentBranch(), name });

    await this.load(root);

    if (added !== null) {
      void this.branchStore.load();
    }

    return added;
  }

  fetch(name: string): void {

    void this.sync.fetchRemote(name);
  }

  fetchAll(): void {

    void this.sync.fetch();
  }

  /** Opent de webpagina van het project. */
  open(remote: Remote): void {

    const url = webAddress(remote.url);

    if (url !== null) {
      void this.backend.openUrl(url);
    }
  }

  /** Wijzigt adres, push-adres en naam, in die volgorde; `false` als het niet lukte (de reden staat in `error`). */
  async save(remote: Remote, change: RemoteChange): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    return this.run(async () => {
      let list = this.listState();
      const pushUrl = change.pushUrl === change.url ? '' : change.pushUrl;

      if (change.url !== remote.url) {
        list = await this.backend.setRemoteUrl(root, remote.name, change.url);
      }

      if (pushUrl !== remote.pushUrl) {
        list = await this.backend.setRemotePushUrl(root, remote.name, pushUrl);
      }

      if (change.name !== remote.name) {
        list = await this.backend.renameRemote(root, remote.name, change.name);
        void this.branchStore.load();
      }

      return list;
    });
  }

  /** Maakt de remote de standaard voor nieuwe branches; met `false` is er geen standaard meer. */
  async setDefault(remote: Remote, on: boolean): Promise<boolean> {

    const root = this.root();

    return root !== null && this.run(() => this.backend.setDefaultRemote(root, on ? remote.name : ''));
  }

  /** Opent Move to another host voor deze remote; ververst daarna de lijst en de branches. */
  async move(remote: Remote): Promise<void> {

    const repository = this.repositories.repository();

    if (repository === null) {
      return;
    }

    const root = repository.root;
    const taken = this.listState().map((other) => other.name);
    const item = { key: remote.name, repository: repository.name, remote: remote.name, url: remote.url, folder: root, taken };
    const moved = await moveRemotes(this.dialog, { items: [item], run: (_item, input) => this.backend.moveRemote(root, input) });

    if (moved) {
      await this.load(root);
      void this.branchStore.load();
    }
  }

  /** Vraagt eerst wat Remove meeneemt; `true` als de remote weg is. */
  async remove(remote: Remote): Promise<boolean> {

    const root = this.root();

    if (root === null) {
      return false;
    }

    const forge = forgeOf(parseAddress(remote.url).host).name;
    const ok = await confirmRemoveRemote(this.dialog, { name: remote.name, forge, impact: removeImpact(remote.name, this.factsOf(remote.name)) });

    if (!ok) {
      return false;
    }

    const removed = await this.run(() => this.backend.removeRemote(root, remote.name));

    if (removed) {
      void this.branchStore.load();
    }

    return removed;
  }

  /** Zonder remotes: de repository op een forge aanmaken en er origin van maken. */
  async publish(): Promise<void> {

    const repository = this.repositories.repository();

    if (repository === null || this.currentBranch() === '') {
      return;
    }

    if ((await publishRepository(this.dialog, { root: repository.root, name: repository.name, branch: repository.head.branch })) !== null) {
      await this.load(repository.root);
      void this.branchStore.load();
    }
  }

  dismissError(): void {

    this.errorState.set(null);
  }

  private async load(root: string | null): Promise<void> {

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.remotes(root);

      if (root === this.root()) {
        this.listState.set(list);
        this.loadedState.set(true);
      }
    } catch (error) {
      if (root === this.root()) {
        this.errorState.set(describeErrorDetailed(toAppError(error)));
        this.loadedState.set(true);
      }
    }
  }

  private async loadTokens(root: string | null): Promise<void> {

    const isCurrent = this.tokensRequest.next();

    if (root === null) {
      return;
    }

    try {
      const accounts = await this.backend.forgeAccounts(root);

      if (!isCurrent()) {
        return;
      }

      this.tokenHosts.set(new Set(accounts.filter((account) => account.hasToken).map((account) => account.host.toLowerCase())));
    } catch {
      // Zonder hosts staat er bij geen remote "token"; de rest werkt gewoon.
    }
  }

  /** Voert een wijziging uit en zet de lijst daarna; `false` als de backend het weigerde (de reden staat in `error`). */
  private async run(action: () => Promise<Remote[]>): Promise<boolean> {

    this.busyState.set(true);
    this.errorState.set(null);

    try {
      this.listState.set(await action());

      return true;
    } catch (error) {
      this.errorState.set(describeRefusal(toAppError(error), 'Not done'));
      await this.load(this.root());

      return false;
    } finally {
      this.busyState.set(false);
    }
  }
}
