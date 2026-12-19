import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TOAST_CLOSE_MS, ToastStore } from '../../core/state/toast-store';
import { ErrorBanner } from './error-banner';
import { heldToast, pageName } from './held-toast';
import { ToastViewport } from './toast-viewport';

@Component({
  imports: [ErrorBanner, ToastViewport],
  template: `
    @if (failed()) {
      <app-error-banner message="Git returned an error." detail="cannot lock ref" (dismissed)="dismissed = dismissed + 1">
        <button type="button" class="retry">Let Claude fix this</button>
      </app-error-banner>
    }
    <app-toast-viewport />
  `,
})
class Page {
  readonly failed = signal(true);
  dismissed = 0;
}

/** Een aanbod zoals UndoOffer het vasthoudt: een key per actie. */
@Component({
  imports: [ToastViewport],
  template: `<app-toast-viewport />`,
})
class Offer {
  readonly key = signal('a');
  readonly text = signal('Deleted branch "oud".');

  constructor() {

    heldToast(() => ({ kind: 'info', title: null, message: this.text(), key: this.key() }));
  }
}

describe('ToastViewport', () => {
  let store: ToastStore;

  // Synchroon renderen: whenStable wacht op een timer van Angular, en die loopt met nep-timers nooit af.
  function setup(): { root: HTMLElement; render: () => void } {

    const fixture = TestBed.createComponent(ToastViewport);

    store = TestBed.inject(ToastStore);
    fixture.detectChanges();

    return { root: fixture.nativeElement as HTMLElement, render: () => fixture.detectChanges() };
  }

  afterEach(() => vi.useRealTimers());

  it('toont een fout als alert, met titel en melding', () => {
    const { root, render } = setup();

    store.error('No microphone was found. Connect one and try again.', { title: 'Dictation failed' });
    render();

    const toast = root.querySelector('app-toast-item') as HTMLElement;

    expect(toast.getAttribute('role')).toBe('alert');
    expect(toast.textContent).toContain('Dictation failed');
    expect(toast.textContent).toContain('No microphone was found.');
    expect(toast.querySelector('.toast__detail')).toBeNull();
  });

  it('toont wat git erbij zei onder de melding', () => {
    const { root, render } = setup();

    store.error('Git refused the push.', { detail: 'rejected: main -> main (fetch first)' });
    render();

    // Canvas D51: ingeklapt tot je erom vraagt.
    expect(root.querySelector('.toast__detail')).toBeNull();
    (root.querySelector('.toast__fold') as HTMLButtonElement).click();
    render();

    expect(root.querySelector('.toast__detail')?.textContent).toBe('rejected: main -> main (fetch first)');
    expect(root.querySelector('.toast__fold')?.textContent?.trim()).toBe('Hide the details');
  });

  it('sluit een melding met het kruisje', () => {
    vi.useFakeTimers();

    const { root, render } = setup();

    store.error('No microphone was found.');
    render();

    (root.querySelector('app-toast-item button') as HTMLButtonElement).click();
    vi.advanceTimersByTime(TOAST_CLOSE_MS);
    render();

    expect(store.toasts()).toEqual([]);
    expect(root.querySelector('app-toast-item')).toBeNull();
  });

  it('sluit een melding met Escape', () => {
    const { root, render } = setup();

    store.error('No microphone was found.');
    render();

    root.querySelector('app-toast-item')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

    expect(store.toasts()[0].closing).toBe(true);
  });

  it('laat een fout staan, maar een succes verdwijnt vanzelf', () => {
    vi.useFakeTimers();

    const { render } = setup();

    store.error('No microphone was found.');
    store.success('Pushed');
    render();

    vi.advanceTimersByTime(60_000);
    render();

    expect(store.toasts().map((toast) => [toast.message, toast.closing])).toEqual([['No microphone was found.', false]]);
  });

  it('zet met F8 de focus op de meldingen', () => {
    const { root, render } = setup();

    store.error('No microphone was found.');
    render();

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'F8' }));

    expect(document.activeElement).toBe(root.querySelector('app-toast-item'));
  });

  describe('meldingen die een pagina vasthoudt (canvas D51)', () => {
    it('zet een fout van de pagina rechtsonder, met zijn knoppen, en niet meer in de pagina', () => {
      const fixture = TestBed.createComponent(Page);
      const root = fixture.nativeElement as HTMLElement;

      fixture.detectChanges();
      fixture.detectChanges();

      const toast = root.querySelector('app-toast-item') as HTMLElement;

      expect(root.querySelector('.banner')).toBeNull();
      expect(toast.getAttribute('data-kind')).toBe('error');
      expect(toast.querySelector('.toast__title')?.textContent).toBe('Git returned an error.');
      expect(toast.querySelector('.toast__actions .retry')?.textContent).toBe('Let Claude fix this');

      // De fout is weg: de melding ook.
      fixture.componentInstance.failed.set(false);
      fixture.detectChanges();

      expect(root.querySelector('app-toast-item')).toBeNull();
    });

    it('legt een gesloten fout weg in de statusbalk, zet hem terug, en vergeet hem met Dismiss', () => {
      const fixture = TestBed.createComponent(Page);
      const root = fixture.nativeElement as HTMLElement;
      const toasts = TestBed.inject(ToastStore);

      fixture.detectChanges();
      fixture.detectChanges();
      (root.querySelector('.toast__close') as HTMLButtonElement).click();
      fixture.detectChanges();

      expect(root.querySelector('app-toast-item')).toBeNull();
      expect(toasts.kept().map((toast) => toast.title)).toEqual(['Git returned an error.']);

      toasts.reveal(toasts.kept()[0].id);
      fixture.detectChanges();
      expect(root.querySelector('app-toast-item .toast__title')?.textContent).toBe('Git returned an error.');
      expect(toasts.kept()).toEqual([]);

      (root.querySelector('.toast__close') as HTMLButtonElement).click();
      toasts.dismiss(toasts.kept()[0].id);
      fixture.detectChanges();

      expect(fixture.componentInstance.dismissed).toBe(1);
      expect(toasts.kept()).toEqual([]);
    });

    it('telt een vastgehouden melding niet mee bij het maximum, en houdt hem tot hij losgelaten wordt', () => {
      const { render } = setup();
      const held = store.hold({ kind: 'warning', title: 'Git LFS is not installed', message: '' });

      for (let index = 0; index < 6; index++) {
        store.success(`Done ${index}`);
      }

      render();

      expect(store.toasts().map((toast) => toast.title ?? toast.message)).toEqual(['Git LFS is not installed', 'Done 3', 'Done 4', 'Done 5']);
      expect(store.toasts()[0].timeout).toBe(0);

      store.release(held);
      expect(store.toasts().map((toast) => toast.message)).toEqual(['Done 3', 'Done 4', 'Done 5']);
    });

    it('laat een vastgehouden melding met timeout vanzelf gaan, maar niet zolang de muis erop staat', () => {
      vi.useFakeTimers();

      const { root, render } = setup();
      const forgotten = vi.fn();

      store.hold({ kind: 'info', title: null, message: 'Deleted branch "oud".', timeout: 30_000, forget: true }, forgotten);
      render();

      root.querySelector('.toasts')?.dispatchEvent(new MouseEvent('mouseenter'));
      render();
      vi.advanceTimersByTime(60_000);
      expect(store.toasts().map((toast) => toast.message)).toEqual(['Deleted branch "oud".']);

      root.querySelector('.toasts')?.dispatchEvent(new MouseEvent('mouseleave'));
      render();
      vi.advanceTimersByTime(29_999);
      expect(forgotten).not.toHaveBeenCalled();

      vi.advanceTimersByTime(1);
      render();

      // Vergeten, niet weggelegd: niets in de statusbalk.
      expect(forgotten).toHaveBeenCalledTimes(1);
      expect(store.toasts()).toEqual([]);
      expect(store.kept()).toEqual([]);
    });

    it('maakt bij een andere key een nieuwe melding, en werkt bij dezelfde key de oude bij', () => {
      const fixture = TestBed.createComponent(Offer);
      const toasts = TestBed.inject(ToastStore);

      // De tweede ronde: pas als de viewport er is, houdt heldToast de melding vast.
      fixture.detectChanges();
      fixture.detectChanges();

      const first = toasts.toasts()[0];

      fixture.componentInstance.text.set('Picked fix-2.');
      fixture.detectChanges();

      expect(toasts.toasts().map((toast) => [toast.id, toast.message])).toEqual([[first.id, 'Picked fix-2.']]);

      fixture.componentInstance.key.set('b');
      fixture.detectChanges();

      expect(toasts.toasts()).toHaveLength(1);
      expect(toasts.toasts()[0].id).not.toBe(first.id);
    });

    it('noemt de pagina waar een melding vandaan komt', () => {
      expect(pageName('/history?view=all')).toBe('History');
      expect(pageName('/dossiers/review?worktree=x')).toBe('Dossiers');
      expect(pageName('/')).toBe('');
    });
  });
});
