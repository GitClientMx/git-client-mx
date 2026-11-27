import { CdkContextMenuTrigger } from '@angular/cdk/menu';
import { CdkVirtualScrollViewport, ScrollingModule } from '@angular/cdk/scrolling';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, input, output, signal, untracked, viewChild } from '@angular/core';

import { BisectMark } from '../../core/state/bisect-store';
import { CiStatuses, GraphRow, LogEntry, RefKind, Signature } from '../../core/wails/backend';
import { ViewportSize } from '../../shared/ui/viewport-size';
import { BisectMarkLabel } from '../bisect/bisect-mark';
import { AgentLabel } from './agent-label';
import { AgentLanes, AgentTag } from './agent-lanes';
import { CiStatus } from './ci-status';
import { GraphCell } from './graph-cell';
import { LANE_WIDTH, ROW_HEIGHT } from './graph-paths';

/** De hoogte van een rij in de compacte lijst: twee regels. */
const COMPACT_ROW_HEIGHT = 42;
import { RefChips } from './ref-chips';
import { OriginMark } from './origin-mark';
import { SignatureMark } from './signature-mark';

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
 */
@Component({
  selector: 'app-commit-list',
  imports: [ScrollingModule, DatePipe, AgentLabel, BisectMarkLabel, CiStatus, GraphCell, OriginMark, RefChips, SignatureMark, ViewportSize],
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

  protected readonly rowHeight = computed(() => (this.compact() ? COMPACT_ROW_HEIGHT : ROW_HEIGHT));
  protected readonly visibleLanes = computed(() => Math.min(this.lanes(), MAX_LANES));
  protected readonly graphPixels = computed(() => (this.graph() ? this.visibleLanes() * LANE_WIDTH + 4 : 0));
  protected readonly activeId = computed(() => {
    const selected = this.selected();

    return selected === null ? null : `commit-${selected}`;
  });

  private readonly viewport = viewChild.required(CdkVirtualScrollViewport);

  /** De eerste rij in beeld en hoeveel rijen er passen; gezet bij elke scroll en resize. */
  private readonly window = signal({ first: 0, rows: 0 });
  private readonly visibleHashes = computed(
    () => {
      const { first, rows } = this.window();

      return this.entries()
        .slice(first, first + rows + 1)
        .map((entry) => entry.hash);
    },
    { equal: sameHashes },
  );

  constructor() {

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

  protected trackHash(_index: number, entry: LogEntry): string {

    return entry.hash;
  }

  protected onScrolled(firstVisible: number): void {

    const visible = Math.ceil(this.viewport().getViewportSize() / this.rowHeight());

    this.window.set({ first: firstVisible, rows: visible });

    if (firstVisible + visible >= this.entries().length - LOAD_AHEAD) {
      this.nearEnd.emit();
    }
  }

  /** Groter geworden (een splitter): misschien is het einde van wat er geladen is nu in beeld. */
  protected onResized(): void {

    this.onScrolled(Math.floor(this.viewport().measureScrollOffset() / this.rowHeight()));
  }

  protected onClick(event: MouseEvent): void {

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
      const kind = chip.dataset['refKind'] === RefKind.RefRemote ? RefKind.RefRemote : RefKind.RefBranch;
      const entry = this.entries().find((candidate) => candidate.hash === hash);
      const name = chip.dataset['ref'] ?? '';

      this.refMenu.emit({ name, kind, current: entry?.refs.some((ref) => ref.name === name && ref.kind === kind && ref.current) ?? false });

      return;
    }

    this.refMenu.emit(null);

    if (hash !== this.selected() && hash !== this.second()) {
      this.selectCommit.emit(hash);
    }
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
    this.scrollIntoView(index);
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
