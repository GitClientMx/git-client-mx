import { Injector, createEnvironmentInjector, runInInjectionContext, EnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { Poller } from './poller';

describe('Poller', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  function create(): Poller {

    return TestBed.runInInjectionContext(() => new Poller());
  }

  it('runs the work once after the delay', () => {
    const work = vi.fn();
    const poller = create();

    poller.once(100, work);
    expect(poller.active).toBe(true);

    vi.advanceTimersByTime(99);
    expect(work).not.toHaveBeenCalled();

    vi.advanceTimersByTime(1);
    expect(work).toHaveBeenCalledTimes(1);
    expect(poller.active).toBe(false);

    vi.advanceTimersByTime(1000);
    expect(work).toHaveBeenCalledTimes(1);
  });

  it('replaces what was planned before', () => {
    const first = vi.fn();
    const second = vi.fn();
    const poller = create();

    poller.once(100, first);
    poller.once(100, second);
    vi.advanceTimersByTime(100);

    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
  });

  it('repeats until it is stopped', () => {
    const work = vi.fn();
    const poller = create();

    poller.every(100, work);
    vi.advanceTimersByTime(350);
    expect(work).toHaveBeenCalledTimes(3);

    poller.stop();
    expect(poller.active).toBe(false);
    vi.advanceTimersByTime(1000);
    expect(work).toHaveBeenCalledTimes(3);
  });

  it('lets a once replace an every', () => {
    const repeated = vi.fn();
    const once = vi.fn();
    const poller = create();

    poller.every(100, repeated);
    poller.once(50, once);
    vi.advanceTimersByTime(500);

    expect(repeated).not.toHaveBeenCalled();
    expect(once).toHaveBeenCalledTimes(1);
  });

  it('stops by itself when its owner is destroyed', () => {
    const work = vi.fn();
    const injector = createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
    const poller = runInInjectionContext(injector as Injector, () => new Poller());

    poller.every(100, work);
    injector.destroy();
    vi.advanceTimersByTime(1000);

    expect(work).not.toHaveBeenCalled();
  });
});
