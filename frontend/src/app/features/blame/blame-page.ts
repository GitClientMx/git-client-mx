import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ScrollingModule } from '@angular/cdk/scrolling';
import { DatePipe, Location } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Blame, BlameCommit } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { selectedTextAt } from '../../shared/ui/selection';
import { ViewportSize } from '../../shared/ui/viewport-size';

/** De hash die git geeft voor regels die nog niet gecommit zijn. */
const UNCOMMITTED = '0000000000000000000000000000000000000000';

/** Hoogte van een regel in pixels; vast, voor virtual scroll. */
const ROW_HEIGHT = 20;

/** Eén regel zoals de weergave hem toont. */
interface Row {
  line: number;
  text: string;
  commit: BlameCommit | null;
  /** De eerste regel van een reeks met dezelfde commit: daar staat de uitleg. */
  first: boolean;
  /** Even of oneven reeks, voor de achtergrond. */
  odd: boolean;
}

/**
 * Blame: elke regel van een bestand met de commit die hem het laatst veranderde. Bij de eerste
 * regel van een reeks staan hash, auteur en datum; een klik daarop opent die commit in Historie.
 * Op een commit (`rev`) of in de werkmap, waar nog niet gecommitte regels apart staan.
 */
@Component({
  selector: 'app-blame-page',
  imports: [ScrollingModule, DatePipe, ViewportSize, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon],
  templateUrl: './blame-page.html',
  styleUrl: './blame-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BlamePage {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly location = inject(Location);
  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);

  private readonly params = toSignal(inject(ActivatedRoute).queryParamMap);

  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly path = computed(() => this.params()?.get('path') ?? '');
  protected readonly rev = computed(() => this.params()?.get('rev') ?? '');
  protected readonly blame = signal<Blame | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loading = signal(false);
  /** De geselecteerde tekst waarop de rechtsklik viel, voor Kopiëren in het menu. */
  protected readonly selectedText = signal('');

  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error === null) {
      return null;
    }

    if (error.code === 'unsupported') {
      return error.detail === 'binary' ? 'This is a binary file; there are no lines to show.' : 'This file has too many lines to show here.';
    }

    return describeError(error);
  });

  protected readonly rows = computed<Row[]>(() => {
    const blame = this.blame();

    if (blame === null) {
      return [];
    }

    const commits = new Map(blame.commits.map((commit) => [commit.hash, commit]));
    let previous = '';
    let odd = true;

    return blame.lines.map((line) => {
      const first = line.commit !== previous;

      if (first) {
        odd = !odd;
        previous = line.commit;
      }

      return { line: line.line, text: line.text, commit: line.commit === UNCOMMITTED ? null : (commits.get(line.commit) ?? null), first, odd };
    });
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const path = this.path();
      const rev = this.rev();

      untracked(() => void this.load(root, path, rev));
    });
  }

  protected onContextMenu(event: MouseEvent): void {

    this.selectedText.set(selectedTextAt(event));
  }

  protected back(): void {

    this.location.back();
  }

  /** De tooltip van een commit in de kantlijn: het bericht en de auteur, en de vraag van een agent. */
  protected whoTitle(commit: BlameCommit): string {

    const title = `${commit.summary} — ${commit.authorEmail}`;

    return commit.intent === '' ? title : `${title}\n\n${commit.intent}`;
  }

  /** De eerste regel van de vraag, zonder "Request: ", voor in het menu. */
  protected firstLine(intent: string): string {

    const line = intent.split('\n')[0].replace(/^Request:\s*/, '');

    return line.length > 80 ? `${line.slice(0, 79)}…` : line;
  }

  protected trackLine(_index: number, row: Row): number {

    return row.line;
  }

  private async load(root: string | undefined, path: string, rev: string): Promise<void> {

    this.blame.set(null);
    this.error.set(null);

    if (root === undefined || path === '') {
      return;
    }

    this.loading.set(true);

    try {
      const blame = await this.backend.blame(root, path, rev);

      if (path === this.path() && rev === this.rev()) {
        this.blame.set(blame);
      }
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.loading.set(false);
    }
  }
}
