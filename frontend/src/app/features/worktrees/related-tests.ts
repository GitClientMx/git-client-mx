import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, RelatedTestRun, RelatedTests } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { CheckTone, DossierCheck } from './dossier-check';
import { reasonsText, relatedSummary } from './related-tests-text';

/**
 * De sectie "Tests that touch this diff" van het merge-dossier (nice 76): tests uit de naam en uit
 * co-change, met per test de reden, en een knop voor de snelle ronde. Het is een versnelling: de
 * volledige set van de wachtrij blijft de laatste poort, en de uitslag hier telt daar niet mee.
 */
@Component({
  selector: 'app-related-tests',
  imports: [DossierCheck],
  templateUrl: './related-tests.html',
  styleUrl: './related-tests.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RelatedTestsSection {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);

  protected readonly related = signal<RelatedTests | null>(null);
  protected readonly run = signal<RelatedTestRun | null>(null);
  protected readonly running = signal(false);
  protected readonly problem = signal<string | null>(null);
  protected readonly summary = relatedSummary;
  protected readonly reasons = reasonsText;

  /** Hoe de controle ervoor staat: nog niet gedraaid, bezig, of de uitslag van de snelle ronde. */
  protected readonly tone = computed<CheckTone>(() => {
    const run = this.run();

    if (this.running()) {
      return 'busy';
    }

    return run === null ? 'todo' : run.passed ? 'ok' : 'bad';
  });

  /** De uitkomst in een paar woorden, op de regel van de controle. */
  protected readonly result = computed(() => {
    const list = this.related();
    const run = this.run();
    const count = list === null ? '' : relatedSummary(list.tests.length + list.more, list.unrunnable);

    if (this.running()) {
      return `running ${list?.command ?? 'the tests'}…`;
    }

    if (run !== null) {
      return `${run.passed ? 'quick round passed' : run.timedOut ? 'quick round timed out' : 'quick round failed'} · ${count}`;
    }

    return count;
  });

  constructor() {

    queueMicrotask(() => void this.load());
  }

  private async load(): Promise<void> {

    try {
      this.related.set(await this.backend.relatedTests(this.root(), this.path()));
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    }
  }

  /** De snelle ronde: de Go-tests uit de lijst, in de worktree van de agent. */
  protected async runThese(): Promise<void> {

    this.running.set(true);
    this.problem.set(null);

    try {
      this.run.set(await this.backend.runRelatedTests(this.root(), this.path()));
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    } finally {
      this.running.set(false);
    }
  }
}
