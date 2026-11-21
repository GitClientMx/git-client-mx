/** De tekst die `internal/redact` op de plek van een weggepoetst geheim zet. */
export const REDACTED_MARKER = '<redacted>';

/** Een stuk tekst, en of het de plek van een weggepoetst geheim is. */
export interface TextSegment {
  text: string;
  redacted: boolean;
}

/**
 * Knipt een tekst in stukken, zodat de weergave elke `<redacted>` kan markeren. De stukken samen
 * zijn precies de tekst: er verdwijnt of verandert niets.
 */
export function splitRedacted(text: string): TextSegment[] {

  const segments: TextSegment[] = [];

  text.split(REDACTED_MARKER).forEach((piece, index) => {
    if (index > 0) {
      segments.push({ text: REDACTED_MARKER, redacted: true });
    }

    if (piece !== '') {
      segments.push({ text: piece, redacted: false });
    }
  });

  return segments;
}
