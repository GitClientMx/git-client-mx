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
