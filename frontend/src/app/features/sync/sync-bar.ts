import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { FollowState, RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncResult, SyncStore } from '../../core/state/sync-store';
import { PullOutcome, SyncOperation } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { Lookup } from '../lookup/lookup';
import { OutgoingPopover } from '../outgoing/outgoing-popover';
import { pullWithChoice } from './pull-strategy-dialog';

const RUNNING_TEXT: Record<SyncOperation, string> = {
  [SyncOperation.$zero]: '',
  [SyncOperation.SyncFetch]: 'Fetching…',
  [SyncOperation.SyncPull]: 'Pulling…',
  [SyncOperation.SyncPush]: 'Pushing…',
  // Een clone loopt in zijn eigen dialoog, nooit in deze balk.
  [SyncOperation.SyncClone]: 'Cloning…',
  [SyncOperation.SyncSubmodules]: 'Updating submodules…',
};

const CI_TEXT: Record<FollowState, string> = {
  waiting: 'Waiting for CI…',
  running: 'CI running…',
  passed: 'CI passed',
  failed: 'CI failed',
  none: 'CI finished',
};

/** Zo lang blijft de melding na een geslaagde synchronisatie staan. */
const RESULT_DURATION = 4000;

/**
 * Ophalen, pullen en pushen, met hoeveel commits de branch voor en achter loopt. Tijdens een
 * synchronisatie toont de balk de voortgang van git en een knop om af te breken.
 */
@Component({
  selector: 'app-sync-bar',
  imports: [Icon, OutgoingPopover],
  templateUrl: './sync-bar.html',
  styleUrl: './sync-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '(document:mousedown)': 'onDocumentDown($event)',
    '(document:keydown.escape)': 'outgoingOpen.set(false)',
  },
})
export class SyncBar {

  protected readonly sync = inject(SyncStore);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly activity = inject(RepositoryActivityStore);
  private readonly lookup = inject(Lookup);
  private readonly router = inject(Router);

  /** Of het venster met wat er met Push meegaat open is. */
  protected readonly outgoingOpen = signal(false);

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
  protected readonly pullLabel = computed(() => (this.behind() > 0 ? `Pull, ${this.behind()} incoming` : 'Pull'));
  protected readonly pushLabel = computed(() => {
    const action = this.hasUpstream() ? 'Push' : 'Publish';

    return this.ahead() > 0 ? `${action}, ${this.ahead()} outgoing` : action;
  });
  protected readonly upstreamTitle = computed(() => {
    const upstream = this.status()?.upstream ?? '';

    return upstream === '' ? 'This branch has no upstream yet' : `Tracks ${upstream}`;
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
  /** De run van de laatste push: de balk meldt hem terwijl hij loopt, en kort daarna de uitkomst. */
  protected readonly ci = computed(() => {
    const state = this.activity.followState();

    return state === null ? null : { state, text: CI_TEXT[state] };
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

  protected pull(): Promise<void> {

    return pullWithChoice(this.dialog, this.sync, this.ahead(), this.behind());
  }

  /** Opent de tab Repository, waar de run staat. Een afgeronde run is daarmee gezien. */
  protected openCi(): void {

    const state = this.activity.followState();

    if (state !== 'waiting' && state !== 'running') {
      this.activity.dismissFollow();
    }

    void this.lookup.open('repository');
  }

  protected push(): void {

    this.outgoingOpen.set(false);
    void this.sync.push();
  }

  protected pushFromOutgoing(): void {

    this.push();
  }

  /** Naar de pagina Outgoing: alles bekijken voor je pusht. */
  protected review(): void {

    this.outgoingOpen.set(false);
    void this.router.navigateByUrl('/outgoing');
  }

  /** Een klik buiten Push en het venster sluit het venster. */
  protected onDocumentDown(event: MouseEvent): void {

    if (this.outgoingOpen() && !(event.target instanceof Element && event.target.closest('.sync__push'))) {
      this.outgoingOpen.set(false);
    }
  }
}

/** De korte melding na een geslaagde synchronisatie. */
export function resultText(result: SyncResult): string {

  switch (result.outcome) {
    case PullOutcome.PullUpToDate:
      return 'Up to date';
    case PullOutcome.PullMerged:
      return 'Merged';
    case PullOutcome.PullRebased:
      return 'Rebased';
    case PullOutcome.PullFastForward:
      return 'Updated';
    default:
      return { [SyncOperation.SyncFetch]: 'Fetched', [SyncOperation.SyncPush]: 'Pushed', [SyncOperation.SyncSubmodules]: 'Submodules updated' }[result.operation as string] ?? 'Done';
  }
}
