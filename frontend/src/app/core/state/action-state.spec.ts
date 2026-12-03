import { describe, expect, it } from 'vitest';

import { AppError } from '../wails/app-error';
import { ActionState } from './action-state';
import { ToastStore } from './toast-store';

describe('ActionState', () => {

  it('is bezig tijdens de actie en geeft de uitkomst terug', async () => {

    const action = new ActionState();
    let during = false;

    const result = await action.run(() => {
      during = action.busy();

      return Promise.resolve(42);
    });

    expect(during).toBe(true);
    expect(action.busy()).toBe(false);
    expect(result).toEqual({ ok: true, value: 42 });
    expect(action.error()).toBeNull();
  });

  it('bewaart de fout en wist hem bij de volgende actie', async () => {

    const action = new ActionState();
    const failed = await action.run(() => Promise.reject(new AppError('conflict', 'a.txt')));

    expect(failed.ok).toBe(false);
    expect(action.error()?.code).toBe('conflict');
    expect(action.busy()).toBe(false);

    await action.run(() => Promise.resolve());

    expect(action.error()).toBeNull();
  });

  it('zet na reset de fout van een nog lopende actie niet meer neer', async () => {

    const action = new ActionState();
    let fail: (error: Error) => void = () => undefined;
    const running = action.run(() => new Promise<void>((_resolve, reject) => (fail = reject)));

    action.reset();
    expect(action.busy()).toBe(false);
    fail(new AppError('conflict', 'a.txt'));
    await running;

    expect(action.error()).toBeNull();
  });

  it('zet de fout in een toast als hij een ToastStore heeft', async () => {

    const toasts = new ToastStore();
    const action = ActionState.toasting(toasts);

    await action.run(() => Promise.reject(new AppError('conflict', 'a.txt')));

    expect(action.error()).toBeNull();
    expect(toasts.toasts()).toEqual([expect.objectContaining({ kind: 'error', detail: 'a.txt' })]);

    await action.run(() => Promise.reject(new AppError('cancelled', '')), { report: (error) => error.code !== 'cancelled' });

    expect(toasts.toasts()).toHaveLength(1);
  });

  it('laat een fout die de aanroeper zelf afhandelt buiten beeld', async () => {

    const action = new ActionState();
    const failed = await action.run(() => Promise.reject(new AppError('cancelled', '')), { report: (error) => error.code !== 'cancelled' });

    expect(failed).toMatchObject({ ok: false });
    expect(action.error()).toBeNull();
  });

  it('doet `after` pas als busy weer uit staat, ook na een fout', async () => {

    const action = new ActionState();
    const seen: boolean[] = [];

    await action.run(() => Promise.reject(new AppError('internal', '')), { after: () => void seen.push(action.busy()) });

    expect(seen).toEqual([false]);
  });

  it('wist de fout met clear', async () => {

    const action = new ActionState();

    await action.run(() => Promise.reject(new AppError('internal', '')));
    action.clear();

    expect(action.error()).toBeNull();
  });

  it('laat een fout in `after` het resultaat niet vervangen', async () => {

    const action = new ActionState();

    const result = await action.run(() => Promise.resolve(7), { after: () => Promise.reject(new Error('refresh')) });

    expect(result).toEqual({ ok: true, value: 7 });
  });
});
