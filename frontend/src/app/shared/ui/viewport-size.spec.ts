import { CdkVirtualScrollViewport, ScrollingModule } from '@angular/cdk/scrolling';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { ViewportSize } from './viewport-size';

@Component({
  imports: [ScrollingModule, ViewportSize],
  template: `
    <cdk-virtual-scroll-viewport appViewportSize itemSize="20" style="height: 200px" (viewportResize)="resized = resized + 1">
      <div *cdkVirtualFor="let item of items">{{ item }}</div>
    </cdk-virtual-scroll-viewport>
  `,
})
class Host {

  readonly items = Array.from({ length: 100 }, (_, i) => i);
  resized = 0;
}

describe('ViewportSize', () => {
  let observed: Element[];
  let notify: () => void;
  let disconnected: boolean;

  beforeEach(() => {
    observed = [];
    disconnected = false;
    vi.stubGlobal(
      'ResizeObserver',
      class {

        constructor(callback: () => void) {

          notify = callback;
        }

        observe(element: Element): void {

          observed.push(element);
        }

        disconnect(): void {

          disconnected = true;
        }
      },
    );
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      callback(0);

      return 1;
    });
  });

  afterEach(() => vi.unstubAllGlobals());

  it('laat de viewport opnieuw meten als zijn element van grootte verandert', async () => {
    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const viewport = fixture.debugElement.children[0].injector.get(CdkVirtualScrollViewport);
    const check = vi.spyOn(viewport, 'checkViewportSize');

    expect(observed).toEqual([(fixture.nativeElement as HTMLElement).querySelector('cdk-virtual-scroll-viewport')]);

    notify();

    expect(check).toHaveBeenCalledTimes(1);
    expect(fixture.componentInstance.resized).toBe(1);

    fixture.destroy();
    expect(disconnected).toBe(true);
  });
});
