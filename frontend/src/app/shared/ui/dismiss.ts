import { Dialog } from '@angular/cdk/dialog';
import { Directive, ElementRef, inject, input, output } from '@angular/core';

/**
 * Een uitklappaneel sluiten met een druk ernaast of met Escape. Zet hem op het element dat het paneel én zijn knop
 * omvat, met `[appDismissWhen]` zolang het paneel open is: `<span (appDismiss)="open.set(false)" [appDismissWhen]="open()">`.
 *
 * Escape telt niet als iets anders hem al afhandelde, en niet als er een dialoog boven het paneel staat: een druk sluit
 * zo steeds één laag.
 */
@Directive({
  selector: '[appDismiss]',
  host: {
    '(document:pointerdown)': 'onPointerDown($event)',
    '(document:keydown.escape)': 'onEscape($event)',
  },
})
export class Dismiss {

  /** Of er nu iets te sluiten is. */
  readonly appDismissWhen = input(true);

  readonly appDismiss = output();

  private readonly element = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly dialog = inject(Dialog);

  protected onPointerDown(event: Event): void {

    if (this.appDismissWhen() && !(event.target instanceof Node && this.element.nativeElement.contains(event.target))) {
      this.appDismiss.emit();
    }
  }

  protected onEscape(event: Event): void {

    if (!this.appDismissWhen() || event.defaultPrevented || this.coveredByDialog()) {
      return;
    }

    event.preventDefault();
    this.appDismiss.emit();
  }

  private coveredByDialog(): boolean {

    return this.dialog.openDialogs.length > 0 && this.element.nativeElement.closest('.cdk-overlay-container') === null;
  }
}
