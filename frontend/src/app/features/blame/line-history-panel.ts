import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, LineCommit, LineHistory, LineHistoryQuery, LineKind, Operation } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { LineRange } from '../../shared/diff/diff-rows';
import { functionLabel, rangeLabel } from '../../shared/diff/line-history';
import { Icon } from '../../shared/ui/icon';

/** Zoveel regels diff toont het paneel per commit: de commit die een grote functie toevoegde, kan lang zijn. */
const MAX_DIFF_LINES = 400;

/** Een rij van het stuk diff bij een commit. */
type DiffRow = { type: 'hunk'; header: string } | { type: 'line'; kind: LineKind; old: number; new: number; content: string };

/** Een commit zoals het paneel hem toont. */
interface ShownCommit {
  commit: LineCommit;
  rows: DiffRow[];
  /** Zoveel regels diff staan er niet bij, boven MAX_DIFF_LINES. */
  hidden: number;
  /** Bij een hernoeming in deze commit: "oud → nieuw"; anders leeg. */
  renamed: string;
}

/**
 * De geschiedenis van regels of van een functie (`git log -L`), naast Blame: elke commit die
 * precies die regels veranderde, de nieuwste eerst, met alleen dat stuk van de diff. Een klik op
 * een commit opent hem in Historie.
 *
 * Met `lines` volgt het die regels van `path` op `rev` (leeg: de werkmap, die de backend naar
 * HEAD omrekent). Met `fn` de functie met die tekst in haar kopregel; een lege `fn` toont alleen
 * het invoerveld voor een functienaam. Dat zoeken kan duren: het is af te breken, en een nieuwe
 * vraag of het sluiten van het paneel breekt de vorige af.
 */
@Component({
  selector: 'app-line-history-panel',
  imports: [DatePipe, Icon],
  templateUrl: './line-history-panel.html',
  styleUrl: './line-history-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LineHistoryPanel {

  readonly path = input.required<string>();
  /** De commit van de blame; leeg voor de werkmap. */
  readonly rev = input('');
  readonly lines = input<LineRange | null>(null);
  /** De tekst van de functie; `null` voor regels, leeg voor alleen het invoerveld. */
  readonly fn = input<string | null>(null);

  readonly closed = output();
  /** De gebruiker vroeg naar een (andere) functie. */
  readonly functionChange = output<string>();

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  protected readonly navigation = inject(FileNavigation);

  protected readonly result = signal<LineHistory | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loading = signal(false);
  /** De gebruiker brak het zoeken af. */
  protected readonly stopped = signal(false);
  /** Hoe lang het zoeken al duurt, zoals "8 s" of "2 min 5 s"; git geeft geen voortgang, dus dit is alles wat er te zeggen is. */
  protected readonly elapsed = computed(() => {
    const since = this.since();

    return since === null ? '' : formatSeconds(Math.max(0, Math.floor((this.now() - since) / 1000)));
  });
  /** Hoeveel commits git tot nu toe vond; git geeft geen totaal, dus alleen deze teller. */
  protected readonly found = signal(0);
  private readonly since = signal<number | null>(null);
  private readonly now = signal(Date.now());
  /** Telt op bij Opnieuw, zodat dezelfde vraag nog eens loopt. */
  private readonly attempt = signal(0);
  private running: Operation<LineHistory> | null = null;

  /** Wat er aan de backend gevraagd wordt; `null` als er niets te vragen is. */
  private readonly query = computed<LineHistoryQuery | null>(
    () => {
      const fn = this.fn();
      const lines = this.lines();

      if (fn !== null) {
        return fn === '' ? null : { path: this.path(), rev: this.rev(), start: 0, end: 0, function: fn };
      }

      return lines === null ? null : { path: this.path(), rev: this.rev(), start: lines.start, end: lines.end, function: '' };
    },
    { equal: sameQuery },
  );

  protected readonly title = computed(() => {
    const fn = this.fn();
    const lines = this.lines();

    if (fn !== null) {
      return fn === '' ? 'History of a function' : `History of ${functionLabel(fn)}`;
    }

    return lines === null ? 'History' : `History of ${rangeLabel(lines).toLowerCase()}`;
  });

  /** In de werkmap kunnen de regels in HEAD op een andere plek staan; dat zegt het paneel erbij. */
  protected readonly moved = computed(() => {
    const result = this.result();
    const lines = this.lines();

    if (result === null || lines === null || this.fn() !== null || result.start === 0) {
      return null;
    }

    return result.start === lines.start && result.end === lines.end ? null : rangeLabel({ start: result.start, end: result.end });
  });

  protected readonly commits = computed<ShownCommit[]>(() => (this.result()?.commits ?? []).map(shown));

  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error === null) {
      return null;
    }

    return error.code === 'git_failed' ? "Git couldn't follow these lines." : describeError(error);
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const query = this.query();

      this.attempt();
      untracked(() => void this.load(root, query));
    });

    // De klok loopt alleen tijdens het zoeken, en met elke tik vragen we hoeveel commits er al zijn.
    effect((onCleanup) => {
      if (this.loading()) {
        const root = untracked(() => this.repositories.repository()?.root);

        this.now.set(Date.now());

        const timer = setInterval(() => {
          this.now.set(Date.now());
          void this.pollFound(root);
        }, 1000);

        onCleanup(() => clearInterval(timer));
      }
    });

    inject(DestroyRef).onDestroy(() => this.running?.cancel());
  }

  /** Breekt het zoeken af; wat er daarna nog terugkomt, telt niet meer. */
  protected cancel(): void {

    const running = this.running;

    this.running = null;
    this.loading.set(false);
    this.stopped.set(true);
    running?.cancel();
  }

  protected retry(): void {

    this.attempt.update((n) => n + 1);
  }

  protected submitFunction(event: Event, name: string): void {

    event.preventDefault();

    if (name.trim() !== '') {
      this.functionChange.emit(name.trim());
    }
  }

  protected marker(kind: LineKind): string {

    switch (kind) {
      case LineKind.LineAdded:
        return '+';
      case LineKind.LineDeleted:
        return '-';
      default:
        return ' ';
    }
  }

  protected kindClass(kind: LineKind): string {

    switch (kind) {
      case LineKind.LineAdded:
        return 'is-added';
      case LineKind.LineDeleted:
        return 'is-deleted';
      default:
        return '';
    }
  }

  private async pollFound(root: string | undefined): Promise<void> {

    if (root === undefined) {
      return;
    }

    try {
      const progress = await this.backend.lineHistoryProgress(root);

      if (this.loading()) {
        this.found.set(progress.found);
      }
    } catch {
      // Voortgang is een extraatje: zonder teller zoekt git gewoon door.
    }
  }

  private async load(root: string | undefined, query: LineHistoryQuery | null): Promise<void> {

    this.running?.cancel();
    this.running = null;
    this.result.set(null);
    this.error.set(null);
    this.stopped.set(false);
    this.loading.set(false);
    this.found.set(0);

    if (root === undefined || query === null) {
      return;
    }

    const running = this.backend.lineHistory(root, query);

    this.running = running;
    this.loading.set(true);
    this.since.set(Date.now());

    try {
      const result = await running.result;

      if (this.running === running) {
        this.result.set(result);
      }
    } catch (error) {
      if (this.running === running) {
        this.error.set(toAppError(error));
      }
    } finally {
      if (this.running === running) {
        this.running = null;
        this.loading.set(false);
      }
    }
  }
}

function formatSeconds(seconds: number): string {

  return seconds < 60 ? `${seconds} s` : `${Math.floor(seconds / 60)} min ${seconds % 60} s`;
}

function sameQuery(a: LineHistoryQuery | null, b: LineHistoryQuery | null): boolean {

  return a === b || (a !== null && b !== null && a.path === b.path && a.rev === b.rev && a.start === b.start && a.end === b.end && a.function === b.function);
}

/** De rijen van een commit: per hunk de kop en de regels, tot MAX_DIFF_LINES. */
function shown(commit: LineCommit): ShownCommit {

  const rows: DiffRow[] = [];
  let hidden = 0;

  for (const hunk of commit.diff.hunks) {
    if (rows.length >= MAX_DIFF_LINES) {
      hidden += hunk.lines.length;
      continue;
    }

    rows.push({ type: 'hunk', header: hunk.header });

    for (const line of hunk.lines) {
      if (rows.length >= MAX_DIFF_LINES) {
        hidden++;
      } else {
        rows.push({ type: 'line', kind: line.kind, old: line.oldNumber, new: line.newNumber, content: line.content });
      }
    }
  }

  const { oldPath, newPath } = commit.diff;
  const renamed = oldPath !== '' && newPath !== '' && oldPath !== newPath ? `${oldPath} → ${newPath}` : '';

  return { commit, rows, hidden, renamed };
}
