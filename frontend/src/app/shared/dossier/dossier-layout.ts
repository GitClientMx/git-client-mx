import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';

import { Icon, IconName } from '../ui/icon';
import { DossierKind, DossierTone, KIND_LOOK } from './dossier-kind';
import { DossierStep } from './dossier-step';
import { DossierStepper } from './dossier-stepper';

/**
 * De vorm van elk dossier: vijf vlakken (docs/ONTWIKKELEN.md, De vijf vlakken). Bovenaan wat
 * het is en de stappen; daaronder de volgorde, het materiaal en het bewijs naast elkaar; onderaan de
 * beslissing. Een dossier vult de vlakken met content projection:
 *
 * ```html
 * <app-dossier-layout kind="review" title="Review rate-limit" [steps]="steps">
 *   <div dossierOrder>…</div>
 *   <div dossierMaterial>…</div>
 *   <div dossierEvidence>…</div>
 *   <div dossierDecision>…</div>
 * </app-dossier-layout>
 * ```
 *
 * De drie kolommen lopen door met `flex-wrap`, zodat ze in een smal venster onder elkaar komen en
 * samen schuiven. Passen ze naast elkaar, dan schuift elk vlak apart: wie bij het bewijs naar beneden
 * gaat, houdt het materiaal in beeld.
 */
@Component({
  selector: 'app-dossier-layout',
  imports: [DossierStepper, Icon, RouterLink],
  template: `
    <header class="head">
      @if (backLink(); as link) {
        <a class="head__back" [routerLink]="link">
          <app-icon name="arrow-left" [size]="16" />
          Dossiers
        </a>
        <span class="head__divider" aria-hidden="true"></span>
      }
      <span class="kind" [class]="'kind--' + look().tone" [title]="look().label">
        <app-icon [name]="look().icon" [size]="15" />
      </span>
      <div class="head__text">
        <span class="head__title-row">
          <h1 class="head__title">{{ title() }}</h1>
          <ng-content select="[dossierBadge]" />
        </span>
        @if (subtitle()) {
          <span class="head__subtitle">{{ subtitle() }}</span>
        }
      </div>
      <span class="head__spacer"></span>
      <app-dossier-stepper [steps]="steps()" />
    </header>

    <div class="body">
      @if (showOrder()) {
        <nav class="order" [attr.aria-label]="orderLabel()">
          <ng-content select="[dossierOrder]" />
        </nav>
      }
      <section class="material" [attr.aria-label]="materialLabel()">
        <ng-content select="[dossierMaterial]" />
      </section>
      <aside class="evidence" aria-label="Evidence">
        <ng-content select="[dossierEvidence]" />
      </aside>
    </div>

    <footer class="decision">
      <ng-content select="[dossierDecision]" />
    </footer>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      min-height: 0;
      background: var(--color-bg-subtle);
      container: dossier / inline-size;
    }

    .head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
      min-height: 60px;
      padding: 10px var(--space-4);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg);

      &__back {
        display: flex;
        align-items: center;
        gap: 6px;
        height: 34px;
        padding: 0 10px 0 6px;
        border-radius: var(--radius-md);
        color: var(--color-text-muted);
        font-weight: 500;
        text-decoration: none;

        &:hover {
          background: var(--color-bg-hover);
          color: var(--color-text);
        }
      }

      &__divider {
        width: 1px;
        height: 24px;
        background: var(--color-border);
      }

      &__text {
        display: flex;
        flex-direction: column;
        min-width: 0;
      }

      &__title-row {
        display: flex;
        align-items: center;
        gap: var(--space-2);
      }

      &__title {
        margin: 0;
        font-size: var(--font-size-lg);
        font-weight: 600;
      }

      &__subtitle {
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
      }

      &__spacer {
        flex: 1 1 24px;
      }
    }

    .kind {
      display: flex;
      align-items: center;
      justify-content: center;
      width: 28px;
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
      flex: 1;
      flex-wrap: wrap;
      align-items: stretch;
      min-height: 0;
      overflow: auto;
    }

    .order {
      display: flex;
      flex: 1 1 280px;
      flex-direction: column;
      gap: var(--space-1);
      max-width: 300px;
      min-width: 0;
      padding: var(--space-4) var(--space-3);
      border-right: 1px solid var(--color-border);
      background: var(--color-bg);
    }

    .material {
      display: flex;
      flex: 999 1 520px;
      flex-direction: column;
      min-width: 0;
      background: var(--color-bg);
    }

    .evidence {
      display: flex;
      flex: 1 1 300px;
      flex-direction: column;
      gap: 10px;
      max-width: 330px;
      min-width: 0;
      padding: var(--space-4);
      border-left: 1px solid var(--color-border);
      background: var(--color-panel);
    }

    // Smal: de volgorde en het bewijs over de hele breedte, boven en onder het materiaal.
    @media (max-width: 1100px) {
      .order,
      .evidence {
        max-width: none;
        border: 0;
      }
    }

    // Vanaf hier passen de drie naast elkaar: de basisbreedtes 280 + 520 + 300. Het gaat om de breedte
    // van het dossier, niet van het venster, want Worktrees heeft er een lijst naast.
    @container dossier (min-width: 1100px) {
      .body {
        flex-wrap: nowrap;
        overflow: hidden;
      }

      .order,
      .material,
      .evidence {
        min-height: 0;
        overflow: auto;
      }
    }

    .decision {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 10px;
      padding: var(--space-3) var(--space-4);
      border-top: 1px solid var(--color-border);
      background: var(--color-bg);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierLayout {

  readonly kind = input.required<DossierKind>();
  readonly title = input.required<string>();
  /** Eén regel onder de titel: branch → basis en de omvang, zoals "4 files, +71 −2". */
  readonly subtitle = input('');
  readonly steps = input.required<DossierStep[]>();
  /** Terug naar de werkbak; `null` voor een dossier binnen een andere pagina, zoals Worktrees. */
  readonly backLink = input<string | null>('/dossiers');
  /** Een ander icoon of een andere toon dan die van de soort, zoals de stand van een agent. */
  readonly icon = input<IconName | null>(null);
  readonly tone = input<DossierTone | null>(null);
  /** Wat de volgorde is, voor schermlezers: "Reading order", "Conflicts", "Today". */
  readonly orderLabel = input('Order');
  readonly materialLabel = input('Material');
  /** Zonder volgorde krijgt het materiaal die breedte erbij, zoals de tijdlijn van een agent. */
  readonly showOrder = input(true);

  protected readonly look = computed(() => {
    const look = KIND_LOOK[this.kind()];

    return { ...look, icon: this.icon() ?? look.icon, tone: this.tone() ?? look.tone };
  });
}
