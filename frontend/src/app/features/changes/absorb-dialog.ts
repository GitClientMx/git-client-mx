import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { AbsorbHunk, AbsorbPlan } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** De keuze uit de dialoog. */
export interface AbsorbChoice {
  allowPushed: boolean;
}

/** Hunks die in dezelfde commit opgaan, onder zijn onderwerp. */
interface AbsorbGroup {
  target: string;
  subject: string;
  pushed: boolean;
  hunks: AbsorbHunk[];
}

/**
 * Laat zien waar elke gestagede hunk heen gaat (de commit die zijn regels het laatst veranderde) en wat
 * blijft staan, en vraagt om bevestiging. Gaat er iets naar een commit die al op een remote staat, dan
 * moet de gebruiker eerst bevestigen dat dat geschiedenis herschrijft.
 */
@Component({
  selector: 'app-absorb-dialog',
  imports: [ChangedChecked, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide absorb">
      <h2 id="absorb-title" class="dialog__title">Absorb the staged changes?</h2>
      <p id="absorb-message" class="dialog__message">
        Each staged change goes into the commit that last changed those lines, and the commits after it are rebuilt on top. Commit messages stay
        as they are. What is not clear stays where it is.
      </p>

      @if (groups().length === 0) {
        <p class="dialog__hint">None of the staged changes can be matched to a recent commit.</p>
      } @else {
        <ul class="absorb__list">
          @for (group of groups(); track group.target) {
            <li class="absorb__group">
              <span class="absorb__subject">{{ group.subject }}</span>
              <code>{{ group.target | shortHash }}</code>
              @if (group.pushed) {
                <span class="absorb__meta">· pushed</span>
              }
              <ul class="absorb__hunks">
                @for (hunk of group.hunks; track hunk.header) {
                  <li>
                    {{ hunk.path }} <span class="absorb__meta">{{ hunk.header }}</span>
                  </li>
                }
              </ul>
            </li>
          }
        </ul>
      }

      @if (staying().length > 0) {
        <h3 class="absorb__heading">Stays staged or in your working tree</h3>
        <ul class="absorb__list">
          @for (hunk of staying(); track hunk.path + hunk.header) {
            <li>
              {{ hunk.path }} <span class="absorb__meta">{{ hunk.header }}</span>
              <div class="absorb__meta">{{ hunk.reason }}</div>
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
        <button type="button" class="button button--primary" [disabled]="!canChoose()" (click)="choose()">Absorb</button>
      </div>
    </div>
  `,
  styles: `
    .absorb__list,
    .absorb__hunks {
      display: flex;
      flex-direction: column;
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .absorb__list {
      max-height: 14rem;
      overflow-y: auto;
    }

    .absorb__group {
      padding: var(--space-1) var(--space-2);
    }

    .absorb__subject {
      margin-right: var(--space-1);
      font-weight: 600;
    }

    .absorb__group > code {
      margin-right: var(--space-1);
    }

    .absorb__hunks {
      padding-left: var(--space-3);
    }

    .absorb__heading {
      margin: var(--space-2) 0 var(--space-1);
      font-size: var(--font-size-sm);
    }

    .absorb__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AbsorbDialog {

  protected readonly plan = inject<AbsorbPlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<AbsorbChoice | null>>(DialogRef);

  protected readonly allowPushed = signal(false);

  /** De hunks die opgaan, per commit; de volgorde van het eerste voorkomen. */
  protected readonly groups = computed<AbsorbGroup[]>(() => {
    const groups: AbsorbGroup[] = [];

    for (const hunk of this.plan.hunks.filter((item) => item.target !== '')) {
      const group = groups.find((item) => item.target === hunk.target);

      if (group === undefined) {
        groups.push({ target: hunk.target, subject: hunk.subject, pushed: hunk.pushed, hunks: [hunk] });
      } else {
        group.hunks.push(hunk);
      }
    }

    return groups;
  });

  protected readonly staying = computed(() => this.plan.hunks.filter((hunk) => hunk.target === ''));
  protected readonly rewritesPushed = computed(() => this.groups().some((group) => group.pushed));
  protected readonly canChoose = computed(() => this.groups().length > 0 && (!this.rewritesPushed() || this.allowPushed()));

  protected choose(): void {

    this.ref.close({ allowPushed: this.allowPushed() });
  }
}

/**
 * Toont wat Absorb gaat doen en vraagt om bevestiging.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmAbsorb(dialog: Dialog, plan: AbsorbPlan): Promise<AbsorbChoice | null> {

  return (await openDialog<AbsorbChoice | null, AbsorbPlan>(dialog, AbsorbDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'absorb-title',
    ariaDescribedBy: 'absorb-message',
  })) ?? null;
}
