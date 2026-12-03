import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { SyncStore } from '../../core/state/sync-store';
import { PullStrategy } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';

/** De keuze uit de dialoog. */
export interface PullChoice {
  strategy: PullStrategy;
  remember: boolean;
}

interface PullContext {
  ahead: number;
  behind: number;
}

/**
 * Vraagt hoe een pull eigen en binnenkomende commits samenvoegt, als dat niet in de config staat.
 */
@Component({
  selector: 'app-pull-strategy-dialog',
  imports: [ChangedChecked],
  template: `
    <div class="dialog dialog--wide pull">
      <h2 id="pull-title" class="dialog__title">Your branch and the remote have diverged</h2>
      <p id="pull-message" class="dialog__message">
        @if (context.ahead > 0 && context.behind > 0) {
          You have {{ context.ahead }} local {{ context.ahead === 1 ? 'commit' : 'commits' }}; the remote has
          {{ context.behind }} new {{ context.behind === 1 ? 'commit' : 'commits' }}.
        }
        How do you want to combine them?
      </p>
      <ul class="options">
        <li><strong>Merge</strong>: a merge commit combines both; your own commits stay as they are.</li>
        <li><strong>Rebase</strong>: your own commits go on top of the remote's; a straight history, but with new hashes.</li>
      </ul>
      <label class="dialog__option">
        <input type="checkbox" [checked]="remember()" (appChecked)="remember.set($event)" />
        Remember my choice for this repository (pull.rebase)
      </label>
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button" (click)="choose(strategies.PullMerge)">Merge</button>
        <button type="button" class="button button--primary" (click)="choose(strategies.PullRebase)">Rebase</button>
      </div>
    </div>
  `,
  styles: `
    .options {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding-left: var(--space-4);
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PullStrategyDialog {

  protected readonly context = inject<PullContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<PullChoice | null>>(DialogRef);
  protected readonly remember = signal(false);
  protected readonly strategies = PullStrategy;

  protected choose(strategy: PullStrategy): void {

    this.ref.close({ strategy, remember: this.remember() });
  }
}

/**
 * Vraagt merge of rebase.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function choosePullStrategy(dialog: Dialog, ahead: number, behind: number): Promise<PullChoice | null> {

  return (await openDialog<PullChoice | null, PullContext>(dialog, PullStrategyDialog, {
    data: { ahead, behind },
    role: 'alertdialog',
    ariaLabelledBy: 'pull-title',
    ariaDescribedBy: 'pull-message',
  })) ?? null;
}

/**
 * Pullt de huidige branch; zijn de branches uit elkaar gelopen en is pull.rebase niet ingesteld,
 * dan vraagt hij eerst merge of rebase. Voor de knop in de top bar en de command palette.
 */
export async function pullWithChoice(dialog: Dialog, sync: SyncStore, ahead: number, behind: number): Promise<void> {

  if ((await sync.pull()) !== 'needs_strategy') {
    return;
  }

  const choice = await choosePullStrategy(dialog, ahead, behind);

  if (choice !== null) {
    await sync.pull(choice.strategy, choice.remember);
  }
}
