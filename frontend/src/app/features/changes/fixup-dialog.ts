import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { FixupPlan } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** De keuze uit de dialoog. */
export interface FixupChoice {
  target: string;
  allowPushed: boolean;
}

/**
 * Vraagt in welke eerdere commit de gestagede wijzigingen moeten opgaan. De commit die de geraakte
 * regels het laatst veranderde (uit blame) staat vooraf gekozen. Herschrijft de keuze een commit die
 * al op een remote staat, dan moet de gebruiker dat eerst bevestigen.
 */
@Component({
  selector: 'app-fixup-dialog',
  imports: [DatePipe, ChangedChecked, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide fixup">
      <h2 id="fixup-title" class="dialog__title">Fix up which commit?</h2>
      <p id="fixup-message" class="dialog__message">
        The staged changes are folded into the commit you pick, and the commits after it are rebuilt on top. The message of the picked
        commit stays as it is.
      </p>

      @if (plan.candidates.length === 0) {
        <p class="dialog__hint">There are no commits to fix up.</p>
      } @else {
        <ul class="fixup__list" role="radiogroup" aria-labelledby="fixup-title">
          @for (commit of plan.candidates; track commit.hash) {
            <li>
              <label class="fixup__row" [class.is-selected]="commit.hash === selected()">
                <input type="radio" name="fixup-target" [checked]="commit.hash === selected()" (change)="selected.set(commit.hash)" />
                <span class="fixup__subject">{{ commit.subject }}</span>
                <span class="fixup__meta">
                  <code>{{ commit.hash | shortHash }}</code> · {{ commit.date | date: 'd MMM' }}
                  @if (commit.lines > 0) {
                    · <strong>{{ commit.lines }} {{ commit.lines === 1 ? 'line' : 'lines' }} changed here</strong>
                  }
                  @if (commit.pushed) {
                    · pushed
                  }
                </span>
              </label>
            </li>
          }
        </ul>
        @if (plan.suggested === '') {
          <p class="dialog__hint">None of these commits last changed the lines you touched, so there is no suggestion.</p>
        }

        @if (rewritesPushed()) {
          <label class="dialog__option">
            <input type="checkbox" [checked]="allowPushed()" (appChecked)="allowPushed.set($event)" />
            I know this rewrites commits that are already on a remote, so I must force push afterwards
          </label>
        }
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" [disabled]="!canChoose()" (click)="choose()">Fix up</button>
      </div>
    </div>
  `,
  styles: `
    .fixup__list {
      display: flex;
      flex-direction: column;
      max-height: 18rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .fixup__row {
      display: grid;
      grid-template-columns: auto 1fr;
      gap: 0 var(--space-2);
      padding: var(--space-1) var(--space-2);
      cursor: pointer;

      &:hover {
        background: var(--color-bg-hover);
      }

      &.is-selected {
        background: var(--color-bg-selected);
      }
    }

    .fixup__subject {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .fixup__meta {
      grid-column: 2;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FixupDialog {

  protected readonly plan = inject<FixupPlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<FixupChoice | null>>(DialogRef);

  /** De suggestie, of de nieuwste commit als blame er geen heeft. */
  protected readonly selected = signal(this.plan.suggested || (this.plan.candidates[0]?.hash ?? ''));
  protected readonly allowPushed = signal(false);

  /** Herschrijft de keuze een gepushte commit? Dat zijn de gekozen commit en alles daarna (de nieuwere). */
  protected readonly rewritesPushed = computed(() => {
    const index = this.plan.candidates.findIndex((commit) => commit.hash === this.selected());

    return index >= 0 && this.plan.candidates.slice(0, index + 1).some((commit) => commit.pushed);
  });
  protected readonly canChoose = computed(() => this.selected() !== '' && (!this.rewritesPushed() || this.allowPushed()));

  protected choose(): void {

    this.ref.close({ target: this.selected(), allowPushed: this.allowPushed() });
  }
}

/**
 * Vraagt in welke commit de gestagede wijzigingen moeten opgaan.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function chooseFixupTarget(dialog: Dialog, plan: FixupPlan): Promise<FixupChoice | null> {

  return (await openDialog<FixupChoice | null, FixupPlan>(dialog, FixupDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'fixup-title',
    ariaDescribedBy: 'fixup-message',
  })) ?? null;
}
