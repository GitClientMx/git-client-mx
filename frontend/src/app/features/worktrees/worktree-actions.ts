import { AgentModelStore } from '../../core/state/agent-model-store';
import { LessonStore } from '../../core/state/lesson-store';
import { makeRule } from './rule-dialog';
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
import { AgentState, Backend, BoundaryFile, QueueItem, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { toAppError } from '../../core/wails/app-error';
import { confirmChainRebase } from './chain-rebase-dialog';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { mergedBoundaryFiles } from './boundaries';
import { MergeDossierChoice, confirmMergeDossier } from './merge-dossier-dialog';
import { confirmRemove } from './remove-worktree-dialog';
import { reviewRunning, smellsText } from './merge-queue-text';
import { retestText } from './queue-card';
import { listText, plural } from '../../shared/format';
import { QueueSettingsActions } from './queue-settings-actions';
import { AgentDelivery } from '../../shared/ui/agent-delivery';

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
  private readonly lessons = inject(LessonStore);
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

  /**
   * Reject op een kaart in de merge-wachtrij: de branch gaat uit de rij, en wat de gebruiker ervan
   * vond wordt een gebeurtenis van de leerlus. De reden mag leeg blijven. De branch en de worktree
   * blijven bestaan.
   */
  async reject(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Reject ${item.name}`,
      label: 'What was wrong with it? (optional)',
      hint: 'The branch leaves the queue and stays as it is. Your words are kept on this computer.',
      checkbox: { label: 'Make a rule from this', value: false },
      confirm: 'Reject',
      command: true,
      optional: true,
    });

    if (answer !== null && (await this.queue.reject(item, answer.value))) {
      this.toasts.success(`Rejected ${item.name}. It is out of the merge queue.`);

      if (answer.checked && answer.value !== '') {
        await makeRule(this.dialog, this.lessons, answer.value);
      }
    }
  }

  /** Van de falende tests van een kaart een regel voor CLAUDE.md maken. */
  async ruleFromFailures(item: QueueItem): Promise<void> {

    const noted = this.lessons.events().find((event) => event.kind === 'failed' && event.branch === item.branch);

    await makeRule(this.dialog, this.lessons, noted?.note ?? item.feedback);
  }

  /** Noteert bij een herstelronde van een kaart wat de agent verkeerd deed; de branch blijft in de rij. */
  async noteRound(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Note a correction for ${item.name}`,
      label: 'What did the agent do wrong?',
      hint: 'Kept on this computer next to your rejections.',
      checkbox: { label: 'Make a rule from this', value: false },
      confirm: 'Note',
      command: true,
    });

    if (answer !== null && (await this.queue.noteRound(item, answer.value))) {
      this.toasts.success(`Noted the correction for ${item.name}.`);

      if (answer.checked) {
        await makeRule(this.dialog, this.lessons, answer.value);
      }
    }
  }

  /**
   * Send to agent op een kaart in de merge-wachtrij: de opdracht om te herstellen wat de wachtrij
   * vond. Draait de agent in een terminal van de app, dan zet Go hem daar in, en toont het paneel
   * die terminal. Anders, of als Claude Code hem niet aannam, gaat hij naar het klembord.
   */
  /** De naam van de agent die in `worktree` start: Claude Code, Mistral Vibe, … */
  agentName(worktree: WorktreeInfo): string {

    return this.agents.nameOf(worktree.cli);
  }

  async sendToAgent(item: QueueItem): Promise<void> {

    const delivery = await this.queue.sendFeedback(item);

    if (delivery === null) {
      return;
    }

    const agent = this.agents.nameAt(item.path);

    this.agentDelivery.deliver(delivery, {
      sent: `Sent what the merge queue found to ${agent} in ${item.name}. When it reports done, the queue tests it again.`,
      what: `the request for ${item.name}`,
      copied: `Copied the request for ${item.name}: paste it into its ${agent} session. An agent can also read it with get_queue_feedback.`,
      refused: `${agent} in ${item.name} did not take the request; it may be asking you something. The request is on the clipboard: `
        + 'if it is not in its input yet, paste it there when it is ready.',
    });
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

    const delivery = await this.toasts.attempt(() => this.backend.sendCiFailure(root, worktree.path));

    if (delivery === null) {
      return;
    }

    this.agentDelivery.deliver(delivery, {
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
   * Toont het merge-dossier en vraagt of de geteste proef-merge in de basis mag, en zet hem er dan
   * in. Een ander bericht maakt een nieuwe proef-merge, die opnieuw getest wordt.
   */
  async land(item: QueueItem): Promise<void> {

    // Of er getest is, staat in het dossier; hier alleen wat er gebeurt.
    const lines = [
      `The trial merge of ${item.branch} is added to ${this.base()} exactly as it was tested: a merge commit, so History shows what came from this worktree.`,
    ];

    // De review houdt het item niet meer tegen: wie nu mergt, hoort te weten dat hij nog loopt of iets vond.
    if (reviewRunning(item)) {
      lines.push('The AI review is still running. Wait for it if you want its findings first.');
    }

    const findings = (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info');

    if (findings.length > 0) {
      lines.push(`The AI review found ${plural(findings.length, 'thing')} to look at. Check them below before you merge.`);
    }

    if (item.skippedRetestAfter !== '') {
      lines.push(retestText(item.skippedRetestAfter));
    }

    // De smells houden de merge niet tegen, maar wie mergt, hoort ze gezien te hebben; ze staan
    // ook per stuk in het dossier.
    if (item.smells.length > 0) {
      lines.push(`The agent may have lowered the bar: ${smellsText(item.smells)}. Check them below before you merge.`);
    }

    // Een test van de tegenspeler die op deze branch faalt, houdt Land tegen; bevestigen in dit dossier is de keuze om het toch te doen.
    const found = item.adversary?.blocking === true;

    if (found) {
      const saved = item.adversary?.proposal ?? '';

      lines.push(`An adversary found a test that fails on this branch${saved === '' ? '' : ` (saved on branch ${saved})`}. Look at it under Try to break it; confirming merges the branch anyway.`);
    }

    // De grenzen voor agents: wat de branch in eigen commits verandert, komt mee met de proef-merge.
    const guarded = mergedBoundaryFiles(this.store.worktrees().find((worktree) => worktree.path === item.path));
    const choice = await this.confirmDossier(item.path, item.branch, lines, true, guarded);

    if (choice?.action === 'retest') {
      await this.queue.setMessage(item, choice.message);
    } else if (choice !== null && (await (found ? this.queue.landAnyway(item) : this.queue.land(item)))) {
      await this.store.load(true);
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

    const choice = await this.confirmDossier(worktree.path, worktree.branch, lines, false, mergedBoundaryFiles(worktree));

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
    const forceBranch = choice.deleteBranch && worktree.ahead > 0;
    const outcome = await this.store.remove(worktree, choice.deleteBranch, worktree.changed > 0, forceBranch);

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
   * Waarom deze poging niet te kiezen is, voor de tooltip; leeg als het wel kan. Kiezen zet hem in
   * de merge-wachtrij en haalt de andere pogingen weg: daarvoor heeft hij eigen commits nodig, moet
   * de tab een branch hebben, en mag er in geen andere poging nog een agent draaien of een tab open
   * zijn.
   */
  pickHint(worktree: WorktreeInfo): string {

    const group = this.store.groupOf(worktree);
    const head = this.repositories.repository()?.head;

    if (group === null) {
      return 'Not an attempt of a task';
    }

    if (worktree.ahead === 0) {
      return 'This attempt has no commits yet';
    }

    if (head === undefined || head.detached || head.unborn) {
      return 'The tab has no branch to merge into';
    }

    const others = this.otherAttempts(group, worktree);
    const running = others.find((other) => other.locked);

    if (running !== undefined) {
      return `An agent is still running in ${running.name}`;
    }

    const open = others.find((other) => this.isOpen(other));

    return open === undefined ? '' : `Close the tab of ${open.name} first`;
  }

  canPick(worktree: WorktreeInfo): boolean {

    return !this.store.busy() && !this.queue.busy() && this.pickHint(worktree) === '';
  }

  /**
   * Kiest een poging, na een bevestiging: hij gaat in de merge-wachtrij (als hij er nog niet in
   * staat), en de andere pogingen gaan weg zoals bij Remove, met Undo voor hun branches. Lukt de
   * wachtrij niet, dan blijft alles staan.
   */
  async pick(worktree: WorktreeInfo): Promise<void> {

    const group = this.store.groupOf(worktree);

    if (group === null || !this.canPick(worktree)) {
      return;
    }

    const others = this.otherAttempts(group, worktree);
    const queued = this.queue.itemOf(worktree) !== null;
    const lines = [
      queued
        ? `${worktree.branch} stays in the merge queue. You merge it into ${this.base()} from there.`
        : `${worktree.branch} goes into the merge queue: a trial merge with the test command and a review. You merge it into ${this.base()} from there.`,
    ];

    if (others.length > 0) {
      lines.push(`The other attempts are removed: ${listText(others.map((other) => other.name))}. Their branches are deleted; Undo brings them back.`);
    }

    for (const other of others.filter((item) => item.changed > 0)) {
      lines.push(`${other.name} has ${plural(other.changed, 'uncommitted file')}: its folder goes to the Recycle Bin.`);
    }

    const ok = await confirm(this.dialog, { title: `Pick ${worktree.name}?`, message: lines.join('\n\n'), confirm: 'Pick this one', danger: others.length > 0 });

    if (!ok || (!queued && !(await this.queue.enqueue(worktree)))) {
      return;
    }

    await this.store.pickAttempt(worktree);
  }

  /** Of er in de groep een poging is die nog in de wachtrij kan, om de pogingen te vergelijken. */
  canQueueAll(group: WorktreeGroup): boolean {

    return this.store.attemptsOf(group).some((worktree) => this.canQueue(worktree));
  }

  /**
   * Zet elke poging met eigen commits in de merge-wachtrij: die test en reviewt ze één voor één,
   * zonder te mergen. Zo staan de uitslagen naast elkaar.
   */
  async queueAll(group: WorktreeGroup): Promise<void> {

    for (const worktree of this.store.attemptsOf(group).filter((item) => this.canQueue(item))) {
      if (!(await this.queue.enqueue(worktree))) {
        return;
      }
    }
  }

  /** De andere pogingen van `group` dan `worktree`. */
  private otherAttempts(group: WorktreeGroup, worktree: WorktreeInfo): WorktreeInfo[] {

    return this.store.attemptsOf(group).filter((other) => other.path !== worktree.path);
  }

  /**
   * Het merge-dossier vóór de bevestiging (zie MergeDossierDialog), met de bestanden binnen een
   * grens voor agents die de merge binnenbrengt: dan kan mergen pas na een extra vinkje.
   */
  private confirmDossier(
    path: string,
    branch: string,
    lines: string[],
    queued: boolean,
    boundaries: BoundaryFile[],
  ): Promise<MergeDossierChoice | null> {

    const root = this.repositories.repository()?.root ?? '';

    return confirmMergeDossier(this.dialog, { root, path, branch, base: this.base(), lines, queued, boundaries });
  }

  private isOpen(worktree: WorktreeInfo): boolean {

    return this.repositories.tabs().some((tab) => tab.root.toLowerCase() === worktree.path.toLowerCase());
  }
}
