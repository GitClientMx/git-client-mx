import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { SyncStore } from '../../core/state/sync-store';
import { PullStrategy } from '../../core/wails/backend';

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
  template: `
    <div class="choice">
      <h2 id="pull-title" class="choice__title">Your branch and the remote have diverged</h2>
      <p id="pull-message" class="choice__message">
        @if (context.ahead > 0 && context.behind > 0) {
          You have {{ context.ahead }} local {{ context.ahead === 1 ? 'commit' : 'commits' }}; the remote has
          {{ context.behind }} new {{ context.behind === 1 ? 'commit' : 'commits' }}.
        }
        How do you want to combine them?
      </p>
      <ul class="choice__options">
        <li><strong>Merge</strong>: a merge commit combines both; your own commits stay as they are.</li>
        <li><strong>Rebase</strong>: your own commits go on top of the remote's; a straight history, but with new hashes.</li>
      </ul>
      <label class="choice__remember">
        <input type="checkbox" [checked]="remember()" (change)="remember.set($any($event.target).checked)" />
        Remember my choice for this repository (pull.rebase)
      </label>
      <div class="choice__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button" (click)="choose(strategies.PullMerge)">Merge</button>
        <button type="button" class="button button--primary" (click)="choose(strategies.PullRebase)">Rebase</button>
      </div>
    </div>
  `,
  styles: `
    .choice {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 500px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .choice__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
    }

    .choice__message,
    .choice__options {
      color: var(--color-text-muted);
    }

    .choice__options {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding-left: var(--space-4);
    }

    .choice__remember {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .choice__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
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

  const ref = dialog.open<PullChoice | null, PullContext>(PullStrategyDialog, {
    data: { ahead, behind },
    role: 'alertdialog',
    ariaLabelledBy: 'pull-title',
    ariaDescribedBy: 'pull-message',
    restoreFocus: true,
  });

  return (await firstValueFrom(ref.closed)) ?? null;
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
