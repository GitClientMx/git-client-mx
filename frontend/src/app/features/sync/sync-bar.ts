import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { Dismiss } from '../../shared/ui/dismiss';
import { Icon } from '../../shared/ui/icon';
import { OutgoingPopover } from '../outgoing/outgoing-popover';
import { pullWithChoice } from './pull-strategy-dialog';
import { pushOrPublish } from './push-or-publish';
import { SyncStatus } from './sync-status';

/**
 * Ophalen, pullen en pushen, met hoeveel commits de branch voor en achter loopt. Ernaast staat de voortgang en wat het
 * opleverde (SyncStatus).
 */
@Component({
  selector: 'app-sync-bar',
  imports: [Dismiss, Icon, OutgoingPopover, SyncStatus],
  templateUrl: './sync-bar.html',
  styleUrl: './sync-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
  },
})
export class SyncBar {

  protected readonly sync = inject(SyncStore);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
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

  protected fetch(): void {

    void this.sync.fetch();
  }

  protected pull(): Promise<void> {

    return pullWithChoice(this.dialog, this.sync, this.ahead(), this.behind());
  }

  protected push(): void {

    this.outgoingOpen.set(false);
    void pushOrPublish(this.dialog, this.sync, this.repositories.repository());
  }

  protected pushFromOutgoing(): void {

    this.push();
  }

  /** Naar de pagina Outgoing: alles bekijken voor je pusht. */
  protected review(): void {

    this.outgoingOpen.set(false);
    void this.router.navigateByUrl('/outgoing');
  }
}
