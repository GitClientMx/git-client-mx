import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { Backend, QueueCoverage, QueueItem } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { prompt } from '../../shared/ui/prompt-dialog';
import { CheckTone, DossierCheck } from './dossier-check';

/** "3-5, 9": oplopende regelnummers kort. */
export function lineRanges(lines: readonly number[]): string {

  const ranges: [number, number][] = [];

  for (const line of lines) {
    const last = ranges.at(-1);

    if (last !== undefined && line === last[1] + 1) {
      last[1] = line;
    } else {
      ranges.push([line, line]);
    }
  }

  return ranges.map(([from, to]) => (from === to ? `${from}` : `${from}-${to}`)).join(', ');
}

/** Wat de regel van de controle zegt, met zijn toon. `reports` zijn de ingestelde paden. */
export function coverageState(
  reports: readonly string[],
  item: QueueItem | null,
): { tone: CheckTone; result: string; coverage: QueueCoverage | null } {

  const coverage = item?.coverage ?? null;
  const none = (tone: CheckTone, why: string): { tone: CheckTone; result: string; coverage: null } => ({ tone, result: why, coverage: null });

  if (coverage !== null && coverage.commit !== item?.merge) {
    return none('todo', 'no coverage report for this trial merge: the last one was for an earlier one');
  }

  if (coverage === null) {
    if (reports.length === 0) {
      return none('todo', 'not set up · which changed lines no test runs');
    }

    return none('todo', 'no coverage report · the test run of the merge queue makes it');
  }

  if (coverage.reports.length === 0) {
    return none('warn', 'no coverage report');
  }

  // Een testvangnet verandert alleen tests: daar gaat het over alle app-code.
  const lines = coverage.whole ? 'app code line' : 'changed line';

  if (coverage.uncovered > 0) {
    return { tone: 'warn', result: `no test runs ${coverage.uncovered} of ${plural(coverage.measured, lines)}`, coverage };
  }

  if (coverage.measured === 0) {
    return { tone: 'todo', result: `no ${lines} is in the coverage report`, coverage };
  }

  return { tone: 'ok', result: `tests run all ${plural(coverage.measured, `measured ${lines}`)}`, coverage };
}

/**
 * De controle "Coverage of the diff" van het merge-dossier (103): welke nieuwe of gewijzigde regels van de branch geen test
 * uitvoerde, uit de rapporten die het testcommando van de wachtrij op de proef-merge schreef. Een hint, geen poort.
 */
@Component({
  selector: 'app-coverage-check',
  imports: [DossierCheck],
  templateUrl: './coverage-check.html',
  styleUrl: './coverage-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CoverageCheckSection {

  readonly root = input.required<string>();
  readonly path = input.required<string>();
  readonly item = input<QueueItem | null>(null);

  private readonly backend = inject(Backend);
  private readonly agents = inject(AgentModelStore);
  private readonly dialog = inject(Dialog);
  private readonly agentDelivery = inject(AgentDelivery);

  protected readonly reports = signal<string[]>([]);
  protected readonly problem = signal<string | null>(null);
  protected readonly sending = signal(false);
  protected readonly state = computed(() => coverageState(this.reports(), this.item()));
  protected readonly lines = lineRanges;

  constructor() {

    queueMicrotask(() => void this.read());
  }

  /** Vraagt waar het testcommando zijn rapporten schrijft; leeg zet de dekking uit. */
  protected async edit(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'Coverage reports of the test command',
      label: 'Report files, separated by commas',
      value: this.reports().join(', '),
      confirm: 'Save',
      command: true,
      optional: true,
      hint: 'Paths from the root of the repository where the test command of the merge queue writes its coverage, for example '
        + '"coverage.out, frontend/coverage/lcov.info". The command has to write them itself: "go test -coverprofile=coverage.out ./..." or '
        + '"vitest run --coverage --coverage.reporter=lcov". A Go cover profile, lcov and istanbul coverage-final.json work. '
        + 'Stored in the app, not in the repository. It counts from the next test run. Leave it empty to switch it off.',
    });

    if (answer === null) {
      return;
    }

    this.problem.set(null);

    try {
      await this.backend.setCoverageReports(this.root(), answer.value.split(',').map((part) => part.trim()).filter((part) => part !== ''));
      await this.read();
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }

  /** Geeft de agent de opdracht tests voor precies deze regels te schrijven. */
  protected async send(): Promise<void> {

    this.sending.set(true);
    this.problem.set(null);

    try {
      const delivery = await this.backend.sendCoverage(this.root(), this.path());

      this.agentDelivery.deliver(delivery, {
        sent: `Asked ${this.agents.nameAt(this.path())} to write tests for these lines.`,
        what: 'the task',
        copied: `Copied the task: paste it into the ${this.agents.nameAt(this.path())} session of this branch.`,
      });
    } catch (error) {
      this.problem.set(describeCaught(error));
    } finally {
      this.sending.set(false);
    }
  }

  private async read(): Promise<void> {

    try {
      this.reports.set(await this.backend.coverageReports(this.root()));
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }
}
