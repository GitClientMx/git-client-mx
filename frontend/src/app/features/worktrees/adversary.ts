import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';

import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { AdversaryProposal, AdversaryState, Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { checkText, untouchedText, verdictLabel } from './adversary-text';
import { CheckTone, DossierCheck } from './dossier-check';

/**
 * De sectie "Try to break it" van het merge-dossier (nice 68): een tweede agent probeert in een
 * wegwerp-worktree een test te schrijven die op deze branch faalt. De app draait die test op de
 * branch en op de basis; alleen een test die op de branch faalt en op de basis slaagt telt als
 * gevonden. Er landt niets: de uitkomst is een tekst, met de toegevoegde tests ter inzage.
 */
@Component({
  selector: 'app-adversary',
  imports: [DossierCheck],
  templateUrl: './adversary.html',
  styleUrl: './adversary.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdversarySection {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);
  private readonly worktrees = inject(WorktreeStore);
  private readonly terminals = inject(TerminalStore);

  protected readonly state = signal<AdversaryState | null>(null);
  protected readonly busy = signal(false);
  /** De voorstel-branch die net gemaakt is; de stand zelf noemt hem pas bij de volgende verversing. */
  protected readonly proposal = signal<AdversaryProposal | null>(null);
  protected readonly problem = signal<string | null>(null);
  protected readonly verdict = verdictLabel;
  protected readonly checkLine = checkText;
  protected readonly untouched = untouchedText;

  /** Nog niet geprobeerd, bezig, of de uitslag: een gevonden test die faalt is een probleem. */
  protected readonly tone = computed<CheckTone>(() => {
    const current = this.state();

    if (current === null || current.phase === 'running' || current.phase === 'checking') {
      return current === null ? 'todo' : 'busy';
    }

    if (current.result === null) {
      return 'todo';
    }

    return current.result.verdict === 'found' ? 'bad' : current.result.verdict === 'nothing_found' ? 'ok' : 'warn';
  });

  protected readonly result = computed(() => {
    const current = this.state();

    switch (current?.phase) {
      case 'running':
        return 'an adversary is looking for a failing test…';
      case 'checking':
        return 'running its tests on the branch and the base…';
      default:
        return current?.result ? verdictLabel(current.result.verdict).toLowerCase() : 'a second agent looks for a failing test';
    }
  });

  constructor() {

    const stop = this.backend.onWorktreeStatus(() => void this.refresh());

    inject(DestroyRef).onDestroy(stop);
    queueMicrotask(() => void this.refresh());
  }

  /** Waar de test staat als de gebruiker er een voorstel-branch van maakte; leeg als nog niet. */
  protected proposed(current: AdversaryState): string {

    return current.proposal !== '' ? current.proposal : (this.proposal()?.branch ?? '');
  }

  /** Haalt de stand op; het paneel volgt de melding van de tegenspeler en het einde van de controle. */
  private async refresh(): Promise<void> {

    try {
      this.state.set(await this.backend.adversaryState(this.root(), this.path()));
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    }
  }

  /** Maakt de worktree en begint Claude Code erin, in het terminalpaneel. */
  protected async start(): Promise<void> {

    await this.act(async () => {
      const started = await this.backend.startAdversary(this.root(), this.path());

      await this.worktrees.load(true);

      const created = this.worktrees.worktrees().filter((worktree) => started.paths.includes(worktree.path));

      for (const terminal of await this.worktrees.startAgents(created, started.task, true)) {
        this.terminals.add(terminal);
      }
    });
  }

  /** Controleert nu wat er in de worktree van de tegenspeler staat, zonder op zijn melding te wachten. */
  protected async finish(): Promise<void> {

    await this.act(async () => {
      this.state.set(await this.backend.finishAdversary(this.root(), this.path()));
    });
  }

  /** Zet de gevonden test als commit op een nieuwe voorstel-branch. De branch van de agent verandert niet en er wordt niets gemerged. */
  protected async propose(): Promise<void> {

    await this.act(async () => {
      this.proposal.set(await this.backend.proposeAdversaryTest(this.root(), this.path()));
    });
  }

  /** Stopt de tegenspeler en ruimt op, zonder uitkomst. */
  protected async discard(): Promise<void> {

    await this.act(async () => {
      await this.backend.discardAdversary(this.root(), this.path());
    });
  }

  private async act(work: () => Promise<void>): Promise<void> {

    this.busy.set(true);
    this.problem.set(null);

    try {
      await work();
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    } finally {
      this.busy.set(false);
      await this.refresh();
    }
  }
}
