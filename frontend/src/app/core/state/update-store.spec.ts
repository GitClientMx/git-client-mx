import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, updateRelease, updateStatus } from '../../testing/fake-backend';
import { lastErrorToast, messageOf } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { CHECK_INTERVAL_MS, FIRST_CHECK_MS, UpdateStore } from './update-store';

describe('UpdateStore', () => {
  let backend: FakeBackend;
  let store: UpdateStore;

  beforeEach(() => {
    vi.useFakeTimers();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(UpdateStore);
  });

  afterEach(() => {
    store.stop();
    vi.useRealTimers();
  });

  it('zoekt een halve minuut na het starten, en daarna elke dag', async () => {
    backend.checkForUpdate.mockResolvedValue(updateRelease());

    await store.start();
    expect(backend.checkForUpdate).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(backend.checkForUpdate).toHaveBeenCalledTimes(1);
    expect(store.offer()?.version).toBe('0.2.0');

    await vi.advanceTimersByTimeAsync(CHECK_INTERVAL_MS);
    expect(backend.checkForUpdate).toHaveBeenCalledTimes(2);
  });

  it('zoekt niet vanzelf als het uit staat of de build het niet kan', async () => {
    backend.updateStatus.mockResolvedValue(updateStatus({ automatic: false }));
    await store.start();
    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(backend.checkForUpdate).not.toHaveBeenCalled();

    backend.updateStatus.mockResolvedValue(updateStatus({ supported: false }));
    await store.start();
    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(backend.checkForUpdate).not.toHaveBeenCalled();
  });

  it('meldt een fout alleen bij met de hand zoeken', async () => {
    backend.checkForUpdate.mockRejectedValue(new AppError('update_failed', 'offline'));

    await store.start();
    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(lastErrorToast()).toBeUndefined();

    await store.check(true);
    expect(lastErrorToast()?.message).toBe(messageOf('update_failed'));
  });

  it('meldt een met Later weggeklikte versie niet meer, tot je zelf zoekt', async () => {
    backend.checkForUpdate.mockResolvedValue(updateRelease());

    await store.check();
    store.dismiss();
    expect(store.offer()).toBeNull();
    expect(store.release()?.version).toBe('0.2.0');

    // Ook niet na een herstart.
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(UpdateStore);
    await store.check();
    expect(store.offer()).toBeNull();

    await store.check(true);
    expect(store.offer()?.version).toBe('0.2.0');
  });

  it('zet vanzelf zoeken uit en weer aan', async () => {
    await store.start();
    await store.setAutomatic(false);

    expect(backend.setAutomaticUpdates).toHaveBeenCalledWith(false);
    expect(store.status()?.automatic).toBe(false);
    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(backend.checkForUpdate).not.toHaveBeenCalled();

    await store.setAutomatic(true);
    await vi.advanceTimersByTimeAsync(FIRST_CHECK_MS);
    expect(backend.checkForUpdate).toHaveBeenCalledTimes(1);
  });

  it('installeert, en meldt een verkeerde controlesom', async () => {
    await store.install();
    expect(backend.installUpdate).toHaveBeenCalled();
    expect(store.installing()).toBe(true);

    backend.installUpdate.mockRejectedValue(new AppError('update_checksum', ''));
    await store.install();
    expect(store.installing()).toBe(false);
    expect(store.error()?.code).toBe('update_checksum');
  });
});
