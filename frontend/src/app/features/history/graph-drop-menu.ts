import { CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, computed, inject, input, output } from '@angular/core';

import { Dismiss } from '../../shared/ui/dismiss';
import { DropAction, GraphDrop, dragLabel, dropChoices } from './graph-drop';

/** Zo dicht bij de rand van het venster schuift het menu terug, in pixels. */
const EDGE = 8;

/**
 * Het kleine menu na het loslaten van een sleep op een branch. Het staat bij de muis; Escape, een klik ernaast of het
 * sluiten van het venster doet niets. Een keuze meldt `choose`, de actie zelf (met zijn bevestiging) is van de pagina.
 */
@Component({
  selector: 'app-graph-drop-menu',
  imports: [CdkMenu, CdkMenuItem],
  template: `
    <div class="menu" cdkMenu role="menu" [attr.aria-label]="'Drop ' + label()">
      <div class="menu__heading" aria-hidden="true">{{ label() }} dropped on {{ drop().target.name }}</div>
      @for (choice of choices(); track choice.action) {
        <button
          type="button"
          class="menu__item"
          cdkMenuItem
          [disabled]="choice.disabled"
          (cdkMenuItemTriggered)="choose.emit(choice.action)"
          (mouseenter)="hover.emit(choice.disabled ? null : choice.action)"
          (focus)="hover.emit(choice.action)"
          (mouseleave)="hover.emit(null)"
          (blur)="hover.emit(null)"
        >
          <span>{{ choice.label }}</span>
          <span class="menu__hint">{{ choice.hint }}</span>
        </button>
      }
    </div>
  `,
  styles: `
    :host {
      position: fixed;
      z-index: 1000;
      left: var(--menu-x);
      top: var(--menu-y);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  // Een druk ernaast of Escape sluit het menu.
  hostDirectives: [Dismiss],
  host: {
    '[style.--menu-x.px]': 'x()',
    '[style.--menu-y.px]': 'y()',
    // Met de focus in het menu handelt cdkMenu Escape al af (preventDefault), en dan doet Dismiss niets.
    '(keydown.escape)': 'closed.emit()',
    '(window:blur)': 'closed.emit()',
  },
})
export class GraphDropMenu {

  readonly drop = input.required<GraphDrop>();
  /** Er loopt al een actie: dan kan er geen nieuwe beginnen. */
  readonly busy = input(false);

  readonly choose = output<DropAction>();
  readonly closed = output();
  /** De keuze die aangewezen wordt, voor de voorvertoning in de graph; `null`: geen. */
  readonly hover = output<DropAction | null>();

  protected readonly label = computed(() => dragLabel(this.drop().source));
  protected readonly choices = computed(() => dropChoices(this.drop(), this.busy()));
  protected readonly x = computed(() => Math.max(EDGE, Math.min(this.drop().x, window.innerWidth - 300)));
  protected readonly y = computed(() => Math.max(EDGE, Math.min(this.drop().y, window.innerHeight - 120)));

  private readonly element = inject<ElementRef<HTMLElement>>(ElementRef);

  constructor() {

    inject(Dismiss).appDismiss.subscribe(() => this.closed.emit());

    // Het toetsenbord werkt meteen: de eerste keuze die kan, heeft de focus.
    afterNextRender(() => this.element.nativeElement.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus());
  }
}
