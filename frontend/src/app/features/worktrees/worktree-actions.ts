import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { ForgeStore } from '../../core/state/forge-store';
import { IssueStore } from '../../core/state/issue-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { OperationStore } from '../../core/state/operation-store';
import { RoutineStore } from '../../core/state/routine-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { askNewAgent, NewAgentInitial } from './new-agent-dialog';
import { issueInitial, parseIssueKey, parseIssueNumber } from './issue-task';
import { askRoutine } from './routine-dialog';
import { askTask } from './task-dialog';
import { askHandover } from './handover-dialog';
import { askSetup } from './setup-dialog';
import { AgentState, Backend, BoundaryFile, QueuedTask, QueueItem, RoutineInfo, RoutineSchedule, SemanticWarning, StartedTask, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { toAppError } from '../../core/wails/app-error';
import { confirmChainRebase } from './chain-rebase-dialog';
import { openStack } from './stack-dialog';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { mergedBoundaryFiles } from './boundaries';
import { MergeDossierChoice, confirmMergeDossier } from './merge-dossier-dialog';
import { confirmRemove } from './remove-worktree-dialog';
import { distroChoices, reviewRunning, smellsText } from './merge-queue-text';
import { retestText } from './queue-card';
import { askPullRequest } from './pull-request-dialog';
import { requestText, withTemplate } from './pull-request-text';
import { listText, plural } from '../../shared/format';
import { CopyText } from '../../shared/ui/copy-text';

/** Het aantal pogingen dat het veld voorstelt, en het hoogste dat Go toelaat (`MaxAutoFeedback`). */
const DEFAULT_AUTO_FEEDBACK = 2;
const MAX_AUTO_FEEDBACK = 10;

/**
 * Wat er met een worktree kan in de cockpit, met de vragen eromheen: mergen in de basis (altijd
 * met een merge-commit), weghalen, als tab openen, Claude Code erin starten (in een terminal of
 * in Claude Desktop), en een nieuwe agent-worktree maken. De lijst en het detailpaneel gebruiken
 * dezelfde regels.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeActions {

  private readonly copyText = inject(CopyText);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  private readonly operations = inject(OperationStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly semantic = inject(SemanticStore);
  private readonly forge = inject(ForgeStore);
  private readonly issues = inject(IssueStore);
  private readonly taskQueue = inject(TaskQueueStore);
  private readonly routines = inject(RoutineStore);
  private readonly backend = inject(Backend);

  /** De basis bij naam; HEAD als die detached is. */
  readonly base = computed(() => this.store.base() || 'HEAD');
  /** Mergen kan niet zonder branch in de tab, en niet terwijl er al iets loopt. */
  readonly canIntegrate = computed(() => {
    const head = this.repositories.repository()?.head;

    return head !== undefined && !head.unborn && !head.detached && this.operations.operation() === null && !this.operations.busy() && !this.store.busy();
  });

  /** Een agent die op een andere voortbouwt, die nog niet gemerged is: de reden dat mergen en de wachtrij nog niet kunnen. */
  chainHint(worktree: WorktreeInfo): string {

    return worktree.parentPending ? `Builds on ${worktree.parentName}, which is not merged yet. Merge that one first: this branch contains its commits.` : '';
  }

  /** Of de branch van de worktree in de basis te mergen is: een eigen branch met eigen commits. */
  canMerge(worktree: WorktreeInfo): boolean {

    return this.canIntegrate() && !worktree.current && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0 && !worktree.parentPending;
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

  /**
   * Reject op een kaart in de merge-wachtrij: de branch gaat uit de rij, en wat de gebruiker ervan
   * vond wordt een gebeurtenis van de leerlus. De reden mag leeg blijven. De branch en de worktree
   * blijven bestaan.
   */
  async reject(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Reject ${item.name}`,
      label: 'What was wrong with it? (optional)',
      hint: 'The branch leaves the queue and stays as it is. Your words are kept on this computer, and when the same thing keeps coming back, Suggest rules can turn it into a rule for CLAUDE.md.',
      confirm: 'Reject',
      command: true,
      optional: true,
    });

    if (answer !== null && (await this.queue.reject(item, answer.value))) {
      this.toasts.success(`Rejected ${item.name}. It is out of the merge queue.`);
    }
  }

  /** Noteert bij een herstelronde van een kaart wat de agent verkeerd deed; de branch blijft in de rij. */
  async noteRound(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Note a correction for ${item.name}`,
      label: 'What did the agent do wrong?',
      hint: 'Kept on this computer next to your rejections, to find what keeps coming back.',
      confirm: 'Note',
      command: true,
    });

    if (answer !== null && (await this.queue.noteRound(item, answer.value))) {
      this.toasts.success(`Noted the correction for ${item.name}.`);
    }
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
      this.toasts.success(`Sent what the merge queue found to Claude Code in ${item.name}. When it reports done, the queue tests it again.`);

      return;
    }

    this.copyText.copy(
      delivery.prompt,
      `the request for ${item.name}`,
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
      && !worktree.prunable && worktree.branch !== '' && worktree.ahead > 0 && !worktree.parentPending && this.queue.itemOf(worktree) === null;
  }

  /**
   * Een pull of merge request kan als de forge achter de remote er een kent, voor een eigen branch
   * met eigen commits. Wat de forge beslist, doet de gebruiker daar; de app pusht alleen.
   */
  canPullRequest(worktree: WorktreeInfo): boolean {

    return this.forge.canRequest() && !this.forge.busy() && !worktree.main && !worktree.current && !worktree.prunable
      && worktree.branch !== '' && worktree.ahead > 0;
  }

  /** Of de keten van deze agent als stapel pull requests te openen is: hij bouwt op een andere agent voort, en de forge kan requests. */
  canStack(worktree: WorktreeInfo): boolean {

    return worktree.parent !== '' && this.canPullRequest(worktree);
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

    if (delivery.terminal !== '') {
      this.terminals.select(delivery.terminal);
    }

    if (delivery.sent) {
      this.toasts.success(`Sent the failed CI job of ${worktree.branch} to Claude Code in ${worktree.name}.`);

      return;
    }

    this.copyText.copy(
      delivery.prompt,
      `the failed CI job of ${worktree.branch}`,
      `Copied the failed CI job of ${worktree.branch}: paste it into the Claude Code session of ${worktree.name}.`,
    );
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

  /** Zet een opdracht onderaan de taakrij; er start niets. */
  async queueTask(): Promise<void> {

    const choice = await askTask(this.dialog);

    if (choice !== null && (await this.taskQueue.add(choice))) {
      this.toasts.success(`Queued "${choice.title}". Start it from the task queue when you are ready.`);
    }
  }

  /** Past een taak in de rij aan. */
  async editTask(task: QueuedTask): Promise<void> {

    const choice = await askTask(this.dialog, { title: task.title, task: task.task, attempts: task.attempts });

    if (choice !== null) {
      await this.taskQueue.edit(task, choice);
    }
  }

  /**
   * Start een taak uit de rij: maakt de agent-worktrees, haalt de taak uit de rij en begint Claude Code
   * erin, in het terminalpaneel, zoals New agent met "in the app". Mislukt het maken (bijvoorbeeld door
   * een naam die al bestaat), dan blijft de taak staan.
   */
  async startQueued(task: QueuedTask): Promise<void> {

    const started = await this.taskQueue.start(task);

    if (started !== null) {
      await this.openStarted(started);
    }
  }

  /**
   * Draait een routine (80): maakt zijn worktree en begint Claude Code erin, zoals bij een taak uit de rij.
   * De agent mag alleen een branch voorstellen; die komt in de merge-wachtrij als hij klaar meldt.
   */
  async runRoutine(routine: RoutineInfo): Promise<boolean> {

    const started = await this.routines.run(routine);

    if (started === null) {
      return false;
    }

    await this.openStarted(started);

    return true;
  }

  /** Past de titel en de opdracht van een routine aan. */
  async editRoutine(routine: RoutineInfo): Promise<void> {

    const choice = await askRoutine(this.dialog, { title: routine.title, task: routine.task, schedule: routine.schedule as RoutineSchedule });

    if (choice !== null && (await this.routines.edit(routine, choice.title, choice.task)) && choice.schedule !== routine.schedule) {
      await this.routines.setSchedule(routine, choice.schedule);
    }
  }

  /** Voegt een eigen routine toe. */
  async addRoutine(): Promise<void> {

    const choice = await askRoutine(this.dialog, { title: '', task: '', schedule: '' }, true);

    if (choice !== null) {
      await this.routines.add(choice.title, choice.task, choice.schedule);
    }
  }

  /** Schrapt een routine, na een vraag; een ingebouwde is later terug te zetten. */
  async removeRoutine(routine: RoutineInfo): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Remove routine',
      message: `Remove "${routine.title}"? Its earlier branches stay as they are.${routine.builtin ? ' You can add it back later.' : ''}`,
      confirm: 'Remove',
      danger: true,
    });

    if (ok) {
      await this.routines.remove(routine);
    }
  }

  /** Selecteert de nieuwe worktrees van een gestarte taak of routine en begint Claude Code erin, in het terminalpaneel. */
  private async openStarted(started: StartedTask): Promise<void> {

    await this.store.load(true);

    const created = started.paths.map((path) => this.store.worktrees().find((worktree) => worktree.path === path)).filter((worktree) => worktree !== undefined);

    if (started.paths.length === 1) {
      this.store.select(started.paths[0]);
    } else {
      this.store.selectGroup(started.name);
    }

    for (const terminal of await this.store.startAgents(created, started.task, true)) {
      this.terminals.add(terminal);
    }
  }

  /** "pull request" of "merge request", zoals de forge het noemt. */
  readonly requestName = this.forge.name;

  /**
   * Pusht de branch van de worktree en maakt er een pull of merge request van, met het merge-dossier
   * als beschrijving om aan te passen. Daarna opent de pagina op de forge.
   */
  async createPullRequest(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;
    const support = this.forge.support();

    if (root === undefined || support === null) {
      return;
    }

    let text = requestText('', worktree.branch);

    try {
      text = requestText((await this.backend.mergeDossier(root, worktree.path)).message, worktree.branch);
    } catch {
      // Zonder dossier is de titel de branch en de beschrijving leeg: de gebruiker vult ze in.
    }

    try {
      text.body = withTemplate(await this.backend.pullRequestTemplate(root, this.store.base()), text.body);
    } catch {
      // Een sjabloon dat niet te lezen is, is geen reden om de request te weigeren.
    }

    const choice = await askPullRequest(this.dialog, {
      name: support.name,
      host: support.host,
      branch: worktree.branch,
      base: this.store.base(),
      title: text.title,
      body: text.body,
    });

    if (choice === null) {
      return;
    }

    const result = await this.forge.createRequest({
      branch: worktree.branch,
      base: choice.base,
      title: choice.title,
      body: choice.body,
      draft: choice.draft,
      labels: choice.labels,
      reviewers: choice.reviewers,
    });

    if (result === null) {
      return;
    }

    const verb = result.existing ? 'Opened the existing' : 'Created';

    this.toasts.success([`${verb} ${result.name} #${result.number} for ${worktree.branch}.`, ...result.warnings].join(' '));
    await this.backend.openUrl(result.url).catch(() => undefined);
  }

  /**
   * Open stacked pull requests: een request per branch van de keten, elk met de ouder-branch als basis, en na het landen van
   * een ouder de basis van het volgende omzetten naar de basis. Toont eerst het plan en wat er waar gebeurt; de dialoog
   * voert het uit en laat de voortgang en de uitkomst zien.
   */
  async openStack(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const plan = await this.toasts.attempt(() => this.backend.stackPlan(root, worktree.path));

    if (plan === null) {
      return;
    }

    const outcome = await openStack(this.dialog, { plan, run: () => this.backend.applyStack(root, worktree.path, plan.key) });

    if (outcome === null) {
      return;
    }

    if (outcome.failed) {
      this.toasts.error(outcome.message);
    } else {
      this.toasts.success(`Opened the stack of ${worktree.branch} on ${outcome.where}.`);
    }
  }

  /** Zet de worktree achteraan in de merge-wachtrij. */
  async queueMerge(worktree: WorktreeInfo): Promise<boolean> {

    // De eerste keer dat de wachtrij echt gaat testen, is het moment voor het aanbod (A2).
    await this.offerWsl();

    return this.queue.enqueue(worktree);
  }

  /**
   * Biedt één keer aan de tests van deze repository in WSL te draaien, want daar duurt de suite
   * ruim twee minuten tegen veel langer in cmd.exe. Alleen op Windows, met een testcommando, als WSL
   * bruikbaar is en de gebruiker er nog niet over besliste: Ja zet Run in WSL aan, Nee wordt onthouden.
   * Er gebeurt nooit iets zonder klik.
   */
  private async offerWsl(): Promise<void> {

    const environment = this.queue.testEnvironment();

    if (!this.queue.wslSupported() || this.queue.testCommand() === '' || environment.wsl || environment.declined) {
      return;
    }

    const wsl = await this.queue.wslDistributions();

    if (wsl.error !== '' || wsl.distributions.length === 0) {
      return;
    }

    const accepted = await confirm(this.dialog, {
      title: 'Run tests in WSL (faster)?',
      message: 'The test command of the merge queue runs in cmd.exe now. In WSL it runs on Linux, which is much faster for most test suites: '
        + 'in a login shell of your default distribution, in a checkout with LF line endings and without your git config.\n\n'
        + 'Cancel keeps cmd.exe and this question will not come back. You can still switch it on under Test command.',
      confirm: 'Run in WSL',
    });

    await this.queue.setTestEnvironment(accepted ? { wsl: true, distro: '', declined: false } : { wsl: false, distro: '', declined: true });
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
      lines.push("Claude's review is still running. Wait for it if you want its findings first.");
    }

    const findings = (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info');

    if (findings.length > 0) {
      lines.push(`Claude found ${plural(findings.length, 'thing')} to look at. Check them below before you merge.`);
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
   * Vraagt het testcommando van de merge-wachtrij voor deze repository. Is er nog geen, dan staat
   * er een voorstel uit de projectbestanden in het veld; opslaan blijft aan de gebruiker. Op
   * Windows kan het ook in WSL draaien, met een keuze voor de distributie; elders is die keuze er niet.
   */
  async editTestCommand(): Promise<void> {

    const current = this.queue.testCommand();
    const environment = this.queue.testEnvironment();
    const wsl = this.queue.wslSupported() ? await this.queue.wslDistributions() : null;
    const suggestion = current === '' ? await this.queue.suggestTestCommand() : null;
    const suggested = suggestion?.command ? `Suggested from ${listText(suggestion.from)}: check it before you save. ` : '';
    let wslHint = '';

    if (wsl !== null) {
      wslHint = 'With Run in WSL it runs on Linux instead of in cmd.exe: in a login shell (sh -l) of the distribution, '
        + 'in a checkout with LF line endings and without your git config. '
        + (wsl.error === '' ? '' : `WSL is not available now: ${wsl.error}. `);
    }

    const result = await prompt(this.dialog, {
      title: 'Test command for the merge queue',
      label: 'Command',
      value: current || suggestion?.command,
      confirm: 'Save',
      command: true,
      optional: true,
      hint: suggested
        + 'Runs in a fresh checkout of every trial merge, like CI, with CI=true: install dependencies first, for example "npm ci && npm test". '
        + wslHint
        + 'It is stored in the app, not in the repository. Leave it empty for no tests.',
      checkbox: wsl === null ? undefined : { label: 'Run in WSL', value: environment.wsl },
      select: wsl === null ? undefined : {
        label: 'WSL distribution',
        options: distroChoices(wsl.distributions, environment.distro),
        value: environment.distro,
        whenChecked: true,
      },
    });

    if (result === null) {
      return;
    }

    // Eerst waar het draait, dan het commando. Beide laten opnieuw beginnen wat klaarstond; een proef
    // die tussendoor startte, telt niet (zie generation in merge_queue.go).
    const chosen = { wsl: wsl !== null && result.checked, distro: wsl !== null && result.checked ? result.selected : '', declined: environment.declined && !(wsl !== null && result.checked) };

    if (chosen.wsl !== environment.wsl || chosen.distro !== environment.distro) {
      if (!(await this.queue.setTestEnvironment(chosen))) {
        return;
      }
    }

    if ((await this.queue.setTestCommand(result.value)) && wsl !== null && !result.checked && result.value.trim() !== '') {
      await this.offerWsl();
    }
  }

  /**
   * Vraagt het controlecommando van de semantische controle (81): wat de app op de achtergrond draait
   * op een proef-merge van twee agent-branches. Alleen bouwen of type-check, geen tests. Leeg zet de
   * controle uit.
   */
  async editBuildCommand(): Promise<void> {

    const current = this.semantic.command();
    const suggestion = current === '' ? await this.semantic.suggestCommand() : '';
    const suggested = suggestion === '' ? '' : 'Suggested from the project files: check it before you save. ';

    const result = await prompt(this.dialog, {
      title: 'Build check for pairs of agents',
      label: 'Command',
      value: current || suggestion,
      confirm: 'Save',
      command: true,
      optional: true,
      checkbox: { label: 'Also run the tests of the merge queue after it (slower)', value: this.semantic.withTests() },
      hint: suggested + 'Runs in the background in a fresh checkout of a trial merge of two open agent branches that merge cleanly, '
        + 'after a commit on one of them, to warn when they cannot build together. Use something fast that only builds or '
        + 'type-checks, for example "go build ./..." or "npx tsc --noEmit". Tests are off by default: they make every pair slow, '
        + 'and the box below adds the test command of the merge queue after it. Install dependencies first if it needs them. '
        + 'It is stored in the app, not in the repository. Leave it empty to switch the check off.',
    });

    if (result !== null) {
      await this.semantic.setCommand(result.value, result.checked);
    }
  }

  /**
   * Send to both agents bij een waarschuwing van de semantische controle: beide krijgen de opdracht
   * de botsing te herstellen, in hun terminal in de app als ze daar draaien. Wat niet verstuurd is,
   * gaat naar het klembord (van de laatste die er niet mee kon).
   */
  async sendSemantic(warning: SemanticWarning): Promise<void> {

    const deliveries = await this.semantic.sendBoth(warning);

    if (deliveries === null) {
      return;
    }

    const unsent = deliveries.filter((delivery) => !delivery.sent);

    if (unsent.length === 0) {
      this.toasts.success(`Sent the build failure to Claude Code in ${warning.first.name} and ${warning.second.name}.`);

      return;
    }

    const prompts = unsent.map((delivery) => delivery.prompt);

    this.copyText.copy(
      prompts.at(-1) ?? '',
      'the request',
      unsent.length === deliveries.length
        ? `Copied the request for ${warning.second.name}: paste it into its Claude Code session. An agent in a terminal of the app gets it directly.`
        : 'One agent did not take the request in its terminal; it is on the clipboard: paste it into its Claude Code session.',
    );
  }

  /**
   * Zet in of uit dat een klaar item na een Land niet opnieuw getest wordt, als zijn merge schoon op de nieuwe basis past en
   * zijn bestanden niet overlappen met die van het gelande item. Aanzetten vraagt eerst een bevestiging: het breekt de
   * belofte dat wat landt precies is wat getest is.
   */
  async toggleSkipRetest(): Promise<void> {

    if (this.queue.skipRetest()) {
      await this.queue.setSkipRetest(false);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Skip the retest after a merge?',
      message: 'After a branch lands, the queue normally tests every ready branch again on the new base, so what lands is exactly what was tested. '
        + 'With this on, a ready branch stays ready, marked "not retested", when it merges cleanly on the new base and shares no files with the branch that landed. '
        + 'That is faster, but a clash between the two can slip through: one branch renames something the other calls.',
      confirm: 'Skip the retest',
      danger: true,
    });

    if (ok) {
      await this.queue.setSkipRetest(true);
    }
  }

  /**
   * Zet in of uit dat de wachtrij de volgende branch al test op de proef-merge van de vorige (de merge-trein). Aanzetten vraagt
   * eerst een bevestiging: het kost rekenkracht en geheugen, en een mislukte voorganger gooit de proef erachter weg.
   */
  async toggleSpeculative(): Promise<void> {

    if (this.queue.speculativeDepth() > 1) {
      await this.queue.setSpeculativeDepth(1);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Test the next branch ahead?',
      message: 'The queue normally tests one branch at a time. With this on, the next branch is already tested on top of the one before it, '
        + 'while that one still tests. When the first one lands, the second is ready at once, without another round. '
        + 'Two test rounds then run side by side, so they need twice the processors and memory, and when the first one fails, '
        + 'the second is tested again from scratch. A branch tested on top of another cannot land before that one has. '
        + 'The test command must be able to run twice at the same time: one that uses a single shared container, port or database would break.',
      confirm: 'Test ahead',
    });

    if (ok) {
      await this.queue.setSpeculativeDepth(2);
    }
  }

  /**
   * Zet de smell "possible secret" van de wachtrij aan of uit. Uitzetten vraagt niets: de scan van het dossier en van
   * Changes blijft, en de smell was een waarschuwing, geen blokkade.
   */
  async toggleSecretSmell(): Promise<void> {

    await this.queue.setSecretSmell(!this.queue.secretSmell());
  }

  /**
   * Zet de snelle ronde van de wachtrij aan of uit: eerst de Go-tests die bij de wijziging horen, en pas daarna het volledige
   * testcommando. Faalt de snelle ronde, dan loopt de volledige niet; slaagt hij, dan blijft de volledige ronde de laatste poort.
   */
  async toggleQuickRound(): Promise<void> {

    await this.queue.setQuickRound(!this.queue.quickRound());
  }

  /**
   * Vraagt hoe vaak de wachtrij een fout (een falende test of een conflict) vanzelf aan de agent
   * doorgeeft, voordat de gebruiker het zelf overneemt. 0 zet het uit.
   */
  async editAutoFeedback(): Promise<void> {

    const current = this.queue.autoFeedback();
    const result = await prompt(this.dialog, {
      title: 'Send errors to the agent automatically',
      label: 'Attempts per branch (0 is off)',
      value: String(current === 0 ? DEFAULT_AUTO_FEEDBACK : current),
      confirm: 'Save',
      hint: 'When the tests fail or the branch conflicts, the queue sends the agent what it found, in its terminal in this app, '
        + 'and tests again when the agent reports done. After this many attempts it stops and leaves it to you. '
        + 'Only for tests and conflicts, not for review findings or lowered checks. 0 turns it off.',
    });

    if (result === null) {
      return;
    }

    const attempts = Number(result.value.trim());

    if (!Number.isInteger(attempts) || attempts < 0 || attempts > MAX_AUTO_FEEDBACK) {
      this.toasts.error(`Enter a whole number from 0 to ${MAX_AUTO_FEEDBACK}.`);

      return;
    }

    await this.queue.setAutoFeedback(attempts);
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
   * Vraagt naam, opdracht en aantal pogingen, en maakt de agent-worktrees vanaf de basis: één, of
   * een groep pogingen van dezelfde opdracht (Best-of-N). Daarna desgewenst Claude Code erin, met
   * de opdracht als eerste prompt.
   */
  async newAgent(onTopOf: WorktreeInfo | null = null, initial?: NewAgentInitial): Promise<void> {

    // Een agent-branch begint op een commit: dat zeggen we vóór de dialoog, niet na het invullen.
    if (onTopOf === null && this.repositories.repository()?.head.unborn) {
      this.toasts.error('This repository has no commits yet. Make a first commit: every agent starts on a new branch from it.');

      return;
    }

    // Op een andere agent: de nieuwe branch begint op de zijne, en bouwt dus voort op zijn werk.
    const base = onTopOf?.branch ?? '';
    const choice = await askNewAgent(this.dialog, base || this.base(), initial);

    if (choice === null) {
      return;
    }

    // De backend controleert alles nog eens; een fout komt in actionError.
    const paths = await this.store.createAgents(choice.name, choice.task, choice.attempts, base, choice.label);

    if (paths === null || choice.start === 'none') {
      return;
    }

    const created = paths
      .map((path) => this.store.worktrees().find((worktree) => worktree.path === path))
      .filter((worktree) => worktree !== undefined);
    const started = await this.store.startAgents(created, choice.task, choice.start === 'app');

    for (const terminal of started) {
      this.terminals.add(terminal);
    }
  }

  /**
   * Vraagt om een issue (nummer of adres) en zet de titel en de beschrijving als opdracht in de dialoog van een nieuwe
   * agent, die `issue-<nummer>` heet. De tekst staat er om gelezen en aangepast te worden: hij komt van een derde. Werkt met
   * de forge van de remote (GitHub, GitLab, Forgejo of Codeberg), of met een sleutel als PROJ-45 de tracker met een API-koppeling.
   */
  async newAgentFromIssue(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'New agent from issue',
      label: 'Issue number or address',
      confirm: 'Continue',
      hint: 'The title and description of the issue become the task, which you can change before the agent starts.',
    });

    if (answer === null) {
      return;
    }

    const key = parseIssueKey(answer.value);

    // Een sleutel als PROJ-45 telt alleen bij een tracker met een API-koppeling; anders is het gewoon het eind van een adres.
    if (key !== null && this.issues.readsTracker(key)) {
      const found = await this.issues.trackerDetails(key);

      if (found === null) {
        this.toasts.error(`Issue ${key} could not be read: it does not exist, or the tracker refused the key. Check the key under Issue trackers.`);

        return;
      }

      await this.newAgent(null, issueInitial(found));

      return;
    }

    const number = parseIssueNumber(answer.value);

    if (number === null) {
      this.toasts.error('That is not an issue number. Type 12, #12, PROJ-45 or the address of the issue.');

      return;
    }

    const details = await this.issues.details(number);

    if (details === null) {
      this.toasts.error(`Issue #${number} could not be read: it does not exist, or the forge of this repository cannot be read by the app.`);

      return;
    }

    await this.newAgent(null, issueInitial(details));
  }

  /**
   * Hand over… (ROADMAP 83): toont de overdrachtsnotitie, en start desgewenst een nieuwe agent met die
   * notitie als eerste opdracht, langs dezelfde route als New agent en de taakrij: eerst de worktree
   * (CreateAgents), dan Claude Code in het terminalpaneel.
   */
  async handOver(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const choice = await askHandover(this.dialog, { root, path: worktree.path, name: worktree.name, locked: worktree.locked });

    if (choice === null) {
      return;
    }

    // Eerst een snapshot van wat nog niet gecommit is: gaat de nieuwe agent er iets mee doen dat de
    // gebruiker niet wil, dan kan het terug. Mislukt de snapshot, dan blijft het een overdracht: het
    // werk zelf is niet verloren.
    await this.backend.handoverSnapshot(root, worktree.path).catch(() => false);

    let targets: WorktreeInfo[] = [worktree];

    if (choice.target === 'new') {
      // Op de branch van de oude agent: de nieuwe bouwt voort op wat die committe.
      const paths = await this.store.createAgents(choice.name, choice.note, 1, worktree.branch);

      if (paths === null) {
        return;
      }

      targets = paths
        .map((path) => this.store.worktrees().find((found) => found.path === path))
        .filter((found) => found !== undefined);
    }

    for (const terminal of await this.store.startAgents(targets, choice.note, true)) {
      this.terminals.add(terminal);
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
