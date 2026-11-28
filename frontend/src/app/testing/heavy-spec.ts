/** Hoe lang een test van een zware spec mag duren, in milliseconden. De standaard van Vitest is 5000. */
export const HEAVY_TEST_TIMEOUT = 20_000;

/** Hoe lang een hook (beforeEach en dergelijke) van een zware spec mag duren, in milliseconden. De standaard van Vitest is 10000. */
export const HEAVY_HOOK_TIMEOUT = 30_000;

/**
 * Geeft de tests en hooks die ná deze aanroep in het bestand komen een ruimere grens. Aanroepen op het hoogste niveau van het
 * spec-bestand, vóór de eerste describe: de grens wordt vastgelegd op het moment dat een test of hook wordt gedefinieerd.
 *
 * Voor een spec die structureel zwaar is, niet voor een die toevallig traag was. Gemeten in de VM van de merge queue (28 nov. 2026):
 * de eerste test van zo'n bestand laadt lazy chunks (@defer) en rendert grote lijsten in jsdom, en komt op een stille machine al in de
 * buurt van de 5 s; de VM rekent ongeveer twee keer zo traag als een ontwikkelmachine. Zonder ruimte valt zo'n spec bij een beetje
 * tegenwind om, en lijkt dat een willekeurige fout. Een spec die snel wordt gemaakt, haalt zijn aanroep weer weg.
 *
 * Wat hiermee niet verandert: een test die echt hangt, faalt nog steeds, alleen na 20 s in plaats van 5 s.
 */
export function allowHeavySpec(): void {

  vi.setConfig({ testTimeout: HEAVY_TEST_TIMEOUT, hookTimeout: HEAVY_HOOK_TIMEOUT });
}
