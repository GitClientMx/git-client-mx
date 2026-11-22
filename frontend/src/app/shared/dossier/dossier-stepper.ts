import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { Icon } from '../ui/icon';
import { DossierStep, StepState, stepSummary } from './dossier-step';

/** Wat een schermlezer na het label hoort, want de cirkel zelf zegt niets. */
const STATE_TEXT: Record<StepState, string> = {
  done: 'done',
  current: 'now',
  todo: 'to do',
  skipped: 'skipped',
};

/**
 * De stappen van een dossier. Groot, als genummerde rij bovenaan een dossier; `compact` als
 * staafjes met "You review · 4 of 5" eronder, voor een rij in de werkbak.
 */
@Component({
  selector: 'app-dossier-stepper',
  imports: [Icon],
  template: `
    @if (compact()) {
      <span class="bars" aria-hidden="true">
        @for (s of steps(); track $index) {
          <span class="bars__bar" [class]="'bars__bar--' + s.state"></span>
        }
      </span>
      <span class="bars__label">{{ summary() }}</span>
    } @else {
      <ol class="steps" aria-label="Progress">
        @for (s of steps(); track $index; let first = $first) {
          @if (!first) {
            <li class="steps__line" [class.steps__line--reached]="s.state === 'done' || s.state === 'current'" aria-hidden="true"></li>
          }
          <li class="steps__step" [class]="'steps__step--' + s.state" [attr.aria-current]="s.state === 'current' ? 'step' : null" [title]="s.title">
            <span class="steps__dot" aria-hidden="true">
              @if (s.state === 'done') {
                <app-icon name="check" [size]="10" />
              }
            </span>
            {{ s.label }}<span class="visually-hidden">, {{ stateText[s.state] }}</span>
          </li>
        }
      </ol>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      min-width: 0;
    }

    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }

    .steps {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;
      margin: 0;
      padding: 0;
      list-style: none;
      font-size: var(--font-size-sm);

      &__line {
        width: 20px;
        height: 2px;
        background: var(--color-border);

        &--reached {
          background: color-mix(in srgb, var(--color-success) 45%, transparent);
        }
      }

      &__step {
        display: flex;
        align-items: center;
        gap: 6px;
        color: var(--color-text-muted);
        font-weight: 500;

        &--done {
          color: var(--color-success);
        }

        &--current {
          color: var(--color-accent);
          font-weight: 600;
        }
      }

      &__dot {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 18px;
        height: 18px;
        border: 2px solid var(--color-border);
        border-radius: 999px;
        background: var(--color-bg);
      }

      &__step--done &__dot {
        border-color: var(--color-success);
        background: var(--color-success);
        color: var(--color-bg);
      }

      &__step--current &__dot {
        border-color: var(--color-accent);
        background: color-mix(in srgb, var(--color-accent) 12%, var(--color-bg));
      }

      &__step--skipped &__dot {
        border-style: dashed;
      }
    }

    .bars {
      display: flex;
      gap: 3px;

      &__bar {
        flex: 1;
        height: 5px;
        border-radius: 3px;
        background: var(--color-border);

        &--done {
          background: var(--color-success);
        }

        &--current {
          background: var(--color-accent);
        }

        &--skipped {
          background: repeating-linear-gradient(90deg, var(--color-border) 0 3px, transparent 3px 5px);
        }
      }

      &__label {
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: nowrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierStepper {

  readonly steps = input.required<DossierStep[]>();
  readonly compact = input(false);

  protected readonly summary = computed(() => stepSummary(this.steps()));
  protected readonly stateText = STATE_TEXT;
}
