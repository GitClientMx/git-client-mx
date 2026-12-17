import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { AbsorbPlan, Backend, FailedPick, FixupPlan, MergeOutlook, MergeParent, OperationKind, OperationState, RebasePlan, RebaseRequest, SplitPlan, SplitRequest } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { StashStore } from './stash-store';
import { shortHash } from '../../shared/format';

/** De keuze uit de merge-dialoog: gewoon mergen, of alles als één commit met dit bericht. */
export type MergeChoice = { noFF: boolean; favor?: MergeSide; squash?: undefined } | { squash: { message: string } };

/** De kant die wint waar beide branches dezelfde regels veranderden: de huidige (ours) of de gemergede (theirs). */
export type MergeSide = 'ours' | 'theirs';

/** Hoe een merge, rebase of voortzetting afliep. */
export type OperationOutcome = 'done' | 'conflict' | 'failed';

/**
 * De merge, rebase, cherry-pick of revert die bezig is, en het starten, voortzetten en
 * afbreken daarvan.
 *
 * De toestand komt uit de status van ChangesStore; die ververst zichzelf al bij elke wijziging in
 * de repository. Conflicten zijn hier geen fout maar een uitkomst: de bewerking loopt dan nog, en
 * de balk bovenaan laat zien wat er moet gebeuren.
 */
@Injectable({ providedIn: 'root' })
export class OperationStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly stash = inject(StashStore);

  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly failedPickState = signal<FailedPick | null>(null);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De lopende bewerking, of `null` als er niets loopt. */
  readonly operation = computed<OperationState | null>(() => {
    const operation = this.changes.status()?.operation;

    return operation === undefined || operation.kind === OperationKind.OperationNone ? null : operation;
  });
  /** Het aantal bestanden met een conflict. */
  readonly conflicts = computed(() => this.changes.conflicted().length);
  /** Of er een actie loopt. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste actie mislukte. */
  readonly error = this.errorState.asReadonly();
  /**
   * De cherry-pick of revert waarvan de ondertekening net mislukte, met de wijzigingen nog gestaged
   * en niets anders in de werkmap. Dan kan de gebruiker ze weggooien of het opnieuw proberen. `null`
   * als dat niet zo is, of als er sindsdien iets veranderde.
   */
  readonly failedPick = this.failedPickState.asReadonly();

  constructor() {

    effect(() => {
      this.root();
      untracked(() => {
        this.errorState.set(null);
        this.failedPickState.set(null);
      });
    });
  }

  /**
   * Voorspelt wat Merge met `ref` zou doen (schoon, botsing in bestanden, fast-forward of al
   * gemerged), zonder iets te veranderen. `null` als de voorspelling niet lukte: dan kan de
   * gebruiker nog steeds mergen, alleen zonder vooruitblik.
   */
  async predictMerge(ref: string): Promise<MergeOutlook | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    try {
      return await this.backend.predictMerge(root, ref);
    } catch {
      return null;
    }
  }

  /**
   * Haalt de commits op waar de gestagede wijzigingen in kunnen opgaan. `null` als dat niet lukte;
   * de reden staat dan in `error`.
   */
  async fixupPlan(): Promise<FixupPlan | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.errorState.set(null);

    try {
      return await this.backend.fixupPlan(root);
    } catch (error) {
      this.errorState.set(toAppError(error));

      return null;
    }
  }

  /** Voegt de gestagede wijzigingen samen met `target`, via een fixup!-commit en een autosquash. */
  fixup(target: string, head: string, allowPushed: boolean): Promise<OperationOutcome> {

    return this.act((root) => this.backend.fixup(root, target, head, allowPushed), 'the fixup');
  }

  /**
   * Haalt op waar elke gestagede hunk heen gaat. `null` als dat niet lukte; de reden staat dan in `error`.
   */
  async absorbPlan(): Promise<AbsorbPlan | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.errorState.set(null);

    try {
      return await this.backend.absorbPlan(root);
    } catch (error) {
      this.errorState.set(toAppError(error));

      return null;
    }
  }

  /** Neemt elke gestagede hunk op in de commit die zijn regels het laatst veranderde. */
  absorb(head: string, allowPushed: boolean): Promise<OperationOutcome> {

    return this.act((root) => this.backend.absorb(root, head, allowPushed), 'the absorb');
  }

  /** Merget een branch, remote branch of tag in de huidige branch. */
  merge(ref: string, noFF: boolean, favor?: MergeSide): Promise<OperationOutcome> {

    return this.act(
      (root) => (favor === undefined ? this.backend.merge(root, ref, noFF) : this.backend.mergeFavoring(root, ref, noFF, favor)),
      `the merge of ${ref}`,
    );
  }

  /** Merget zoals in de merge-dialoog gekozen. */
  mergeAs(ref: string, choice: MergeChoice): Promise<OperationOutcome> {

    return choice.squash === undefined ? this.merge(ref, choice.noFF, choice.favor) : this.squashMerge(ref, choice.squash.message);
  }

  /** Zet alles van een branch als één commit op de huidige branch. */
  private squashMerge(ref: string, message: string): Promise<OperationOutcome> {

    return this.act((root) => this.backend.squashMerge(root, ref, message), `the squash merge of ${ref}`);
  }

  /** Merget een branch in de huidige branch, altijd met een merge-commit met dit bericht. */
  mergeWithMessage(ref: string, message: string): Promise<OperationOutcome> {

    return this.act((root) => this.backend.mergeWithMessage(root, ref, message), `the merge of ${ref}`);
  }

  /** Bouwt de huidige branch opnieuw op bovenop een branch, remote branch of tag. */
  rebase(onto: string): Promise<OperationOutcome> {

    return this.act((root) => this.backend.rebase(root, onto), `the rebase onto ${onto}`);
  }

  /**
   * De commits van een commit tot HEAD voor de editor van een interactieve rebase, of `null` als
   * dat niet kan, zoals bij een merge-commit ertussen; de reden staat dan in `error`.
   */
  async rebasePlan(from: string): Promise<RebasePlan | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.errorState.set(null);

    try {
      return await this.backend.rebasePlan(root, from);
    } catch (error) {
      this.errorState.set(toAppError(error));

      return null;
    }
  }

  /**
   * De bestanden en hunks van een commit tot HEAD, om over nieuwe commits te verdelen, of `null` als
   * dat niet kan; de reden staat dan in `error`.
   */
  async splitPlan(from: string): Promise<SplitPlan | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.errorState.set(null);

    try {
      return await this.backend.splitPlan(root, from);
    } catch (error) {
      this.errorState.set(toAppError(error));

      return null;
    }
  }

  /** Vervangt de commits door de verdeling uit de dialoog. */
  splitCommits(request: SplitRequest): Promise<OperationOutcome> {

    return this.act((root) => this.backend.splitCommits(root, request), 'the split');
  }

  /** Start een interactieve rebase met de keuzes uit de editor. */
  interactiveRebase(request: RebaseRequest): Promise<OperationOutcome> {

    return this.act((root) => this.backend.interactiveRebase(root, request), 'the interactive rebase');
  }

  /** Past een commit toe op de huidige branch. */
  cherryPick(hash: string): Promise<OperationOutcome> {

    return this.act((root) => this.backend.cherryPick(root, hash), `the cherry-pick of ${shortHash(hash)}`);
  }

  /** Maakt een commit die een commit terugdraait. */
  revert(hash: string): Promise<OperationOutcome> {

    return this.act((root) => this.backend.revert(root, hash), `the revert of ${shortHash(hash)}`);
  }

  /** De ouders van een merge-commit, of `null` als dat niet lukt; de reden staat dan in `error`. */
  async mergeParents(hash: string): Promise<MergeParent[] | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.errorState.set(null);

    try {
      return await this.backend.mergeParents(root, hash);
    } catch (error) {
      this.errorState.set(toAppError(error));

      return null;
    }
  }

  /** Past toe wat een merge-commit bracht tegenover ouder `mainline`. */
  cherryPickMerge(hash: string, mainline: number): Promise<OperationOutcome> {

    return this.act((root) => this.backend.cherryPickMerge(root, hash, mainline), `the cherry-pick of ${shortHash(hash)}`);
  }

  /** Draait terug wat een merge-commit bracht tegenover ouder `mainline`. */
  revertMerge(hash: string, mainline: number): Promise<OperationOutcome> {

    return this.act((root) => this.backend.revertMerge(root, hash, mainline), `the revert of ${shortHash(hash)}`);
  }

  /** Zet de lopende bewerking voort (bij een merge: afronden). */
  continue(): Promise<OperationOutcome> {

    return this.act((root) => this.backend.continueOperation(root));
  }

  /** Slaat de commit over waarbij de bewerking stopte. */
  skip(): Promise<OperationOutcome> {

    return this.act((root) => this.backend.skipOperation(root));
  }

  /** Breekt de lopende bewerking af. */
  abort(): Promise<OperationOutcome> {

    return this.act((root) => this.backend.abortOperation(root));
  }

  /** Gooit de gestagede wijzigingen van de mislukte revert weg. */
  discardFailedPick(): Promise<OperationOutcome> {

    return this.act((root) => this.backend.discardFailedPick(root));
  }

  /** Gooit ze weg en doet de revert opnieuw, voor als de ondertekening intussen werkt. */
  retryFailedPick(): Promise<OperationOutcome> {

    return this.act((root) => this.backend.retryFailedPick(root));
  }

  /** Verbergt de fout van de laatste actie. */
  dismissError(): void {

    this.errorState.set(null);
    this.failedPickState.set(null);
  }

  /** Voert een actie uit; met `label` kan hij na opbergen opnieuw (zie StashStore). */
  private async act(action: (root: string) => Promise<void>, label?: string): Promise<OperationOutcome> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return 'failed';
    }

    this.busyState.set(true);
    this.errorState.set(null);
    this.failedPickState.set(null);

    try {
      await action(root);

      return 'done';
    } catch (error) {
      const appError = toAppError(error);

      if (appError.code === 'conflict') {
        return 'conflict';
      }

      this.errorState.set(appError);

      if (appError.code === 'local_changes' && label !== undefined) {
        this.stash.offer(label, () => this.act(action, label));
      }

      if (appError.code.startsWith('signing_')) {
        await this.loadFailedPick(root);
      }

      return 'failed';
    } finally {
      this.busyState.set(false);
      await this.changes.refresh();
    }
  }

  /** Vraagt of de ondertekening bij een revert mislukte met alleen zijn wijzigingen gestaged. */
  private async loadFailedPick(root: string): Promise<void> {

    try {
      const pick = await this.backend.failedPick(root);

      this.failedPickState.set(pick.hash === '' ? null : pick);
    } catch {
      // Zonder dit blijft het bij de gewone fout: de wijzigingen staan in Changes.
      this.failedPickState.set(null);
    }
  }
}
