import { FileNavigation } from '../../core/state/file-navigation';
import { DiffMenuAction } from './diff-panel';
import { DiffLines, LineRange } from './diff-rows';
import { functionName } from './function-line';

/**
 * Waar de regels van een kant van een diff staan: het pad, en de commit (leeg voor de werkmap).
 *
 * Met `resolve` staan de regelnummers van de diff niet in `rev` maar ergens anders, zoals in de index bij
 * de oude kant van een ongestagede diff, en rekent `resolve` ze eerst om naar `rev`. `null` is: dat kan
 * niet (de aanroeper meldt waarom), en er gebeurt dan niets.
 */
export interface LineSource {
  path: string;
  rev: string;
  resolve?: (range: LineRange) => Promise<LineRange | null>;
}

/**
 * Waar elke kant van een diff te volgen is: de oude en de nieuwe kant, en waar een functie te
 * zoeken is. `null` als die kant geen geschiedenis heeft, zoals de index bij gestagede wijzigingen.
 */
export interface DiffSources {
  old: LineSource | null;
  new: LineSource | null;
  fn: LineSource | null;
}

/** Opent Blame met de regels, nadat ze naar de commit van de bron zijn omgerekend als dat nodig is. */
async function showLines(navigation: FileNavigation, source: LineSource, range: LineRange): Promise<void> {

  const lines = source.resolve === undefined ? range : await source.resolve(range);

  if (lines !== null) {
    await navigation.showBlame(source.path, source.rev, { lines });
  }
}

/** "Line 12" of "Lines 12–20". */
export function rangeLabel(range: LineRange): string {

  return range.start === range.end ? `Line ${range.start}` : `Lines ${range.start}–${range.end}`;
}

/** Hoe een functie in een menu heet: haar naam, of anders het begin van de kopregel. */
export function functionLabel(line: string): string {

  const name = functionName(line);

  if (name !== null) {
    return name;
  }

  return line.length > 60 ? `${line.slice(0, 59)}…` : line;
}

/**
 * De items "History of these lines" en "History of this function" voor een stuk van een diff.
 * De nieuwe kant gaat voor: die versie staat in de diff. Bestaan de regels alleen aan de oude kant
 * (verwijderd), dan die. Zonder functie in de hunk-kop is er "History of a function…": Blame met
 * een leeg invoerveld.
 */
export function lineHistoryActions(lines: DiffLines, sources: DiffSources, navigation: FileNavigation): DiffMenuAction[] {

  const actions: DiffMenuAction[] = [];

  if (lines.old !== null || lines.new !== null) {
    const side = lines.new !== null && sources.new !== null ? { range: lines.new, source: sources.new } : null;
    const picked = side ?? (lines.old !== null && sources.old !== null ? { range: lines.old, source: sources.old } : null);

    if (picked === null) {
      actions.push({ label: 'History of these lines', icon: 'history', hint: 'These lines have no history yet', disabled: true, run: () => undefined });
    } else {
      const { range, source } = picked;

      actions.push({
        label: range.start === range.end ? 'History of this line' : 'History of these lines',
        icon: 'history',
        hint: rangeLabel(range),
        run: () => void showLines(navigation, source, range),
      });
    }
  }

  const fn = sources.fn;

  if (fn !== null && lines.functionLine !== '') {
    actions.push({
      label: 'History of this function',
      icon: 'history',
      hint: functionLabel(lines.functionLine),
      run: () => void navigation.showBlame(fn.path, fn.rev, { fn: lines.functionLine }),
    });
  } else if (fn !== null) {
    actions.push({ label: 'History of a function…', icon: 'history', run: () => void navigation.showBlame(fn.path, fn.rev, { fn: '' }) });
  }

  return actions;
}
