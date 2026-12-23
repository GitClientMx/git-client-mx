import { SingleFlight } from './single-flight';

/** Een taak waarvan de test elke ronde zelf laat aflopen. */
function rounds(): { task: () => Promise<void>; calls: () => number; finish: () => void } {

  const open: (() => void)[] = [];
  let calls = 0;

  return {
    task: () => {
      calls++;

      return new Promise<void>((resolve) => open.push(resolve));
    },
    calls: () => calls,
    finish: () => open.shift()?.(),
  };
}

describe('SingleFlight', () => {

  it('doet na een lopende ronde precies één extra ronde, hoe vaak er ook gevraagd werd', async () => {

    const { task, calls, finish } = rounds();
    const flight = new SingleFlight(task);
    const first = flight.run();
    const second = flight.run();
    const third = flight.run();

    expect(second).toBe(first);
    expect(third).toBe(first);
    expect(calls()).toBe(1);

    finish();
    await vi.waitFor(() => expect(calls()).toBe(2));
    expect(flight.running).toBe(true);

    finish();
    await first;

    expect(calls()).toBe(2);
    expect(flight.running).toBe(false);
  });

  it('begint na reset meteen een nieuwe ronde, en de oude vraagt geen extra ronde meer', async () => {

    const { task, calls, finish } = rounds();
    const flight = new SingleFlight(task);
    const old = flight.run();

    void flight.run();
    flight.reset();

    const fresh = flight.run();

    expect(fresh).not.toBe(old);
    expect(calls()).toBe(2);

    finish();
    await old;
    finish();
    await fresh;

    expect(calls()).toBe(2);
    expect(flight.running).toBe(false);
  });

  it('stopt bij een fout, en een volgende run begint opnieuw', async () => {

    let fail = true;
    const flight = new SingleFlight(() => (fail ? Promise.reject(new Error('stuk')) : Promise.resolve()));

    await expect(flight.run()).rejects.toThrow('stuk');
    expect(flight.running).toBe(false);

    fail = false;
    await expect(flight.run()).resolves.toBeUndefined();
  });
});
