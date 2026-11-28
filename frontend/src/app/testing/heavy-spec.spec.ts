import { allowHeavySpec, HEAVY_HOOK_TIMEOUT, HEAVY_TEST_TIMEOUT } from './heavy-spec';

/** De standaard van Vitest voor een test. Staat in niets in deze repository ingesteld, dus dit is wat elke andere spec heeft. */
const VITEST_DEFAULT_TEST_TIMEOUT = 5000;

describe('allowHeavySpec', () => {
  it('laat een test van vóór de aanroep op de standaardgrens: alleen wat erna komt wordt ruimer', ({ task }) => {
    expect(task.timeout).toBe(VITEST_DEFAULT_TEST_TIMEOUT);
  });

  allowHeavySpec();

  it('geeft een test van ná de aanroep de ruimere grens', ({ task }) => {
    expect(task.timeout).toBe(HEAVY_TEST_TIMEOUT);
  });

  it('houdt de grenzen ruim genoeg voor een trage VM, en toch eindig', () => {
    // Twee keer zo traag als een ontwikkelmachine plus de eerste test die lazy chunks laadt: ruim boven de 5 s en 10 s van de standaard.
    expect(HEAVY_TEST_TIMEOUT).toBeGreaterThanOrEqual(3 * VITEST_DEFAULT_TEST_TIMEOUT);
    expect(HEAVY_HOOK_TIMEOUT).toBeGreaterThan(HEAVY_TEST_TIMEOUT);
    // Een hang moet nog opgemerkt worden: geen minuten.
    expect(HEAVY_HOOK_TIMEOUT).toBeLessThanOrEqual(60_000);
  });
});
