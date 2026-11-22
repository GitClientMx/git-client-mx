import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, output, signal } from '@angular/core';

import { HOTSPOT_MONTHS, HotspotStore } from '../../core/state/hotspot-store';
import { Hotspot, RiskLevel } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { formatSize, inputValue, plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { fileType } from '../browse/entry-list';
import { DEFAULT_HOTSPOT_SORT, fileDir, fileName, HotspotColumn, HotspotSort, riskExplanation, riskLabel, sortHotspots, toggleSort } from './hotspot-sort';

/** Een kolom van de lijst, voor de koppen. `end`: rechts uitgelijnd, zoals getallen. */
interface Column {
  id: HotspotColumn;
  label: string;
  title: string;
  end?: boolean;
}

const COLUMNS: readonly Column[] = [
  { id: 'path', label: 'Name', title: 'Sort by path' },
  { id: 'type', label: 'Type', title: 'Sort by the kind of file' },
  { id: 'risk', label: 'Risk hint', title: 'Sort by risk hint: a score from fixed rules, not a prediction' },
  { id: 'commits', label: 'Commits', title: 'Sort by the number of commits that changed the file', end: true },
  { id: 'authors', label: 'Authors', title: 'Sort by the number of different authors', end: true },
  { id: 'fixes', label: 'Fixes', title: 'Sort by the number of commits with "fix" in the title', end: true },
  { id: 'reverts', label: 'Reverts', title: 'Sort by the number of commits with "revert" in the title', end: true },
  { id: 'size', label: 'Size', title: 'Sort by the size of the file now', end: true },
  { id: 'lastChange', label: 'Last change', title: 'Sort by the date of the latest commit that changed the file', end: true },
];

/**
 * Het tabblad Hotspots van Historie: per bestand hoe vaak het veranderde, door hoeveel mensen en hoe vaak
 * in een fix of revert, met een risico-aanwijzing uit vaste regels. Elk getal is een knop naar de commits
 * van dat bestand (History). Sorteerbaar, met een instelbaar tijdvenster, en in de opmaak van Browse files: een klik kiest een
 * rij, een dubbelklik opent de commits van het bestand.
 */
@Component({
  selector: 'app-hotspots',
  imports: [DatePipe, Icon],
  templateUrl: './hotspots-tab.html',
  styleUrl: './hotspots-tab.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HotspotsTab {

  protected readonly store = inject(HotspotStore);

  /** Het bestand waarvan de commits getoond moeten worden. */
  readonly openFile = output<string>();

  protected readonly columns = COLUMNS;
  protected readonly monthChoices = HOTSPOT_MONTHS;
  protected readonly risks = RiskLevel;
  protected readonly sort = signal<HotspotSort>(DEFAULT_HOTSPOT_SORT);

  /** Het gekozen bestand, voor de markering van de rij. */
  protected readonly selected = signal<string | null>(null);
  protected readonly errorMessage = errorText(this.store.error);
  protected readonly files = computed(() => sortHotspots(this.store.report()?.files ?? [], this.sort()));

  /** De regel boven de lijst: hoeveel commits er telden en of de telling is afgekapt. */
  protected readonly summary = computed(() => {
    const report = this.store.report();

    if (report === null) {

      return '';
    }

    const parts = [`${plural(report.commits, 'commit')} in the last ${plural(report.months, 'month')}`];

    if (report.truncated) {
      parts.push('older commits in this window were left out');
    }

    if (report.bulk > 0) {
      parts.push(`${plural(report.bulk, 'bulk commit')} ignored`);
    }

    if (report.total > report.files.length) {
      parts.push(`top ${report.files.length} of ${report.total} files`);
    }

    return parts.join('; ');
  });

  constructor() {

    this.store.load();
  }

  protected setSort(column: HotspotColumn): void {

    this.sort.update((sort) => toggleSort(sort, column));
  }

  protected ariaSort(column: HotspotColumn): 'ascending' | 'descending' | 'none' {

    const sort = this.sort();

    if (sort.column !== column) {

      return 'none';
    }

    return sort.descending ? 'descending' : 'ascending';
  }

  protected onMonths(event: Event): void {

    this.store.setMonths(Number(inputValue(event)));
  }

  protected label(file: Hotspot): string {

    return riskLabel(file.risk);
  }

  protected explanation(file: Hotspot): string {

    return riskExplanation(file);
  }

  protected name(file: Hotspot): string {

    return fileName(file.path);
  }

  protected dir(file: Hotspot): string {

    return fileDir(file.path);
  }

  protected type(file: Hotspot): string {

    return fileType(fileName(file.path));
  }

  protected size(file: Hotspot): string {

    return formatSize(file.size);
  }

  protected countTitle(file: Hotspot, what: string): string {

    return `Show the commits behind this number: ${what} of ${file.path}`;
  }
}
