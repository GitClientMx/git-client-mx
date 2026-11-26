import { Structure } from '../../core/wails/backend';

/** Waar de structuur over gaat: de gestagede of ongestagede wijzigingen, twee commits, of één commit. */
export type StructureScope =
  | { kind: 'worktree'; staged: boolean }
  | { kind: 'range'; from: string; to: string }
  | { kind: 'commit'; hash: string };

/** De regelnummers van één bestand die git als verplaatst markeerde, aan de oude en aan de nieuwe kant. */
export interface MovedSets {
  old: ReadonlySet<number>;
  new: ReadonlySet<number>;
}

/** Hoeveel regels we hoogstens per bestand aanmerken; daarboven is het geen leesbare diff meer. */
const MAX_MOVED_LINES = 200_000;

/** De verplaatste regels van `path` (het nieuwe pad, of het oude bij een verwijderd bestand), of `null` als er geen zijn. */
export function movedLinesOf(structure: Structure | null | undefined, path: string | null): MovedSets | null {

  const file = structure?.lines.find((entry) => entry.path === path);

  if (file === undefined) {
    return null;
  }

  return { old: expand(file.old), new: expand(file.new) };
}

/** Of er iets is om te melden: een verplaatst bestand, een verplaatst blok, een hernoemde functie of een herformattering. */
export function hasStructure(structure: Structure | null | undefined): boolean {

  return structure !== null && structure !== undefined && (structure.moved.length > 0 || structure.reformatted.length > 0 || structure.movedLines > 0 || structure.functions.length > 0);
}

function expand(spans: readonly { start: number; end: number }[]): ReadonlySet<number> {

  const numbers = new Set<number>();

  for (const span of spans) {
    for (let n = span.start; n <= span.end && numbers.size < MAX_MOVED_LINES; n++) {
      numbers.add(n);
    }
  }

  return numbers;
}
