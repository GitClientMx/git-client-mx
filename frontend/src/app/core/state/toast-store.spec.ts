import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { describeError } from '../wails/error-messages';
import { MAX_TOASTS, TOAST_CLOSE_MS, ToastStore } from './toast-store';

describe('ToastStore', () => {
  let store: ToastStore;

  beforeEach(() => {
    store = TestBed.inject(ToastStore);
  });

  afterEach(() => vi.useRealTimers());

  it('laat een fout staan tot je hem sluit, en een succes een paar tellen', () => {
    store.error('No microphone was found.', { title: 'Dictation failed' });
    store.success('Pushed');

    const [error, success] = store.toasts();

    expect(error).toMatchObject({ kind: 'error', title: 'Dictation failed', message: 'No microphone was found.', detail: '', timeout: 0 });
    expect(success).toMatchObject({ kind: 'success', title: null, message: 'Pushed' });
    expect(success.timeout).toBeGreaterThan(0);
  });

  it('zet een fout van de backend om in de melding van zijn code, met de uitvoer van git als detail', () => {
    store.failure(new AppError('push_rejected', 'rejected: main -> main (fetch first)'), 'Push failed');

    expect(store.toasts()[0]).toMatchObject({
      kind: 'error',
      title: 'Push failed',
      message: describeError(new AppError('push_rejected', '')),
      detail: 'rejected: main -> main (fetch first)',
    });
  });

  it('geeft bij attempt het resultaat, of na een fout null met een toast', async () => {

    expect(await store.attempt(() => Promise.resolve(7))).toBe(7);
    expect(store.toasts()).toEqual([]);

    expect(await store.attempt(() => Promise.reject(new AppError('push_rejected', 'x')), 'Push failed')).toBeNull();
    expect(store.toasts()[0]).toMatchObject({ kind: 'error', title: 'Push failed', detail: 'x' });
  });

  it('ziet dezelfde melding met een ander detail als een andere melding', () => {
    store.error('Push failed', { detail: 'one' });
    store.error('Push failed', { detail: 'two' });

    expect(store.toasts()).toHaveLength(2);
  });

  it('maakt van dezelfde melding twee keer één melding, onderaan', () => {
    store.error('No microphone was found.');
    store.error('Something else');
    store.error('No microphone was found.');

    expect(store.toasts().map((toast) => toast.message)).toEqual(['Something else', 'No microphone was found.']);
  });

  it('houdt er hooguit een paar tegelijk; de oudste gaat weg', () => {
    for (let index = 0; index < MAX_TOASTS + 2; index++) {
      store.error(`Error ${index}`);
    }

    expect(store.toasts()).toHaveLength(MAX_TOASTS);
    expect(store.toasts()[0].message).toBe('Error 2');
  });

  it('laat een gesloten melding eerst wegfaden en haalt hem dan weg', () => {
    vi.useFakeTimers();

    const id = store.error('No microphone was found.');

    store.close(id);
    expect(store.toasts()[0].closing).toBe(true);

    vi.advanceTimersByTime(TOAST_CLOSE_MS);
    expect(store.toasts()).toEqual([]);
  });
});
