import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { defaultKeymap, history, historyKeymap, indentWithTab, redo, redoDepth, selectAll, undo, undoDepth } from '@codemirror/commands';
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search';
import { EditorState, Extension, Prec, RangeSetBuilder, StateCommand } from '@codemirror/state';
import { Decoration, DecorationSet, EditorView, ViewPlugin, ViewUpdate, drawSelection, highlightActiveLine, highlightSpecialChars, keymap, lineNumbers } from '@codemirror/view';

import { ConflictFile } from '../../core/wails/backend';
import { BlockChoice, ConflictBlock, parseConflicts, resolveBlock } from '../../shared/merge/conflict-blocks';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { canReadClipboard, readClipboardText } from '../../shared/ui/selection';
import { CardSuggestion, activeIndex, blockKey, conflictCards, refreshCards, shortLabel } from './conflict-cards';

/** Een knop om een conflict op te lossen. */
interface ChoiceButton {
  choice: BlockChoice;
  label: string;
  title: string;
}

/**
 * De merge-editor (canvas D41): het resultaat als gewone teksteditor, met elk conflict als kaart erin (beide kanten in kleur,
 * de keuzes erboven), en links een lijstje van de conflicten.
 *
 * De markeringen van git in de tekst zijn de enige bron: een keuze vervangt het blok, en wie met de hand de markeringen
 * weghaalt (Edit by hand), heeft dat conflict ook opgelost. Ongedaan maken werkt voor beide (Ctrl+Z).
 *
 * Een rechtsklik in het resultaat zet de cursor daar (buiten de selectie) en opent een menu: het
 * conflict daar oplossen, ongedaan maken en de gewone bewerkingen. Die gaan via CodeMirror en niet
 * via de browser, zodat ook Alles selecteren het hele bestand pakt en niet alleen wat in beeld is.
 */
@Component({
  selector: 'app-merge-editor',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon],
  templateUrl: './merge-editor.html',
  styleUrl: './merge-editor.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeEditor {

  /** Het bestand met zijn versies en labels. */
  readonly file = input.required<ConflictFile>();
  /** De tekst om mee te beginnen; anders dan `file().merged` als er een concept was. */
  readonly initialText = input.required<string>();
  readonly busy = input(false);

  /** De tekst na elke wijziging, om als concept te bewaren. */
  readonly textChange = output<string>();
  /** Opslaan als opgelost, met het resultaat. */
  readonly save = output<string>();
  /** Opnieuw beginnen met de samenvoeging van git. */
  readonly restart = output();

  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);
  private readonly host = viewChild.required<ElementRef<HTMLElement>>('editor');

  private view: EditorView | null = null;
  /** Welk bestand en welke begintekst er in de editor geladen zijn. */
  private loaded: { file: ConflictFile; text: string } | null = null;

  protected readonly text = signal('');
  private readonly cursor = signal(0);
  /** Hoeveel conflicten er waren toen het bestand geladen werd, voor "N resolved". */
  private readonly initialCount = signal(0);
  /** De voorstellen van Claude, op `blockKey`; een conflict dat opgelost is, valt er vanzelf uit. */
  private readonly suggestions = signal<ReadonlyMap<string, CardSuggestion>>(new Map());
  /** De conflicten die met de hand bewerkt worden, op `blockKey`. */
  private readonly editing = signal<ReadonlySet<string>>(new Set());

  protected readonly blocks = computed(() => parseConflicts(this.text()));
  /** Hoeveel conflicten er nog in het resultaat staan. */
  readonly remaining = computed(() => this.blocks().length);
  /** Hoeveel van die conflicten een voorstel van Claude hebben. */
  readonly suggested = computed(() => this.blocks().filter((block) => this.suggestions().has(blockKey(block))).length);
  protected readonly resolvedCount = computed(() => Math.max(0, this.initialCount() - this.blocks().length));
  /** Het conflict onder de cursor, anders het volgende, anders het laatste; `-1` zonder conflicten. */
  protected readonly active = computed(() => activeIndex(this.blocks(), this.cursor()));
  /** Alleen het conflict waar de cursor echt in staat: het menu lost niet een ander op. */
  protected readonly blockAtCursor = computed<ConflictBlock | null>(() => {
    const cursor = this.cursor();

    return this.blocks().find((block) => cursor >= block.from && cursor <= block.to) ?? null;
  });
  protected readonly pasteAllowed = signal(true);
  protected readonly undo = undo;
  protected readonly redo = redo;
  protected readonly selectAll = selectAll;
  protected readonly choices = computed<ChoiceButton[]>(() => {
    const { oursLabel: ours, theirsLabel: theirs } = this.file();
    const current = shortLabel(ours, 'current');
    const incoming = shortLabel(theirs, 'incoming');

    return [
      { choice: 'ours', label: current, title: `The lines from ${ours}` },
      { choice: 'theirs', label: incoming, title: `The lines from ${theirs}` },
      { choice: 'ours-theirs', label: `both, ${current} first`, title: `${ours}, with ${theirs} below it` },
      { choice: 'theirs-ours', label: `both, ${incoming} first`, title: `${theirs}, with ${ours} below it` },
      { choice: 'base', label: 'base', title: 'The version from before both changes' },
    ];
  });

  constructor() {

    afterNextRender(() => this.load(this.file(), this.initialText()));

    effect(() => {
      const file = this.file();
      const text = this.initialText();

      untracked(() => this.load(file, text));
    });

    // Een voorstel, een conflict dat je met de hand bewerkt of een actie die loopt: de kaarten opnieuw tekenen.
    effect(() => {
      this.suggestions();
      this.editing();
      this.busy();
      untracked(() => this.view?.dispatch({ effects: refreshCards.of(null) }));
    });

    inject(DestroyRef).onDestroy(() => this.view?.destroy());
  }

  /** Een rechtsklik buiten de selectie zet de cursor op die plek, zoals in een gewone editor. */
  protected onEditorContextMenu(event: MouseEvent): void {

    void canReadClipboard().then((allowed) => this.pasteAllowed.set(allowed));

    const view = this.view;
    const pos = view?.posAtCoords({ x: event.clientX, y: event.clientY }) ?? null;

    if (view === null || pos === null) {
      return;
    }

    const { from, to } = view.state.selection.main;

    if (pos < from || pos > to) {
      view.dispatch({ selection: { anchor: pos }, userEvent: 'select.pointer' });
    }
  }

  protected canUndo(): boolean {

    return this.view !== null && undoDepth(this.view.state) > 0;
  }

  protected canRedo(): boolean {

    return this.view !== null && redoDepth(this.view.state) > 0;
  }

  protected hasSelection(): boolean {

    return this.view !== null && !this.view.state.selection.main.empty;
  }

  /** Een commando van CodeMirror, zoals ongedaan maken; daarna terug in de editor. */
  protected edit(command: StateCommand): void {

    if (this.view !== null) {
      command(this.view);
      this.view.focus();
    }
  }

  protected copy(cut: boolean): void {

    const view = this.view;

    if (view === null) {
      return;
    }

    const { from, to } = view.state.selection.main;

    this.clipboard.copy(view.state.sliceDoc(from, to));

    if (cut) {
      view.dispatch({ changes: { from, to }, userEvent: 'delete.cut' });
    }

    view.focus();
  }

  protected async paste(): Promise<void> {

    const text = await readClipboardText();
    const view = this.view;

    if (view === null || text === null) {
      return;
    }

    view.dispatch({ ...view.state.replaceSelection(text), scrollIntoView: true, userEvent: 'input.paste' });
    view.focus();
  }

  /** Vervangt het conflict onder de cursor door een keuze (het menu bij een rechtsklik). */
  protected choose(choice: BlockChoice): void {

    this.chooseAt(this.active(), choice);
  }

  /** Vervangt conflict `index` (vanaf 0, in de tekst van nu) door een keuze. */
  private chooseAt(index: number, choice: BlockChoice): void {

    const block = this.currentBlocks()[index];

    if (block !== undefined) {
      this.replace(block, resolveBlock(block, choice), 'input.conflict');
    }
  }

  /** Vervangt conflict `index` door het voorstel van Claude. */
  private acceptAt(index: number): void {

    const block = this.currentBlocks()[index];
    const suggestion = block === undefined ? undefined : this.suggestions().get(blockKey(block));

    if (block !== undefined && suggestion !== undefined) {
      this.replace(block, this.withNewline(block, suggestion.text), 'input.claude');
    }
  }

  private replace(block: ConflictBlock, insert: string, userEvent: string): void {

    this.view?.dispatch({ changes: { from: block.from, to: block.to, insert }, selection: { anchor: block.from }, scrollIntoView: true, userEvent });
    this.view?.focus();
  }

  /** Het blok eindigt met een regeleinde; een vervanging dan ook, anders plakt de volgende regel eraan. */
  private withNewline(block: ConflictBlock, text: string): string {

    const doc = this.view?.state.doc.toString() ?? this.text();

    return doc.charAt(block.to - 1) === '\n' && text !== '' && !text.endsWith('\n') ? `${text}\n` : text;
  }

  private currentBlocks(): ConflictBlock[] {

    return parseConflicts(this.view?.state.doc.toString() ?? this.text());
  }

  /** Een conflict met de hand bewerken, of terug naar de kaart. */
  private setEditing(index: number, on: boolean): void {

    const block = this.currentBlocks()[index];

    if (block === undefined) {
      return;
    }

    const key = blockKey(block);

    this.editing.update((current) => {
      const next = new Set(current);

      if (on) {
        next.add(key);
      } else {
        next.delete(key);
      }

      return next;
    });

    if (on) {
      this.view?.dispatch({ selection: { anchor: block.from }, scrollIntoView: true });
      this.view?.focus();
    }
  }

  protected hasSuggestion(block: ConflictBlock): boolean {

    return this.suggestions().has(blockKey(block));
  }

  /** Zet de cursor op een conflict en scrolt erheen. */
  goTo(index: number): void {

    const block = this.blocks()[index];

    if (this.view === null || block === undefined) {
      return;
    }

    this.view.dispatch({ selection: { anchor: block.from }, effects: EditorView.scrollIntoView(block.from, { y: 'start', yMargin: 48 }) });
    this.view.focus();
  }

  /** De tekst zoals hij nu is, bijvoorbeeld om Claude om een voorstel te vragen. */
  currentText(): string {

    return this.view?.state.doc.toString() ?? this.text();
  }

  /**
   * Zet een voorstel van Claude bij elk conflict, in de volgorde van het bestand. Er verandert nog niets aan de tekst: je
   * neemt een voorstel over met Accept op de kaart, of met `acceptAll`.
   *
   * @returns `false` als het aantal conflicten intussen anders is; er verandert dan niets.
   */
  offerSuggestions(items: readonly CardSuggestion[]): boolean {

    const blocks = this.currentBlocks();

    if (blocks.length === 0 || blocks.length !== items.length) {
      return false;
    }

    this.suggestions.set(new Map(blocks.map((block, i) => [blockKey(block), { text: items[i].text, explanation: items[i].explanation, intentsExclude: items[i].intentsExclude }])));

    return true;
  }

  /** Neemt elk voorstel dat nog bij een conflict staat over, in één stap: Ctrl+Z draait ze samen terug. */
  acceptAll(): void {

    const view = this.view;

    if (view === null) {
      return;
    }

    const blocks = this.currentBlocks();
    const changes = blocks.flatMap((block) => {
      const suggestion = this.suggestions().get(blockKey(block));

      return suggestion === undefined ? [] : [{ from: block.from, to: block.to, insert: this.withNewline(block, suggestion.text) }];
    });

    if (changes.length > 0) {
      view.dispatch({ changes, selection: { anchor: changes[0].from }, scrollIntoView: true, userEvent: 'input.claude' });
    }
  }

  /** Opslaan als opgelost; met conflicten erin vraagt het eerst. */
  requestSave(): Promise<void> {

    return this.onSave();
  }

  /** Opnieuw beginnen met de samenvoeging van git, na een vraag. */
  requestRestart(): Promise<void> {

    return this.onRestart();
  }

  protected async onSave(): Promise<void> {

    const text = this.view?.state.doc.toString() ?? this.text();
    const left = parseConflicts(text).length;

    if (left > 0) {
      const ok = await confirm(this.dialog, {
        title: left === 1 ? '1 conflict remains' : `${left} conflicts remain`,
        message: 'The markers will end up in the file as they are, and git will consider it resolved. Save anyway?',
        confirm: 'Save anyway',
        danger: true,
      });

      if (!ok) {
        return;
      }
    }

    this.save.emit(text);
  }

  protected async onRestart(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Start over?',
      message: 'Your edits to the result will be lost. You start again from the merge that git made.',
      confirm: 'Start over',
      danger: true,
    });

    if (ok) {
      this.restart.emit();
    }
  }

  /** Laadt een bestand in de editor; dezelfde tekst voor hetzelfde bestand laat de editor met rust. */
  private load(file: ConflictFile, text: string): void {

    const host = this.host().nativeElement;

    if (this.loaded?.file === file && this.loaded.text === text && this.view !== null) {
      return;
    }

    this.loaded = { file, text };
    this.text.set(text);
    this.cursor.set(0);
    this.initialCount.set(parseConflicts(text).length);
    this.suggestions.set(new Map());
    this.editing.set(new Set());

    const state = EditorState.create({ doc: text, extensions: this.extensions() });

    if (this.view === null) {
      this.view = new EditorView({ state, parent: host });
    } else {
      this.view.setState(state);
    }
  }

  private jump(step: number): boolean {

    const target = this.active() + step;

    if (target >= 0 && target < this.blocks().length) {
      this.goTo(target);
    }

    return true;
  }

  private extensions(): Extension[] {

    return [
      lineNumbers(),
      highlightSpecialChars(),
      history(),
      drawSelection(),
      highlightActiveLine(),
      search({ top: true }),
      highlightSelectionMatches(),
      // Alt+↓ en Alt+↑ springen tussen de conflicten, in plaats van een regel te verplaatsen.
      Prec.high(
        keymap.of([
          { key: 'Alt-ArrowDown', run: () => this.jump(1) },
          { key: 'Alt-ArrowUp', run: () => this.jump(-1) },
        ]),
      ),
      keymap.of([...defaultKeymap, ...historyKeymap, ...searchKeymap, indentWithTab]),
      conflictHighlight,
      conflictCards(
        () => ({
          oursLabel: this.file().oursLabel,
          theirsLabel: this.file().theirsLabel,
          busy: this.busy(),
          editing: this.editing(),
          suggestions: this.suggestions(),
        }),
        {
          choose: (index, choice) => this.chooseAt(index, choice),
          accept: (index) => this.acceptAt(index),
          edit: (index, on) => this.setEditing(index, on),
        },
      ),
      editorTheme,
      EditorView.contentAttributes.of({ 'aria-label': 'Merge result' }),
      EditorView.updateListener.of((update: ViewUpdate) => {
        if (update.docChanged) {
          const text = update.state.doc.toString();

          this.text.set(text);
          this.textChange.emit(text);
        }

        if (update.docChanged || update.selectionSet) {
          this.cursor.set(update.state.selection.main.head);
        }
      }),
    ];
  }
}

/** Kleurt de conflicten in het resultaat: markeringen, ons, basis en hun elk anders. */
const conflictHighlight = ViewPlugin.fromClass(
  class {

    decorations: DecorationSet;

    constructor(view: EditorView) {

      this.decorations = decorate(view);
    }

    update(update: ViewUpdate): void {

      if (update.docChanged) {
        this.decorations = decorate(update.view);
      }
    }
  },
  { decorations: (plugin) => plugin.decorations },
);

const LINE_CLASSES = {
  marker: Decoration.line({ class: 'cm-conflict-marker' }),
  ours: Decoration.line({ class: 'cm-conflict-ours' }),
  base: Decoration.line({ class: 'cm-conflict-base' }),
  theirs: Decoration.line({ class: 'cm-conflict-theirs' }),
};

function decorate(view: EditorView): DecorationSet {

  const builder = new RangeSetBuilder<Decoration>();
  const doc = view.state.doc;

  for (const block of parseConflicts(doc.toString())) {
    let position = block.from;

    while (position < block.to && position <= doc.length) {
      const line = doc.lineAt(position);

      builder.add(line.from, line.from, LINE_CLASSES[lineKind(block, line.from)]);
      position = line.to + 1;
    }
  }

  return builder.finish();
}

function lineKind(block: ConflictBlock, position: number): keyof typeof LINE_CLASSES {

  if (block.markers.some((marker) => marker.from === position)) {
    return 'marker';
  }

  if (block.base !== null && position >= block.base.from && position < block.base.to) {
    return 'base';
  }

  return position >= block.theirs.from ? 'theirs' : 'ours';
}

/** De editor in de kleuren van de app, licht en donker. */
const editorTheme = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'var(--color-bg)', color: 'var(--color-text)', fontSize: 'var(--font-size-md)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.5' },
  '.cm-content': { caretColor: 'var(--color-text)' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--color-text)' },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground': { backgroundColor: 'var(--color-bg-selected)' },
  '.cm-gutters': { backgroundColor: 'var(--color-bg-subtle)', color: 'var(--color-text-muted)', borderRight: '1px solid var(--color-border)' },
  '.cm-activeLine': { backgroundColor: 'transparent', boxShadow: 'inset 2px 0 var(--color-accent)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--color-bg-hover)' },
  '.cm-conflict-marker': { backgroundColor: 'var(--color-bg-sunken)', color: 'var(--color-text-muted)', fontWeight: '600' },
  '.cm-conflict-ours': { backgroundColor: 'var(--color-diff-hunk-bg)' },
  '.cm-conflict-base': { backgroundColor: 'var(--color-bg-sunken)' },
  '.cm-conflict-theirs': { backgroundColor: 'var(--color-diff-added-bg)' },
  '.cm-panels': { backgroundColor: 'var(--color-bg-subtle)', color: 'var(--color-text)' },
  '.cm-panels.cm-panels-top': { borderBottom: '1px solid var(--color-border)' },
  '.cm-searchMatch': { backgroundColor: 'var(--color-bg-selected)' },
});
