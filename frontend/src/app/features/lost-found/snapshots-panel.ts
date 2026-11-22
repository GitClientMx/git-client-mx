import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { OperationStore } from '../../core/state/operation-store';
import { SNAPSHOT_DAYS, SNAPSHOT_MINUTES, SnapshotStore, snapshotReason, snapshotWorktree } from '../../core/state/snapshot-store';
import { Snapshot } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { CommitDetailsView } from '../history/commit-details';
import { groupByDay } from './lost-found-days';

/**
 * Het vangnet in Lost & found: links de snapshots van ongecommit werk (wanneer, waarom, van welke
 * worktree, welke bestanden), rechts de bestanden en diff van de gekozen snapshot tegenover HEAD
 * van toen, met **Restore**.
 *
 * Bij Lost & found en niet bij Stashes: een snapshot maak je niet zelf om later verder te werken,
 * hij is er voor als er iets misging, net als de reflog ernaast. De reflog vindt verloren commits
 * terug, de snapshots het werk dat nog niet gecommit was.
 */
@Component({
  selector: 'app-snapshots-panel',
  imports: [CommitDetailsView, DatePipe, DiffPanel, ErrorBanner, Icon, Splitter],
  templateUrl: './snapshots-panel.html',
  styleUrl: './snapshots-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SnapshotsPanel {

  protected readonly store = inject(SnapshotStore);
  private readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);

  protected readonly days = SNAPSHOT_DAYS;
  protected readonly minutes = SNAPSHOT_MINUTES;
  protected readonly reason = snapshotReason;
  protected readonly worktree = snapshotWorktree;
  protected readonly listWidth = signal(420);
  protected readonly detailsWidth = signal(340);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly detailsErrorMessage = errorText(this.store.detailsError);
  protected readonly actionError = this.store.actionError;
  protected readonly actionErrorMessage = errorText(this.actionError);
  /** Tijdens een merge of rebase weigert de backend Restore; de knop dus ook. */
  protected readonly busy = computed(() => this.store.busy() || this.operations.busy() || this.operations.operation() !== null);
  protected readonly head = computed(() => this.changes.status()?.head ?? null);
  protected readonly diffLabel = computed(() => this.store.details()?.hash.slice(0, 7) ?? '');
  /** De snapshots per dag, met een kop erboven: "Today", "Yesterday" of een datum. */
  protected readonly snapshotDays = computed(() => groupByDay(this.store.shown(), (snapshot) => snapshot.time));
  /** Wat de beslissing onderaan zegt, voordat er iets gebeurt. */
  protected readonly decisionText = computed(() =>
    this.store.selected() === null
      ? 'Choose a snapshot to put its files back. Nothing changes until you do.'
      : 'Your current work is saved as a snapshot first, so restoring can be undone.',
  );

  constructor() {

    this.store.activate();
  }

  /** Na een bevestiging: een snapshot weggooien kan niet ongedaan gemaakt worden. */
  protected async deleteSnapshot(snapshot: Snapshot): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete snapshot',
      message:
        `This deletes the snapshot of ${this.reason(snapshot).toLowerCase()}, taken ${snapshot.time.toLocaleString()}. ` +
        'You can no longer restore these files from it. Your working tree and the other snapshots are not touched.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.store.delete(snapshot);
    }
  }

  protected toggleOnlyCurrent(): void {

    this.store.setOnlyCurrent(!this.store.onlyCurrent());
  }

  /** De bestanden van een snapshot in de lijst: de eerste paar, en hoeveel er nog meer zijn. */
  protected files(snapshot: Snapshot): string {

    const shown = snapshot.files.slice(0, 3).map((path) => path.split('/').pop() ?? path);
    const more = snapshot.fileCount - shown.length;

    return more > 0 ? `${shown.join(', ')} +${more}` : shown.join(', ');
  }

  /** Alle paden die de lijst meekreeg, onder elkaar, als tooltip. */
  protected filesTitle(snapshot: Snapshot): string {

    return snapshot.files.join('\n');
  }

  /** De snapshot is op een andere commit gemaakt dan waar HEAD nu staat. */
  protected otherBase(snapshot: Snapshot): boolean {

    const head = this.head();

    return head !== null && snapshot.base !== head.commit;
  }
}
