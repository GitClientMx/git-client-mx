import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChainRebasePlan } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** De keuze uit de dialoog. */
export interface ChainRebaseChoice {
  allowPushed: boolean;
}

/**
 * Laat zien welke eigen commits van de agent opnieuw worden afgespeeld op de basis, en waarom het niet kan als er een
 * blocker is. Staan er gepushte commits bij, dan moet de gebruiker eerst bevestigen dat dat geschiedenis herschrijft.
 */
@Component({
  selector: 'app-chain-rebase-dialog',
  imports: [ChangedChecked, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide chain-rebase">
      <h2 id="chain-rebase-title" class="dialog__title">Rebase onto {{ plan.base }}?</h2>
      <p id="chain-rebase-message" class="dialog__message">
        {{ plan.branch }} was built on {{ plan.parent }}, which has landed in {{ plan.base }} in a way git cannot see (a squash or rebase merge).
        Its own commits are replayed on {{ plan.base }}, so it no longer depends on {{ plan.parent }}.
      </p>

      @if (plan.blockers.length > 0) {
        <ul class="chain-rebase__blockers">
          @for (blocker of plan.blockers; track blocker) {
            <li>{{ blocker }}</li>
          }
        </ul>
      }

      @if (plan.commits.length > 0) {
        <h3 class="chain-rebase__heading">Commits that are replayed</h3>
        <ul class="chain-rebase__list">
          @for (commit of plan.commits; track commit.hash) {
            <li>
              <span class="chain-rebase__subject">{{ commit.subject }}</span>
              <code>{{ commit.hash | shortHash }}</code>
              @if (commit.pushed) {
                <span class="chain-rebase__meta">· pushed</span>
              }
            </li>
          }
        </ul>
      }

      @if (rewritesPushed()) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="allowPushed()" (appChecked)="allowPushed.set($event)" />
          I know this rewrites commits that are already on a remote, so I must force push afterwards
        </label>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" [disabled]="!canChoose()" (click)="choose()">Rebase</button>
      </div>
    </div>
  `,
  styles: `
    .chain-rebase__list,
    .chain-rebase__blockers {
      display: flex;
      flex-direction: column;
      margin: 0;
      padding: 0 var(--space-2);
      list-style: none;
    }

    .chain-rebase__list {
      max-height: 14rem;
      overflow-y: auto;
    }

    .chain-rebase__blockers {
      color: var(--color-danger);
    }

    .chain-rebase__subject {
      margin-right: var(--space-1);
      font-weight: 600;
    }

    .chain-rebase__list code {
      margin-right: var(--space-1);
    }

    .chain-rebase__heading {
      margin: var(--space-2) 0 var(--space-1);
      font-size: var(--font-size-sm);
    }

    .chain-rebase__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ChainRebaseDialog {

  protected readonly plan = inject<ChainRebasePlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<ChainRebaseChoice | null>>(DialogRef);

  protected readonly allowPushed = signal(false);

  protected readonly rewritesPushed = computed(() => this.plan.commits.some((commit) => commit.pushed));
  protected readonly canChoose = computed(() => this.plan.blockers.length === 0 && (!this.rewritesPushed() || this.allowPushed()));

  protected choose(): void {

    this.ref.close({ allowPushed: this.allowPushed() });
  }
}

/**
 * Toont wat Rebase onto gaat doen en vraagt om bevestiging.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmChainRebase(dialog: Dialog, plan: ChainRebasePlan): Promise<ChainRebaseChoice | null> {

  return (await openDialog<ChainRebaseChoice | null, ChainRebasePlan>(dialog, ChainRebaseDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'chain-rebase-title',
    ariaDescribedBy: 'chain-rebase-message',
  })) ?? null;
}
