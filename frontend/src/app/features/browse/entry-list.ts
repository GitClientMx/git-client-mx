import { TreeItem } from '../../core/wails/backend';

/** Op welke kolom de lijst gesorteerd is, zoals de kolomkoppen in Verkenner. */
export type SortKey = 'name' | 'type' | 'size';

export interface Sort {
  key: SortKey;
  descending: boolean;
}

/** Het soort van een regel in de kolom Type: "File folder", "Go file", "Symbolic link". */
export function entryType(item: TreeItem): string {

  switch (item.kind) {
    case 'directory':
      return 'File folder';
    case 'submodule':
      return 'Submodule';
    case 'symlink':
      return 'Symbolic link';
    default:
      return fileType(item.name);
  }
}

/** Het soort van een bestand op zijn naam: "Go file", of "File" zonder extensie. */
export function fileType(name: string): string {

  const dot = name.lastIndexOf('.');

  // Een bestand zonder extensie is "File"; ".gitignore" heeft er een, zoals in Verkenner.
  return dot < 0 || dot === name.length - 1 ? 'File' : `${name.slice(dot + 1).toUpperCase()} file`;
}

function isFolder(item: TreeItem): boolean {

  return item.kind === 'directory' || item.kind === 'submodule';
}

function byName(a: TreeItem, b: TreeItem): number {

  return a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' });
}

/**
 * De regels van een map in de volgorde van Verkenner: mappen altijd eerst, daarbinnen op de gekozen kolom (omgekeerd bij
 * `descending`), en gelijke waarden op naam. De invoer blijft ongemoeid.
 */
export function sortEntries(items: readonly TreeItem[], sort: Sort): TreeItem[] {

  const direction = sort.descending ? -1 : 1;

  return [...items].sort((a, b) => {
    if (isFolder(a) !== isFolder(b)) {

      return isFolder(a) ? -1 : 1;
    }

    let order = 0;

    if (sort.key === 'type') {
      order = entryType(a).localeCompare(entryType(b));
    } else if (sort.key === 'size') {
      order = a.size - b.size;
    }

    return order === 0 ? byName(a, b) * (sort.key === 'name' ? direction : 1) : order * direction;
  });
}

/** De map boven een pad: `src/app` is `src`, en `src` is de root (`''`). */
export function parentDir(path: string): string {

  return path.split('/').filter((part) => part !== '').slice(0, -1).join('/');
}
