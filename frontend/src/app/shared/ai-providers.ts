/** De aanbieders in de cloud die de backend kent (assistant.Clouds), met hun naam voor in een zin. */
export const CLOUD_PROVIDER_NAMES: Readonly<Record<string, string>> = {
  mistral: 'Mistral',
  gemini: 'Google Gemini',
  openai: 'OpenAI',
};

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
