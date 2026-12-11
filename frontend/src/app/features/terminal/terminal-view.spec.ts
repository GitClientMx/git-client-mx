import { ComponentFixture, TestBed } from '@angular/core/testing';
import { FitAddon } from '@xterm/addon-fit';
import { Terminal as Xterm } from '@xterm/xterm';

import { TerminalStore } from '../../core/state/terminal-store';
import { createFakeBackend, provideFakeBackend, terminal } from '../../testing/fake-backend';
import { TerminalView } from './terminal-view';

describe('TerminalView', () => {
  /** De frames die wachten; de test bepaalt zelf wanneer de browser tekent. */
  let frames: Map<number, FrameRequestCallback>;
  let resized: () => void;
  let focus: ReturnType<typeof vi.fn<() => void>>;

  beforeEach(() => {
    localStorage.clear();
    frames = new Map();
    let next = 0;

    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      frames.set(++next, callback);

      return next;
    });
    vi.stubGlobal('cancelAnimationFrame', (id: number) => frames.delete(id));
    vi.stubGlobal('ResizeObserver', class {

      constructor(callback: () => void) {

        resized = callback;
      }

      observe(): void {}

      disconnect(): void {}
    });

    // jsdom kent geen matchMedia en tekent niets: xterm.js blijft dus dicht en krijgt geen maat.
    vi.stubGlobal('matchMedia', () => ({ addEventListener: vi.fn(), removeEventListener: vi.fn() }));
    vi.spyOn(Xterm.prototype, 'open').mockImplementation(() => {});
    vi.spyOn(FitAddon.prototype, 'fit').mockImplementation(() => {});
    focus = vi.fn<() => void>();
    vi.spyOn(Xterm.prototype, 'focus').mockImplementation(focus);

    TestBed.configureTestingModule({ providers: [provideFakeBackend(createFakeBackend())] });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  function paint(): void {

    const waiting = [...frames.values()];

    frames.clear();

    for (const callback of waiting) {
      callback(0);
    }
  }

  async function render(visible: boolean): Promise<ComponentFixture<TerminalView>> {

    const fixture = TestBed.createComponent(TerminalView);
    const element = fixture.nativeElement as HTMLElement;

    Object.defineProperty(element, 'offsetWidth', { value: 800 });
    Object.defineProperty(element, 'offsetHeight', { value: 300 });
    fixture.componentRef.setInput('terminal', terminal());
    fixture.componentRef.setInput('visible', visible);
    fixture.detectChanges();
    await fixture.whenStable();

    return fixture;
  }

  it('krijgt de focus, ook als een nieuwe maat het wachtende frame vervangt', async () => {
    await render(true);

    resized();
    paint();

    expect(focus).toHaveBeenCalled();
  });

  it('krijgt de focus opnieuw bij een klik op de tab die al actief is', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal());

    const fixture = await render(true);

    paint();
    focus.mockClear();

    store.select('terminal-1');
    await fixture.whenStable();
    paint();

    expect(focus).toHaveBeenCalledTimes(1);
  });

  it('pakt de focus niet bij alleen een nieuwe maat', async () => {
    await render(true);
    paint();
    focus.mockClear();

    resized();
    paint();

    expect(focus).not.toHaveBeenCalled();
  });

  it('pakt de focus niet zolang hij verborgen is', async () => {
    const store = TestBed.inject(TerminalStore);
    const fixture = await render(false);

    store.add(terminal({ id: 'terminal-2' }));
    await fixture.whenStable();
    paint();

    expect(focus).not.toHaveBeenCalled();
  });
});
