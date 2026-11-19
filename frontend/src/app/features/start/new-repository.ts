import { RecentRepository } from '../../core/wails/backend';

/** Onder deze sleutel onthoudt de app waar de laatste nieuwe repository kwam. */
const LOCATION_KEY = 'new-repository-location';

/** Een schema zoals "https://" of "ssh://" vooraan een adres. */
const SCHEME = /^[a-z][a-z0-9+.-]*:\/\//i;

/** Wat Windows niet in een mapnaam toelaat; zoals `forbiddenNameChars` in Go. */
const FORBIDDEN = /[/\\:*?"<>|]/;

/** Apparaatnamen van Windows, ook met een extensie erachter ("nul.txt"). */
const DEVICE = /^(?:con|prn|aux|nul|com\d|lpt\d)(?:\..*)?$/i;

/**
 * De mapnaam die git zelf uit een adres zou afleiden: wat na de laatste "/", "\" of ":" staat, zonder
 * ".git". Zo werkt het voor elke forge: `https://host/owner/repo.git`, `ssh://git@host:2222/owner/repo`,
 * `git@host:owner/repo.git` en een lokaal pad. Leeg als er niets af te leiden is.
 */
export function repositoryNameFromUrl(url: string): string {

  const trimmed = url.trim();
  const withScheme = SCHEME.test(trimmed);
  const rest = trimmed
    .replace(SCHEME, '')
    .replace(/[\\/]+$/, '')
    .replace(/[\\/]\.git$/i, '')
    .replace(/\.git$/i, '')
    .replace(/[\\/]+$/, '');

  // Alleen een host, zoals "https://user@host:8443": de host, zonder gebruiker en poort.
  if (withScheme && !/[\\/]/.test(rest)) {
    return rest.replace(/^.*@/, '').replace(/:\d*$/, '');
  }

  return rest.slice(Math.max(rest.lastIndexOf('/'), rest.lastIndexOf('\\'), rest.lastIndexOf(':')) + 1).trim();
}

/** Wat er mis is met een adres om te klonen, of `null`; leeg is (nog) geen fout. */
export function cloneUrlError(url: string): string | null {

  if (url.startsWith('-')) {
    return 'An address cannot start with "-".';
  }

  return hasControlCharacter(url) ? 'An address cannot contain line breaks or tabs.' : null;
}

/** Wat er mis is met de naam van een nieuwe map, of `null`; zoals `validFolderName` in Go. Leeg is (nog) geen fout. */
export function folderNameError(name: string): string | null {

  if (name === '') {
    return null;
  }

  if (name === '.' || name === '..' || FORBIDDEN.test(name) || hasControlCharacter(name)) {
    return 'Use a folder name without "/", "\\", ":", "*", "?", quotes, "<", ">" or "|".';
  }

  if (name.trim() !== name || name.endsWith('.')) {
    return 'A folder name cannot start or end with a space, or end with a ".".';
  }

  return DEVICE.test(name) ? `Windows reserves the name "${name}" for a device.` : null;
}

/** Het pad van map `name` in `parent`, met het scheidingsteken dat `parent` al gebruikt; alleen om te tonen. */
export function joinPath(parent: string, name: string): string {

  if (/[\\/]$/.test(parent)) {
    return parent + name;
  }

  return parent + (parent.includes('\\') || /^[a-z]:$/i.test(parent) ? '\\' : '/') + name;
}

/** De map waar `path` in staat: "C:\code\repo" geeft "C:\code", "C:\repo" geeft "C:\". Leeg zonder scheidingsteken. */
export function parentOf(path: string): string {

  const trimmed = path.replace(/[\\/]+$/, '');
  const index = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));

  if (index < 0) {
    return '';
  }

  const parent = trimmed.slice(0, index);

  // De wortel houdt zijn scheidingsteken.
  return parent === '' || /^[a-z]:$/i.test(parent) ? trimmed.slice(0, index + 1) : parent;
}

/**
 * Waar een nieuwe repository standaard komt: waar de vorige kwam, of anders naast de laatst geopende.
 * Leeg als er niets te raden valt; de gebruiker kiest dan zelf.
 */
export function defaultLocation(recent: readonly RecentRepository[]): string {

  try {
    const saved = localStorage.getItem(LOCATION_KEY);

    if (saved !== null && saved !== '') {
      return saved;
    }
  } catch {
    // Zonder opslag: raden uit de recente lijst.
  }

  const latest = recent.find((repository) => repository.exists);

  return latest === undefined ? '' : parentOf(latest.path);
}

/** Onthoudt waar een nieuwe repository kwam, voor de volgende keer. */
export function rememberLocation(location: string): void {

  try {
    localStorage.setItem(LOCATION_KEY, location);
  } catch {
    // Dan begint de volgende keer bij de recente lijst.
  }
}

function hasControlCharacter(text: string): boolean {

  return [...text].some((character) => character.charCodeAt(0) < 32 || character.charCodeAt(0) === 127);
}
