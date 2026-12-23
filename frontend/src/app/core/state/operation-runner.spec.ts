import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { Operation } from '../wails/backend';
import { OperationRunner } from './operation-runner';

/** Een operatie die de test zelf laat aflopen. */
function controlled<T>(): { operation: Operation<T>; cancel: () => void; resolve: (value: T) => void; reject: (error: unknown) => void } {

  let resolve: (value: T) => void = () => undefined;
  let reject: (error: unknown) => void = () => undefined;
  const result = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  const cancel = vi.fn(() => reject(new AppError('cancelled', 'canceled')));

  return { operation: { result, cancel }, cancel, resolve, reject };
}

describe('OperationRunner', () => {

  function create(): OperationRunner {

    return TestBed.runInInjectionContext(() => new OperationRunner());
  }

  it('geeft wat de operatie opleverde en staat tussendoor op running', async () => {

    const runner = create();
    const { operation, resolve } = controlled<string>();
    const done = runner.run(() => operation);

    expect(runner.running()).toBe(true);
    resolve('klaar');

    expect(await done).toEqual({ ok: true, value: 'klaar' });
    expect(runner.running()).toBe(false);
  });

  it('annuleert de vorige bij een nieuwe, en alleen de nieuwe telt', async () => {

    const runner = create();
    const first = controlled<string>();
    const second = controlled<string>();
    const old = runner.run(() => first.operation);
    const next = runner.run(() => second.operation);

    expect(first.cancel).toHaveBeenCalled();
    expect(runner.running()).toBe(true);

    second.resolve('nieuw');

    expect(await old).toEqual({ ok: false, error: null });
    expect(await next).toEqual({ ok: true, value: 'nieuw' });
    expect(runner.running()).toBe(false);
  });

  it('telt een antwoord na cancel() niet meer, en is meteen niet meer running', async () => {

    const runner = create();
    const { operation, resolve } = controlled<string>();
    const done = runner.run(() => operation);

    runner.cancel();
    expect(runner.running()).toBe(false);
    resolve('te laat');

    expect(await done).toEqual({ ok: false, error: null });
  });

  it('geeft een fout door, maar een annulering door git niet', async () => {

    const runner = create();
    const failing = controlled<string>();
    const failed = runner.run(() => failing.operation);

    failing.reject(new AppError('unknown', 'stuk'));
    expect(await failed).toMatchObject({ ok: false, error: { code: 'unknown' } });

    const cancelled = controlled<string>();
    const stopped = runner.run(() => cancelled.operation);

    cancelled.reject(new AppError('cancelled', 'canceled'));
    expect(await stopped).toEqual({ ok: false, error: null });
  });

  it('annuleert wat loopt als de component opgeruimd wordt', () => {

    const { operation, cancel } = controlled<string>();

    @Component({ template: '' })
    class Host {
      readonly runner = new OperationRunner();

      constructor() {

        void this.runner.run(() => operation);
      }
    }

    const fixture = TestBed.createComponent(Host);

    fixture.destroy();

    expect(cancel).toHaveBeenCalled();
  });
});
