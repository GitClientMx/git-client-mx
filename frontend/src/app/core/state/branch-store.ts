import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, BranchInfo, BranchList, CleanupPlan, ResetMode, Signatures, TagInfo, TagOnRemote, TagRequest } from '../wails/backend';
import { listText, shortHash } from '../../shared/format';
import { SentGate, sendGated } from './prompt-gate';
import { RepositoryStore } from './repository-store';
import { StashStore } from './stash-store';
import { Latest } from './latest';
import { ActionState } from './action-state';
import { ToastStore } from './toast-store';
import { UndoStore } from './undo-store';
import { whenRepositoryChanged } from './when-repository-changed';
import { onRepositorySwitch } from './on-repository-switch';

/**
 * Branches, tags en remotes van de geopende repository, en de acties erop.
 *
 * Laadt pas als de weergave voor het eerst getoond wordt, en ververst daarna bij `repository:changed`
 * (fetch, commit en wisselen veranderen allemaal refs).
 */
@Injectable({ providedIn: 'root' })
export class BranchStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly stash = inject(StashStore);
  private readonly undo = inject(UndoStore);

  private readonly listState = signal<BranchList | null>(null);
  private readonly tagSignatureState = signal<Signatures>({});
  private readonly errorState = signal<AppError | null>(null);
  private readonly action = new ActionState();

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private activated = false;
  private readonly request = new Latest();

  readonly error = this.errorState.asReadonly();
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.action.error;
  /** Of er een actie loopt. */
  readonly busy = this.action.busy;
  readonly loaded = computed(() => this.listState() !== null);

  readonly local = computed<BranchInfo[]>(() => this.listState()?.branches.filter((b) => !b.remote) ?? []);
  readonly remote = computed<BranchInfo[]>(() => this.listState()?.branches.filter((b) => b.remote) ?? []);
  readonly tags = computed<TagInfo[]>(() => this.listState()?.tags ?? []);
  readonly remotes = computed<string[]>(() => this.listState()?.remotes ?? []);
  /**
   * De handtekening van de ondertekende tags, per naam. Een tag zonder handtekening staat er niet
   * in, en een tag die nog niet gecontroleerd is (of waarvan de controle mislukte) ook niet: de
   * lijst toont dan alleen `signed` van de tag zelf.
   */
  readonly tagSignatures = this.tagSignatureState.asReadonly();

  constructor() {

    onRepositorySwitch(this.root, () => this.reset());

    whenRepositoryChanged(this.root, () => {
      if (this.activated) {
        void this.load();
      }
    });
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
        void this.loadTagSignatures(root, list.tags, isCurrent);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /**
   * Vraagt de handtekening van de ondertekende tags. Dat start per tag ssh-keygen of gpg, dus pas
   * nadat de lijst er staat en alleen voor de ondertekende tags; een fout geeft geen melding, dan
   * staat er gewoon geen uitslag.
   */
  private async loadTagSignatures(root: string, tags: TagInfo[], isCurrent: () => boolean): Promise<void> {

    const names = tags.filter((t) => t.signed !== '').map((t) => t.name);

    if (names.length === 0) {
      this.tagSignatureState.set({});

      return;
    }

    try {
      const signatures = await this.backend.tagSignatures(root, names);

      if (isCurrent()) {
        this.tagSignatureState.set(signatures);
      }
    } catch {
      // Zonder uitslag toont de lijst de tag als ondertekend, niet als geverifieerd.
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

  /**
   * Laat een model een naam voor een nieuwe branch voorstellen uit de wijzigingen tot nu toe (nice 74). Het model is dat van
   * de instelling per functie. Geeft `null` als de gebruiker de preview annuleert; een fout wordt gegooid.
   */
  async suggestName(gate?: SentGate): Promise<string | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const title = await sendGated(this.backend, root, gate, {
      preview: () => this.backend.previewBranchTitle(root),
      send: (id, excluded) => this.backend.sendBranchTitle(root, id, excluded),
      direct: () => this.backend.suggestBranchTitle(root),
    });

    return title?.slug ?? null;
  }

  /** Zet HEAD los op een commit. */
  checkoutCommit(hash: string): Promise<boolean> {

    return this.act((root) => this.backend.checkoutCommit(root, hash), `the checkout of ${shortHash(hash)}`);
  }

  /** Zet de huidige branch op een commit. */
  resetTo(hash: string, mode: ResetMode): Promise<boolean> {

    return this.act((root) => this.backend.reset(root, hash, mode));
  }

  /** Maakt een tag op een commit: licht, geannoteerd (met bericht) of ondertekend. */
  createTag(request: TagRequest): Promise<boolean> {

    return this.act((root) => this.backend.createTag(root, request));
  }

  /** Ondertekent een bestaande tag achteraf, met een bericht; de tag blijft op dezelfde commit. */
  signTag(name: string, message: string): Promise<boolean> {

    return this.act((root) => this.backend.signTag(root, name, message));
  }

  /** Verwijdert een lokale tag. */
  async deleteTag(name: string): Promise<void> {

    if (await this.act((root) => this.backend.deleteTag(root, name))) {
      this.toasts.success(`Deleted tag ${name} here.`);
    }
  }

  /** Pusht een tag naar `remote`. */
  async pushTag(remote: string, name: string): Promise<void> {

    if (await this.act((root) => this.backend.pushTag(root, remote, name))) {
      this.toasts.success(`Tag ${name} is on ${remote}.`);
    }
  }

  /**
   * Vraagt `remote` waar tag `name` daar staat.
   *
   * @returns `null` als het opvragen mislukte; de fout staat dan bij `actionError`.
   */
  async remoteTag(remote: string, name: string): Promise<TagOnRemote | null> {

    let there: TagOnRemote | null = null;

    await this.act(async (root) => {
      there = await this.backend.remoteTag(root, remote, name);
    });

    return there;
  }

  /** Verwijdert een tag op `remote`, als hij daar nog naar `expect` wijst. */
  async deleteRemoteTag(remote: string, name: string, expect: string): Promise<void> {

    if (await this.act((root) => this.backend.deleteRemoteTag(root, remote, name, expect))) {
      this.toasts.success(`Deleted tag ${name} on ${remote}.`);
    }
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

  /**
   * Verwijdert een branch overal waar hij is: lokaal (als hij er is en niet uitgecheckt staat) en op elke remote in
   * `remotes`. Bedoeld voor een branch die helemaal in de huidige branch zit; zegt daarna wat er gebeurde.
   */
  async deleteEverywhere(name: string, local: boolean, remotes: string[]): Promise<boolean> {

    const done: string[] = [];
    const mark = local ? await this.undo.mark() : null;
    const ok = await this.act(async (root) => {
      if (local) {
        await this.backend.deleteBranch(root, name, false);
        done.push('here');
      }

      for (const remote of remotes) {
        await this.backend.deleteRemoteBranch(root, remote, name);
        done.push(remote);
      }
    });

    if (done.length === 0) {
      return ok;
    }

    const text = `Deleted ${name} ${listText(done.map((place) => (place === 'here' ? 'here' : `on ${place}`)))}.`;

    // Ging hij hier weg, dan staat dit in het aanbod met Undo; Undo haalt hem alleen hier terug, niet op de remote.
    if (done.includes('here')) {
      await this.undo.announce(mark, done.length > 1 ? `${text} Undo brings it back here only.` : text);
    } else {
      this.toasts.success(text);
    }

    return ok;
  }

  /** Haalt op welke lokale branches weg kunnen. `null` als dat niet lukte; de reden staat in `actionError`. */
  async cleanupPlan(): Promise<CleanupPlan | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    const result = await this.action.run(() => this.backend.cleanupPlan(root));

    return result.ok ? result.value : null;
  }

  /** Haalt de lokale branches `names` weg, elk met zijn eigen Ongedaan maken, en zegt wat er gebeurde. */
  async deleteMany(names: string[]): Promise<void> {

    const root = this.root();

    if (root === null || names.length === 0) {
      return;
    }

    const mark = await this.undo.mark();
    const result = await this.action.run(() => this.backend.deleteBranches(root, names), { after: () => this.load() });

    if (!result.ok) {
      return;
    }

    const { deleted, failed } = result.value;
    const text = deleted.length === 1 ? 'Deleted 1 branch. Undo brings it back.' : `Deleted ${deleted.length} branches. Undo brings them back, one at a time.`;

    // Wat niet weg kon, blijft staan tot je het gezien hebt; een opruiming zonder missers staat in het aanbod met Undo.
    if (failed.length === 0) {
      await this.undo.announce(mark, text);
    } else {
      this.toasts.error(`${text} Could not delete ${failed.map((item) => item.name).join(', ')}.`);
    }
  }

  /** Verbergt de fout van de laatste actie. */
  dismissActionError(): void {

    this.action.clear();
  }

  /** Maakt een branch zonder geschiedenis en gaat erheen. */
  createOrphan(name: string, keepFiles: boolean): Promise<boolean> {

    return this.act((root) => this.backend.createOrphanBranch(root, name, keepFiles), `starting ${name}`);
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

    const result = await this.action.run(() => action(root), { after: () => this.load() });

    if (!result.ok && result.error.code === 'local_changes' && label !== undefined) {
      this.stash.offer(label, async () => ((await this.act(action, label)) ? 'done' : 'failed'));
    }

    return result.ok;
  }

  private reset(): void {

    this.request.invalidate();
    this.activated = false;
    this.listState.set(null);
    this.tagSignatureState.set({});
    this.errorState.set(null);
    this.action.reset();
  }
}
