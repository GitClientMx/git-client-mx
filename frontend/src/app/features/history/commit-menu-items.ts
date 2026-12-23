import { Dialog } from '@angular/cdk/dialog';
import { CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input } from '@angular/core';
import { Router } from '@angular/router';

import { BisectStore } from '../../core/state/bisect-store';
import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { OperationOutcome, OperationStore } from '../../core/state/operation-store';
import { PreviewStore } from '../../core/state/preview-store';
import { BisectVerdict, PreviewKind } from '../../core/wails/backend';
import { shortHash } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { CopyText } from '../../shared/ui/copy-text';
import { Icon } from '../../shared/ui/icon';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { askBisectStart } from '../bisect/bisect-start';
import { askNewBranch } from '../branches/ask-new-branch';
import { IntegrateActions } from '../branches/integrate-actions';
import { openCompare } from '../compare/compare-link';
import { showConflicts } from '../operation/show-conflicts';
import { PatchActions, commitPatch } from '../patches/patch-actions';
import { BackportOptions, askBackport } from './backport-dialog';
import { askCreateTag } from './create-tag-dialog';
import { MergeParentContext, askMergeParent } from './merge-parent-dialog';
import { askReset } from './reset-dialog';

/** Een commit waar het menu over gaat: uit de lijst of de details. */
export interface MenuCommit {
  hash: string;
  parents: string[];
  subject: string;
}

/**
 * De items van het menu van een commit in Historie: vergelijken, een branch of tag maken, cherry-pick, backport, revert,
 * checkout, reset, een interactieve rebase, splitsen, bisect, bladeren en kopiëren. Zet hem in een `cdkMenu`. Met twee
 * gekozen commits (`comparePair`) vergelijkt en backport het menu die twee; Cherry-pick aanwijzen toont een voorvertoning.
 */
@Component({
  selector: 'app-commit-menu-items',
  imports: [CdkMenuItem, Icon, ShortHashPipe],
  templateUrl: './commit-menu-items.html',
  styles: ':host { display: contents; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitMenuItems {

  protected readonly bisect = inject(BisectStore);
  protected readonly patches = inject(PatchActions);
  private readonly branches = inject(BranchStore);
  private readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);
  private readonly integrate = inject(IntegrateActions);
  private readonly navigation = inject(FileNavigation);
  private readonly preview = inject(PreviewStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly copier = inject(CopyText);

  readonly commit = input.required<MenuCommit>();
  /** De twee gekozen commits als A en B (de oudste is A), of null met één gekozen commit. */
  readonly comparePair = input<{ a: string; b: string } | null>(null);
  /** De commits tussen de twee gekozen, voor een backport; null met één gekozen commit. */
  readonly backportSelection = input<BackportOptions | null>(null);

  protected readonly verdicts = BisectVerdict;
  protected readonly commitPatch = commitPatch;
  /** In een event-binding mag geen pipe. */
  protected readonly short = shortHash;

  protected readonly head = computed(() => this.changes.status()?.head ?? null);
  /** De branch die een actie verandert: de huidige, of HEAD als die los staat. */
  protected readonly branchLabel = computed(() => this.head()?.branch || 'HEAD');
  protected readonly actionsBusy = computed(() => this.branches.busy() || this.operations.busy() || this.operations.operation() !== null);
  /** Tijdens een bisect kan elke commit een oordeel krijgen, behalve terwijl het testcommando loopt. */
  protected readonly bisectBusy = computed(() => this.bisect.busy() || this.bisect.running());

  /** De voorvertoning van Cherry-pick die bij het aanwijzen hoort. */
  private hovered: number | null = null;

  constructor() {

    // Het menu sluit: de voorvertoning gaat mee.
    inject(DestroyRef).onDestroy(() => this.endHover());
  }

  protected isMerge(commit: MenuCommit): boolean {

    return commit.parents.length > 1;
  }

  protected isHead(commit: MenuCommit): boolean {

    return commit.hash === this.head()?.commit;
  }

  /** Aanwijzen van Cherry-pick: er is geen vraag vooraf, dus hier komt de voorvertoning. */
  protected hoverPick(commit: MenuCommit): void {

    if (!this.isMerge(commit) && !this.isHead(commit) && !this.actionsBusy()) {
      this.endHover();
      this.hovered = this.preview.show(`Cherry-pick ${shortHash(commit.hash)} onto ${this.branchLabel()}`, { kind: PreviewKind.PreviewCherryPick, ref: commit.hash }, false);
    }
  }

  protected endHover(): void {

    if (this.hovered !== null) {
      this.preview.clear(this.hovered);
      this.hovered = null;
    }
  }

  /** Compare met de twee gekozen commits, of met deze commit en de huidige branch. */
  protected async compare(commit: MenuCommit): Promise<void> {

    const pair = this.comparePair();

    await (pair === null ? openCompare(this.router, commit.hash, this.branchLabel()) : openCompare(this.router, pair.a, pair.b));
  }

  protected async createBranch(commit: MenuCommit): Promise<void> {

    const answer = await askNewBranch(this.dialog, { title: `Create branch at ${shortHash(commit.hash)}` });

    if (answer !== null) {
      await this.branches.create(answer.name, commit.hash, answer.switchTo);
    }
  }

  protected async createTag(commit: MenuCommit): Promise<void> {

    const answer = await askCreateTag(this.dialog, { commit: shortHash(commit.hash) });

    if (answer !== null) {
      await this.branches.createTag({ name: answer.name, hash: commit.hash, message: answer.message, sign: answer.sign });
    }
  }

  protected async cherryPick(commit: MenuCommit): Promise<void> {

    if (!this.isMerge(commit)) {
      await this.integrate.cherryPick(commit.hash);

      return;
    }

    const mainline = await this.chooseParent(commit, {
      title: `Cherry-pick merge ${shortHash(commit.hash)}?`,
      message: `A merge has more than one side. The new commit on ${this.branchLabel()} holds what the merge changed compared with the parent you choose.`,
      confirm: 'Cherry-pick',
    });

    if (mainline !== null) {
      await this.afterPick(await this.operations.cherryPickMerge(commit.hash, mainline));
    }
  }

  protected async backport(commit: MenuCommit): Promise<void> {

    await askBackport(this.dialog, this.backportSelection() ?? { commits: [{ hash: commit.hash, subject: commit.subject }] });
  }

  protected async revert(commit: MenuCommit): Promise<void> {

    if (!this.isMerge(commit)) {
      await this.afterPick(await this.operations.revert(commit.hash));

      return;
    }

    const mainline = await this.chooseParent(commit, {
      title: `Revert merge ${shortHash(commit.hash)}?`,
      message:
        'The new commit takes out what the merge changed compared with the parent you choose. Git still counts the merged commits as merged: ' +
        'merging that branch again will not bring them back, revert this revert for that.',
      confirm: 'Revert',
    });

    if (mainline !== null) {
      await this.afterPick(await this.operations.revertMerge(commit.hash, mainline));
    }
  }

  protected async checkout(commit: MenuCommit): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Check out ${shortHash(commit.hash)}?`,
      message: 'HEAD will be detached, not on a branch. To keep working here, create a branch at this commit.',
      confirm: 'Check out',
    });

    if (ok) {
      await this.branches.checkoutCommit(commit.hash);
    }
  }

  protected async reset(commit: MenuCommit): Promise<void> {

    const shown = this.preview.show(`Reset ${this.branchLabel()} to ${shortHash(commit.hash)}`, { kind: PreviewKind.PreviewReset, ref: commit.hash });
    const options = { branch: this.branchLabel(), commit: `${shortHash(commit.hash)} "${commit.subject}"` };
    const mode = await askReset(this.dialog, options, this.preview.dialogPosition());

    this.preview.clear(shown);

    if (mode !== null) {
      await this.branches.resetTo(commit.hash, mode);
    }
  }

  /** Opent de editor met de commits van deze commit tot HEAD, en start daarna de rebase. */
  protected async interactiveRebase(commit: MenuCommit): Promise<void> {

    const plan = await this.operations.rebasePlan(commit.hash);

    if (plan === null) {
      return;
    }

    // Pas hier geladen: de editor (met slepen van de CDK) hoeft niet in de eerste bundel.
    const { askRebase } = await import('../rebase/rebase-editor');
    const request = await askRebase(this.dialog, plan);

    if (request !== null) {
      await showConflicts(this.router, await this.operations.interactiveRebase(request));
    }
  }

  /** Verdeelt de commits van deze commit tot HEAD opnieuw over nieuwe commits. De dialoog laadt pas hier. */
  protected async split(commit: MenuCommit): Promise<void> {

    const plan = await this.operations.splitPlan(commit.hash);

    if (plan === null) {
      return;
    }

    const { askSplit } = await import('./split-dialog');
    const request = await askSplit(this.dialog, plan);

    if (request !== null) {
      await this.operations.splitCommits(request);
    }
  }

  /** Begint een bisect met deze commit als fout of goed; de dialoog vraagt naar de andere kant. */
  protected async startBisect(commit: MenuCommit, verdict: BisectVerdict.BisectBad | BisectVerdict.BisectGood): Promise<void> {

    // Een goede commit begint meestal een zoektocht naar wat er sindsdien op de branch misging.
    const suggestion = verdict === BisectVerdict.BisectGood ? (this.head()?.branch ?? '') : '';
    const choice = await askBisectStart(this.dialog, verdict, commit, suggestion);

    if (choice !== null) {
      await this.bisect.start(verdict, commit.hash, choice.other);
    }
  }

  /** Zoekt met een script de eerste foute commit; deze commit is de goede kant. De dialoog laadt pas hier. */
  protected async findWithScript(commit: MenuCommit): Promise<void> {

    const { findWithScript } = await import('../bisect/repro-dialog');

    await findWithScript(this.dialog, commit.hash);
  }

  /** Browse files op deze commit: de mappen en bestanden zoals ze toen waren. */
  protected browse(hash: string): void {

    void this.navigation.showTree(hash);
  }

  protected copyHash(commit: MenuCommit): void {

    this.copier.copy(commit.hash, 'the commit hash');
  }

  /** Haalt de ouders van een merge-commit op en vraagt tegenover welke; `null` bij annuleren of een fout. */
  private async chooseParent(commit: MenuCommit, context: Omit<MergeParentContext, 'parents'>): Promise<number | null> {

    const parents = await this.operations.mergeParents(commit.hash);

    return parents === null ? null : askMergeParent(this.dialog, { ...context, parents });
  }

  /** Bij conflicten naar Wijzigingen, waar ze op te lossen zijn. */
  private afterPick(outcome: OperationOutcome): Promise<void> {

    return showConflicts(this.router, outcome);
  }
}
