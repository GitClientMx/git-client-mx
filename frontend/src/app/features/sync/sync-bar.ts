import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncResult, SyncStore } from '../../core/state/sync-store';
import { PullOutcome, SyncOperation } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { choosePullStrategy } from './pull-strategy-dialog';

const RUNNING_TEXT: Record<SyncOperation, string> = {
  [SyncOperation.$zero]: '',
  [SyncOperation.SyncFetch]: 'Ophalen…',
  [SyncOperation.SyncPull]: 'Pullen…',
  [SyncOperation.SyncPush]: 'Pushen…',
};

/** Zo lang blijft de melding na een geslaagde synchronisatie staan. */
const RESULT_DURATION = 4000;

/**
 * Ophalen, pullen en pushen, met hoeveel commits de branch voor en achter loopt. Tijdens een
 * synchronisatie toont de balk de voortgang van git en een knop om af te breken.
 */
@Component({
  selector: 'app-sync-bar',
  templateUrl: './sync-bar.html',
  styleUrl: './sync-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncBar {

  protected readonly sync = inject(SyncStore);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  private readonly status = this.changes.status;
  private readonly head = computed(() => this.repositories.repository()?.head ?? null);

  protected readonly ahead = computed(() => this.status()?.ahead ?? 0);
  protected readonly behind = computed(() => this.status()?.behind ?? 0);
  protected readonly hasUpstream = computed(() => (this.status()?.upstream ?? '') !== '');
  protected readonly onBranch = computed(() => {
    const head = this.head();

    return head !== null && !head.detached && !head.unborn;
  });
  /** Toegankelijke namen met de aantallen erin; de tooltip zegt welke upstream. */
  protected readonly pullLabel = computed(() => (this.behind() > 0 ? `Pull, ${this.behind()} binnenkomend` : 'Pull'));
  protected readonly pushLabel = computed(() => {
    const action = this.hasUpstream() ? 'Push' : 'Publiceren';

    return this.ahead() > 0 ? `${action}, ${this.ahead()} uitgaand` : action;
  });
  protected readonly upstreamTitle = computed(() => {
    const upstream = this.status()?.upstream ?? '';

    return upstream === '' ? 'Deze branch heeft nog geen upstream' : `Volgt ${upstream}`;
  });

  protected readonly runningText = computed(() => {
    const running = this.sync.running();

    return running === null ? '' : RUNNING_TEXT[running];
  });
  protected readonly percent = computed(() => {
    const percent = this.sync.progress()?.percent ?? -1;

    return percent < 0 ? null : percent;
  });
  protected readonly visibleResult = signal<string | null>(null);
  protected readonly errorMessage = computed(() => {
    const error = this.sync.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    let timer: ReturnType<typeof setTimeout> | undefined;

    // Een geslaagde synchronisatie kort melden, en dan weer weg.
    effect(() => {
      const result = this.sync.result();

      clearTimeout(timer);
      this.visibleResult.set(result === null ? null : resultText(result));

      if (result !== null) {
        timer = setTimeout(() => this.visibleResult.set(null), RESULT_DURATION);
      }
    });

    inject(DestroyRef).onDestroy(() => clearTimeout(timer));
  }

  protected fetch(): void {

    void this.sync.fetch();
  }

  protected async pull(): Promise<void> {

    if ((await this.sync.pull()) !== 'needs_strategy') {
      return;
    }

    const choice = await choosePullStrategy(this.dialog, this.ahead(), this.behind());

    if (choice !== null) {
      await this.sync.pull(choice.strategy, choice.remember);
    }
  }

  protected push(): void {

    void this.sync.push();
  }
}

/** De korte melding na een geslaagde synchronisatie. */
export function resultText(result: SyncResult): string {

  switch (result.outcome) {
    case PullOutcome.PullUpToDate:
      return 'Al bij';
    case PullOutcome.PullMerged:
      return 'Gemerged';
    case PullOutcome.PullRebased:
      return 'Gerebased';
    case PullOutcome.PullFastForward:
      return 'Bijgewerkt';
    default:
      return { [SyncOperation.SyncFetch]: 'Opgehaald', [SyncOperation.SyncPush]: 'Gepusht' }[result.operation as string] ?? 'Klaar';
  }
}
