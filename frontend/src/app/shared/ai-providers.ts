/** De aanbieders in de cloud die de backend kent (assistant.Clouds), met hun naam voor in een zin. */
export const CLOUD_PROVIDER_NAMES: Readonly<Record<string, string>> = {
  mistral: 'Mistral',
  gemini: 'Google Gemini',
  openai: 'OpenAI',
};

/** De korte namen, voor in een knop of een zin: "Suggest with Gemini", "Mistral found 2 warnings". */
const SHORT_NAMES: Readonly<Record<string, string>> = { claude: 'Claude', mistral: 'Mistral', gemini: 'Gemini', openai: 'OpenAI' };

/** De korte naam van een aanbieder; een onbekende (of geen) is Claude, de standaard. */
export function shortProviderName(provider: string | undefined): string {

  return SHORT_NAMES[provider ?? ''] ?? 'Claude';
}

/** Of een aanroep of prompt naar een aanbieder in de cloud ging (niet Claude, niet het lokale model). */
export function isCloudProvider(provider: string | undefined): boolean {

  return provider !== undefined && Object.hasOwn(CLOUD_PROVIDER_NAMES, provider);
}

/** Of een soort in het commandolog een aanroep van een model is: Claude, het lokale model of een aanbieder in de cloud. */
export function isModelKind(kind: string | undefined): boolean {

  return kind === 'claude' || kind === 'local' || isCloudProvider(kind);
}

/** De naam van wie een tekst kreeg, voor een titel: "Claude", "Local model" of de naam van de aanbieder. */
export function providerName(provider: string | undefined): string {

  if (provider === 'local') {
    return 'Local model';
  }

  return (provider !== undefined && isCloudProvider(provider) ? CLOUD_PROVIDER_NAMES[provider] : undefined) ?? 'Claude';
}
