import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CleanupBranch, CleanupPlan } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Waarom een branch in de lijst staat, in gewone woorden. */
export function cleanupReason(branch: CleanupBranch, base = 'the current branch'): string {

  const merged = branch.reasons.includes('merged');
  const sameChange = branch.reasons.includes('same-change');
  const gone = branch.reasons.includes('gone');
  const first = merged ? 'merged' : sameChange ? `already in ${base} (same change)` : 'its remote branch is gone';

  return gone && (merged || sameChange) ? `${first}, and its remote branch is gone` : first;
}

/**
 * Ruimt lokale branches in één keer op (ROADMAP 47): de gemergede in de huidige branch en die waarvan de
 * remote weg is. Wat veilig is staat aangevinkt; een branch met commits die nergens anders staan niet,
 * en die zegt hoeveel. Elke verwijderde branch krijgt zijn eigen Ongedaan maken.
 */
@Component({
  selector: 'app-cleanup-dialog',
  imports: [DatePipe, Icon],
  template: `
    <div class="dialog dialog--wide cleanup">
      <h2 id="cleanup-title" class="dialog__title">Clean up branches</h2>
      <p id="cleanup-message" class="dialog__message">
        Local branches that are merged into {{ plan.base }}, whose changes are already in {{ plan.base }} under other hashes, or whose remote
        branch is gone. Only the local branches are deleted; Undo brings each one back.
      </p>

      @if (plan.branches.length === 0) {
        <p class="dialog__hint">Nothing to clean up: every other branch has work that is not merged and is still on its remote.</p>
      } @else {
        <div class="cleanup__tools">
          <button type="button" class="button button--small" (click)="selectSafe()">Select the safe ones</button>
          <button type="button" class="button button--small" (click)="selected.set([])">Select none</button>
        </div>
        <ul class="cleanup__list">
          @for (branch of plan.branches; track branch.name) {
            <li>
              <label class="cleanup__row" [class.is-unsafe]="!branch.safe">
                <input type="checkbox" [checked]="isSelected(branch.name)" (change)="toggle(branch.name)" />
                <span class="cleanup__name selectable">{{ branch.name }}</span>
                <span class="cleanup__meta">
                  @if (isSameChange(branch)) {
                    <app-icon class="cleanup__check" name="check" [size]="12" />
                  }
                  {{ reason(branch, plan.base) }} · {{ branch.commitTime | date: 'd MMM y' }} · {{ branch.subject }}
                </span>
                @if (!branch.safe) {
                  <span class="cleanup__warning">{{ plural(branch.unique, 'commit') }} only on this branch</span>
                  @if (branch.sameFiles) {
                    <span class="cleanup__hint">No exact match; same files changed in {{ plan.base }}. A squash-merge looks like this: check the pull request.</span>
                  }
                }
              </label>
            </li>
          }
        </ul>
      }
      @if (plan.inWorktrees > 0) {
        <p class="dialog__hint">{{ plural(plan.inWorktrees, 'more branch', 'more branches') }} could go, but they are checked out in a worktree.</p>
      }

      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary button--danger" [disabled]="selected().length === 0" (click)="ref.close(selected())">
          Delete {{ plural(selected().length, 'branch', 'branches') }}
        </button>
      </div>
    </div>
  `,
  styles: `
    .cleanup__tools {
      display: flex;
      gap: var(--space-2);
    }

    .cleanup__list {
      max-height: 22rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .cleanup__row {
      display: grid;
      grid-template-columns: auto 12rem 1fr;
      align-items: baseline;
      gap: 0 var(--space-2);
      padding: var(--space-1) var(--space-2);
      cursor: pointer;

      &:hover {
        background: var(--color-bg-hover);
      }
    }

    .cleanup__name {
      overflow: hidden;
      font-family: var(--font-mono);
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .cleanup__meta {
      overflow: hidden;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .cleanup__warning {
      grid-column: 2 / span 2;
      color: var(--color-warning);
      font-size: var(--font-size-sm);
    }

    .cleanup__hint {
      grid-column: 2 / span 2;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .cleanup__check {
      color: var(--color-success);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CleanupDialog {

  protected readonly plan = inject<CleanupPlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<string[] | null>>(DialogRef);

  protected readonly plural = plural;
  protected readonly reason = cleanupReason;

  /** Elke commit zit al onder een andere hash in de basis: groen vinkje, veilig te verwijderen. */
  protected isSameChange(branch: CleanupBranch): boolean {

    return branch.reasons.includes('same-change');
  }

  /** De gekozen branches; vooraf alles wat veilig is. */
  protected readonly selected = signal<string[]>(this.plan.branches.filter((branch) => branch.safe).map((branch) => branch.name));
  protected readonly count = computed(() => this.selected().length);

  protected isSelected(name: string): boolean {

    return this.selected().includes(name);
  }

  protected toggle(name: string): void {

    this.selected.update((names) => (names.includes(name) ? names.filter((other) => other !== name) : [...names, name]));
  }

  protected selectSafe(): void {

    this.selected.set(this.plan.branches.filter((branch) => branch.safe).map((branch) => branch.name));
  }
}

/**
 * Vraagt welke branches weg mogen.
 *
 * @returns de namen, of `null` bij annuleren.
 */
export async function askCleanup(dialog: Dialog, plan: CleanupPlan): Promise<string[] | null> {

  return (await openDialog<string[] | null, CleanupPlan>(dialog, CleanupDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'cleanup-title',
    ariaDescribedBy: 'cleanup-message',
  })) ?? null;
}
