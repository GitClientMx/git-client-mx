import { AgentModelStore } from '../../core/state/agent-model-store';
import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { ForgeStore } from '../../core/state/forge-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { askSetup } from './setup-dialog';
import { AgentState, Backend, BoundaryFile, WorktreeInfo } from '../../core/wails/backend';
import { toAppError } from '../../core/wails/app-error';
import { confirmChainRebase } from './chain-rebase-dialog';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { mergedBoundaryFiles } from './boundaries';
import { MergeDossierChoice, confirmMergeDossier } from './merge-dossier-dialog';
import { confirmRemove } from './remove-worktree-dialog';
import { plural } from '../../shared/format';
import { QueueSettingsActions } from './queue-settings-actions';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { showConflicts } from '../operation/show-conflicts';

/**
 * Wat er met een worktree kan in de cockpit, met de vragen eromheen: mergen in de basis (altijd
 * met een merge-commit), weghalen, als tab openen, Claude Code erin starten (in een terminal of
 * in Claude Desktop). Nieuwe agents, taken, pull requests en de instellingen van de wachtrij hebben elk hun eigen *Actions. De lijst en het detailpaneel gebruiken
 * dezelfde regels.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeActions {

  private readonly agentDelivery = inject(AgentDelivery);
  private readonly queueSettings = inject(QueueSettingsActions);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  private readonly operations = inject(OperationStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly forge = inject(ForgeStore);
  private readonly backend = inject(Backend);
  private readonly agents = inject(AgentModelStore);

  /** De basis bij naam; HEAD als die detached is. */
  readonly base = computed(() => this.store.base() || 'HEAD');
  /** Mergen kan niet zonder branch in de tab, en niet terwijl er al iets loopt. */
  readonly canIntegrate = computed(() => {
    const head = this.repositories.repository()?.head;

    return head !== undefined && !head.unborn && !head.detached && this.operations.operation() === null && !this.operations.busy() && !this.store.busy();
  });

  /** Een agent die op een andere voortbouwt, die nog niet gemerged is: de reden dat mergen en de wachtrij nog niet kunnen. */
  chainHint(worktree: WorktreeInfo): string {

    if (worktree.contained) {
      return `The content of ${worktree.branch} is already in ${this.base()}: there is nothing to merge.`;
    }

    return worktree.parentPending ? `Builds on ${worktree.parentName}, which is not merged yet. Merge that one first: this branch contains its commits.` : '';
  }

  /** Of de branch van de worktree in de basis te mergen is: een eigen branch met eigen commits. */
  canMerge(worktree: WorktreeInfo): boolean {

    return this.canIntegrate() && !worktree.current && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0 && !worktree.contained && !worktree.parentPending;
  }

  /** Weghalen kan niet bij de hoofdwerkmap, een worktree die als tab open is, of waar een agent in draait. */
  canRemove(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !worktree.main && !worktree.current && !worktree.locked && !this.isOpen(worktree);
  }

  /**
   * Geforceerd weghalen is er alleen voor een worktree met een lock, zoals een agent die bleef openstaan nadat zijn
   * werk klaar was. Verder gelden dezelfde grenzen als bij Remove.
   */
  canForceRemove(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !worktree.main && !worktree.current && worktree.locked && !this.isOpen(worktree);
  }

  /** Claude Code starten kan in elke worktree die er is, behalve waar al een agent in draait. */
  canStart(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !worktree.prunable && !worktree.locked;
  }

  canOpen(worktree: WorktreeInfo): boolean {

    return !worktree.current && !worktree.prunable;
  }

  /** Waarom weghalen niet kan, voor de tooltip; leeg als het wel kan. */
  removeHint(worktree: WorktreeInfo): string {

    if (worktree.main) {
      return 'The main worktree cannot be removed';
    }

    if (worktree.current || this.isOpen(worktree)) {
      return 'Close its tab first';
    }

    return worktree.locked ? 'An agent is still running in it' : '';
  }

  openTab(worktree: WorktreeInfo): void {

    void this.repositories.open(worktree.path);
  }

  start(worktree: WorktreeInfo): Promise<boolean> {

    return this.store.startAgent(worktree);
  }

  /** Start Claude Code in het terminalpaneel van de app, en toont hem daar. */
  async startInApp(worktree: WorktreeInfo): Promise<void> {

    const terminal = await this.store.startAgentInApp(worktree);

    if (terminal !== null) {
      this.terminals.add(terminal);
    }
  }

  /**
   * Het setupcommando (`prepare`) of het startcommando (`try`) in het terminalpaneel. Is dat er nog
   * niet, dan eerst de instelling; blijft het leeg, dan gebeurt er niets.
   */
  async runCommand(worktree: WorktreeInfo, what: 'prepare' | 'try'): Promise<void> {

    if ((await this.store.hasCommand(what)) === false) {
      await this.editSetup();

      if (!(await this.store.hasCommand(what))) {
        return;
      }
    }

    const terminal = await this.store.runCommand(worktree, what);

    if (terminal !== null) {
      this.terminals.add(terminal);
    }
  }

  editSetup(): Promise<void> {

    return this.store.editSetup((current) => askSetup(this.dialog, current));
  }

  /**
   * Claude Code in Claude Desktop in plaats van een terminal. Dezelfde regel als `canStart`: geen
   * tweede agent waar er al een draait. De sessie is geen proces van de app, dus de worktree
   * krijgt geen lock en Remove houdt haar niet tegen.
   */
  openInDesktop(worktree: WorktreeInfo): Promise<boolean> {

    return this.store.openInClaudeDesktop(worktree);
  }

  prune(): Promise<boolean> {

    return this.store.prune();
  }

  /** Vraagt de nieuwe map en verplaatst de worktree daarheen. */
  async move(worktree: WorktreeInfo): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Move ${worktree.name}`,
      label: 'New folder (it must not exist yet)',
      value: worktree.path,
      confirm: 'Move',
      command: true,
    });

    if (answer !== null && answer.value !== worktree.path && (await this.store.move(worktree, answer.value))) {
      this.toasts.success(`Moved ${worktree.name} to ${answer.value}.`);
    }
  }

  /** Herstelt de verwijzingen nadat een werkmap of de repository met de hand verplaatst is. */
  async repair(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'Repair worktree links',
      label: 'Folder a worktree was moved to by hand (optional)',
      hint: 'Leave it empty after moving the repository itself.',
      confirm: 'Repair',
      command: true,
      optional: true,
    });

    if (answer !== null && (await this.store.repair(answer.value))) {
      this.toasts.success('Repaired the worktree links.');
    }
  }

  /** De naam van de agent die in `worktree` start: Claude Code, Mistral Vibe, … */
  agentName(worktree: WorktreeInfo): string {

    return this.agents.nameOf(worktree.cli);
  }

  /**
   * In de merge-wachtrij kan een andere worktree dan die van de tab, met een branch met eigen
   * commits, die er nog niet in staat. De basis moet een branch zijn.
   */
  canQueue(worktree: WorktreeInfo): boolean {

    const head = this.repositories.repository()?.head;

    return !this.queue.busy() && head !== undefined && !head.detached && !head.unborn && !worktree.main && !worktree.current
      && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0 && !worktree.contained && !worktree.parentPending
      && this.queue.itemOf(worktree) === null;
  }

  /** Of de CI van de branch van de agent in de worktree op de forge te herstellen is: een eigen branch, geen hoofdwerkmap. */
  canFixCi(worktree: WorktreeInfo): boolean {

    return this.forge.canRequest() && !worktree.main && !worktree.current && !worktree.prunable && !worktree.detached && worktree.branch !== '';
  }

  /**
   * Fix CI failure: geeft de agent de log van de falende CI-job van zijn branch, als opdracht. Draait
   * hij in een terminal van de app, dan zet Go de opdracht daar in; anders gaat hij naar het klembord.
   */
  async fixCi(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    await this.agentDelivery.send(() => this.backend.sendCiFailure(root, worktree.path), {
      sent: `Sent the failed CI job of ${worktree.branch} to ${this.agentName(worktree)} in ${worktree.name}.`,
      what: `the failed CI job of ${worktree.branch}`,
      copied: `Copied the failed CI job of ${worktree.branch}: paste it into the ${this.agentName(worktree)} session of ${worktree.name}.`,
    });
  }

  /**
   * Rebase onto: speelt de eigen commits van een agent die op een andere voortbouwt opnieuw af op de basis, voor als de
   * ouder via een squash- of rebase-merge is geland. Vraagt eerst het plan en toont dat; bij een conflict loopt de rebase
   * nog in de worktree van de agent.
   */
  async chainRebase(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const plan = await this.toasts.attempt(() => this.backend.chainRebasePlan(root, worktree.path));

    if (plan === null) {
      return;
    }

    const choice = await confirmChainRebase(this.dialog, plan);

    if (choice === null) {
      return;
    }

    try {
      await this.backend.chainRebase(root, worktree.path, plan.head, choice.allowPushed);
    } catch (error) {
      const appError = toAppError(error);

      // Het conflict zelf toont de operation-bar in die worktree; deze melding blijft staan tot je hem gezien hebt.
      if (appError.code === 'conflict') {
        this.toasts.error(
          `Rebasing ${plan.branch} onto ${plan.base} stopped on a conflict. The rebase is still running in the worktree of ${worktree.name}: `
            + 'open that worktree as a tab and resolve it there.',
        );
      } else {
        this.toasts.failure(appError);
      }

      await this.store.load(true);

      return;
    }

    this.toasts.success(`Rebased ${plan.branch} onto ${plan.base}; it no longer depends on ${plan.parent}.`);
    await this.store.load(true);
  }

  /** Zet de worktree achteraan in de merge-wachtrij. */
  async queueMerge(worktree: WorktreeInfo): Promise<boolean> {

    // De eerste keer dat de wachtrij echt gaat testen, is het moment voor het aanbod (A2).
    await this.queueSettings.offerWsl();

    return this.queue.enqueue(worktree);
  }

  /**
   * Toont het merge-dossier en vraagt of de branch van de worktree in de basis gemerged moet
   * worden, altijd met een merge-commit, met het bericht uit het dossier.
   */
  async merge(worktree: WorktreeInfo): Promise<void> {

    const base = this.base();
    const verb = worktree.ahead === 1 ? 'is' : 'are';
    const lines = [
      `The ${plural(worktree.ahead, 'commit')} of ${worktree.name} ${verb} added to ${base}, with a merge commit: History then shows what came from this worktree.`,
    ];

    if (worktree.conflicts.length > 0) {
      lines.push(`Git expects conflicts in ${worktree.conflicts.join(', ')}. The merge then stops, and you resolve them in Changes.`);
    }

    if (worktree.locked || worktree.status?.state === AgentState.AgentWorking) {
      lines.push('The agent may still be working and add more commits.');
    }

    if (worktree.changed > 0) {
      lines.push(`${plural(worktree.changed, 'uncommitted file')} in the worktree ${worktree.changed === 1 ? 'is' : 'are'} not part of the merge.`);
    }

    const choice = await this.confirmDossier(worktree.path, worktree.branch, lines, false, mergedBoundaryFiles(worktree));

    if (choice === null) {
      return;
    }

    await showConflicts(this.router, await this.operations.mergeWithMessage(worktree.branch, choice.message));

    await this.store.load(true);
  }

  /**
   * Vraagt of de worktree weg mag, en of zijn branch mee moet. Met `unlock` ook als er een agent in draait: die stopt
   * dan eerst (zie canForceRemove).
   */
  async remove(worktree: WorktreeInfo, unlock = false): Promise<void> {

    const choice = await confirmRemove(this.dialog, worktree, this.base(), unlock);

    if (choice === null) {
      return;
    }

    // De dialoog zei al wat er meegaat: ongecommitte bestanden naar de prullenbak, en een branch
    // met eigen commits (terug te halen met Undo).
    const forceBranch = choice.deleteBranch && worktree.ahead > 0;
    const outcome = await this.store.remove(worktree, choice.deleteBranch, worktree.changed > 0, forceBranch, unlock);

    if (outcome !== 'not_merged') {
      return;
    }

    // Intussen kwamen er commits bij: de worktree is weg, de branch nog niet.
    const again = await confirm(this.dialog, {
      title: `Delete ${worktree.branch} anyway?`,
      message: `The worktree is removed, but ${worktree.branch} has commits that are not on any other branch. Undo brings the branch back.`,
      confirm: 'Delete branch',
      danger: true,
    });

    if (again) {
      await this.store.deleteBranch(worktree.branch);
    }
  }

  /**
   * Het merge-dossier vóór de bevestiging (zie MergeDossierDialog), met de bestanden binnen een
   * grens voor agents die de merge binnenbrengt: dan kan mergen pas na een extra vinkje.
   */
  confirmDossier(path: string, branch: string, lines: string[], queued: boolean, boundaries: BoundaryFile[]): Promise<MergeDossierChoice | null> {

    const root = this.repositories.repository()?.root ?? '';

    return confirmMergeDossier(this.dialog, { root, path, branch, base: this.base(), lines, queued, boundaries });
  }

  /** Of de worktree als tab open staat. */
  isOpen(worktree: WorktreeInfo): boolean {

    return this.repositories.tabs().some((tab) => tab.root.toLowerCase() === worktree.path.toLowerCase());
  }
}
