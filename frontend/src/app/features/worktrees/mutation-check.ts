import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { Latest } from '../../core/state/latest';
import { Backend, BackendEvent, MutationRun } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { CheckTone, DossierCheck } from './dossier-check';
import { mutationLabel, mutationNotes, mutationSummary, outcomeText } from './mutation-check-text';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { ChangedText } from '../../shared/ui/field-events';

/**
 * De sectie "Check the tests" van het merge-dossier (nice 69): draait de tests opnieuw met een
 * omgedraaide operator op de regels die de branch veranderde (Go per pakket, andere talen met het testcommando van de
 * wachtrij), of bij een testvangnet (119) op de app-regels die de tests uitvoeren. Het is een hulp op
 * verzoek, geen poort: een overlevende mutatie bewijst niet altijd een slechte test.
 */
@Component({
  selector: 'app-mutation-check',
  imports: [DossierCheck, ChangedText],
  templateUrl: './mutation-check.html',
  styleUrl: './mutation-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MutationCheckSection {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);
  private readonly agents = inject(AgentModelStore);
  private readonly agentDelivery = inject(AgentDelivery);

  protected readonly state = signal<MutationRun | null>(null);
  protected readonly limit = signal(10);
  protected readonly problem = signal<string | null>(null);
  protected readonly sending = signal(false);
  protected readonly summary = mutationSummary;
  protected readonly label = mutationLabel;
  protected readonly outcome = outcomeText;
  protected readonly notes = mutationNotes;

  /** Nog niet gedraaid, bezig, of de uitslag: een overlevende mutatie is een hint om naar te kijken, geen fout. */
  protected readonly tone = computed<CheckTone>(() => {
    const run = this.state();

    if (!this.own(run)) {
      return 'todo';
    }

    if (run.running) {
      return 'busy';
    }

    if (run.survived > 0) {
      return 'warn';
    }

    return run.killed > 0 ? 'ok' : 'todo';
  });

  protected readonly result = computed(() => {
    const run = this.state();

    if (!this.own(run)) {
      return 'not run · flips comparisons and sees if a test notices';
    }

    return run.running ? `trying ${run.results.length + 1} of ${run.planned}…` : mutationSummary(run);
  });

  private readonly request = new Latest();

  constructor() {

    // De backend meldt met `mutation-check:changed` dat de stand veranderde.
    const stop = this.backend.on(BackendEvent.MutationCheckChanged, (root) => {
      if (root === this.root()) {
        void this.refresh();
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stop();
      this.request.invalidate();
    });
    queueMicrotask(() => void this.refresh());
  }

  /** Is dit de stand van deze branch? Een run van een andere branch hoort niet in dit dossier. */
  protected own(run: MutationRun | null): run is MutationRun {

    return run !== null && run.worktree === this.path();
  }

  protected setLimit(raw: string): void {

    const value = Number(raw);

    this.limit.set(Number.isFinite(value) ? Math.min(50, Math.max(1, Math.round(value))) : 10);
  }

  protected async start(): Promise<void> {

    this.problem.set(null);

    try {
      await this.backend.startMutationCheck(this.root(), this.path(), this.limit());
      await this.refresh();
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }

  protected async cancel(): Promise<void> {

    try {
      await this.backend.cancelMutationCheck(this.root());
      await this.refresh();
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }

  /** Geeft de agent de overlevende mutaties, om zijn tests sterker te maken (120). */
  protected async send(): Promise<void> {

    this.sending.set(true);
    this.problem.set(null);

    try {
      const delivery = await this.backend.sendMutations(this.root(), this.path());
      const name = this.agents.nameAt(this.path());

      this.agentDelivery.deliver(delivery, {
        sent: `Asked ${name} to make the tests catch these mutations.`,
        what: 'the task',
        copied: `Copied the task: paste it into the ${name} session of this branch.`,
      });
    } catch (error) {
      this.problem.set(describeCaught(error));
    } finally {
      this.sending.set(false);
    }
  }

  private async refresh(): Promise<void> {

    const isCurrent = this.request.next();

    try {
      const run = await this.backend.mutationStatus(this.root());

      // Een ouder antwoord, of een dat na het opruimen binnenkomt, telt niet.
      if (isCurrent()) {
        this.state.set(run);
      }
    } catch (error) {
      if (isCurrent()) {
        this.problem.set(describeCaught(error));
      }
    }
  }
}
