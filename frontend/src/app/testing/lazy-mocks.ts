/** Per eigenschap de functie die de waarde maakt. */
export type Factories<T> = { [K in keyof T]: () => T[K] };

/**
 * Zet op `target` de eigenschappen van `factories`, en maakt elke waarde pas bij het eerste gebruik; daarna blijft het dezelfde.
 *
 * Voor de nep-backend: die heeft honderden methodes en een test gebruikt er een handvol. Vitest onthoudt elke `vi.fn` zolang de worker
 * leeft (voor `vi.resetAllMocks`), en met `isolate: false` is dat de hele suite. Alle methodes vooraf maken kostte per test ruim
 * 2 MB die nooit meer vrijkwam, tot de worker in CI zonder geheugen zat.
 */
export function lazyMocks<T extends object, E extends object>(factories: Factories<T>, target: E): T & E {

  for (const key of Object.keys(factories) as (keyof T & string)[]) {
    const define = (value: unknown): void => {

      Object.defineProperty(target, key, { configurable: true, enumerable: true, writable: true, value });
    };

    Object.defineProperty(target, key, {
      configurable: true,
      enumerable: true,
      get: () => {
        const value = factories[key]();

        define(value);

        return value;
      },
      set: define,
    });
  }

  return target as T & E;
}
