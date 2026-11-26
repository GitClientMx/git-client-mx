/** De titel en de beschrijving van een pull of merge request. */
export interface RequestText {
  title: string;
  body: string;
}

/**
 * Maakt van het merge-commitbericht van het dossier de tekst voor de forge. Dat bericht is
 * `Merge branch 'agent/x': Titel`, een lege regel en de rest. De titel is wat achter de dubbele
 * punt staat, de beschrijving de rest; zonder dat patroon is de eerste regel de titel. Zonder
 * bruikbare tekst is de titel de branch.
 */
export function requestText(message: string, branch: string): RequestText {

  const [first = '', ...rest] = message.trim().split(/\r?\n/);
  const merge = /^Merge branch '[^']*': (.+)$/.exec(first);
  const title = (merge?.[1] ?? first).trim();

  return { title: title === '' || /^Merge branch '[^']*'$/.test(title) ? branch : title, body: rest.join('\n').trim() };
}

/** Koppen waaronder de beschrijving van een sjabloon hoort, zoals de forges ze in hun sjablonen gebruiken. */
const DESCRIPTION_HEADING = /^#{1,6}\s+(description|summary|changes|what|about|overview|beschrijving|samenvatting|wijzigingen)\b.*$/im;

/**
 * Zet de beschrijving uit het dossier in het sjabloon van de repository: onder de eerste kop die om
 * een beschrijving vraagt (Description, Summary, Changes, ...), en anders onder het hele sjabloon.
 * Zonder sjabloon blijft de beschrijving wat ze was; zonder beschrijving is het sjabloon de tekst.
 */
export function withTemplate(template: string, body: string): string {

  const text = template.replace(/\r\n/g, '\n').trim();
  const description = body.trim();

  if (text === '') {
    return description;
  }

  if (description === '') {
    return `${text}\n`;
  }

  const heading = DESCRIPTION_HEADING.exec(text);

  if (heading === null) {
    return `${text}\n\n${description}\n`;
  }

  const end = heading.index + heading[0].length;

  return `${text.slice(0, end)}\n\n${description}\n${text.slice(end)}`.replace(/\n{3,}/g, '\n\n').trimEnd() + '\n';
}
