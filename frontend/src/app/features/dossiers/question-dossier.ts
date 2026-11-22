import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, MergeDossier } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { Icon } from '../../shared/ui/icon';
import { timeAgo } from '../worktrees/worktree-text';
import { askedText } from './review-evidence';
import { agentQuestion, agentTerminal, chosenAnswer, questionEvidence, questionSteps } from './question-evidence';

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
  protected readonly notice = signal<string | null>(null);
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
    this.notice.set(null);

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

      this.notice.set(
        this.clipboard.copy(delivery.prompt)
          ? `Copied your answer: paste it into the Claude Code session of ${agent.name}.`
          : `Could not copy your answer to the clipboard.`,
      );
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
