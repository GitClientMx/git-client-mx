import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { AgentState, QueueItem, WorktreeInfo } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { MergeDossierChoice, confirmMergeDossier } from './merge-dossier-dialog';
import { confirmRemove } from './remove-worktree-dialog';
import { smellsText } from './merge-queue-text';
import { listText, plural } from '../../shared/format';

/**
 * Wat er met een worktree kan in de cockpit, met de vragen eromheen: mergen in de basis (altijd
 * met een merge-commit), weghalen, als tab openen, Claude Code erin starten (in een terminal of
 * in Claude Desktop), en een nieuwe agent-worktree maken. De lijst en het detailpaneel gebruiken
 * dezelfde regels.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeActions {

  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly store = inject(WorktreeStore);
  private readonly operations = inject(OperationStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly queue = inject(MergeQueueStore);

  /** De basis bij naam; HEAD als die detached is. */
  readonly base = computed(() => this.store.base() || 'HEAD');
  /** Mergen kan niet zonder branch in de tab, en niet terwijl er al iets loopt. */
  readonly canIntegrate = computed(() => {
    const head = this.repositories.repository()?.head;

    return head !== undefined && !head.unborn && !head.detached && this.operations.operation() === null && !this.operations.busy() && !this.store.busy();
  });

  /** Of de branch van de worktree in de basis te mergen is: een eigen branch met eigen commits. */
  canMerge(worktree: WorktreeInfo): boolean {

    return this.canIntegrate() && !worktree.current && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0;
  }

  /** Weghalen kan niet bij de hoofdwerkmap, een worktree die als tab open is, of waar een agent in draait. */
  canRemove(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !worktree.main && !worktree.current && !worktree.locked && !this.isOpen(worktree);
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

  /**
   * In de merge-wachtrij kan een andere worktree dan die van de tab, met een branch met eigen
   * commits, die er nog niet in staat. De basis moet een branch zijn.
   */
  canQueue(worktree: WorktreeInfo): boolean {

    const head = this.repositories.repository()?.head;

    return !this.queue.busy() && head !== undefined && !head.detached && !head.unborn && !worktree.main && !worktree.current
      && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0 && this.queue.itemOf(worktree) === null;
  }

  /** Zet de worktree achteraan in de merge-wachtrij. */
  queueMerge(worktree: WorktreeInfo): Promise<boolean> {

    return this.queue.enqueue(worktree);
  }

  /**
   * Toont het merge-dossier en vraagt of de geteste proef-merge in de basis mag, en zet hem er dan
   * in. Een ander bericht maakt een nieuwe proef-merge, die opnieuw getest wordt.
   */
  async land(item: QueueItem): Promise<void> {

    // Of er getest is, staat in het dossier; hier alleen wat er gebeurt.
    const lines = [
      `The trial merge of ${item.branch} is added to ${this.base()} exactly as it was tested: a merge commit, so History shows what came from this worktree.`,
    ];

    // De smells houden de merge niet tegen, maar wie mergt, hoort ze gezien te hebben; ze staan
    // ook per stuk in het dossier.
    if (item.smells.length > 0) {
      lines.push(`The agent may have lowered the bar: ${smellsText(item.smells)}. Check them below before you merge.`);
    }

    const choice = await this.confirmDossier(item.path, item.branch, lines, true);

    if (choice?.action === 'retest') {
      await this.queue.setMessage(item, choice.message);
    } else if (choice !== null && (await this.queue.land(item))) {
      await this.store.load(true);
    }
  }

  /**
   * Vraagt het testcommando van de merge-wachtrij voor deze repository. Is er nog geen, dan staat
   * er een voorstel uit de projectbestanden in het veld; opslaan blijft aan de gebruiker.
   */
  async editTestCommand(): Promise<void> {

    const current = this.queue.testCommand();
    const suggestion = current === '' ? await this.queue.suggestTestCommand() : null;
    const suggested = suggestion?.command ? `Suggested from ${listText(suggestion.from)}: check it before you save. ` : '';
    const result = await prompt(this.dialog, {
      title: 'Test command for the merge queue',
      label: 'Command',
      value: current || suggestion?.command,
      confirm: 'Save',
      command: true,
      optional: true,
      hint: suggested
        + 'Runs in a fresh checkout of every trial merge, like CI, with CI=true: install dependencies first, for example "npm ci && npm test". '
        + 'It is stored in the app, not in the repository. Leave it empty for no tests.',
    });

    if (result !== null) {
      await this.queue.setTestCommand(result.value);
    }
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

    const choice = await this.confirmDossier(worktree.path, worktree.branch, lines, false);

    if (choice === null) {
      return;
    }

    const outcome = await this.operations.mergeWithMessage(worktree.branch, choice.message);

    if (outcome === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }

    await this.store.load(true);
  }

  /** Vraagt of de worktree weg mag, en of zijn branch mee moet. */
  async remove(worktree: WorktreeInfo): Promise<void> {

    const choice = await confirmRemove(this.dialog, worktree, this.base());

    if (choice === null) {
      return;
    }

    // De dialoog zei al wat er meegaat: ongecommitte bestanden naar de prullenbak, en een branch
    // met eigen commits (terug te halen met Undo).
    const force = worktree.changed > 0 || (choice.deleteBranch && worktree.ahead > 0);
    const outcome = await this.store.remove(worktree, choice.deleteBranch, force);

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

  /** Vraagt een naam en maakt een agent-worktree vanaf de basis; desgewenst met Claude Code erin. */
  async newAgent(): Promise<void> {

    const base = this.base();
    const result = await prompt(this.dialog, {
      title: 'New agent worktree',
      label: 'Name',
      confirm: 'Create',
      hint: `Creates the branch agent/<name> from ${base}, in .claude/worktrees/<name>. Letters, digits, "-" and "_".`,
      checkbox: { label: 'Start Claude Code in it', value: true },
    });

    if (result === null) {
      return;
    }

    // De backend controleert de naam; een ongeldige geeft invalid_worktree_name in actionError.
    const path = await this.store.create(result.value);
    const created = this.store.worktrees().find((worktree) => worktree.path === path);

    if (result.checked && created !== undefined) {
      await this.store.startAgent(created);
    }
  }

  /** Het merge-dossier vóór de bevestiging (zie MergeDossierDialog). */
  private confirmDossier(path: string, branch: string, lines: string[], queued: boolean): Promise<MergeDossierChoice | null> {

    const root = this.repositories.repository()?.root ?? '';

    return confirmMergeDossier(this.dialog, { root, path, branch, base: this.base(), lines, queued });
  }

  private isOpen(worktree: WorktreeInfo): boolean {

    return this.repositories.tabs().some((tab) => tab.root.toLowerCase() === worktree.path.toLowerCase());
  }
}
