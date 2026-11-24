import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { EditorPreference } from '../../core/state/editor-preference';
import { FileNavigation } from '../../core/state/file-navigation';
import { FileSearchStore, MatchRef, kindOf } from '../../core/state/file-search-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { timeAgo } from '../worktrees/worktree-text';
import { TextPart, fileBadge, highlightParts, initials, splitFile } from './search-text';

/**
 * De gekozen treffer van Search in zijn bestand (canvas D18): de regels eromheen, wie de regel het laatst veranderde, en
 * wat je ermee kunt. Een treffer in een andere repository opent eerst die repository.
 */
@Component({
  selector: 'app-search-preview',
  imports: [ErrorBanner],
  templateUrl: './search-preview.html',
  styleUrl: './search-preview.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'region', 'aria-label': 'Chosen match' },
})
export class SearchPreview {

  protected readonly store = inject(FileSearchStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);
  private readonly editor = inject(EditorPreference);

  protected readonly describe = describeError;
  protected readonly kindOf = kindOf;
  protected readonly badge = fileBadge;
  protected readonly split = splitFile;

  /** Een fout van een actie (de editor, een repository die niet opent). */
  protected readonly actionError = signal<AppError | null>(null);
  /** Kort "Copied" bij de knop die net kopieerde. */
  protected readonly copied = signal<'path' | 'line' | null>(null);

  /** De positie van de gekozen treffer in zijn bestand: "Match 3 of 5". */
  protected readonly position = computed(() => {
    const file = this.store.selectedFile();
    const match = this.store.selectedMatch();

    return file === null || match === null ? null : { index: file.matches.indexOf(match) + 1, total: file.count, loaded: file.matches.length };
  });

  /** Wie de gekozen regel het laatst veranderde. */
  protected readonly lastChange = computed(() => {
    const last = this.store.matchContext()?.last;

    return last === null || last === undefined ? null : { ...last, ago: timeAgo(new Date(last.when)), initials: initials(last.author) };
  });

  protected parts(text: string): TextPart[] {

    return highlightParts(text, this.store.pattern());
  }

  async openInBlame(): Promise<void> {

    const match = await this.chosen();

    if (match !== null) {
      this.store.remember();
      await this.navigation.showBlame(match.path, '', { line: match.line });
    }
  }

  async openInEditor(): Promise<void> {

    const match = await this.chosen();
    const root = this.repositories.repository()?.root;

    if (match === null || root === undefined) {
      return;
    }

    try {
      await this.backend.openWorkingFile(root, match.path, this.editor.command());
    } catch (error) {
      this.actionError.set(toAppError(error));
    }
  }

  protected async showInBrowse(): Promise<void> {

    const match = await this.chosen();
    const head = this.repositories.repository()?.head.commit ?? '';

    if (match !== null && head !== '') {
      this.store.remember();
      await this.navigation.showTree(head, { path: match.path });
    }
  }

  protected async showHistory(): Promise<void> {

    const match = await this.chosen();

    if (match !== null) {
      this.store.remember();
      await this.navigation.showHistory(match.path);
    }
  }

  protected copy(what: 'path' | 'line'): void {

    const match = this.store.selectedMatch();

    if (match !== null && this.clipboard.copy(what === 'path' ? match.path : match.text)) {
      this.copied.set(what);
      setTimeout(() => this.copied.update((current) => (current === what ? null : current)), 1500);
    }
  }

  /** De gekozen treffer, met zijn repository open in de tab; `null` als er niets gekozen is of de repository niet opent. */
  private async chosen(): Promise<MatchRef | null> {

    const match = this.store.selected();

    this.actionError.set(null);

    if (match === null) {
      return null;
    }

    if (this.repositories.repository()?.root === match.repository || (await this.repositories.open(match.repository))) {
      return match;
    }

    return null;
  }
}
