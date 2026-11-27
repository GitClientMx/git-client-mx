import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { StackOutcome, StackPlan } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { stackBlocker, stackButtonText, stackIntro, stackResultText, stackStepText } from './stack-text';

/** Wat de dialoog nodig heeft: het plan, en hoe het uitgevoerd wordt (de aanroep van de backend). */
export interface StackDialogData {
  plan: StackPlan;
  run: () => Promise<StackOutcome>;
}

/**
 * Toont welke pull requests er op welke forge worden gemaakt, met welke basis, en wat er gebeurt als er één faalt. Na de
 * bevestiging blijft de dialoog open met de voortgang en daarna de uitkomst: bij een mislukking staat erin wat er half is
 * blijven staan.
 */
@Component({
  selector: 'app-stack-dialog',
  template: `
    <div class="dialog dialog--wide stack">
      <h2 id="stack-title" class="dialog__title">Open stacked {{ plan.name }}s?</h2>

      @if (outcome(); as result) {
        <p id="stack-message" class="dialog__message" [class.stack__blocker]="result.failed">
          {{ result.failed ? result.message : 'The stack is open on ' + result.where + '.' }}
        </p>
        <ol class="stack__steps" aria-label="What happened, bottom first">
          @for (step of result.steps; track step.branch; let index = $index) {
            <li [class.stack__step--failed]="step.status === 'failed'">
              <span class="stack__text">{{ resultText(index) }}</span>
            </li>
          }
        </ol>
        @for (warning of result.warnings; track warning) {
          <p class="stack__mode">{{ warning }}</p>
        }
        <div class="dialog__actions">
          <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close(result)">Close</button>
        </div>
      } @else {
        <p id="stack-message" class="dialog__message">{{ intro }}</p>
        <p class="stack__mode">{{ plan.mode }}</p>

        <ol class="stack__steps" aria-label="Branches of the stack, bottom first">
          @for (step of plan.steps; track step.branch) {
            <li [class.stack__step--idle]="step.action === 'keep' || step.action === 'landed'">
              <span class="stack__branch">{{ step.branch }}</span>
              <span class="stack__text">{{ stepText(step) }}</span>
            </li>
          }
        </ol>

        @if (blocker !== '') {
          <p class="stack__blocker" role="status">{{ blocker }}</p>
        }
        @if (failure() !== '') {
          <p class="stack__blocker" role="alert">{{ failure() }}</p>
        }
        @if (working()) {
          <p class="stack__progress" role="status">Working from the bottom up… this can take a moment, because each branch is pushed first.</p>
        }

        <div class="dialog__actions">
          <button type="button" class="button" [disabled]="working()" (click)="ref.close(null)">Cancel</button>
          <button type="button" class="button button--primary" [disabled]="blocker !== '' || working()" (click)="start()">{{ button }}</button>
        </div>
      }
    </div>
  `,
  styles: `
    .stack__steps {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0 0 0 var(--space-4);
    }

    .stack__branch {
      margin-right: var(--space-2);
      font-family: var(--font-mono);
      font-weight: 600;
    }

    .stack__step--idle,
    .stack__mode {
      color: var(--color-text-muted);
    }

    .stack__step--failed,
    .stack__blocker {
      color: var(--color-danger);
    }

    .stack__mode {
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StackDialog {

  private readonly data = inject<StackDialogData>(DIALOG_DATA);

  protected readonly ref = inject<DialogRef<StackOutcome | null>>(DialogRef);
  protected readonly plan = this.data.plan;
  protected readonly intro = stackIntro(this.data.plan);
  protected readonly blocker = stackBlocker(this.data.plan);
  protected readonly button = stackButtonText(this.data.plan);

  protected readonly working = signal(false);
  protected readonly failure = signal('');
  protected readonly outcome = signal<StackOutcome | null>(null);

  protected stepText(step: StackPlan['steps'][number]): string {

    return stackStepText(step, this.plan);
  }

  protected resultText(index: number): string {

    return stackResultText(this.outcome() as StackOutcome, index);
  }

  protected async start(): Promise<void> {

    this.working.set(true);
    this.failure.set('');

    try {
      this.outcome.set(await this.data.run());
    } catch (error) {
      this.failure.set(describeError(toAppError(error)));
    } finally {
      this.working.set(false);
    }
  }
}

/**
 * Toont het plan en voert het uit na bevestiging.
 *
 * @returns de uitkomst, of `null` als de gebruiker annuleerde.
 */
export async function openStack(dialog: Dialog, data: StackDialogData): Promise<StackOutcome | null> {

  return (await openDialog<StackOutcome | null, StackDialogData>(dialog, StackDialog, {
    data,
    role: 'dialog',
    ariaLabelledBy: 'stack-title',
    ariaDescribedBy: 'stack-message',
  })) ?? null;
}
