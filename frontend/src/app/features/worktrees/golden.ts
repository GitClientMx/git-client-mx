import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { GoldenStore } from '../../core/state/golden-store';
import { GoldenRun, GoldenTaskInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { goldenSentence, MAX_TASKS, MIN_OVERLAP, replayLine, resultDetail, resultVerdict, runScore, trendText } from './golden-text';

/** Zoveel kandidaten toont de lijst; de rest op verzoek. */
const SHOWN_CANDIDATES = 5;

/**
 * De herhaalset als bord in Worktrees: afgeronde taken die goed afliepen, die de app na een wijziging aan CLAUDE.md, het model of de
 * MCP-tools opnieuw door wegwerp-agents laat doen. Bovenaan één zin en de knop die de set draait; daaronder de taken, de afgeronde
 * opdrachten die er nog bij kunnen, en de uitslagen met hoe elke taak het deed en waarom hij faalde. De app oordeelt zelf (tests, smells
 * en bestanden) en laat Claude een geslaagde herhaling naast de oude diff leggen; er landt nooit iets.
 */
@Component({
  selector: 'app-golden',
  imports: [ChangedText, DatePipe, Icon, InputText],
  templateUrl: './golden.html',
  styleUrl: './golden.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Golden {

  protected readonly golden = inject(GoldenStore);
  private readonly dialog = inject(Dialog);

  protected readonly plural = plural;
  protected readonly score = runScore;
  protected readonly trend = trendText;
  protected readonly verdict = resultVerdict;
  protected readonly detail = resultDetail;
  protected readonly replay = replayLine;
  protected readonly maxTasks = MAX_TASKS;
  protected readonly minOverlap = MIN_OVERLAP;

  /** Waarom de gebruiker de set draait; gaat mee in de uitslag. */
  protected readonly cause = signal('');
  protected readonly allCandidates = signal(false);
  /** De run waarvan de taken openstaan. */
  protected readonly open = signal<string | null>(null);

  protected readonly sentence = computed(() => goldenSentence(this.golden.tasks().length, this.golden.candidates().length, this.golden.runs()));
  protected readonly candidates = computed(() => (this.allCandidates() ? this.golden.candidates() : this.golden.candidates().slice(0, SHOWN_CANDIDATES)));
  protected readonly hiddenCandidates = computed(() => this.golden.candidates().length - this.candidates().length);
  protected readonly full = computed(() => this.golden.tasks().length >= MAX_TASKS);

  /** De uitslag van de vorige run, voor de trend van een run. */
  protected previous(run: GoldenRun): GoldenRun | undefined {

    const runs = this.golden.runs();

    return runs[runs.indexOf(run) + 1];
  }

  /** Of de taken van deze run openstaan: de nieuwste staat open tot de gebruiker er een andere kiest. */
  protected isOpen(run: GoldenRun): boolean {

    const open = this.open();

    return open === null ? this.golden.runs()[0]?.id === run.id : open === run.id;
  }

  protected toggle(run: GoldenRun): void {

    this.open.set(this.isOpen(run) ? '' : run.id);
  }

  /** Vraagt eerst wat er gebeurt: er starten evenveel agents tegelijk als er taken zijn. */
  protected async start(): Promise<void> {

    const count = this.golden.tasks().length;
    const ok = await confirm(this.dialog, {
      title: `Run the set: ${plural(count, 'task')}?`,
      message: `This starts ${plural(count, 'Claude Code agent')} at once, in the terminal panel. Each works on a throw-away branch from the commit its task `
        + 'started from, with the CLAUDE.md, model and tools you have now. Nothing is merged. When they are done, the app runs the tests one repeat at a time, '
        + 'and not while the merge queue is testing; then it saves the score and removes the branches.',
      confirm: 'Run the set',
    });

    if (ok && await this.golden.start(this.cause().trim())) {
      this.cause.set('');
    }
  }

  protected async take(task: GoldenTaskInfo): Promise<void> {

    await this.golden.unmark(task);
  }

  /** Slaat de drempel op zodra het veld verlaten is; een waarde buiten 1 tot 100 doet niets. */
  protected async changeBar(value: string): Promise<void> {

    const bar = Number.parseInt(value, 10);

    if (Number.isInteger(bar) && bar >= 1 && bar <= 100 && bar !== this.golden.bar()) {
      await this.golden.setBar(bar);
    }
  }
}
