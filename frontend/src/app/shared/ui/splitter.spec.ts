import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { Splitter } from './splitter';

@Component({
  imports: [Splitter],
  template: `<div appSplitter [(size)]="width" [min]="100" [max]="300" aria-label="Breedte"></div>`,
})
class Host {

  readonly width = signal(200);
}

@Component({
  imports: [Splitter],
  template: `<div appSplitter orientation="horizontal" [(size)]="height" [min]="100" [max]="300" aria-label="Hoogte"></div>`,
})
class HorizontalHost {

  readonly height = signal(200);
}

@Component({
  imports: [Splitter],
  template: `<div appSplitter [after]="true" [(size)]="width" [min]="100" [max]="300" aria-label="Breedte van het paneel rechts"></div>`,
})
class AfterHost {

  readonly width = signal(200);
}

describe('Splitter', () => {
  async function setup(): Promise<{ host: Host; element: HTMLElement }> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    return { host: fixture.componentInstance, element: root.querySelector('[appSplitter]') as HTMLElement };
  }

  function press(element: HTMLElement, key: string): void {

    element.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
  }

  it('is een toegankelijke scheiding', async () => {
    const { element } = await setup();

    expect(element.getAttribute('role')).toBe('separator');
    expect(element.getAttribute('aria-valuenow')).toBe('200');
    expect(element.getAttribute('aria-valuemin')).toBe('100');
    expect(element.getAttribute('aria-valuemax')).toBe('300');
    expect(element.tabIndex).toBe(0);
  });

  it('verschuift met de pijltoetsen', async () => {
    const { host, element } = await setup();

    press(element, 'ArrowRight');
    expect(host.width()).toBe(216);

    press(element, 'ArrowLeft');
    press(element, 'ArrowLeft');
    expect(host.width()).toBe(184);
  });

  it('gebruikt pijl omhoog en omlaag als hij horizontaal ligt', async () => {
    const fixture = TestBed.createComponent(HorizontalHost);

    await fixture.whenStable();

    const element = (fixture.nativeElement as HTMLElement).querySelector('[appSplitter]') as HTMLElement;

    expect(element.getAttribute('aria-orientation')).toBe('horizontal');
    expect(element.classList).toContain('splitter--horizontal');

    press(element, 'ArrowDown');
    expect(fixture.componentInstance.height()).toBe(216);

    press(element, 'ArrowRight');
    expect(fixture.componentInstance.height()).toBe(216);
  });

  it('maakt met after het paneel rechts breder als de lijn naar links gaat', async () => {
    const fixture = TestBed.createComponent(AfterHost);

    await fixture.whenStable();

    const element = (fixture.nativeElement as HTMLElement).querySelector('[appSplitter]') as HTMLElement;

    press(element, 'ArrowLeft');
    expect(fixture.componentInstance.width()).toBe(216);

    press(element, 'ArrowRight');
    press(element, 'ArrowRight');
    expect(fixture.componentInstance.width()).toBe(184);
  });

  it('blijft binnen minimum en maximum', async () => {
    const { host, element } = await setup();

    press(element, 'End');
    expect(host.width()).toBe(300);

    press(element, 'ArrowRight');
    expect(host.width()).toBe(300);

    press(element, 'Home');
    expect(host.width()).toBe(100);
  });
});
