import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { CIState } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';

const LABELS: Record<CIState, string> = {
  [CIState.CINone]: '',
  [CIState.CIPassed]: 'CI passed',
  [CIState.CIFailed]: 'CI failed',
  [CIState.CIRunning]: 'CI running',
};

/**
 * De CI-status van een commit als klein teken: een vinkje (geslaagd), een kruis (gefaald) of een
 * knipperende stip (bezig). Zonder status tekent het niets. Neutraal "CI", zonder de naam van een
 * forge: de app heeft geen voorkeur.
 */
@Component({
  selector: 'app-ci-status',
  imports: [Icon],
  template: `
    @switch (state()) {
      @case (states.CIPassed) {
        <app-icon name="check" [size]="12" />
      }
      @case (states.CIFailed) {
        <app-icon name="close" [size]="12" />
      }
      @case (states.CIRunning) {
        <span class="ci__dot"></span>
      }
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      width: 12px;
      height: 12px;
    }

    :host {
      cursor: pointer;
    }

    :host(.ci--passed) {
      color: var(--color-success);
    }

    :host(.ci--failed) {
      color: var(--color-danger);
    }

    :host(.ci--running) {
      color: var(--color-warning);
    }

    .ci__dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: currentColor;
      animation: ci-pulse 1.4s ease-in-out infinite;
    }

    @keyframes ci-pulse {
      50% {
        opacity: 0.3;
      }
    }

    @media (prefers-reduced-motion: reduce) {
      .ci__dot {
        animation: none;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'img',
    '[class]': "'ci ci--' + state()",
    '[attr.aria-label]': 'label()',
    '[attr.title]': 'label() + " (click to open)"',
  },
})
export class CiStatus {

  readonly state = input.required<CIState>();

  protected readonly states = CIState;
  protected readonly label = computed(() => LABELS[this.state()]);
}
