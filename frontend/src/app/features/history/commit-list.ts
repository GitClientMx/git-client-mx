import { CdkContextMenuTrigger } from '@angular/cdk/menu';
import { CdkVirtualScrollViewport, ScrollingModule } from '@angular/cdk/scrolling';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, afterRenderEffect, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';

import { BisectMark } from '../../core/state/bisect-store';
import { ShownPreview } from '../../core/state/preview-store';
import { CiStatuses, GraphRow, LogEntry, RefKind, Signature } from '../../core/wails/backend';
import { ViewportSize } from '../../shared/ui/viewport-size';
import { BisectMarkLabel } from '../bisect/bisect-mark';
import { AgentLabel } from './agent-label';
import { AgentLanes, AgentTag } from './agent-lanes';
import { CiStatus } from './ci-status';
import { GraphCell } from './graph-cell';
import { DragSource, DropTarget, GraphDrop, dragLabel, isDropTarget } from './graph-drop';
import { LANE_WIDTH, ROW_HEIGHT } from './graph-paths';

/** De hoogte van een rij in de compacte lijst: twee regels. */
const COMPACT_ROW_HEIGHT = 42;
import { RefChips } from './ref-chips';
import { OriginMark } from './origin-mark';
import { SignatureMark } from './signature-mark';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { ListRow, listRows, previewMark, shadowCommits } from './shadow-rows';

/** Zoveel pixels moet de muis bewegen voordat een klik een sleep wordt: een wiebelende klik doet dus niets. */
const DRAG_THRESHOLD = 6;

/** Zo dicht bij het einde van de geladen commits begint het laden van de volgende pagina. */
const LOAD_AHEAD = 60;

/** Breder dan dit wordt de graph afgekapt; zoveel branches naast elkaar leest toch niemand. */
const MAX_LANES = 24;

/** Geen labels: één lege lijst, zodat een rij zonder agent niets nieuws maakt. */
const NO_TAGS: AgentTag[] = [];

/**
 * De commits onder elkaar, met graph, CI-status, handtekening, refs, auteur, datum en korte hash.
 * Virtual scroll houdt ook tienduizenden commits vlot; bij het naderen van het einde vraagt de
 * lijst om meer, en `visible` meldt welke commits in beeld zijn, voor hun CI-status en handtekening.
 *
 * Toetsenbord: pijltjes, Page Up/Down, Home en End kiezen een commit. Met `menu` opent een
 * rechtsklik (of de contextmenutoets) een menu voor de gekozen commit; de rechtsklik kiest hem eerst.
 * Ctrl+klik (Cmd op een Mac) kiest een tweede commit (`second`), om twee commits te vergelijken.
 *
 * Slepen: het label van een branch of een commit (elders in zijn rij) sleep je naar het label van een lokale branch;
 * loslaten meldt `dropped`, de pagina toont dan een menu. Loslaten ergens anders, of Escape, doet niets. Slepen komt
 * erbij: elke actie blijft via het menu van de rechtsklik bereikbaar.
 */
@Component({
  selector: 'app-commit-list',
  imports: [ScrollingModule, DatePipe, AgentLabel, BisectMarkLabel, CiStatus, GraphCell, OriginMark, RefChips, SignatureMark, ViewportSize, ShortHashPipe],
  templateUrl: './commit-list.html',
  styleUrl: './commit-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  hostDirectives: [{ directive: CdkContextMenuTrigger, inputs: ['cdkContextMenuTriggerFor: menu'] }],
  host: {
    role: 'listbox',
    tabindex: '0',
    'aria-label': 'Commits',
    '[attr.aria-activedescendant]': 'activeId()',
    '[attr.aria-multiselectable]': 'second() === null ? null : true',
    '[style.--graph-width.px]': 'graphPixels()',
    '[class.commit-list--compact]': 'compact()',
    '(keydown)': 'onKeydown($event)',
    // Eén handler voor alle rijen: de focus blijft op de lijst (aria-activedescendant).
    '(click)': 'onClick($event)',
    '(pointerdown)': 'onPointerDown($event)',
    '[class.commit-list--dragging]': 'drag() !== null',
  },
})
export class CommitList {

  readonly entries = input.required<LogEntry[]>();
  readonly graph = input(true);
  /** Twee regels per commit (onderwerp; hash en tijd) voor een smalle kolom, zoals in Compare. */
  readonly compact = input(false);
  /** De breedste rij van de graph in banen. */
  readonly lanes = input(1);
  readonly selected = input<string | null>(null);
  /** Een tweede gekozen commit (Ctrl+klik), naast `selected`; om de twee te vergelijken. */
  readonly second = input<string | null>(null);
  /** De CI-status per commit; een commit zonder status krijgt geen teken. */
  readonly ci = input<CiStatuses>({});
  /** De handtekening per commit; `null` of ontbrekend: geen teken. */
  readonly signatures = input<Partial<Record<string, Signature | null>>>({});
  /** Tijdens een bisect: wat elke commit erin is; een commit zonder markering staat er niet in. */
  readonly bisect = input<Partial<Record<string, BisectMark>>>({});
  /** De agent-lanes: labels bij de koppen en herkleurde rijen; `null`: de graph zoals hij is. */
  readonly agents = input<AgentLanes | null>(null);
  /** De voorvertoning van een actie: schaduwcommits boven de lijst en tekens bij de commits die ze raakt. */
  readonly preview = input<ShownPreview | null>(null);

  readonly selectCommit = output<string>();
  /** Ctrl+klik op een commit: kies hem als tweede, of laat hem weer los. */
  readonly selectSecond = output<string>();
  /** De lijst nadert het einde van wat geladen is. */
  readonly nearEnd = output();
  /** De hashes van de commits in beeld, als die veranderen. */
  readonly visible = output<string[]>();
  /** Klik op het CI-teken van een commit: de pagina met zijn CI op de forge. */
  readonly openCi = output<string>();
  /** Klik op het label van een agent-branch: de worktree, voor zijn dossier. */
  readonly openAgent = output<string>();
  /**
   * Een rechtsklik op het label van een branch (`kind` branch of remote) of op iets anders (`null`): het menu van `menu` weet dan
   * of het dat van een branch of van een commit toont.
   */
  readonly refMenu = output<{ name: string; kind: RefKind; current: boolean } | null>();

  /** Een sleep op een branch of commit is losgelaten op een lokale branch. */
  readonly dropped = output<GraphDrop>();

  /** De sleep die bezig is: wat, waar de muis is, en boven welke branch (`over`). */
  protected readonly drag = signal<{ source: DragSource; x: number; y: number; over: string | null } | null>(null);
  protected readonly ghost = computed(() => {
    const drag = this.drag();

    return drag === null ? '' : dragLabel(drag.source);
  });

  protected readonly rowHeight = computed(() => (this.compact() ? COMPACT_ROW_HEIGHT : ROW_HEIGHT));
  protected readonly visibleLanes = computed(() => Math.min(this.lanes(), MAX_LANES));
  protected readonly graphPixels = computed(() => (this.graph() ? this.visibleLanes() * LANE_WIDTH + 4 : 0));
  protected readonly activeId = computed(() => {
    const selected = this.selected();

    return selected === null ? null : `commit-${selected}`;
  });

  /** Waar de muis is ingedrukt en op wat; nog geen sleep tot de muis DRAG_THRESHOLD ver is. */
  private press: { x: number; y: number; source: DragSource } | null = null;
  private following: AbortController | null = null;
  /** Na een sleep komt er nog een klik op de plek van het loslaten: die kiest niets. */
  private suppressClick = false;

  private readonly viewport = viewChild.required(CdkVirtualScrollViewport);

  /** De eerste rij in beeld en hoeveel rijen er passen; gezet bij elke scroll en resize. */
  private readonly window = signal({ first: 0, rows: 0 });
  /** De schaduwcommits staan als gewone rijen vooraan in de virtuele lijst. */
  private readonly shadows = computed(() => shadowCommits(this.preview()?.result ?? null, this.entries()));
  protected readonly rows = computed(() => listRows(this.shadows(), this.entries()));
  protected readonly leaving = computed(() => new Set(this.preview()?.result.leaving ?? []));
  /** Hoeveel schaduwrijen de vorige keer in de lijst stonden, en waar de lijst stond voor hij naar boven ging. */
  private shownShadows = 0;
  private returnTo: number | null = null;

  private readonly visibleHashes = computed(
    () => {
      const { first, rows } = this.window();
      const start = Math.max(0, first - this.shadows().length);

      return this.entries()
        .slice(start, start + rows + 1)
        .map((entry) => entry.hash);
    },
    { equal: sameHashes },
  );

  constructor() {

    inject(DestroyRef).onDestroy(() => this.stopFollowing());

    // Na het tekenen: dan is de lijst al zo hoog als met (of zonder) de nieuwe rijen.
    afterRenderEffect(() => {
      const count = this.shadows().length;
      const reveal = this.preview()?.reveal ?? false;

      untracked(() => this.keepPosition(count, reveal));
    });

    effect(() => {
      const hashes = this.visibleHashes();

      if (hashes.length > 0) {
        untracked(() => this.visible.emit(hashes));
      }
    });
  }

  /** De rij van de graph: in de kleur van de agent als de commit op een agent-lane ligt. */
  protected rowOf(entry: LogEntry): GraphRow {

    return this.agents()?.rows.get(entry.hash) ?? entry.graph;
  }

  protected tagsOf(entry: LogEntry): AgentTag[] {

    return this.agents()?.tags.get(entry.hash) ?? NO_TAGS;
  }

  /** De keten-kinderen die van deze commit afsplitsen: de ouder-kindlijn. */
  protected forksOf(entry: LogEntry): AgentTag[] {

    return this.agents()?.forks.get(entry.hash) ?? NO_TAGS;
  }

  protected trackRow(_index: number, row: ListRow): string {

    return row.shadow === null ? row.entry.hash : row.key;
  }

  /** Wat de voorvertoning over deze commit zegt, of leeg. */
  protected markOf(hash: string): string {

    return previewMark(this.preview()?.result ?? null, this.shadows().length, hash);
  }

  /**
   * Houdt de lijst op zijn plek als er schaduwrijen bij komen of weggaan. Met `reveal` (een dialoog) gaat hij naar
   * boven, en daarna weer terug.
   */
  private keepPosition(count: number, reveal: boolean): void {

    const before = this.shownShadows;

    if (count === before) {
      return;
    }

    const viewport = this.viewport();
    const offset = viewport.measureScrollOffset('top');

    this.shownShadows = count;

    if (reveal && count > 0) {
      this.returnTo ??= Math.max(0, offset - before * this.rowHeight());
      viewport.scrollToOffset(0);
    } else if (count === 0 && this.returnTo !== null) {
      viewport.scrollToOffset(this.returnTo);
      this.returnTo = null;
    } else if (offset > 0) {
      viewport.scrollToOffset(Math.max(0, offset + (count - before) * this.rowHeight()));
    }
  }

  protected onScrolled(firstVisible: number): void {

    const visible = Math.ceil(this.viewport().getViewportSize() / this.rowHeight());

    this.window.set({ first: firstVisible, rows: visible });

    if (firstVisible + visible >= this.rows().length - LOAD_AHEAD) {
      this.nearEnd.emit();
    }
  }

  /** Groter geworden (een splitter): misschien is het einde van wat er geladen is nu in beeld. */
  protected onResized(): void {

    this.onScrolled(Math.floor(this.viewport().measureScrollOffset() / this.rowHeight()));
  }

  protected onClick(event: MouseEvent): void {

    if (this.suppressClick) {
      this.suppressClick = false;

      return;
    }

    const row = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-hash]') : null;
    const hash = row?.dataset['hash'];

    if (hash === undefined) {
      return;
    }

    const agent = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-agent-path]') : null;

    if (agent !== null) {
      this.openAgent.emit(agent.dataset['agentPath'] ?? '');

      return;
    }

    if (event.target instanceof Element && event.target.closest('app-ci-status') !== null) {
      this.openCi.emit(hash);

      return;
    }

    if (event.ctrlKey || event.metaKey) {
      this.selectSecond.emit(hash);
    } else {
      this.selectCommit.emit(hash);
    }
  }

  /** Een rechtsklik kiest de commit eerst, tenzij hij al gekozen is: dan blijft een paar (Ctrl+klik) staan. */
  protected onContextMenu(hash: string, event: MouseEvent): void {

    const chip = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-ref]') : null;

    if (chip !== null) {
      this.refMenu.emit(this.refOf(hash, chip));

      return;
    }

    this.refMenu.emit(null);

    if (hash !== this.selected() && hash !== this.second()) {
      this.selectCommit.emit(hash);
    }
  }

  /**
   * Luistert alleen zolang de knop ingedrukt is naar de hele pagina: anders komt elke muisbeweging in de app hier langs.
   */
  private followPointer(): void {

    this.stopFollowing();
    const following = new AbortController();
    const options = { signal: following.signal };

    this.following = following;
    document.addEventListener('pointermove', (event) => this.onPointerMove(event), options);
    document.addEventListener('pointerup', (event) => this.onPointerUp(event), options);
    document.addEventListener('pointercancel', () => this.cancelDrag(), options);
    document.addEventListener('keydown', (event) => this.onDragKey(event), options);
  }

  private stopFollowing(): void {

    this.following?.abort();
    this.following = null;
  }

  private onDragKey(event: KeyboardEvent): void {

    if (event.key === 'Escape' && !event.defaultPrevented) {
      if (this.drag() !== null) {
        event.preventDefault();
      }

      this.cancelDrag();
    }
  }

  protected onPointerDown(event: MouseEvent): void {

    this.press = null;
    this.stopFollowing();

    if (event.button !== 0 || !(event.target instanceof Element) || event.ctrlKey || event.metaKey) {
      return;
    }

    const hash = event.target.closest<HTMLElement>('[data-hash]')?.dataset['hash'];

    // De labels van een agent en de CI-status zijn knoppen: die klikken, die slepen niet.
    if (hash === undefined || event.target.closest('[data-agent-path], app-ci-status') !== null) {
      return;
    }

    const chip = event.target.closest<HTMLElement>('[data-ref]');
    const source = chip === null ? this.commitSource(hash) : this.branchSource(hash, chip);

    if (source !== null) {
      this.press = { x: event.clientX, y: event.clientY, source };
      this.followPointer();
    }
  }

  private onPointerMove(event: MouseEvent): void {

    const press = this.press;

    if (press === null) {
      return;
    }

    if (this.drag() === null && Math.hypot(event.clientX - press.x, event.clientY - press.y) < DRAG_THRESHOLD) {
      return;
    }

    if (this.drag() === null) {
      this.suppressClick = true;
      window.getSelection()?.removeAllRanges();
    }

    this.drag.set({ source: press.source, x: event.clientX, y: event.clientY, over: this.targetAt(press.source, event.clientX, event.clientY)?.name ?? null });
  }

  private onPointerUp(event: MouseEvent): void {

    const press = this.press;
    const dragging = this.drag() !== null;

    this.stopFollowing();
    this.press = null;
    this.drag.set(null);

    if (!dragging || press === null) {
      return;
    }

    // De klik na het loslaten komt meteen; blijft hij uit (ander element), dan mag hij de volgende klik niet opeten.
    setTimeout(() => (this.suppressClick = false));

    const target = this.targetAt(press.source, event.clientX, event.clientY);

    if (target !== null) {
      this.dropped.emit({ source: press.source, target, x: event.clientX, y: event.clientY });
    }
  }

  /** Escape of een afgebroken aanraking: de sleep is voorbij en doet niets. */
  private cancelDrag(): void {

    this.stopFollowing();

    if (this.drag() !== null) {
      setTimeout(() => (this.suppressClick = false));
    }

    this.press = null;
    this.drag.set(null);
  }

  protected onKeydown(event: KeyboardEvent): void {

    const entries = this.entries();

    if (entries.length === 0) {
      return;
    }

    const current = entries.findIndex((entry) => entry.hash === this.selected());
    const page = Math.max(1, Math.floor(this.viewport().getViewportSize() / this.rowHeight()) - 1);
    const next: number | undefined = {
      ArrowDown: current + 1,
      ArrowUp: current === -1 ? 0 : current - 1,
      PageDown: current + page,
      PageUp: current - page,
      Home: 0,
      End: entries.length - 1,
    }[event.key];

    if (next === undefined) {
      return;
    }

    event.preventDefault();

    const index = Math.max(0, Math.min(entries.length - 1, next));

    this.selectCommit.emit(entries[index].hash);
    this.scrollIntoView(index + this.shadows().length);
  }

  private commitSource(hash: string): DragSource | null {

    const entry = this.entries().find((candidate) => candidate.hash === hash);

    return entry === undefined ? null : { kind: 'commit', hash, subject: entry.subject, merge: entry.parents.length > 1 };
  }

  private branchSource(hash: string, chip: HTMLElement): DragSource {

    const { name, kind, current } = this.refOf(hash, chip);

    return { kind: 'branch', name, refKind: kind, current };
  }

  /** Het label van een branch in de rij van `hash`: naam, soort, en of HEAD erop staat. */
  private refOf(hash: string, chip: HTMLElement): { name: string; kind: RefKind; current: boolean } {

    const kind = chip.dataset['refKind'] === RefKind.RefRemote ? RefKind.RefRemote : RefKind.RefBranch;
    const entry = this.entries().find((candidate) => candidate.hash === hash);
    const name = chip.dataset['ref'] ?? '';

    return { name, kind, current: entry?.refs.some((ref) => ref.name === name && ref.kind === kind && ref.current) ?? false };
  }

  /** De lokale branch onder de muis waarop `source` los te laten is, of `null`. */
  private targetAt(source: DragSource, x: number, y: number): DropTarget | null {

    const chip = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-ref]');
    const hash = chip?.closest<HTMLElement>('[data-hash]')?.dataset['hash'];

    if (chip === null || chip === undefined || hash === undefined) {
      return null;
    }

    const { name, kind, current } = this.refOf(hash, chip);

    return isDropTarget(source, name, kind) ? { name, current } : null;
  }

  /** Scrolt alleen als de rij buiten beeld valt, en dan zo weinig mogelijk. */
  private scrollIntoView(index: number): void {

    const viewport = this.viewport();
    const row = this.rowHeight();
    const top = index * row;
    const offset = viewport.measureScrollOffset('top');
    const height = viewport.getViewportSize();

    if (top < offset) {
      viewport.scrollToOffset(top);
    } else if (top + row > offset + height) {
      viewport.scrollToOffset(top + row - height);
    }
  }
}

function sameHashes(a: string[], b: string[]): boolean {

  return a.length === b.length && a.every((hash, i) => hash === b[i]);
}
