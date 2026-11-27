/** Iemand die mee aan een commit werkte: komt als trailer Co-authored-by onder het bericht. */
export interface CoAuthorEntry {
  name: string;
  email: string;
  commits: number;
}

/** Hoe een mede-auteur in de lijst en de invoer staat: `Naam <e-mail>`. */
export function formatCoAuthor(author: Pick<CoAuthorEntry, 'name' | 'email'>): string {

  return `${author.name} <${author.email}>`;
}

/**
 * Leest wat de gebruiker typte: `Naam <e-mail>`, of alleen een e-mailadres of naam die bij een
 * suggestie hoort. `null` als er geen geldige naam met e-mailadres uit komt.
 */
export function parseCoAuthor(text: string, known: readonly CoAuthorEntry[]): CoAuthorEntry | null {

  const value = text.trim();
  const match = /^(.*?)\s*<([^<>\s]+@[^<>\s]+)>$/.exec(value);

  if (match !== null && match[1].trim() !== '') {
    return { name: match[1].trim(), email: match[2], commits: 0 };
  }

  const lower = value.toLowerCase();
  const found = known.find((author) => author.email.toLowerCase() === lower || author.name.toLowerCase() === lower);

  return found === undefined ? null : { ...found };
}

/** Voegt lijsten samen op e-mailadres (hoofdletters tellen niet): wie eerder staat, blijft voorop. */
export function mergeCoAuthors(...lists: readonly (readonly CoAuthorEntry[])[]): CoAuthorEntry[] {

  const seen = new Set<string>();
  const merged: CoAuthorEntry[] = [];

  for (const author of lists.flat()) {
    const key = author.email.toLowerCase();

    if (!seen.has(key)) {
      seen.add(key);
      merged.push(author);
    }
  }

  return merged;
}
