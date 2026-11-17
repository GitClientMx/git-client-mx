/** Een pad gesplitst in bestandsnaam en de map ervoor. */
export interface SplitPath {
  name: string;
  /** De map, zonder / aan het eind; leeg voor een bestand in de root. */
  dir: string;
}

/**
 * Splitst een git-pad (altijd met / als scheidingsteken).
 */
export function splitPath(path: string): SplitPath {

  const slash = path.lastIndexOf('/');

  return slash === -1 ? { name: path, dir: '' } : { name: path.slice(slash + 1), dir: path.slice(0, slash) };
}

/** Een map of bestand in de boomweergave. */
export interface TreeNode<T> {
  /** Uniek binnen de boom: het pad van de map, of het pad van het bestand. */
  key: string;
  /** Wat er getoond wordt; bij samengevoegde mappen bijvoorbeeld "src/app". */
  label: string;
  /** Het bestand; `null` voor een map. */
  item: T | null;
  children: TreeNode<T>[];
}

/**
 * Bouwt een mappenboom van bestanden. Mappen staan voor bestanden, beide alfabetisch, en een
 * map met als enige inhoud een andere map wordt samengevoegd ("src/app"), zoals in de meeste
 * editors.
 */
export function buildTree<T>(items: readonly T[], pathOf: (item: T) => string): TreeNode<T>[] {

  const root: TreeNode<T> = { key: '', label: '', item: null, children: [] };

  for (const item of items) {
    const parts = pathOf(item).split('/');
    let node = root;

    for (let i = 0; i < parts.length - 1; i++) {
      const key = parts.slice(0, i + 1).join('/');
      let child = node.children.find((c) => c.item === null && c.key === key);

      if (child === undefined) {
        child = { key, label: parts[i], item: null, children: [] };
        node.children.push(child);
      }

      node = child;
    }

    node.children.push({ key: pathOf(item), label: parts[parts.length - 1], item, children: [] });
  }

  return root.children.map(compact).sort(byKindAndName);
}

/** De bestanden in een map van de boom, ook die in submappen. */
export function itemsIn<T>(node: TreeNode<T>): T[] {

  return node.item === null ? node.children.flatMap((child) => itemsIn(child)) : [node.item];
}

function compact<T>(node: TreeNode<T>): TreeNode<T> {

  let current = node;

  while (current.item === null && current.children.length === 1 && current.children[0].item === null) {
    const only = current.children[0];

    current = { key: only.key, label: `${current.label}/${only.label}`, item: null, children: only.children };
  }

  return { ...current, children: current.children.map(compact).sort(byKindAndName) };
}

function byKindAndName<T>(a: TreeNode<T>, b: TreeNode<T>): number {

  if ((a.item === null) !== (b.item === null)) {
    return a.item === null ? -1 : 1;
  }

  return a.label.localeCompare(b.label, undefined, { sensitivity: 'base' });
}
