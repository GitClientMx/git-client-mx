import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';

import { HistoryStore } from './history-store';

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

  /** De blame van een bestand: op een commit, of zonder rev in de werkmap. */
  async showBlame(path: string, rev = ''): Promise<void> {

    await this.router.navigate(['/blame'], { queryParams: rev === '' ? { path } : { path, rev } });
  }

  /** Historie met deze commit gekozen. */
  async showCommit(hash: string): Promise<void> {

    await this.router.navigateByUrl('/history');
    await this.history.select(hash);
  }
}
