import { FileStatus } from '../../core/wails/backend';

/** Een voorgestelde commit: bestanden die bij elkaar horen, met een naam die zegt waarom. */
export interface WorkGroup {
  id: string;
  label: string;
  paths: string[];
}

/** Manifesten en lockfiles van pakketbeheerders: verandering daarin is een eigen commit ("Update dependencies"). */
const DEPENDENCY_FILES = new Set([
  'package.json', 'package-lock.json', 'pnpm-lock.yaml', 'yarn.lock', 'go.mod', 'go.sum', 'composer.json', 'composer.lock', 'Cargo.toml', 'Cargo.lock',
]);

/** Tests horen bij de code die ze testen: dezelfde map, dus dezelfde groep. */
const TEST_SUFFIXES = ['_test.go', '.spec.ts', '.test.ts', 'Test.php'];

function baseName(path: string): string {

  return path.split('/').pop() ?? path;
}

function isDocs(path: string): boolean {

  return /\.(md|mdx)$/i.test(path) || path.startsWith('docs/') || path.startsWith('site/');
}

/** De sleutel van de groep waar een bestand in hoort, met het opschrift. */
function groupOf(path: string): { id: string; label: string } {

  if (DEPENDENCY_FILES.has(baseName(path))) {
    return { id: 'dependencies', label: 'Dependencies' };
  }

  if (isDocs(path)) {
    return { id: 'docs', label: 'Documentation' };
  }

  const parts = path.split('/');

  if (parts.length === 1) {
    return { id: 'root', label: 'Files in the root' };
  }

  // Een feature van de frontend is een eigen groep: frontend/src/app/features/<naam>/…
  const feature = parts.indexOf('features');

  if (feature >= 0 && parts.length > feature + 2) {
    return { id: parts.slice(0, feature + 2).join('/'), label: parts.slice(feature, feature + 2).join('/') };
  }

  const directory = parts.slice(0, Math.min(parts.length - 1, 2)).join('/');

  return { id: directory, label: directory };
}

/** Of een bestand een test is; die telt voor het opschrift niet mee, alleen voor de volgorde van de lijst. */
export function isTestPath(path: string): boolean {

  return TEST_SUFFIXES.some((suffix) => path.endsWith(suffix));
}

/**
 * Stelt commits voor uit de gewijzigde bestanden: pakketbestanden, documentatie, en de rest per map (een feature van de
 * frontend is één map). Een test staat in de groep van de code in dezelfde map. Een groep met één bestand blijft een
 * groep: een voorstel is geen regel. Bestanden die de gebruiker buiten de commit houdt, staan er niet in. De volgorde is die van
 * de eerste bestanden in `files`, en binnen een groep staat code vóór de tests.
 */
export function proposeGroups(files: readonly FileStatus[], keptOut: readonly string[] = []): WorkGroup[] {

  const kept = new Set(keptOut);
  const groups = new Map<string, WorkGroup>();

  for (const file of files) {
    if (kept.has(file.path)) {
      continue;
    }

    const { id, label } = groupOf(file.path);
    const group = groups.get(id) ?? { id, label, paths: [] };

    group.paths.push(file.path);
    groups.set(id, group);
  }

  return [...groups.values()].map((group) => ({ ...group, paths: [...group.paths].sort((a, b) => Number(isTestPath(a)) - Number(isTestPath(b))) }));
}
