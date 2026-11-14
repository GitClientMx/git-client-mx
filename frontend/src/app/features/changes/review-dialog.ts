import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { Finding, Review, Severity } from '../../core/wails/backend';

const LABELS: Record<string, string> = {
  [Severity.SeverityError]: 'Fout',
  [Severity.SeverityWarning]: 'Let op',
  [Severity.SeverityInfo]: 'Tip',
};

/**
 * De uitkomst van een review door Claude: een zin over de wijziging, en de bevindingen met
 * bestand en regel. Bekijken sluit de dialoog en kiest dat bestand.
 */
@Component({
  selector: 'app-review-dialog',
  template: `
    <div class="review">
      <h2 id="review-title" class="review__title">Review door Claude</h2>
      @if (review.summary) {
        <p class="review__summary">{{ review.summary }}</p>
      }
      @if (review.findings.length === 0) {
        <p class="review__empty">Claude vond niets om op te letten.</p>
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
                <button type="button" class="button button--small" (click)="ref.close(finding.file)">Bekijken</button>
              }
            </li>
          }
        </ul>
      }
      <p class="review__note">Claude kijkt alleen naar de gestagede regels en kan zich vergissen; jij beslist.</p>
      <div class="review__actions">
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close(null)">Sluiten</button>
      </div>
    </div>
  `,
  styles: `
    .review {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 560px;
      max-width: calc(100vw - 32px);
      max-height: calc(100vh - 64px);
      padding: var(--space-4);
      overflow-y: auto;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .review__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
    }

    .review__empty,
    .review__note {
      color: var(--color-text-muted);
    }

    .review__note {
      font-size: var(--font-size-sm);
    }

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

    .review__actions {
      display: flex;
      justify-content: flex-end;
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
