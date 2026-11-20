import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';

import { HistoryStore } from './history-store';

/**
 * Waar Blame naartoe gaat, naast het bestand en de commit: een regel om te tonen, of de
 * geschiedenis van regels of van een functie in het paneel ernaast. Alles staat in de URL, zodat
 * Terug weer precies hier uitkomt.
 */
export interface BlameTarget {
  /** Naar deze regel scrollen en hem kiezen. */
  line?: number;
  /** Deze regels kiezen en hun geschiedenis tonen (`git log -L`). */
  lines?: { start: number; end: number };
  /** De geschiedenis van de functie met deze tekst in haar kopregel; leeg toont alleen het invoerveld. */
  fn?: string;
  /** De commit waarvan dit de versie ervoor is ("Blame before this change"), voor de kop. */
  before?: string;
}

/**
 * Naar de historie of de blame van een bestand, of naar een commit in Historie. Vanuit
 * Wijzigingen, Historie en de blame zelf.
 */
@Injectable({ providedIn: 'root' })
export class FileNavigation {

  private readonly router = inject(Router);
  private readonly history = inject(HistoryStore);

  /** Historie met alleen de commits van dit bestand (over hernoemingen heen). */
  async showHistory(path: string): Promise<void> {

    this.history.setQuery({ path, text: '', author: '', content: '' });
    await this.router.navigateByUrl('/history');
  }

  /** De blame van een bestand: op een commit, of zonder rev in de werkmap; eventueel met een regel of regelgeschiedenis. */
  async showBlame(path: string, rev = '', target: BlameTarget = {}): Promise<void> {

    await this.router.navigate(['/blame'], { queryParams: { path, ...(rev === '' ? {} : { rev }), ...blameParams(target) } });
  }

  /** De mappen en bestanden zoals ze op deze commit stonden (volledige hash), eventueel in een map of een bestand. */
  async showTree(hash: string, location: { dir?: string; path?: string } = {}): Promise<void> {

    await this.router.navigate(['/browse'], { queryParams: { rev: hash, dir: location.dir ?? null, path: location.path ?? null } });
  }

  /** Historie met deze commit gekozen. */
  async showCommit(hash: string): Promise<void> {

    await this.router.navigateByUrl('/history');
    await this.history.select(hash);
  }
}

/** De query-parameters van Blame voor een doel; wat er niet is, laat de URL weg. */
export function blameParams(target: BlameTarget): Record<string, string | null> {

  return {
    line: target.line === undefined ? null : String(target.line),
    lines: target.lines === undefined ? null : `${target.lines.start}-${target.lines.end}`,
    fn: target.fn ?? null,
    before: target.before ?? null,
  };
}
