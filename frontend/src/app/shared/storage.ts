import { WritableSignal, effect, signal } from '@angular/core';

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

/**
 * Een signal dat onthouden wordt: begint met wat `parse` van de bewaarde tekst maakt (`null` als er niets is) en bewaart elke
 * nieuwe waarde via `format`. Alleen in een injectiecontext te maken, zoals een veldinitialisatie.
 */
export function storedSignal<T>(key: string, parse: (stored: string | null) => T, format: (value: T) => string | null = String): WritableSignal<T> {

  const value = signal(parse(readStored(key)));

  effect(() => writeStored(key, format(value())));

  return value;
}

/** Een onthouden aan/uit; `fallback` als er niets (geldigs) bewaard is. */
export function storedFlag(key: string, fallback: boolean): WritableSignal<boolean> {

  return storedSignal(key, (stored) => (fallback ? stored !== 'false' : stored === 'true'));
}

/** Een onthouden getal, zoals een breedte; `fallback` als er niets (geldigs, niet nul) bewaard is. */
export function storedNumber(key: string, fallback: number): WritableSignal<number> {

  return storedSignal(key, (stored) => Number(stored) || fallback);
}

/** Een onthouden tekst; leeg als er niets bewaard is. */
export function storedText(key: string): WritableSignal<string> {

  return storedSignal(key, (stored) => stored ?? '', (value) => value);
}
