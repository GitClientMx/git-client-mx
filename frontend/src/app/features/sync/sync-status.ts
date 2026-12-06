import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { Poller } from '../../core/state/poller';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { SyncStore } from '../../core/state/sync-store';
import { Backend, RunInfo, SyncOperation } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { Lookup } from '../lookup/lookup';
import { STEP_COUNT, Segment, ciSummary, elapsedText, failedText, resultText, runningText, stepOf, stepSegments } from './sync-steps';

/** Zo lang blijft de melding na een geslaagde synchronisatie staan. */
export const RESULT_DURATION = 4000;

const DONE: Segment[] = Array.from({ length: STEP_COUNT }, () => ({ tone: 'passed', fill: 1 }));
const FAILED: Segment[] = [{ tone: 'failed', fill: 1 }];

/** Wat er na afloop staat: wat het deed, en hoe lang het duurde. */
interface Finished {
  text: string;
  time: string;
}

/**
 * De voortgang naast Push (canvas D38, B): bovenaan in woorden wat er gebeurt met het percentage, eronder één streepje per
 * stap van git. Daarna kort wat het opleverde, en bij een push de CI van die commit, met één streepje per workflow. Er knippert
 * niets: alleen een streepje dat vult.
 */
@Component({
  selector: 'app-sync-status',
  imports: [Icon],
  templateUrl: './sync-status.html',
  styleUrl: './sync-status.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncStatus {

  protected readonly sync = inject(SyncStore);
  private readonly activity = inject(RepositoryActivityStore);
  private readonly lookup = inject(Lookup);
  private readonly backend = inject(Backend);

  protected readonly stepCount = STEP_COUNT;
  protected readonly done = DONE;
  protected readonly failedSegments = FAILED;

  /** Wat er gebeurde, kort na afloop; daarna weer weg. */
  protected readonly finished = signal<Finished | null>(null);
  /** Voor hoe lang een run al loopt: tikt alleen zolang er een loopt. */
  private readonly now = signal(Date.now());

  protected readonly progress = computed(() => {
    const operation = this.sync.running();

    if (operation === null) {
      return null;
    }

    const progress = this.sync.progress();
    const phase = progress?.phase ?? '';
    const percent = progress !== null && progress.percent >= 0 ? progress.percent : null;
    const step = stepOf(phase);

    return {
      text: runningText(operation, phase, this.sync.started()?.ahead ?? 0),
      step: step < 0 ? null : step + 1,
      percent,
      segments: stepSegments(step, percent),
      title: progress?.text ?? '',
    };
  });

  protected readonly failed = computed(() => failedText(this.sync.started()?.operation ?? null));

  protected readonly ci = computed(() => {
    const state = this.activity.followState();

    return state === null || state === 'none' ? null : ciSummary(this.activity.followedRuns(), this.now());
  });

  constructor() {

    const resultTimer = new Poller();
    const ticker = new Poller();

    // Een geslaagde synchronisatie kort melden, en dan weer weg.
    effect(() => {
      const result = this.sync.result();

      untracked(() => {
        resultTimer.stop();
        const start = this.sync.started();

        this.finished.set(
          result === null ? null : { text: this.finishedText(result.operation, resultText(result)), time: elapsedText(Date.now() - (start?.at ?? Date.now())) },
        );

        if (result !== null) {
          resultTimer.once(RESULT_DURATION, () => this.finished.set(null));
        }
      });
    });

    // De klok van een lopende run: elke seconde, en alleen zolang er een loopt.
    effect(() => {
      const running = this.ci()?.tone === 'running';

      untracked(() => {
        ticker.stop();

        if (running) {
          ticker.every(1000, () => this.now.set(Date.now()));
        }
      });
    });
  }

  /** Opent de tab Repository, waar de runs staan. Een afgeronde run is daarmee gezien. */
  protected openCi(): void {

    const state = this.activity.followState();

    if (state !== 'waiting' && state !== 'running') {
      this.activity.dismissFollow();
    }

    void this.lookup.open('repository');
  }

  protected openLog(run: RunInfo): void {

    void this.backend.openUrl(run.url);
  }

  /** "Pushed 4 commits to origin/main" in plaats van alleen "Pushed", als dat bekend is. */
  private finishedText(operation: SyncOperation, text: string): string {

    const start = this.sync.started();

    if (operation === SyncOperation.SyncPush && start !== null && start.ahead > 0) {
      return `Pushed ${plural(start.ahead, 'commit')}${start.upstream === '' ? '' : ` to ${start.upstream}`}`;
    }

    return text;
  }
}
