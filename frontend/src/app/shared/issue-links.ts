/** Wat de weergave nodig heeft om verwijzingen naar issues klikbaar te maken (`IssueLinks` in Go). */
export interface IssueLinkConfig {
  /** Sjabloon voor `#123` bij de forge van de remote, met `{id}`; leeg zonder forge. */
  forgeUrl: string;
  /** Trackers buiten de forge, voor sleutels als `PROJ-45`. */
  trackers: readonly { prefix: string; url: string }[];
}

/** Een stuk tekst, met een adres als het een verwijzing naar een issue is. */
export interface LinkPart {
  text: string;
  url?: string;
}

/** Tekens die in een reguliere expressie iets betekenen. */
const SPECIAL = /[.*+?^${}()|[\]\\]/g;

/**
 * Knipt tekst in stukken en geeft elke verwijzing naar een issue een adres: `#123` volgens het sjabloon van de forge, en
 * `PREFIX-45` volgens het sjabloon van de tracker met dat voorvoegsel. Een `#` midden in een woord, een adres of een
 * kleurcode (`a#1`, `/#2`) is geen verwijzing, en een sleutel van een tracker die niet is ingesteld ook niet.
 */
export function linkIssues(text: string, config: IssueLinkConfig): LinkPart[] {

  const trackers = new Map(config.trackers.map((tracker) => [tracker.prefix.toUpperCase(), tracker.url]));
  const alternatives: string[] = [];

  if (config.forgeUrl !== '') {
    alternatives.push(String.raw`(?<![\w&/#])#(?<number>\d{1,9})\b`);
  }

  if (trackers.size > 0) {
    const prefixes = [...trackers.keys()].map((prefix) => prefix.replace(SPECIAL, String.raw`\$&`)).join('|');

    alternatives.push(String.raw`(?<![\w/-])(?<key>(?:${prefixes})-\d{1,9})\b`);
  }

  if (alternatives.length === 0 || text === '') {
    return text === '' ? [] : [{ text }];
  }

  const pattern = new RegExp(alternatives.join('|'), 'g');
  const parts: LinkPart[] = [];
  let last = 0;

  for (const match of text.matchAll(pattern)) {
    const start = match.index;
    const number = match.groups?.['number'];
    const key = match.groups?.['key'];
    const url = number !== undefined ? config.forgeUrl.replace('{id}', number) : trackers.get((key ?? '').split('-')[0].toUpperCase())?.replace('{id}', key ?? '');

    if (url === undefined) {
      continue;
    }

    if (start > last) {
      parts.push({ text: text.slice(last, start) });
    }

    parts.push({ text: match[0], url });
    last = start + match[0].length;
  }

  if (last < text.length) {
    parts.push({ text: text.slice(last) });
  }

  return parts;
}
