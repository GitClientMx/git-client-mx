import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import { Icon, IconName } from '../ui/icon';
import { DossierTone } from './dossier-kind';

/**
 * Eén kaart in het bewijs van een dossier: een gekleurd icoon, een kop en één zin uitleg (de
 * inhoud). Knoppen bij de kaart krijgen het attribuut `evidenceActions` en komen onder de uitleg.
 */
@Component({
  selector: 'app-evidence-card',
  imports: [Icon],
  template: `
    <span class="icon" [class]="'icon--' + tone()" aria-hidden="true">
      <app-icon [name]="icon()" [size]="14" />
    </span>
    <span class="body">
      <span class="heading">{{ heading() }}</span>
      <span class="detail"><ng-content /></span>
      <span class="actions"><ng-content select="[evidenceActions]" /></span>
    </span>
  `,
  styles: `
    :host {
      display: flex;
      gap: 10px;
      padding: var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-card);
    }

    .icon {
      display: flex;
      flex: 0 0 28px;
      align-items: center;
      justify-content: center;
      height: 28px;
      border-radius: var(--radius-md);

      @each $tone in accent, success, warning, danger {
        &--#{$tone} {
          background: color-mix(in srgb, var(--color-#{$tone}) 12%, transparent);
          color: var(--color-#{$tone});
        }
      }

      &--muted {
        background: var(--color-bg-sunken);
        color: var(--color-text-muted);
      }
    }

    .body {
      display: flex;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
    }

    .heading {
      font-weight: 600;
    }

    .detail {
      color: var(--color-text-muted);
    }

    .actions:not(:empty) {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
      margin-top: var(--space-1);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EvidenceCard {

  readonly icon = input.required<IconName>();
  readonly heading = input.required<string>();
  /** Volgorde in het bewijs: wat tegenhoudt (danger, warning) eerst, dan success, dan muted. */
  readonly tone = input<DossierTone>('muted');
}
