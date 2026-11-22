import { Hotspot, RiskLevel } from '../../core/wails/backend';
import { fileType } from '../browse/entry-list';

/** De kolommen van de lijst waarop te sorteren valt. */
export type HotspotColumn = 'path' | 'type' | 'risk' | 'commits' | 'authors' | 'fixes' | 'reverts' | 'size' | 'lastChange';

/** Hoe de lijst gesorteerd staat. */
export interface HotspotSort {
  column: HotspotColumn;
  descending: boolean;
}

/** De volgorde bij het openen: het hoogste risico eerst, de backend breekt gelijke scores op commits. */
export const DEFAULT_HOTSPOT_SORT: HotspotSort = { column: 'risk', descending: true };

/** De bestandsnaam van een pad: `src/app/main.go` is `main.go`. */
export function fileName(path: string): string {

  return path.slice(path.lastIndexOf('/') + 1);
}

/** De map van een pad, zonder slotstreep; leeg voor een bestand in de root. */
export function fileDir(path: string): string {

  const slash = path.lastIndexOf('/');

  return slash < 0 ? '' : path.slice(0, slash);
}

function value(file: Hotspot, column: Exclude<HotspotColumn, 'path' | 'type'>): number {

  switch (column) {
    case 'risk':
      return file.score;
    case 'lastChange':
      return new Date(file.lastChange).getTime();
    default:
      return file[column];
  }
}

/**
 * De bestanden op `sort`; gelijke waarden vallen terug op het aantal commits en dan op het pad, zodat de
 * volgorde stabiel is. Pad sorteert van A naar Z als het oplopend is, de getallen van laag naar hoog.
 */
export function sortHotspots(files: readonly Hotspot[], sort: HotspotSort): Hotspot[] {

  const direction = sort.descending ? -1 : 1;

  return [...files].sort((a, b) => {
    let primary: number;

    if (sort.column === 'path') {
      primary = a.path.localeCompare(b.path);
    } else if (sort.column === 'type') {
      primary = fileType(fileName(a.path)).localeCompare(fileType(fileName(b.path)));
    } else {
      primary = value(a, sort.column) - value(b, sort.column);
    }

    return direction * primary || b.commits - a.commits || a.path.localeCompare(b.path);
  });
}

/** De sortering na een klik op een kop: dezelfde kolom keert om, een andere begint met de hoogste waarde (bij naam en soort: A eerst). */
export function toggleSort(sort: HotspotSort, column: HotspotColumn): HotspotSort {

  if (sort.column === column) {

    return { column, descending: !sort.descending };
  }

  return { column, descending: column !== 'path' && column !== 'type' };
}

/** Het label bij een risico-aanwijzing, in woorden die niets beloven. */
export function riskLabel(risk: RiskLevel): string {

  switch (risk) {
    case RiskLevel.RiskHigh:
      return 'High';
    case RiskLevel.RiskMedium:
      return 'Medium';
    default:
      return 'Low';
  }
}

/** De uitleg van de aanwijzing: de regels die punten gaven, of dat er niets opvalt. */
export function riskExplanation(file: Hotspot): string {

  const reasons = file.reasons.length === 0 ? 'nothing stands out' : file.reasons.join(', ');

  return `Risk hint ${riskLabel(file.risk).toLowerCase()}: ${reasons}. A hint from fixed rules, not a prediction.`;
}
