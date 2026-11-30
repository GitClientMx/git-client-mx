import { TestBed } from '@angular/core/testing';

import { TOAST_CLOSE_MS, ToastStore } from '../../core/state/toast-store';
import { ToastViewport } from './toast-viewport';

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

    expect(root.querySelector('.toast__detail')?.textContent).toBe('rejected: main -> main (fetch first)');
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
});
