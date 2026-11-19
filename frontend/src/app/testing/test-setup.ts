// Voor elke test een lege localStorage: keuzes die de app onthoudt (thema, witruimte, open tabs)
// mogen niet van de ene test naar de andere lekken.
beforeEach(() => localStorage.clear());

// `vi.waitFor` wacht standaard maar 1 s. Specs die op een `@defer`-chunk of op een zware route
// wachten, halen dat niet als de machine belast is (parallelle tests, CI). Wie bewust korter of
// langer wil wachten, geeft zelf een `timeout` mee.
const WAIT_FOR_TIMEOUT_MS = 10_000;
const waitForMetStandaardTimeout = vi.waitFor.bind(vi);

vi.waitFor = ((callback, options) => {
  const eigen = typeof options === 'number' ? { timeout: options } : options;

  return waitForMetStandaardTimeout(callback, { timeout: WAIT_FOR_TIMEOUT_MS, ...eigen });
});
