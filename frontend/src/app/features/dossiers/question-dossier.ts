import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, MergeDossier } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { timeAgo } from '../worktrees/worktree-text';
import { askedText } from './review-evidence';
import { agentQuestion, agentTerminal, chosenAnswer, questionEvidence, questionSteps } from './question-evidence';
import { planSteps } from './question-plan';

/**
 * Het question-dossier (docs/ONTWERP-DOSSIERS.md, Question): een agent die op de gebruiker wacht
 * (report_status met waiting, eventueel met options) of vastzit. Links wat er gevraagd werd en wat
 * de agent al deed; in het midden de vraag, met de voorgestelde antwoorden als keuzes en altijd een
 * eigen antwoord; rechts waar het antwoord heen gaat en wat er verder speelt; onderaan Send answer.
 *
 * Het antwoord gaat zoals Send to agent bij de wachtrij (WorktreeService.Answer): in de terminal van
 * de app waarin de agent draait, en anders naar het klembord.
 */
@Component({
  selector: 'app-question-dossier',
  imports: [DossierLayout, EvidenceCard, Icon, RouterLink],
  templateUrl: './question-dossier.html',
  styleUrl: './question-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class QuestionDossier {

  private readonly worktrees = inject(WorktreeStore);
  private readonly terminals = inject(TerminalStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);

  /** Het pad van de worktree van de agent, uit `?worktree=`. */
  readonly worktree = input<string | null>(null);

  protected readonly agent = computed(() => this.worktrees.worktrees().find((item) => item.path === this.worktree()) ?? null);
  protected readonly loaded = this.worktrees.loaded;
  protected readonly question = computed(() => agentQuestion(this.agent()));
  protected readonly steps = questionSteps();
  protected readonly evidence = computed(() => {
    const agent = this.agent();

    return agent === null ? [] : questionEvidence({ worktree: agent, terminals: this.terminals.terminals() });
  });
  protected readonly inApp = computed(() => {
    const agent = this.agent();

    return agent !== null && agentTerminal({ worktree: agent, terminals: this.terminals.terminals() }) !== null;
  });
  /** Het plan van de agent als volgorde, met de stap waar hij nu is; leeg als hij er geen meldde. */
  protected readonly plan = computed(() => planSteps(this.agent()?.status));
  protected readonly dossier = signal<MergeDossier | null>(null);
  protected readonly asked = computed(() => askedText(this.dossier()));
  protected readonly commits = computed(() => this.dossier()?.commits ?? []);
  protected readonly subtitle = computed(() => {
    const agent = this.agent();
    const question = this.question();

    if (agent === null || question === null) {
      return '';
    }

    return `${agent.branch} · ${question.blocked ? 'stuck' : 'paused'} ${timeAgo(question.at, this.worktrees.loadedAt())}`;
  });

  /** De gekozen optie; -1 is "Something else", met de eigen tekst. */
  protected readonly choice = signal(0);
  protected readonly own = signal('');
  protected readonly sending = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly answer = computed(() => chosenAnswer(this.question()?.options ?? [], this.choice(), this.own()));
  protected readonly canSend = computed(() => this.answer() !== '' && !this.sending());

  constructor() {

    inject(DestroyRef).onDestroy(this.worktrees.watch());

    // Zonder voorgestelde antwoorden is er alleen het eigen antwoord.
    effect(() => {
      const options = this.question()?.options.length ?? 0;

      untracked(() => {
        if (options === 0) {
          this.choice.set(-1);
        }
      });
    });

    // Het dossier van de agent, voor de vraag van de gebruiker en de commits tot nu toe.
    effect(() => {
      const path = this.agent()?.path ?? null;

      untracked(() => void this.loadDossier(path));
    });
  }

  /**
   * Stop the agent…: stopt na een bevestiging Claude Code in de terminal van de app. Wat de agent niet gecommit heeft, blijft in de
   * worktree staan; de bevestiging zegt dat. Een agent die buiten de app draait, kan de app niet stoppen: daar is de knop uit.
   */
  protected async stop(): Promise<void> {

    const agent = this.agent();
    const terminal = agent === null ? null : agentTerminal({ worktree: agent, terminals: this.terminals.terminals() });

    if (agent === null || terminal === null) {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: `Stop ${agent.name}?`,
      message: `Claude Code in ${agent.name} stops, with everything it started. Work it has not committed stays in its worktree; nothing is deleted. ` +
        'You can start an agent there again later.',
      confirm: 'Stop the agent',
      danger: true,
    });

    if (!ok) {
      return;
    }

    await this.terminals.close(terminal.id);
    await this.worktrees.load(true);
    this.toasts.success(`Stopped Claude Code in ${agent.name}. Its uncommitted work is still in the worktree.`);
  }

  protected pick(index: number): void {

    this.choice.set(index);
  }

  protected write(event: Event): void {

    this.own.set((event.target as HTMLTextAreaElement).value);
    this.choice.set(-1);
  }

  /** Send answer: naar de terminal van de agent, of naar het klembord. */
  protected async send(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const agent = this.agent();

    if (root === undefined || agent === null || !this.canSend()) {
      return;
    }

    this.sending.set(true);
    this.error.set(null);

    try {
      const delivery = await this.backend.answerAgent(root, agent.path, this.answer());

      if (delivery.sent) {
        if (delivery.terminal !== '') {
          this.terminals.select(delivery.terminal);
        }

        await this.worktrees.load(true);
        await this.router.navigateByUrl('/dossiers');

        return;
      }

      if (this.clipboard.copy(delivery.prompt)) {
        this.toasts.success(`Copied your answer: paste it into the Claude Code session of ${agent.name}.`);
      } else {
        this.toasts.error('Could not copy your answer to the clipboard.');
      }
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    } finally {
      this.sending.set(false);
    }
  }

  private async loadDossier(path: string | null): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || path === null) {
      this.dossier.set(null);

      return;
    }

    try {
      this.dossier.set(await this.backend.mergeDossier(root, path));
    } catch {
      // Zonder dossier ontbreken alleen de vraag van de gebruiker en de commits; de vraag van de agent staat er.
      this.dossier.set(null);
    }
  }
}
