import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { IssueStore } from '../../core/state/issue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { askFirstTask } from './ask-first';
import { askNewAgent, NewAgentChoice, NewAgentInitial } from './new-agent-dialog';
import { issueInitial, parseIssueKey, parseIssueNumber } from './issue-task';
import { askHandover } from './handover-dialog';
import { Backend, WorktreeInfo } from '../../core/wails/backend';
import { prompt } from '../../shared/ui/prompt-dialog';
import { WorktreeActions } from './worktree-actions';

/**
 * Een agent beginnen: een nieuwe, een vanaf een issue, of een die het werk van een andere overneemt.
 */
@Injectable({ providedIn: 'root' })
export class AgentLaunchActions {

  private readonly dialog = inject(Dialog);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly issues = inject(IssueStore);
  private readonly backend = inject(Backend);
  private readonly worktreeActions = inject(WorktreeActions);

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
    await this.newAgentOn(onTopOf?.branch ?? '', initial);
  }

  /** Als `newAgent`, met een nieuwe branch die op de lokale branch `base` begint (leeg: de basis). */
  async newAgentOn(base: string, initial?: NewAgentInitial): Promise<void> {

    const choice = await askNewAgent(this.dialog, base || this.worktreeActions.base(), initial);

    if (choice === null) {
      return;
    }

    await this.start(choice, base);
  }

  /**
   * Maakt de agents van een keuze (uit New agent, of uit het vak op Dossiers) vanaf `base` (leeg: de basis), en start Claude Code
   * erin als de keuze dat vraagt. Geeft of de worktrees er zijn; een fout staat dan in een toast of in actionError.
   */
  async start(choice: NewAgentChoice, base = ''): Promise<boolean> {

    if (base === '' && this.repositories.repository()?.head.unborn) {
      this.toasts.error('This repository has no commits yet. Make a first commit: every agent starts on a new branch from it.');

      return false;
    }

    // De backend controleert alles nog eens; een fout komt in actionError.
    const paths = await this.store.createAgents(choice.name, choice.task, choice.attempts, base, choice.label);

    if (paths === null) {
      return false;
    }

    if (choice.start === 'none') {
      return true;
    }

    const created = paths
      .map((path) => this.store.worktrees().find((worktree) => worktree.path === path))
      .filter((worktree) => worktree !== undefined);
    // createAgents bewaarde de opdracht zoals de gebruiker hem schreef; de vraag om eerst te vragen gaat alleen naar Claude Code.
    const started = await this.store.startAgents(created, askFirstTask(choice.task, choice.askFirst), choice.start === 'app');

    for (const terminal of started) {
      this.terminals.add(terminal);
    }

    return true;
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
}
