/**
 * De mappenboom van het sparse-checkout-dialoog. In cone-modus (`git sparse-checkout set --cone`) is
 * een gekozen map altijd met alles erin uitgecheckt; dat is wat een vinkje hier betekent. De logica
 * staat los van de component, zodat ze zonder DOM te testen is.
 */

/** Een map in de boom. `path` heeft "/" als scheidingsteken en geen slash aan de randen. */
export interface SparseNode {
  path: string;
  /** De laatste naam van het pad, voor in de lijst. */
  name: string;
  /** Hoe diep de map staat: 0 voor een map in de root. */
  depth: number;
  children: SparseNode[];
}

/**
 * Hoe een map er in de boom voor staat:
 * - `on`: de gebruiker koos hem zelf;
 * - `inherited`: een map erboven is gekozen, dus deze doet mee;
 * - `partial`: er is iets onder gekozen, maar de map zelf niet;
 * - `off`: niets.
 */
export type SparseState = 'on' | 'inherited' | 'partial' | 'off';

/** Bouwt de boom uit de paden van alle mappen. Een map zonder bovenliggende map in de lijst hangt in de root. */
export function buildSparseTree(dirs: readonly string[]): SparseNode[] {

  const nodes = new Map<string, SparseNode>();
  const roots: SparseNode[] = [];

  // Op diepte, zodat een map zijn bovenliggende map vindt.
  const ordered = [...new Set(dirs)].sort((a, b) => a.split('/').length - b.split('/').length || a.localeCompare(b));

  for (const path of ordered) {
    const cut = path.lastIndexOf('/');
    const parent = cut < 0 ? undefined : nodes.get(path.slice(0, cut));
    const node: SparseNode = { path, name: path.slice(cut + 1), depth: parent === undefined ? 0 : parent.depth + 1, children: [] };

    nodes.set(path, node);
    (parent === undefined ? roots : parent.children).push(node);
  }

  return roots;
}

/** De mappen die zichtbaar zijn, in lijstvolgorde: een map staat open als hij in `expanded` zit. */
export function visibleSparseNodes(roots: readonly SparseNode[], expanded: ReadonlySet<string>): SparseNode[] {

  const rows: SparseNode[] = [];
  const walk = (nodes: readonly SparseNode[]): void => {

    for (const node of nodes) {
      rows.push(node);

      if (expanded.has(node.path)) {
        walk(node.children);
      }
    }
  };

  walk(roots);

  return rows;
}

/** De staat van `path` bij de gekozen mappen `selected`. */
export function sparseState(path: string, selected: ReadonlySet<string>): SparseState {

  if (selected.has(path)) {
    return 'on';
  }

  for (const chosen of selected) {
    if (path.startsWith(`${chosen}/`)) {
      return 'inherited';
    }
  }

  for (const chosen of selected) {
    if (chosen.startsWith(`${path}/`)) {
      return 'partial';
    }
  }

  return 'off';
}

/**
 * De keuze nadat de gebruiker het vinkje van `path` omzette. Aanvinken haalt de keuzes eronder weg,
 * want die zitten er nu al in; uitvinken van een gekozen map haalt alleen die map weg. Een map die
 * meedoet door een map erboven (`inherited`) kan hier niet uit: die map moet zelf uit.
 */
export function toggleSparse(path: string, selected: ReadonlySet<string>): Set<string> {

  const next = new Set(selected);
  const state = sparseState(path, selected);

  if (state === 'inherited') {
    return next;
  }

  if (state === 'on') {
    next.delete(path);

    return next;
  }

  for (const chosen of selected) {
    if (chosen.startsWith(`${path}/`)) {
      next.delete(chosen);
    }
  }

  next.add(path);

  return next;
}

/** De lijst die naar git gaat: de gekozen mappen, op volgorde, zonder wat al in een bovenliggende map zit. */
export function sparseSelection(selected: ReadonlySet<string>): string[] {

  return [...selected].filter((path) => ![...selected].some((other) => path.startsWith(`${other}/`))).sort();
}

/** Of twee keuzes dezelfde mappen zijn. */
export function sameSelection(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {

  return a.size === b.size && [...a].every((path) => b.has(path));
}

/** De mappen waarvan de naam `query` bevat, met de mappen erboven, zodat de boom bij zoeken klopt. */
export function filterSparseDirs(dirs: readonly string[], query: string): string[] {

  const needle = query.trim().toLowerCase();

  if (needle === '') {
    return [...dirs];
  }

  const keep = new Set<string>();

  for (const dir of dirs) {
    if (dir.toLowerCase().includes(needle)) {
      for (let cut = dir.indexOf('/'); cut >= 0; cut = dir.indexOf('/', cut + 1)) {
        keep.add(dir.slice(0, cut));
      }

      keep.add(dir);
    }
  }

  return dirs.filter((dir) => keep.has(dir));
}
