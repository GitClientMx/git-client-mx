import { Injector, createEnvironmentInjector, runInInjectionContext, EnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { Poller, Watch } from './poller';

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

  describe('with a hidden window', () => {
    let hidden = false;

    beforeEach(() => {
      hidden = false;
      vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden);
    });

    afterEach(() => {
      vi.restoreAllMocks();
    });

    function setHidden(value: boolean): void {

      hidden = value;
      document.dispatchEvent(new Event('visibilitychange'));
    }

    it('rests while hidden and runs once at once when visible again', () => {
      const work = vi.fn();
      const poller = create();

      poller.every(100, work);
      vi.advanceTimersByTime(200);
      expect(work).toHaveBeenCalledTimes(2);

      setHidden(true);
      vi.advanceTimersByTime(1000);
      expect(work).toHaveBeenCalledTimes(2);
      expect(poller.active).toBe(true);

      setHidden(false);
      expect(work).toHaveBeenCalledTimes(3);

      vi.advanceTimersByTime(100);
      expect(work).toHaveBeenCalledTimes(4);
    });

    it('does not start when it is asked to repeat while hidden', () => {
      const work = vi.fn();
      const poller = create();

      hidden = true;
      poller.every(100, work);
      vi.advanceTimersByTime(1000);
      expect(work).not.toHaveBeenCalled();

      setHidden(false);
      expect(work).toHaveBeenCalledTimes(1);
    });

    it('keeps repeating when the work throws as the window shows again', () => {
      const work = vi.fn().mockImplementationOnce(() => {
        throw new Error('boom');
      });
      const poller = create();
      const absorb = (event: ErrorEvent): void => event.preventDefault();

      window.addEventListener('error', absorb);
      poller.every(100, work);
      setHidden(true);
      setHidden(false);
      window.removeEventListener('error', absorb);

      vi.advanceTimersByTime(100);
      expect(work).toHaveBeenCalledTimes(2);
    });

    it('stays stopped after stop, also when the window shows again', () => {
      const work = vi.fn();
      const poller = create();

      poller.every(100, work);
      setHidden(true);
      poller.stop();
      setHidden(false);
      vi.advanceTimersByTime(1000);

      expect(work).not.toHaveBeenCalled();
    });
  });
});

describe('Watch', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('runs at once and then repeatedly while someone watches', () => {
    const work = vi.fn();
    const watch = TestBed.runInInjectionContext(() => new Watch(100, work));

    expect(watch.active).toBe(false);

    const stop = watch.start();

    expect(watch.active).toBe(true);
    expect(work).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(250);
    expect(work).toHaveBeenCalledTimes(3);

    stop();
    expect(watch.active).toBe(false);
    vi.advanceTimersByTime(1000);
    expect(work).toHaveBeenCalledTimes(3);
  });

  it('waits for the window to show before the first run when it is hidden', () => {
    let hidden = true;

    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden);

    const work = vi.fn();
    const watch = TestBed.runInInjectionContext(() => new Watch(100, work));

    watch.start();
    vi.advanceTimersByTime(1000);
    expect(work).not.toHaveBeenCalled();

    hidden = false;
    document.dispatchEvent(new Event('visibilitychange'));
    expect(work).toHaveBeenCalledTimes(1);

    vi.restoreAllMocks();
  });

  it('keeps running until the last watcher leaves, and counts a stop only once', () => {
    const work = vi.fn();
    const watch = TestBed.runInInjectionContext(() => new Watch(100, work));
    const first = watch.start();
    const second = watch.start();

    first();
    first();
    expect(watch.active).toBe(true);

    vi.advanceTimersByTime(100);
    expect(work).toHaveBeenCalledTimes(3);

    second();
    expect(watch.active).toBe(false);
  });
});
