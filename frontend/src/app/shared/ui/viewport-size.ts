import { CdkVirtualScrollViewport } from '@angular/cdk/scrolling';
import { DestroyRef, Directive, ElementRef, inject, output } from '@angular/core';

/**
 * Laat een CDK virtual-scroll-viewport meegroeien met zijn element.
 *
 * De viewport meet zijn hoogte alleen bij het starten en als het venster van grootte verandert.
 * Sleept de gebruiker een splitter, dan verandert alleen het element, en blijft de viewport
 * evenveel rijen tekenen als voor de oude hoogte: eronder blijft het leeg. Een ResizeObserver
 * vangt dat, en laat de viewport opnieuw meten (hooguit één keer per frame).
 */
@Directive({ selector: 'cdk-virtual-scroll-viewport[appViewportSize]' })
export class ViewportSize {

  /** Na elke nieuwe meting, voor wie meer moet laden als er ruimte bijkomt. */
  readonly viewportResize = output();

  constructor() {

    const viewport = inject(CdkVirtualScrollViewport);
    const element = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

    // Niet in elke omgeving (jsdom); daar meet de viewport zoals hij altijd deed.
    if (typeof ResizeObserver === 'undefined') {
      return;
    }

    let frame = 0;
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        viewport.checkViewportSize();
        this.viewportResize.emit();
      });
    });

    observer.observe(element);
    inject(DestroyRef).onDestroy(() => {
      observer.disconnect();
      cancelAnimationFrame(frame);
    });
  }
}
