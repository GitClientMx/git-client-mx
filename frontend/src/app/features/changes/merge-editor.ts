import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { defaultKeymap, history, historyKeymap, indentWithTab, redo, redoDepth, selectAll, undo, undoDepth } from '@codemirror/commands';
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search';
import { EditorState, Extension, RangeSetBuilder, StateCommand } from '@codemirror/state';
import { Decoration, DecorationSet, EditorView, ViewPlugin, ViewUpdate, drawSelection, highlightActiveLine, highlightSpecialChars, keymap, lineNumbers } from '@codemirror/view';

import { ConflictFile, ConflictIntent, ConflictIntents, SideIntents } from '../../core/wails/backend';
import { BlockChoice, ConflictBlock, blockAt, parseConflicts, resolveBlock } from '../../shared/merge/conflict-blocks';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { canReadClipboard, readClipboardText } from '../../shared/ui/selection';

/** Een knop om een conflict op te lossen. */
interface ChoiceButton {
  choice: BlockChoice;
  label: string;
  title: string;
}

/**
 * De merge-editor: bovenaan de drie versies van het conflict onder de cursor (ons, basis, hun),
 * daaronder het resultaat in een gewone teksteditor met de conflictmarkeringen van git.
 *
 * De markeringen in de tekst zijn de enige bron: een knop vervangt het blok onder de cursor, en
 * wie zelf de markeringen weghaalt, heeft dat conflict ook opgelost. Ongedaan maken werkt voor
 * beide (Ctrl+Z).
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
  /** Of de knop voor een voorstel van Claude er staat (alleen met een sleutel). */
  readonly canSuggest = input(false);
  readonly suggesting = input(false);
  /** Wat elke kant wilde, boven zijn tekst; `null` zolang het niet bekend is. */
  readonly intents = input<ConflictIntents | null>(null);
  /** De uitleg van Claude bij zijn voorstel, een zin per conflict in de volgorde van het bestand; `null` zonder voorstel. */
  readonly explanations = input<readonly string[] | null>(null);

  /** De tekst na elke wijziging, om als concept te bewaren. */
  readonly textChange = output<string>();
  /** Opslaan als opgelost, met het resultaat. */
  readonly save = output<string>();
  /** Opnieuw beginnen met de samenvoeging van git. */
  readonly restart = output();
  /** Claude om een voorstel vragen, met de tekst zoals hij nu is. */
  readonly suggest = output<string>();

  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);
  private readonly host = viewChild.required<ElementRef<HTMLElement>>('editor');

  private view: EditorView | null = null;
  /** Welk bestand en welke begintekst er in de editor geladen zijn. */
  private loaded: { file: ConflictFile; text: string } | null = null;

  protected readonly text = signal('');
  private readonly cursor = signal(0);

  protected readonly blocks = computed(() => parseConflicts(this.text()));
  /** Het conflict onder de cursor, anders het volgende, anders het laatste; `-1` zonder conflicten. */
  protected readonly active = computed(() => {
    const blocks = this.blocks();
    const index = blockAt(blocks, this.cursor());

    return index === -1 ? blocks.length - 1 : index;
  });
  protected readonly block = computed<ConflictBlock | null>(() => this.blocks()[this.active()] ?? null);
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

    return [
      { choice: 'ours', label: 'Ours', title: `The version from ${ours}` },
      { choice: 'theirs', label: 'Theirs', title: `The version from ${theirs}` },
      { choice: 'ours-theirs', label: 'Both, ours first', title: `${ours}, with ${theirs} below it` },
      { choice: 'theirs-ours', label: 'Both, theirs first', title: `${theirs}, with ${ours} below it` },
      { choice: 'base', label: 'Base', title: 'The version from before both changes' },
    ];
  });

  /** Waarom Claude het conflict waar je nu bent zo oploste: één zin onder het resultaat. */
  protected readonly reason = computed(() => {
    const all = this.explanations() ?? [];
    const items = all.filter((item) => item !== '');
    const blocks = this.blocks().length;

    if (items.length === 0) {
      return null;
    }

    // Is alles opgelost (het voorstel is toegepast), dan staat de hele uitleg er. Staan er nog evenveel conflicten als uitleggen,
    // dan hoort de uitleg bij het conflict waar je bent. Anders klopt de volgorde niet meer en zeggen we niets.
    if (blocks === 0) {
      return items.join(' ');
    }

    return blocks === all.length ? all[this.active()] || null : null;
  });
  protected readonly oursIntents = computed(() => this.intents()?.ours ?? null);
  protected readonly theirsIntents = computed(() => this.intents()?.theirs ?? null);

  constructor() {

    afterNextRender(() => this.load(this.file(), this.initialText()));

    effect(() => {
      const file = this.file();
      const text = this.initialText();

      untracked(() => this.load(file, text));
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

  /** Vervangt het conflict onder de cursor door een keuze. */
  protected choose(choice: BlockChoice): void {

    const block = this.block();

    if (this.view === null || block === null) {
      return;
    }

    this.view.dispatch({
      changes: { from: block.from, to: block.to, insert: resolveBlock(block, choice) },
      selection: { anchor: block.from },
      scrollIntoView: true,
      userEvent: 'input.conflict',
    });
  }

  /** Zet de cursor op een conflict en scrolt erheen. */
  protected goTo(index: number): void {

    const block = this.blocks()[index];

    if (this.view === null || block === undefined) {
      return;
    }

    this.view.dispatch({ selection: { anchor: block.from }, effects: EditorView.scrollIntoView(block.from, { y: 'start', yMargin: 48 }) });
    this.view.focus();
  }

  /** De regel bij een intentie: de vraag, de opdracht of het commitbericht, met de commit erbij. */
  protected intentLabel(entry: ConflictIntent): string {

    switch (entry.source) {
      case 'note':
        return `Request ${entry.commit}`;
      case 'task':
        return 'Agent task';
      default:
        return `Commit ${entry.commit}`;
    }
  }

  /** Wat er meer is dan getoond wordt, voor de kant `side`. */
  protected moreText(side: SideIntents): string {

    return `and ${side.more} more`;
  }

  protected onSuggest(): void {

    this.suggest.emit(this.view?.state.doc.toString() ?? this.text());
  }

  /**
   * Vervangt elk conflict door de tekst van een voorstel, in één stap: Ctrl+Z draait het hele
   * voorstel terug.
   *
   * @returns `false` als het aantal conflicten intussen anders is; er verandert dan niets.
   */
  applySuggestions(texts: readonly string[]): boolean {

    const view = this.view;

    if (view === null) {
      return false;
    }

    const doc = view.state.doc.toString();
    const blocks = parseConflicts(doc);

    if (blocks.length === 0 || blocks.length !== texts.length) {
      return false;
    }

    const changes = blocks.map((block, i) => {
      // Het blok eindigt met een regeleinde; de vervanging dan ook, anders plakt de volgende regel eraan.
      const insert = doc.charAt(block.to - 1) === '\n' && texts[i] !== '' && !texts[i].endsWith('\n') ? `${texts[i]}\n` : texts[i];

      return { from: block.from, to: block.to, insert };
    });

    view.dispatch({ changes, selection: { anchor: blocks[0].from }, scrollIntoView: true, userEvent: 'input.claude' });

    return true;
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

    const state = EditorState.create({ doc: text, extensions: this.extensions() });

    if (this.view === null) {
      this.view = new EditorView({ state, parent: host });
    } else {
      this.view.setState(state);
    }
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
      keymap.of([...defaultKeymap, ...historyKeymap, ...searchKeymap, indentWithTab]),
      conflictHighlight,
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
