import { Clipboard } from '@angular/cdk/clipboard';
import { CdkMenu, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, ElementRef, HostListener, computed, inject, viewChild } from '@angular/core';

import { CopiedFlag } from '../../shared/ui/copied-flag';
import { FileSearchStore, RecentSearch, SearchFile, kindOf } from '../../core/state/file-search-store';
import { FileMatch } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { SearchPreview } from './search-preview';
import { TextPart, fileBadge, highlightParts, splitFile } from './search-text';
import { InputText } from '../../shared/ui/field-events';

/** Een uitweg als er niets gevonden is: wat de zoekopdracht beperkte, en de knop die het verruimt. */
interface Widening {
  text: string;
  label: string;
  apply: () => void;
}

/**
 * De weergave Search (canvas D18): één veld met zijn opties erin, In voor mappen en patronen, en het bereik. Links de
 * treffers per bestand, rechts de gekozen treffer in zijn bestand, met wie de regel schreef en wat je ermee kunt.
 */
@Component({
  selector: 'app-search-page',
  imports: [ErrorBanner, Icon, CdkMenu, CdkMenuItemRadio, CdkMenuTrigger, SearchPreview, InputText],
  templateUrl: './search-page.html',
  styleUrl: './search-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SearchPage {

  protected readonly store = inject(FileSearchStore);
  private readonly clipboard = inject(Clipboard);

  private readonly field = viewChild<ElementRef<HTMLInputElement>>('field');
  private readonly preview = viewChild(SearchPreview);

  protected readonly plural = plural;
  protected readonly describe = describeError;
  protected readonly kindOf = kindOf;
  protected readonly badge = fileBadge;
  protected readonly split = splitFile;

  /** Kort "Copied" bij Copy results. */
  private readonly feedback = new CopiedFlag();
  protected readonly copied = this.feedback.key;

  /** Wat de zoekopdracht beperkte, als er niets is: elk met een knop die het verruimt en opnieuw zoekt. */
  protected readonly widenings = computed<Widening[]>(() => {
    const ways: Widening[] = [];

    if (this.store.paths().trim() !== '') {
      ways.push({ text: `Search everywhere, not only in ${this.store.paths().trim()}`, label: 'Clear In', apply: () => this.store.paths.set('') });
    }

    if (this.store.caseSensitive()) {
      ways.push({ text: 'Ignore upper and lower case', label: 'Turn off Aa', apply: () => this.store.caseSensitive.set(false) });
    }

    if (this.store.wholeWord()) {
      ways.push({ text: 'Also match inside longer words', label: 'Turn off whole words', apply: () => this.store.wholeWord.set(false) });
    }

    if (!this.store.allRepositories()) {
      ways.push({ text: 'Search the other open and recent repositories too', label: 'All repositories', apply: () => this.store.allRepositories.set(true) });
    }

    return ways;
  });

  /** Ctrl+F zet de cursor in het veld, waar je ook bent op deze pagina. */
  @HostListener('document:keydown', ['$event'])
  protected onDocumentKey(event: KeyboardEvent): void {

    // Met Shift is het een andere sneltoets (standaard fetch), en wat al afgehandeld is, is niet meer van deze pagina.
    if (!event.defaultPrevented && !event.shiftKey && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f') {
      event.preventDefault();
      this.field()?.nativeElement.select();
    }
  }

  protected onQuery(value: string): void {

    this.store.query.set(value);
    this.store.schedule();
  }

  protected onPaths(value: string): void {

    this.store.paths.set(value);
    this.store.schedule();
  }

  /** Een knopje in het veld of het bereik: meteen opnieuw zoeken. */
  protected toggle(option: 'caseSensitive' | 'wholeWord' | 'regex'): void {

    this.store[option].update((on) => !on);
    void this.store.run();
  }

  protected setScope(all: boolean): void {

    this.store.allRepositories.set(all);
    void this.store.run();
  }

  protected clear(): void {

    this.store.query.set('');
    void this.store.run();
    this.field()?.nativeElement.focus();
  }

  /**
   * De toetsen in het veld en de lijst: pijltjes lopen door de treffers, Enter zoekt meteen (als er iets wacht) of opent
   * de gekozen treffer in Blame, Ctrl+Enter in de editor, Escape wist het veld.
   */
  protected async onKey(event: KeyboardEvent): Promise<void> {

    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        event.preventDefault();
        this.store.step(event.key === 'ArrowDown' ? 1 : -1);
        this.scrollToSelected();
        break;
      case 'Enter': {
        event.preventDefault();

        const searchFirst = this.store.pending() || this.store.query() !== this.store.searched();

        if (searchFirst) {
          await this.store.run();
          this.store.remember();
        } else if (event.ctrlKey || event.metaKey) {
          await this.preview()?.openInEditor();
        } else {
          await this.preview()?.openInBlame();
        }

        break;
      }
      case 'Escape':
        if (event.target === this.field()?.nativeElement && this.store.query() !== '') {
          event.preventDefault();
          this.clear();
        }

        break;
    }
  }

  protected choose(match: FileMatch): void {

    this.store.select(match);
  }

  /** Dubbelklik op een treffer: meteen naar Blame. */
  protected async openMatch(match: FileMatch): Promise<void> {

    this.store.select(match);
    await this.preview()?.openInBlame();
  }

  /** Alleen dit bestand doorzoeken, voor als de lijst bij een grens ophield. */
  protected onlyThisFile(file: SearchFile): void {

    this.store.paths.set(file.path);
    void this.store.run();
  }

  protected async repeat(entry: RecentSearch): Promise<void> {

    await this.store.repeat(entry);
  }

  protected widen(way: Widening): void {

    way.apply();
    void this.store.run();
  }

  /** Alle treffers die nu zichtbaar zijn als tekst, "pad:regel: tekst", om te plakken. */
  protected copyResults(): void {

    const text = this.store
      .visibleFiles()
      .flatMap((file) => file.matches.map((line) => `${file.path}:${line.line}: ${line.text.trim()}`))
      .join('\n');

    if (text !== '' && this.clipboard.copy(text)) {
      this.feedback.show(true);
    }
  }

  protected isSelected(match: FileMatch): boolean {

    const selected = this.store.selected();

    return selected !== null && selected.repository === match.repository && selected.path === match.path && selected.line === match.line;
  }

  protected parts(text: string): TextPart[] {

    return highlightParts(text.trim(), this.store.pattern());
  }

  /** Hoeveel regels een bestand nog niet toont. */
  protected hidden(file: SearchFile): number {

    return file.count - this.store.shown(file).length;
  }

  private scrollToSelected(): void {

    setTimeout(() => document.querySelector('.match--selected')?.scrollIntoView?.({ block: 'nearest' }));
  }
}
