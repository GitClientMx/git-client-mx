import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { Finding, Review, Severity } from '../../core/wails/backend';

const LABELS: Record<string, string> = {
  [Severity.SeverityError]: 'Error',
  [Severity.SeverityWarning]: 'Warning',
  [Severity.SeverityInfo]: 'Tip',
};

/**
 * De uitkomst van een review door Claude: een zin over de wijziging, en de bevindingen met
 * bestand en regel. Bekijken sluit de dialoog en kiest dat bestand.
 */
@Component({
  selector: 'app-review-dialog',
  template: `
    <div class="dialog dialog--wide review">
      <h2 id="review-title" class="dialog__title">Claude review</h2>
      @if (review.summary) {
        <p class="review__summary">{{ review.summary }}</p>
      }
      @if (review.findings.length === 0) {
        <p class="dialog__message">Claude found nothing to flag.</p>
      } @else {
        <ul class="review__findings">
          @for (finding of review.findings; track $index) {
            <li class="finding">
              <span class="finding__severity" [class]="'finding__severity finding__severity--' + finding.severity">{{ label(finding) }}</span>
              <div class="finding__body">
                @if (finding.file) {
                  <span class="finding__place mono">{{ finding.file }}{{ finding.line > 0 ? ':' + finding.line : '' }}</span>
                }
                <p class="finding__message">{{ finding.message }}</p>
              </div>
              @if (finding.file) {
                <button type="button" class="button button--small" (click)="ref.close(finding.file)">View</button>
              }
            </li>
          }
        </ul>
      }
      <p class="dialog__message dialog__hint">Claude only looks at the staged lines and can make mistakes; the decision is yours.</p>
      <div class="dialog__actions">
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close(null)">Close</button>
      </div>
    </div>
  `,
  styles: `
    .review__findings {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .finding {
      display: flex;
      align-items: flex-start;
      gap: var(--space-2);
    }

    .finding__severity {
      flex: none;
      min-width: 52px;
      padding: 0 var(--space-1);
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
      font-size: var(--font-size-sm);
      font-weight: 600;
      text-align: center;

      &--error {
        color: var(--color-danger);
      }

      &--warning {
        color: var(--color-warning);
      }
    }

    .finding__body {
      flex: 1;
      min-width: 0;
    }

    .finding__place {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      overflow-wrap: anywhere;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReviewDialog {

  protected readonly review = inject<Review>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected label(finding: Finding): string {

    return LABELS[finding.severity] ?? finding.severity;
  }
}

/**
 * Toont een review.
 *
 * @returns het bestand om te bekijken, of `null`.
 */
export async function showReview(dialog: Dialog, review: Review): Promise<string | null> {

  const ref = dialog.open<string | null, Review>(ReviewDialog, { data: review, ariaLabelledBy: 'review-title', restoreFocus: true });

  return (await firstValueFrom(ref.closed)) ?? null;
}
