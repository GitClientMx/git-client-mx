import { Command } from './command';

/**
 * Zoekt in de commando's: elk woord van de zoekopdracht moet in de naam of de groep staan. Wat
 * met de zoekopdracht begint, staat bovenaan.
 */
export function filterCommands(commands: readonly Command[], query: string): Command[] {

  const words = query.toLowerCase().split(/\s+/).filter((word) => word !== '');

  if (words.length === 0) {
    return [...commands];
  }

  const matches = commands.filter((command) => {
    const text = `${command.label} ${command.group}`.toLowerCase();

    return words.every((word) => text.includes(word));
  });
  const start = words.join(' ');

  return matches.sort((a, b) => Number(b.label.toLowerCase().startsWith(start)) - Number(a.label.toLowerCase().startsWith(start)));
}

/** Hoe ver `query` van het woord in `label` af ligt dat er het meest op lijkt: tikfouten, ook twee letters omgedraaid. */
export function closest(query: string, label: string): number {

  const words = label.toLowerCase().split(/[^a-z0-9]+/).filter((word) => word.length > 1);

  return Math.min(Number.POSITIVE_INFINITY, ...words.map((word) => distance(query, word)));
}

/** De afstand van Damerau-Levenshtein (optimal string alignment): toevoegen, weglaten, vervangen of omdraaien kost 1. */
function distance(a: string, b: string): number {

  const d = Array.from({ length: a.length + 1 }, (_, i) => Array.from({ length: b.length + 1 }, (_, j) => (i === 0 ? j : j === 0 ? i : 0)));

  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1;

      d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + cost);

      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) {
        d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
      }
    }
  }

  return d[a.length][b.length];
}
