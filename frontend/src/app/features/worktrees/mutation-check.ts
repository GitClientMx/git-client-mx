import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, MutationRun } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { CheckTone, DossierCheck } from './dossier-check';
import { mutationLabel, mutationNotes, mutationSummary, outcomeText } from './mutation-check-text';

/** Hoe vaak de stand van een lopende check wordt opgehaald. */
const POLL_MS = 1000;

/**
 * De sectie "Check the tests" van het merge-dossier (nice 69): draait de Go-tests opnieuw met een
 * omgedraaide vergelijkingsoperator op de regels die de branch veranderde. Het is een hulp op
 * verzoek, geen poort: een overlevende mutatie bewijst niet altijd een slechte test.
 */
@Component({
  selector: 'app-mutation-check',
  imports: [DossierCheck],
  templateUrl: './mutation-check.html',
  styleUrl: './mutation-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MutationCheckSection {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);

  protected readonly state = signal<MutationRun | null>(null);
  protected readonly limit = signal(10);
  protected readonly problem = signal<string | null>(null);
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
      return 'not run · flips comparisons and sees if a test notices · Go only';
    }

    return run.running ? `trying ${run.results.length + 1} of ${run.planned}…` : mutationSummary(run);
  });

  private timer: ReturnType<typeof setInterval> | null = null;
  private destroyed = false;

  constructor() {

    inject(DestroyRef).onDestroy(() => {
      this.destroyed = true;
      this.stopPolling();
    });
    queueMicrotask(() => void this.refresh());
  }

  /** Is dit de stand van deze branch? Een run van een andere branch hoort niet in dit dossier. */
  protected own(run: MutationRun | null): run is MutationRun {

    return run !== null && run.worktree === this.path();
  }

  protected setLimit(event: Event): void {

    const value = Number((event.target as HTMLInputElement).value);

    this.limit.set(Number.isFinite(value) ? Math.min(50, Math.max(1, Math.round(value))) : 10);
  }

  protected async start(): Promise<void> {

    this.problem.set(null);

    try {
      await this.backend.startMutationCheck(this.root(), this.path(), this.limit());
      await this.refresh();
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    }
  }

  protected async cancel(): Promise<void> {

    try {
      await this.backend.cancelMutationCheck(this.root());
      await this.refresh();
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    }
  }

  private async refresh(): Promise<void> {

    try {
      const run = await this.backend.mutationStatus(this.root());

      // Een antwoord dat na het opruimen binnenkomt, mag de poll niet opnieuw starten.
      if (this.destroyed) {
        return;
      }

      this.state.set(run);

      if (run?.running) {
        this.startPolling();
      } else {
        this.stopPolling();
      }
    } catch (error) {
      this.stopPolling();
      this.problem.set(describeError(toAppError(error)));
    }
  }

  private startPolling(): void {

    if (!this.destroyed) {
      this.timer ??= setInterval(() => void this.refresh(), POLL_MS);
    }
  }

  private stopPolling(): void {

    if (this.timer !== null) {
      clearInterval(this.timer);
      this.timer = null;
    }
  }
}
