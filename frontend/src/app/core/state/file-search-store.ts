import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, FileMatch, FileSearch, Operation, SearchContext } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** Hoe lang het typen stil moet zijn voordat de zoekopdracht vanzelf loopt. */
export const SEARCH_DELAY = 250;
/** Hoeveel regels een bestand eerst toont; de rest na "and N more". */
export const FIRST_MATCHES = 3;
/** Hoeveel recente zoekopdrachten er bewaard blijven. */
const RECENT_LIMIT = 6;
const RECENT_KEY = 'search-recent';

/** Een bestand met treffers: hoeveel er zijn, en de regels die git gaf (bij een grens minder). */
export interface SearchFile {
  key: string;
  repository: string;
  name: string;
  path: string;
  count: number;
  matches: FileMatch[];
}

/** De bestanden van één repository. */
export interface SearchGroup {
  repository: string;
  name: string;
  files: SearchFile[];
  count: number;
}

/** Een knop in de rij onder het veld: een map of een soort bestand, met het aantal treffers. */
export interface SearchFacet {
  key: string;
  label: string;
  count: number;
}

/** Een eerdere zoekopdracht, om met één klik opnieuw te doen. */
export interface RecentSearch {
  query: string;
  paths: string;
  all: boolean;
}

/** Waar een treffer staat: genoeg om hem terug te vinden na een nieuwe uitslag. */
export interface MatchRef {
  repository: string;
  path: string;
  line: number;
}

/**
 * Zoeken in bestanden (ROADMAP 52, canvas D18): git grep in de werkmap van de repository van de tab, of van alle
 * repositories die open of recent zijn. Het zoekt terwijl je typt; de uitslag blijft staan als je naar een treffer gaat
 * en terugkomt. Een treffer kiezen laadt de regels eromheen en wie die regel het laatst veranderde.
 */
@Injectable({ providedIn: 'root' })
export class FileSearchStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** Wat er gezocht wordt, en hoe: het veld, de knopjes erin, In en het bereik. */
  readonly query = signal('');
  readonly regex = signal(false);
  readonly caseSensitive = signal(false);
  readonly wholeWord = signal(false);
  readonly allRepositories = signal(false);
  /** In: mappen en patronen, met komma's gescheiden ("src/, *.ts, !*.spec.ts"). Leeg is overal. */
  readonly paths = signal('');

  private readonly resultState = signal<FileSearch | null>(null);
  private readonly searchedState = signal('');
  private readonly patternState = signal<RegExp | null>(null);
  private readonly runningState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly filterState = signal<string | null>(null);
  private readonly expandedState = signal<ReadonlySet<string>>(new Set());
  private readonly collapsedState = signal<ReadonlySet<string>>(new Set());
  private readonly selectedState = signal<MatchRef | null>(null);
  private readonly contextState = signal<SearchContext | null>(null);
  private readonly contextErrorState = signal<AppError | null>(null);
  private readonly recentState = signal<RecentSearch[]>(readRecent());
  private readonly context = new Latest();
  private current: Operation<FileSearch> | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;

  /** De laatste uitslag, of `null` zolang er niet gezocht is. */
  readonly result = this.resultState.asReadonly();
  /** Waar de uitslag over gaat, voor de kop. */
  readonly searched = this.searchedState.asReadonly();
  /** Hoe de treffers in de tekst oplichten: zoals er gezocht is, niet zoals het veld nu staat. `null` als dat niet kan. */
  readonly pattern = this.patternState.asReadonly();
  readonly running = this.runningState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De gekozen map of soort bestand (`folder:docs/`, `kind:.md`), of `null` voor alles. */
  readonly filter = this.filterState.asReadonly();
  readonly selected = this.selectedState.asReadonly();
  /** De regels rond de gekozen treffer; `null` zolang ze laden of als er niets gekozen is. */
  readonly matchContext = this.contextState.asReadonly();
  readonly contextError = this.contextErrorState.asReadonly();
  readonly recent = this.recentState.asReadonly();

  /** Alle bestanden met een treffer, met hun aantal: uit Files van de backend, aangevuld met de regels. */
  readonly files = computed<SearchFile[]>(() => {
    const result = this.resultState();

    if (result === null) {
      return [];
    }

    const files = new Map<string, SearchFile>();
    const names = new Map(result.matches.map((match) => [match.repository, match.name]));

    for (const count of result.files ?? []) {
      const key = fileKey(count.repository, count.path);

      files.set(key, { key, repository: count.repository, name: names.get(count.repository) ?? baseName(count.repository), path: count.path, count: count.count, matches: [] });
    }

    for (const match of result.matches) {
      const key = fileKey(match.repository, match.path);
      const file = files.get(key) ?? { key, repository: match.repository, name: match.name, path: match.path, count: 0, matches: [] };

      file.matches.push(match);
      files.set(key, file);
    }

    return [...files.values()].map((file) => ({ ...file, count: Math.max(file.count, file.matches.length) }));
  });

  /** Het totaal aantal treffers, ook voorbij de grenzen van de lijst. */
  readonly total = computed(() => this.files().reduce((sum, file) => sum + file.count, 0));

  /** De mappen bovenaan (of een bestand in de root) met de meeste treffers. */
  readonly folders = computed(() => facets(this.files(), (file) => folderOf(file.path), 'folder', 6));
  /** De soorten bestanden (extensies) met de meeste treffers. */
  readonly kinds = computed(() => facets(this.files(), (file) => kindOf(file.path), 'kind', 4));

  /** De bestanden die de gekozen map of soort laat zien. */
  readonly visibleFiles = computed(() => {
    const filter = this.filterState();

    return filter === null ? this.files() : this.files().filter((file) => facetKeys(file.path).includes(filter));
  });

  /** De zichtbare bestanden per repository, in de volgorde van de uitslag. */
  readonly groups = computed<SearchGroup[]>(() => {
    const groups = new Map<string, SearchGroup>();

    for (const file of this.visibleFiles()) {
      const group = groups.get(file.repository) ?? { repository: file.repository, name: file.name, files: [], count: 0 };

      group.files.push(file);
      group.count += file.count;
      groups.set(file.repository, group);
    }

    return [...groups.values()];
  });

  /** Het aantal bestanden met een treffer, over alle repositories. */
  readonly fileCount = computed(() => this.files().length);

  /** Of alle bestanden ingeklapt zijn. */
  readonly allCollapsed = computed(() => this.files().length > 0 && this.files().every((file) => this.collapsedState().has(file.key)));

  /** De treffers in de volgorde waarin ze op het scherm staan: om met de pijltjes door te lopen. */
  readonly shownMatches = computed(() => this.visibleFiles().flatMap((file) => this.shown(file)));

  /** De gekozen treffer zelf, als hij in de uitslag staat. */
  readonly selectedMatch = computed(() => {
    const selected = this.selectedState();

    return selected === null ? null : this.files().find((file) => file.key === fileKey(selected.repository, selected.path))?.matches.find((match) => match.line === selected.line) ?? null;
  });

  /** Het bestand van de gekozen treffer. */
  readonly selectedFile = computed(() => {
    const selected = this.selectedState();

    return selected === null ? null : this.files().find((file) => file.key === fileKey(selected.repository, selected.path)) ?? null;
  });

  /** Zoekt na een korte pauze in het typen; een volgende toets schuift het op. */
  schedule(): void {

    this.clearTimer();
    this.timer = setTimeout(() => {
      this.timer = null;
      void this.run();
    }, SEARCH_DELAY);
  }

  /** Of er nog een zoekopdracht wacht op de pauze in het typen. */
  pending(): boolean {

    return this.timer !== null;
  }

  /** Zoekt wat in het veld staat. Een lopende zoekopdracht stopt eerst. Een leeg veld wist de uitslag. */
  async run(): Promise<void> {

    this.clearTimer();

    const root = this.repositories.repository()?.root;
    const query = this.query();

    if (root === undefined) {
      return;
    }

    if (query.trim() === '') {
      this.current?.cancel();
      this.resultState.set(null);
      this.errorState.set(null);
      this.select(null);

      return;
    }

    this.current?.cancel();

    const options = {
      query,
      regex: this.regex(),
      caseSensitive: this.caseSensitive(),
      wholeWord: this.wholeWord(),
      paths: splitPaths(this.paths()),
      all: this.allRepositories(),
    };
    const running = this.backend.searchFiles(root, options);

    this.current = running;
    this.runningState.set(true);
    this.errorState.set(null);

    try {
      const result = await running.result;

      if (this.current === running) {
        const previous = this.selectedState();

        this.resultState.set(result);
        this.searchedState.set(query);
        this.patternState.set(highlightPattern(query, options.regex, options.caseSensitive, options.wholeWord));
        this.filterState.set(null);
        this.expandedState.set(new Set());
        this.collapsedState.set(new Set());

        // Dezelfde treffer blijft gekozen als hij er nog is; anders de eerste.
        const keep = previous === null ? undefined : result.matches.find((match) => sameMatch(match, previous));

        this.select(keep ?? result.matches.at(0) ?? null);
      }
    } catch (error) {
      const appError = toAppError(error);

      // Annuleren (ook door een nieuwe zoekopdracht) is geen fout om te tonen.
      if (this.current === running && appError.code !== 'cancelled') {
        this.errorState.set(appError);
      }
    } finally {
      if (this.current === running) {
        this.current = null;
        this.runningState.set(false);
      }
    }
  }

  /** Stopt de lopende zoekopdracht; wat al binnen was, komt niet meer. */
  cancel(): void {

    this.clearTimer();
    this.current?.cancel();
  }

  /** Kiest een treffer, en laadt de regels eromheen. */
  select(match: MatchRef | null): void {

    const isCurrent = this.context.next();

    this.selectedState.set(match === null ? null : { repository: match.repository, path: match.path, line: match.line });
    this.contextState.set(null);
    this.contextErrorState.set(null);

    const root = this.repositories.repository()?.root;

    if (match === null || root === undefined) {
      return;
    }

    void this.backend.searchContext(root, match.repository, match.path, match.line).then(
      (context) => {
        if (isCurrent()) {
          this.contextState.set(context);
        }
      },
      (error: unknown) => {
        if (isCurrent()) {
          this.contextErrorState.set(toAppError(error));
        }
      },
    );
  }

  /** De volgende (1) of vorige (-1) treffer op het scherm, of in het bestand (`inFile`). */
  step(direction: 1 | -1, inFile = false): void {

    const selected = this.selectedState();
    const list = inFile ? (this.selectedFile()?.matches ?? []) : this.shownMatches();

    if (list.length === 0) {
      return;
    }

    const index = selected === null ? -1 : list.findIndex((match) => sameMatch(match, selected));
    const next = index === -1 ? (direction === 1 ? 0 : list.length - 1) : Math.min(list.length - 1, Math.max(0, index + direction));
    const match = list[next];

    // Een treffer verder in een bestand dat nog ingekort staat: dat bestand gaat open.
    const file = this.files().find((candidate) => candidate.key === fileKey(match.repository, match.path));

    if (file !== undefined && !this.shown(file).includes(match)) {
      this.expand(file.key);
    }

    this.select(match);
  }

  /** Alleen de bestanden in deze map of van deze soort; nog een keer (of `null`) toont alles weer. */
  setFilter(key: string | null): void {

    this.filterState.update((current) => (current === key ? null : key));
  }

  /** De regels die een bestand nu toont: ingeklapt geen, anders de eerste paar of (uitgeklapt) alle. */
  shown(file: SearchFile): FileMatch[] {

    if (this.collapsedState().has(file.key)) {
      return [];
    }

    return this.expandedState().has(file.key) ? file.matches : file.matches.slice(0, FIRST_MATCHES);
  }

  isCollapsed(file: SearchFile): boolean {

    return this.collapsedState().has(file.key);
  }

  isExpanded(file: SearchFile): boolean {

    return this.expandedState().has(file.key);
  }

  /** Toont alle regels van een bestand. */
  expand(key: string): void {

    this.expandedState.update((keys) => new Set([...keys, key]));
  }

  /** Klapt één bestand in of uit. */
  toggleCollapsed(key: string): void {

    this.collapsedState.update((keys) => {
      const next = new Set(keys);

      if (!next.delete(key)) {
        next.add(key);
      }

      return next;
    });
  }

  /** Klapt alle bestanden in, of als ze dat al zijn, weer uit. */
  toggleAll(): void {

    this.collapsedState.set(this.allCollapsed() ? new Set() : new Set(this.files().map((file) => file.key)));
  }

  /** Onthoudt de zoekopdracht van nu bij Recent: als je er iets mee deed (Enter, een treffer openen). */
  remember(): void {

    const query = this.searchedState() || this.query();

    if (query.trim() === '') {
      return;
    }

    const entry: RecentSearch = { query, paths: this.paths().trim(), all: this.allRepositories() };
    const list = [entry, ...this.recentState().filter((item) => item.query !== query || item.paths !== entry.paths || item.all !== entry.all)].slice(
      0,
      RECENT_LIMIT,
    );

    this.recentState.set(list);
    writeRecent(list);
  }

  /** Zet een recente zoekopdracht terug in het veld en zoekt. */
  async repeat(entry: RecentSearch): Promise<void> {

    this.query.set(entry.query);
    this.paths.set(entry.paths);
    this.allRepositories.set(entry.all);
    await this.run();
  }

  private clearTimer(): void {

    if (this.timer !== null) {
      clearTimeout(this.timer);
      this.timer = null;
    }
  }
}

/** In als lijst: op komma's gesplitst, zonder lege stukken. */
export function splitPaths(text: string): string[] {

  return text
    .split(',')
    .map((part) => part.trim())
    .filter((part) => part !== '');
}

/** De map bovenaan van een pad ("docs/"), of het bestand zelf als het in de root staat. */
export function folderOf(path: string): string {

  const slash = path.indexOf('/');

  return slash === -1 ? path : path.slice(0, slash + 1);
}

/** De extensie van een pad (".md"), of leeg zonder. */
export function kindOf(path: string): string {

  const name = path.slice(path.lastIndexOf('/') + 1);
  const dot = name.lastIndexOf('.');

  return dot <= 0 ? '' : name.slice(dot).toLowerCase();
}

function facetKeys(path: string): string[] {

  return [`folder:${folderOf(path)}`, `kind:${kindOf(path)}`];
}

function facets(files: readonly SearchFile[], labelOf: (file: SearchFile) => string, prefix: string, limit: number): SearchFacet[] {

  const counts = new Map<string, number>();

  for (const file of files) {
    const label = labelOf(file);

    if (label !== '') {
      counts.set(label, (counts.get(label) ?? 0) + file.count);
    }
  }

  // Eén map of één soort zegt niets: dan geen knoppen.
  if (counts.size < 2) {
    return [];
  }

  return [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .slice(0, limit)
    .map(([label, count]) => ({ key: `${prefix}:${label}`, label, count }));
}

function fileKey(repository: string, path: string): string {

  return `${repository}\u0000${path}`;
}

function sameMatch(match: MatchRef, other: MatchRef): boolean {

  return match.repository === other.repository && match.path === other.path && match.line === other.line;
}

function baseName(path: string): string {

  return path.replace(/[\\/]+$/, '').split(/[\\/]/).at(-1) ?? path;
}

function readRecent(): RecentSearch[] {

  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');

    return Array.isArray(parsed) ? parsed.filter((item): item is RecentSearch => typeof (item as RecentSearch)?.query === 'string').slice(0, RECENT_LIMIT) : [];
  } catch {
    return [];
  }
}

function writeRecent(list: readonly RecentSearch[]): void {

  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(list));
  } catch {
    // Zonder opslag blijft Recent alleen voor deze sessie.
  }
}

/**
 * De uitdrukking waarmee de treffers in de tekst oplichten. git grep leest extended POSIX; dat komt voor gewone
 * zoekopdrachten overeen met JavaScript. Past een uitdrukking daar niet, dan lichten we niets op (de treffers blijven).
 */
function highlightPattern(query: string, regex: boolean, caseSensitive: boolean, wholeWord: boolean): RegExp | null {

  try {
    const source = regex ? query : query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

    return new RegExp(wholeWord ? `(?<![\\w])(?:${source})(?![\\w])` : source, caseSensitive ? 'g' : 'gi');
  } catch {
    return null;
  }
}
