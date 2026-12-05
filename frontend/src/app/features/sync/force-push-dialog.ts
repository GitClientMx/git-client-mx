import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { SyncStore } from '../../core/state/sync-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, ForcePushPlan } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { ChangedChecked } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Wat er gepusht wordt, en waar de remote branch dan nog op moet staan. */
export interface ForcePushChoice {
  head: string;
  expect: string;
}

/**
 * Haalt de remote op en toont wat een force push van de huidige branch weggooit. Verdwijnt er werk dat niet herschreven
 * in de eigen branch zit, of is het de standaardbranch, dan moet de gebruiker dat eerst aanvinken.
 */
@Component({
  selector: 'app-force-push-dialog',
  imports: [ChangedChecked, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide force">
      <h2 id="force-title" class="dialog__title">Force push</h2>
      <div id="force-message" class="force__message">
        @if (error(); as failure) {
          <p class="force__error" role="alert">{{ describe(failure) }}</p>
          @if (failure.detail) {
            <p class="force__detail mono selectable">{{ failure.detail }}</p>
          }
        } @else if (plan(); as plan) {
          @if (plan.dropped.length === 0) {
            <p class="dialog__message">{{ plan.upstream }} has nothing that {{ plan.branch }} lacks. A normal push is enough.</p>
          } @else {
            <p class="dialog__message">
              {{ plan.upstream }} gets {{ plural(plan.ahead, 'commit') }} from {{ plan.branch }}.
              {{ plan.dropped.length === 1 ? 'This commit disappears' : 'These ' + plural(plan.dropped.length, 'commit') + ' disappear' }}
              from it{{ plan.truncated ? ' (and older ones)' : '' }}:
            </p>
            <ul class="force__commits">
              @for (commit of plan.dropped; track commit.hash) {
                <li class="force__commit" [class.force__commit--lost]="!commit.rewritten">
                  <span class="mono">{{ commit.hash | shortHash }}</span>
                  <span class="force__subject">{{ commit.subject }}</span>
                  <span class="force__meta">{{ commit.authorName }}, {{ timeAgo(commit.when) }}</span>
                  <span class="force__state">{{ commit.rewritten ? 'Rewritten in your branch' : 'Not in your branch' }}</span>
                </li>
              }
            </ul>
            <p class="force__hint">
              The push only happens if {{ plan.upstream }} is still where it was just now. Anyone who has these commits has to
              repair their copy.
            </p>
            @if (warning(); as text) {
              <label class="dialog__option">
                <input type="checkbox" [checked]="accepted()" (appChecked)="accepted.set($event)" />
                {{ text }}
              </label>
            }
          }
        } @else {
          <p class="dialog__message" role="status">Looking at the remote…</p>
        }
      </div>
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary button--danger" [disabled]="!ready()" (click)="choose()">Force push</button>
      </div>
    </div>
  `,
  styles: `
    .force__message {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      min-width: 0;
    }

    .force__commits {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      max-height: 40vh;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .force__commit {
      display: grid;
      grid-template-columns: auto 1fr auto;
      gap: 0 var(--space-2);
    }

    .force__subject {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .force__meta,
    .force__hint,
    .force__detail {
      color: var(--color-text-muted);
    }

    .force__state {
      grid-column: 2 / -1;
      color: var(--color-text-muted);
    }

    .force__commit--lost .force__state,
    .force__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ForcePushDialog {

  protected readonly ref = inject<DialogRef<ForcePushChoice | null>>(DialogRef);
  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly timeAgo = timeAgo;

  protected readonly plan = signal<ForcePushPlan | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly accepted = signal(false);

  /** Wat de gebruiker moet aanvinken; leeg als alles herschreven in de eigen branch zit en het niet de standaardbranch is. */
  protected readonly warning = computed(() => {
    const plan = this.plan();

    if (plan === null) {
      return '';
    }

    const lost = plan.dropped.filter((commit) => !commit.rewritten).length;
    const parts = [
      lost > 0 ? `${plural(lost, 'commit')} that ${lost === 1 ? 'is' : 'are'} not in my branch will be gone from ${plan.upstream}` : '',
      plan.defaultBranch ? `${plan.upstream} is the default branch of the remote` : '',
    ].filter((part) => part !== '');

    return parts.length === 0 ? '' : `I know that ${parts.join(', and that ')}`;
  });

  protected readonly ready = computed(() => {
    const plan = this.plan();

    return plan !== null && plan.dropped.length > 0 && (this.warning() === '' || this.accepted());
  });

  constructor() {

    const loading = inject(Backend).forcePushPlan(inject<string>(DIALOG_DATA));

    inject(DestroyRef).onDestroy(() => {

      // Sluiten terwijl git nog ophaalt: stoppen.
      if (this.plan() === null && this.error() === null) {
        loading.cancel();
      }
    });

    loading.result.then(
      (plan) => this.plan.set(plan),
      (error: unknown) => this.error.set(toAppError(error)),
    );
  }

  protected choose(): void {

    const plan = this.plan();

    if (plan !== null && this.ready()) {
      this.ref.close({ head: plan.head, expect: plan.expect });
    }
  }
}

/**
 * Toont wat een force push van `root` zou doen en pusht na een bevestiging.
 *
 * @returns of er gepusht is.
 */
export async function forcePushWithPreview(dialog: Dialog, sync: SyncStore, root: string): Promise<boolean> {

  const choice = await openDialog<ForcePushChoice | null, string>(dialog, ForcePushDialog, {
    data: root,
    role: 'alertdialog',
    ariaLabelledBy: 'force-title',
    ariaDescribedBy: 'force-message',
  });

  return choice ? sync.forcePush(choice.head, choice.expect) : false;
}
