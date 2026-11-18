import { Clipboard } from '@angular/cdk/clipboard';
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
import { confirmRemove } from './remove-worktree-dialog';
import { listText, plural } from '../../shared/format';

/**
 * Wat er met een worktree kan in de cockpit, met de vragen eromheen: mergen in de basis (altijd
 * met een merge-commit), weghalen, als tab openen, Claude Code erin starten (in een terminal of
 * in Claude Desktop), en een nieuwe agent-worktree maken. De lijst en het detailpaneel gebruiken
 * dezelfde regels.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeActions {

  private readonly clipboard = inject(Clipboard);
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
   * Send to agent op een kaart in de merge-wachtrij: de opdracht om te herstellen wat de wachtrij
   * vond. Draait de agent in een terminal van de app, dan zet Go hem daar in, en toont het paneel
   * die terminal. Anders, of als Claude Code hem niet aannam, gaat hij naar het klembord.
   */
  async sendToAgent(item: QueueItem): Promise<void> {

    const delivery = await this.queue.sendFeedback(item);

    if (delivery === null) {
      return;
    }

    if (delivery.terminal !== '') {
      this.terminals.select(delivery.terminal);
    }

    if (delivery.sent) {
      this.store.announce(`Sent what the merge queue found to Claude Code in ${item.name}. When it reports done, the queue tests it again.`);

      return;
    }

    if (!this.clipboard.copy(delivery.prompt)) {
      this.store.announce(`Could not copy the request for ${item.name} to the clipboard.`);

      return;
    }

    this.store.announce(
      delivery.terminal === ''
        ? `Copied the request for ${item.name}: paste it into its Claude Code session. An agent can also read it with get_queue_feedback.`
        : `Claude Code in ${item.name} did not take the request; it may be asking you something. The request is on the clipboard: `
          + 'if it is not in its input yet, paste it there when it is ready.',
    );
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

  /** Vraagt of de geteste proef-merge in de basis mag, en zet hem er dan in. */
  async land(item: QueueItem): Promise<void> {

    const base = this.base();
    const lines = [
      `The trial merge of ${item.branch} is added to ${base} exactly as it was tested: a merge commit, so History shows what came from this worktree.`,
    ];

    if (item.test === null) {
      lines.push('There is no test command for this repository, so only the merge itself was checked.');
    }

    const ok = await confirm(this.dialog, { title: `Merge ${item.branch} into ${base}?`, message: lines.join('\n\n'), confirm: 'Merge' });

    if (ok && (await this.queue.land(item))) {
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

  /** Vraagt of de branch van de worktree in de basis gemerged moet worden, altijd met een merge-commit. */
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

    const ok = await confirm(this.dialog, { title: `Merge ${worktree.branch} into ${base}?`, message: lines.join('\n\n'), confirm: 'Merge' });

    if (!ok) {
      return;
    }

    const outcome = await this.operations.merge(worktree.branch, true);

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

  private isOpen(worktree: WorktreeInfo): boolean {

    return this.repositories.tabs().some((tab) => tab.root.toLowerCase() === worktree.path.toLowerCase());
  }
}
