import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { CdkVirtualScrollViewport, ScrollingModule } from '@angular/cdk/scrolling';
import { Location } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, linkedSignal, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { BlameTarget, FileNavigation, blameParams } from '../../core/state/file-navigation';
import { repositoryQueryParams } from '../../core/state/repository-query-params';
import { RepositoryStore } from '../../core/state/repository-store';
import { PartialWait } from '../../shared/ui/partial-wait';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Blame, BlameCommit, BlameMoves, BlameOptions } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { LineRange } from '../../shared/diff/diff-rows';
import { MAX_COLORED_LINES } from '../../shared/diff/diff-syntax';
import { functionLineAbove } from '../../shared/diff/function-line';
import { functionLabel, rangeLabel } from '../../shared/diff/line-history';
import { plural, shortHash, timeAgo } from '../../shared/format';
import { Token, canHighlight, highlightLines } from '../../shared/syntax/highlight';
import { Icon } from '../../shared/ui/icon';
import { beforeContextMenus, linesAt, selectedTextAt } from '../../shared/ui/selection';
import { Splitter } from '../../shared/ui/splitter';
import { ViewportSize } from '../../shared/ui/viewport-size';
import { OriginMark } from '../history/origin-mark';
import { BlameAside } from './blame-aside';
import { BlamePreferences } from './blame-preferences';
import { BlameRow, ColorBy, commitColors } from './blame-summary';
import { LineHistoryPanel } from './line-history-panel';
import { InputText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { baseName } from '../../shared/paths';
import { CopyText } from '../../shared/ui/copy-text';

/** De hash die git geeft voor regels die nog niet gecommit zijn. */
const UNCOMMITTED = '0000000000000000000000000000000000000000';

/** Hoogte van een regel in pixels; vast, voor virtual scroll. */
const ROW_HEIGHT = 20;

/** Zoveel regels blijven er boven een regel waar Blame naartoe scrolt, voor de context. */
const SCROLL_CONTEXT = 5;

/** De kleur van de streep bij een regel die nog niet gecommit is. */
const UNCOMMITTED_COLOR = 'var(--color-warning)';

/** Waarnaar de streep kan kleuren, met uitleg. */
const COLOR_OPTIONS: { value: ColorBy; label: string; title: string }[] = [
  { value: 'age', label: 'Age', title: 'Newer lines darker, older lines lighter' },
  { value: 'commit', label: 'Commit', title: 'One color per commit' },
  { value: 'author', label: 'Author', title: 'One color per author' },
];

/** De keuzes voor verplaatste regels, met hun uitleg. */
const MOVES: { value: BlameMoves; label: string; hint: string }[] = [
  { value: BlameMoves.BlameMovesOff, label: "Don't follow", hint: 'A moved line belongs to the commit that moved it' },
  { value: BlameMoves.BlameMovesFile, label: 'Within this file', hint: 'Lines moved or copied within the file keep their commit (-M)' },
  { value: BlameMoves.BlameMovesFiles, label: 'From other files too', hint: 'Also lines from files changed in the same commit (-C)' },
];

/**
 * Blame (canvas D15): elke regel van een bestand met de commit die hem het laatst veranderde. Bij de
 * eerste regel van een reeks staan de hash en het onderwerp, bij de tweede wie en wanneer; een streep
 * kleurt naar leeftijd, commit of auteur. Rechts zonder keuze wie het bestand schreef, en met een
 * gekozen regel zijn commit als dossier (`BlameAside`), of in de tab Line history de geschiedenis.
 * Op een commit (`rev`) of in de werkmap, waar nog niet gecommitte regels apart staan.
 *
 * Regels kiezen gaat met een klik op hun nummer (Shift voor een reeks) of door hun tekst te
 * selecteren. Het menu bij een rechtsklik toont dan de geschiedenis van die regels of van hun
 * functie in een paneel ernaast (`git log -L`), en "Blame before this change": dezelfde regel in
 * de versie vóór de commit die hem het laatst raakte. Terug gaat weer hierheen.
 *
 * De toolbar kiest of Blame commits uit `.git-blame-ignore-revs` overslaat (alleen als de
 * repository dat bestand heeft) en of hij verplaatste regels volgt; beide onthoudt de app.
 *
 * De URL bepaalt wat er te zien is: `path` en `rev`, en verder `line` (daar naartoe), `lines`
 * ("12-20": die regels en hun geschiedenis), `fn` (de geschiedenis van een functie) en `before`
 * (de commit waarvan dit de versie ervoor is).
 */
@Component({
  selector: 'app-blame-page',
  imports: [
    PartialWait,
    ScrollingModule,
    ViewportSize,
    CdkContextMenuTrigger,
    CdkMenuTrigger,
    CdkMenu,
    CdkMenuItem,
    CdkMenuItemCheckbox,
    CdkMenuItemRadio,
    BlameAside,
    OriginMark,
    Icon,
    Splitter,
    LineHistoryPanel,
    InputText,
    ShortHashPipe,
  ],
  templateUrl: './blame-page.html',
  styleUrl: './blame-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    // Eén handler voor de regelnummers; de rijen zelf komen en gaan met virtual scroll.
    '(click)': 'onClick($event)',
  },
})
export class BlamePage {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly location = inject(Location);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);
  protected readonly copyText = inject(CopyText);
  protected readonly preferences = inject(BlamePreferences);
  protected readonly diffPreferences = inject(DiffPreferences);

  private readonly params = repositoryQueryParams();
  private readonly viewport = viewChild(CdkVirtualScrollViewport);

  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly moves = MOVES;
  protected readonly colorOptions = COLOR_OPTIONS;
  protected readonly timeAgo = timeAgo;
  protected readonly path = computed(() => this.params().get('path') ?? '');
  protected readonly rev = computed(() => this.params().get('rev') ?? '');
  /** De commit waarvan dit de versie ervoor is; leeg als Blame niet zo geopend is. */
  protected readonly before = computed(() => this.params().get('before') ?? '');
  /** De regels waarvan het paneel de geschiedenis toont (`lines` in de URL). */
  protected readonly historyLines = computed(() => parseRange(this.params().get('lines') ?? null), { equal: sameRange });
  /** De functie waarvan het paneel de geschiedenis toont (`fn`); leeg voor alleen het invoerveld. */
  protected readonly historyFunction = computed(() => this.params().get('fn') ?? null);
  protected readonly historyOpen = computed(() => this.historyLines() !== null || this.historyFunction() !== null);
  /** De regel uit de URL om naartoe te gaan: `line`, of het begin van `lines`. */
  private readonly targetLine = computed(() => {
    const line = Number(this.params().get('line'));

    return Number.isInteger(line) && line > 0 ? line : (this.historyLines()?.start ?? null);
  });

  protected readonly blame = signal<Blame | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loading = signal(false);
  /** De geselecteerde tekst waarop de rechtsklik viel, voor Kopiëren in het menu. */
  protected readonly selectedText = signal('');
  /**
   * De gekozen regels: wat de URL zegt (`lines`, of `line`), en anders wat er al gekozen was, zolang
   * het hetzelfde bestand op dezelfde commit is. Zo blijven ze staan als het paneel sluit.
   */
  protected readonly selection = linkedSignal<{ file: string; range: LineRange | null }, LineRange | null>({
    source: () => {
      const line = this.targetLine();

      return { file: `${this.path()}\n${this.rev()}`, range: this.historyLines() ?? (line === null ? null : { start: line, end: line }) };
    },
    computation: (source, previous) => source.range ?? (previous !== undefined && previous.source.file === source.file ? previous.value : null),
  });
  /** Waar een Shift-klik vanaf telt. */
  private anchor: number | null = null;
  /** Repository, bestand en commit van de getoonde regels; naar de regel uit de URL ging het voor `scrolled`. */
  private shown = '';
  private scrolled = '';

  protected readonly options = computed<BlameOptions>(() => ({ ignoreRevs: this.preferences.ignoreRevs(), moves: this.preferences.moves() }));
  /** Wat er onder Options anders staat dan gewoon, achter de knop: " · moved lines followed". */
  protected readonly optionsNote = computed(() => {
    const parts = [
      this.preferences.moves() === BlameMoves.BlameMovesOff ? '' : 'moved lines followed',
      this.blame()?.ignoreRevsFile && !this.preferences.ignoreRevs() ? 'listed commits shown' : '',
    ].filter((part) => part !== '');

    return parts.length === 0 ? '' : ` · ${parts.join(', ')}`;
  });

  protected readonly repositoryName = computed(() => this.repositories.repository()?.name ?? '/');
  protected readonly fileName = computed(() => baseName(this.path()));
  protected readonly crumbs = computed(() => {
    const parts = this.path().split('/').filter((part) => part !== '');

    return parts.map((name, index) => ({ name, dir: parts.slice(0, index + 1).join('/') }));
  });

  /** De kop in één zin: waar, hoeveel regels uit hoeveel commits en van hoeveel auteurs, en wanneer het laatst. */
  protected readonly summary = computed(() => {
    if (this.path() === '') {
      return '';
    }

    const rev = this.rev();
    const head = this.repositories.repository()?.head;
    const before = this.before();
    const where =
      rev === '' ? 'In the working tree' : `As of ${shortHash(rev)}${head !== undefined && head.commit === rev && head.branch !== '' ? ` on ${head.branch}` : ''}`;
    const parts = [before === '' ? where : `${where}, the version before ${shortHash(before)}`];
    const blame = this.blame();

    if (blame !== null) {
      // Eén keer door de regels: per commit opnieuw zoeken liep bij een groot bestand met veel commits kwadratisch.
      const hashes = new Set(blame.lines.map((line) => line.commit));
      const used = blame.commits.filter((commit) => hashes.has(commit.hash));
      const authors = new Set(used.map((commit) => commit.authorName));
      const uncommitted = blame.lines.filter((line) => line.commit === UNCOMMITTED).length;
      const newest = Math.max(...used.map((commit) => new Date(commit.authorTime).getTime()));

      parts.push(`${plural(blame.lines.length, 'line')} from ${plural(used.length, 'commit')} by ${plural(authors.size, 'author')}`);

      if (uncommitted > 0) {
        parts.push(`${uncommitted} not committed yet`);
      }

      if (used.length > 0) {
        parts.push(`last changed ${timeAgo(new Date(newest))}`);
      }
    }

    return parts.join(' · ');
  });

  /** De kleur van de streep per commit. */
  protected readonly colors = computed(() => commitColors(this.blame()?.commits ?? [], this.preferences.colorBy()));

  /** De commit van de gekozen regel: alle regels ervan zijn gemarkeerd. */
  private readonly chosenCommit = computed(() => {
    const selection = this.selection();

    return selection === null ? null : (this.rows().find((row) => row.line === selection.start)?.commit?.hash ?? null);
  });

  /** Zoeken in het bestand: de tekst, of ":42" voor een regel. */
  protected readonly find = signal('');
  protected readonly matches = computed(() => {
    const needle = this.find().trim().toLowerCase();

    if (needle === '' || needle.startsWith(':')) {
      return [];
    }

    return this.rows().filter((row) => row.text.toLowerCase().includes(needle)).map((row) => row.line);
  });

  private readonly matchSet = computed(() => new Set(this.matches()));
  protected readonly matchCount = computed(() => (this.matches().length === 1 ? '1 line' : `${this.matches().length} lines`));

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

  protected readonly rows = computed<BlameRow[]>(() => {
    const blame = this.blame();

    if (blame === null) {
      return [];
    }

    const commits = new Map(blame.commits.map((commit) => [commit.hash, commit]));
    let previous = '';
    let odd = true;
    let run = 0;

    return blame.lines.map((line) => {
      const first = line.commit !== previous;

      if (first) {
        odd = !odd;
        previous = line.commit;
        run = 0;
      }

      run++;

      return {
        line: line.line,
        text: line.text,
        commit: line.commit === UNCOMMITTED ? null : (commits.get(line.commit) ?? null),
        origLine: line.origLine,
        previousPath: line.previousPath || blame.path,
        first,
        second: run === 2,
        odd,
      };
    });
  });

  /**
   * De kleur van de code per regel van het bestand (index = regelnummer - 1). Leeg als de schakelaar uit staat of de taal
   * onbekend is; alleen de eerste regels (MAX_COLORED_LINES) worden gekleurd, zodat een groot bestand vlot blijft.
   */
  private readonly tokens = computed<Token[][]>(() => {

    const blame = this.blame();

    if (blame === null || !this.diffPreferences.syntax() || !canHighlight(this.path())) {

      return [];
    }

    return highlightLines(blame.lines.slice(0, MAX_COLORED_LINES).map((line) => line.text), this.path());
  });

  /** De kopregel van de functie bij de gekozen regels, voor "History of this function"; `null` als die er niet is. */
  protected readonly functionLine = computed(() => {
    const selection = this.selection();
    const blame = this.blame();

    return selection === null || blame === null ? null : functionLineAbove(blame.lines.map((line) => line.text), selection.start - 1);
  });

  constructor() {

    beforeContextMenus(inject<ElementRef<HTMLElement>>(ElementRef).nativeElement, (event) => this.onContextMenu(event), inject(DestroyRef));

    effect(() => {
      const root = this.repositories.repository()?.root;
      const path = this.path();
      const rev = this.rev();
      const options = this.options();

      untracked(() => void this.load(root, path, rev, options));
    });

    // Naar de regel uit de URL, zodra de regels van een bestand er staan; niet opnieuw als alleen
    // het paneel of een keuze in de toolbar verandert.
    effect(() => {
      const viewport = this.viewport();

      if (viewport === undefined || this.blame() === null || this.scrolled === this.shown) {
        return;
      }

      const line = untracked(() => this.targetLine());

      this.scrolled = this.shown;

      if (line !== null) {
        viewport.scrollToIndex(Math.max(0, line - 1 - SCROLL_CONTEXT));
      }
    });
  }

  /** Een rechtsklik: wat er geselecteerd is, en welke regels het menu bedoelt (zie beforeContextMenus). */
  private onContextMenu(event: MouseEvent): void {

    this.selectedText.set(selectedTextAt(event));

    const at = linesAt(event, 'line');

    if (at === null) {
      return;
    }

    const from = Number(at.from);
    const to = Number(at.to);
    const current = this.selection();

    // Een rechtsklik binnen de gekozen regels houdt die; anders telt de regel of de selectie daar.
    if (from === to && current !== null && from >= current.start && from <= current.end) {
      return;
    }

    this.selection.set({ start: Math.min(from, to), end: Math.max(from, to) });
    this.anchor = from;
  }

  /** Een klik op een regelnummer kiest die regel; met Shift alles vanaf de vorige klik. */
  protected onClick(event: MouseEvent): void {

    const number = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-number]') : null;
    const line = Number(number?.dataset['number']);

    if (number === null || !Number.isInteger(line)) {
      return;
    }

    if (event.shiftKey && this.anchor !== null) {
      this.selection.set({ start: Math.min(this.anchor, line), end: Math.max(this.anchor, line) });
    } else {
      this.selection.set({ start: line, end: line });
      this.anchor = line;
    }
  }

  protected isSelected(line: number): boolean {

    const selection = this.selection();

    return selection !== null && line >= selection.start && line <= selection.end;
  }

  /** Of de regel van de gekozen commit is (en niet zelf gekozen): die zijn gemarkeerd. */
  /** De gekleurde stukken van een regel, of `null` als die gewone tekst is. */
  protected tokensOf(line: number): Token[] | null {

    const tokens = this.tokens()[line - 1];

    return tokens === undefined || tokens.length === 0 ? null : tokens;
  }

  protected isMarked(row: BlameRow): boolean {

    const hash = this.chosenCommit();

    return hash !== null && row.commit?.hash === hash && !this.isSelected(row.line);
  }

  protected isMatch(line: number): boolean {

    return this.matchSet().has(line);
  }

  /** De streep bij een regel: de kleur van zijn commit; bij een gekozen commit zijn de andere grijs. */
  protected stripe(row: BlameRow): string {

    if (row.commit === null) {
      return UNCOMMITTED_COLOR;
    }

    const hash = this.chosenCommit();

    if (hash !== null && row.commit.hash !== hash && this.preferences.colorBy() !== 'age') {
      return 'var(--color-border)';
    }

    return this.colors().get(row.commit.hash) ?? 'var(--color-border)';
  }

  protected onFind(value: string): void {

    this.find.set(value);
  }

  /** Enter in het zoekveld: ":42" gaat naar regel 42, anders naar de volgende treffer na de gekozen regel. */
  protected onFindEnter(): void {

    const text = this.find().trim();
    const line = /^:(\d+)$/.exec(text);

    if (line !== null) {
      this.goToLine(Number(line[1]));

      return;
    }

    const matches = this.matches();
    const after = this.selection()?.start ?? 0;
    const next = matches.find((match) => match > after) ?? matches[0];

    if (next !== undefined) {
      this.goToLine(next);
    }
  }

  /** Kiest een regel en scrolt erheen. */
  protected goToLine(line: number): void {

    const last = this.rows().length;

    if (last === 0) {
      return;
    }

    const target = Math.min(Math.max(1, line), last);

    this.chooseLine(target);
    this.viewport()?.scrollToIndex(Math.max(0, target - 1 - SCROLL_CONTEXT));
  }

  /** Kiest één regel: rechts staat dan zijn commit. */
  protected chooseLine(line: number): void {

    this.selection.set({ start: line, end: line });
    this.anchor = line;
  }

  /** Browse files op deze commit (of op HEAD voor de werkmap): in een map, of zonder map met dit bestand open. */
  protected browse(dir?: string): void {

    const hash = this.rev() || this.repositories.repository()?.head.commit || '';

    if (hash !== '') {
      void this.navigation.showTree(hash, dir === undefined ? { path: this.path() } : { dir });
    }
  }

  protected back(): void {

    this.location.back();
  }

  /** De tooltip van een commit in de kantlijn: het onderwerp en de auteur, en de vraag van een agent. */
  protected whoTitle(commit: BlameCommit): string {

    const title = `${commit.summary} — ${commit.authorName} <${commit.authorEmail}>`;

    return commit.intent === '' ? title : `${title}\n\n${commit.intent}`;
  }

  /** De eerste regel van de vraag, zonder "Request: ", voor in het menu. */
  protected firstLine(intent: string): string {

    const line = intent.split('\n')[0].replace(/^Request:\s*/, '');

    return line.length > 80 ? `${line.slice(0, 79)}…` : line;
  }

  protected rangeLabel(range: LineRange): string {

    return rangeLabel(range);
  }

  protected functionLabel(line: string): string {

    return functionLabel(line);
  }

  /** De geschiedenis van de gekozen regels in het paneel. */
  protected showLineHistory(): void {

    const selection = this.selection();

    if (selection !== null) {
      void this.showHistory({ lines: selection });
    }
  }

  /** De geschiedenis van een functie in het paneel; leeg toont alleen het invoerveld. */
  protected showFunctionHistory(fn: string): void {

    void this.showHistory({ fn });
  }

  protected closeHistory(): void {

    void this.showHistory({});
  }

  /** Dezelfde regel in de versie vóór de commit die hem het laatst veranderde. */
  protected blameBefore(row: BlameRow): void {

    if (row.commit?.previous) {
      void this.navigation.showBlame(row.previousPath, row.commit.previous, { line: row.origLine, before: row.commit.hash });
    }
  }

  protected setMoves(moves: BlameMoves): void {

    this.preferences.moves.set(moves);
  }

  protected trackLine(_index: number, row: BlameRow): number {

    return row.line;
  }

  /** Zet het paneel in de URL, zonder een stap in de geschiedenis: Terug gaat naar waar Blame vandaan kwam. */
  private async showHistory(target: BlameTarget): Promise<void> {

    const { lines, fn } = blameParams(target);

    await this.router.navigate([], { relativeTo: this.route, queryParams: { lines, fn, line: null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  private async load(root: string | undefined, path: string, rev: string, options: BlameOptions): Promise<void> {

    // Een andere keuze in de toolbar laat de regels staan tot de nieuwe er zijn: zo blijft de
    // plek in het bestand bewaard. Een ander bestand of een andere commit begint leeg.
    const shown = `${root}\n${path}\n${rev}`;

    if (shown !== this.shown) {
      this.blame.set(null);
      this.shown = shown;
    }

    this.error.set(null);

    if (root === undefined || path === '') {
      return;
    }

    this.loading.set(true);

    try {
      const blame = await this.backend.blame(root, path, rev, options);

      if (path === this.path() && rev === this.rev() && options === this.options()) {
        this.blame.set(blame);
      }
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.loading.set(false);
    }
  }
}

/** "12-20" of "12" uit de URL; `null` als het geen geldige regels zijn. */
function parseRange(text: string | null): LineRange | null {

  const match = /^(\d+)(?:-(\d+))?$/.exec(text ?? '');

  if (match === null) {
    return null;
  }

  const start = Number(match[1]);
  const end = Number(match[2] ?? match[1]);

  return start < 1 || end < start ? null : { start, end };
}

function sameRange(a: LineRange | null, b: LineRange | null): boolean {

  return a === b || (a !== null && b !== null && a.start === b.start && a.end === b.end);
}
