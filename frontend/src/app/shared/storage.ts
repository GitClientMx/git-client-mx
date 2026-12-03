/**
 * localStorage zonder verrassingen. Opslag kan ontbreken of vol zijn; dan geldt een keuze alleen deze sessie, en dat is
 * geen fout die iemand hoeft te zien.
 */

/** De bewaarde tekst, of `null` als er niets is of de opslag niet werkt. */
export function readStored(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

/** Bewaart een tekst; `null` haalt hem weg. */
export function writeStored(key: string, value: string | null): void {

  try {
    if (value === null) {
      localStorage.removeItem(key);
    } else {
      localStorage.setItem(key, value);
    }
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}

/** Wat er als JSON bewaard is; `null` als er niets is of het niet te lezen is. De aanroeper controleert de vorm. */
export function readStoredJson(key: string): unknown {

  try {
    return JSON.parse(readStored(key) ?? 'null') as unknown;
  } catch {
    return null;
  }
}

/** Bewaart een waarde als JSON. */
export function writeStoredJson(key: string, value: unknown): void {

  writeStored(key, JSON.stringify(value));
}
