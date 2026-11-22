import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { FileSearchStore } from '../../core/state/file-search-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { FileMatch } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue, plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';

/**
 * De weergave Search: zoeken in de bestanden van de repository van de tab, of van alle repositories die open of recent
 * zijn (ROADMAP 52). Per treffer de repository, het bestand en de regel; een klik opent de repository (als hij nog
 * niet open is) en toont het bestand in Blame op die regel.
 */
@Component({
  selector: 'app-search-page',
  imports: [ErrorBanner],
  templateUrl: './search-page.html',
  styleUrl: './search-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SearchPage {

  protected readonly store = inject(FileSearchStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);

  protected readonly value = inputValue;
  protected readonly plural = plural;
  protected readonly describe = describeError;

  protected submit(event: Event): void {

    event.preventDefault();
    void this.store.run();
  }

  /** De regel in stukken, met wat de zoekopdracht raakte apart, zodat het template het kan oplichten. */
  protected parts(text: string): { text: string; hit: boolean }[] {

    const trimmed = text.trim();
    const pattern = this.store.pattern();
    const parts: { text: string; hit: boolean }[] = [];
    let from = 0;

    if (pattern !== null) {
      pattern.lastIndex = 0;

      for (let found = pattern.exec(trimmed); found !== null && found[0] !== ''; found = pattern.exec(trimmed)) {
        if (found.index > from) {
          parts.push({ text: trimmed.slice(from, found.index), hit: false });
        }

        parts.push({ text: found[0], hit: true });
        from = found.index + found[0].length;
      }
    }

    return from < trimmed.length ? [...parts, { text: trimmed.slice(from), hit: false }] : parts;
  }

  /** De map van een pad, met de slash, en de bestandsnaam: de naam is wat je zoekt, de map is context. */
  protected split(path: string): { directory: string; file: string } {

    const slash = path.lastIndexOf('/') + 1;

    return { directory: path.slice(0, slash), file: path.slice(slash) };
  }

  /** Opent de repository van de treffer, als die niet de actieve tab is, en toont het bestand op de regel. */
  protected async open(match: FileMatch): Promise<void> {

    if (this.repositories.repository()?.root !== match.repository && !(await this.repositories.open(match.repository))) {
      return;
    }

    await this.navigation.showBlame(match.path, '', { line: match.line });
  }
}
