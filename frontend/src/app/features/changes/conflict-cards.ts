import { EditorState, Extension, Range, StateEffect, StateField } from '@codemirror/state';
import { Decoration, DecorationSet, EditorView, WidgetType } from '@codemirror/view';

import { BlockChoice, ConflictBlock, blockAt, parseConflicts } from '../../shared/merge/conflict-blocks';

/** Een voorstel van Claude voor één conflict. */
export interface CardSuggestion {
  text: string;
  explanation: string;
  intentsExclude: boolean;
}

/** Wat de kaarten van buiten de editor nodig hebben. */
export interface CardContext {
  oursLabel: string;
  theirsLabel: string;
  busy: boolean;
  /** De conflicten die met de hand bewerkt worden, op `blockKey`: die staan als tekst met markeringen in de editor. */
  editing: ReadonlySet<string>;
  /** De voorstellen van Claude, op `blockKey`. */
  suggestions: ReadonlyMap<string, CardSuggestion>;
}

/** Wat een knop op een kaart doet; `index` telt de conflicten in de tekst van nu, vanaf 0. */
export interface CardActions {
  choose(index: number, choice: BlockChoice): void;
  accept(index: number): void;
  edit(index: number, editing: boolean): void;
}

/** Tekent de kaarten opnieuw met de context van nu, bijvoorbeeld na een voorstel van Claude. */
export const refreshCards = StateEffect.define<null>();

/** Herkent een conflict aan zijn twee kanten, ook als de tekst erboven verschuift. */
export function blockKey(block: ConflictBlock): string {

  return `${block.ours.text}\u0000${block.theirs.text}`;
}

/** Het conflict onder de cursor, anders het volgende, anders het laatste; `-1` zonder conflicten. */
export function activeIndex(blocks: readonly ConflictBlock[], position: number): number {

  const index = blockAt(blocks, position);

  return index === -1 ? blocks.length - 1 : index;
}

/** Een knop zegt de naam van de kant als die kort is, en anders wat de kant is. */
export function shortLabel(label: string, role: string): string {

  return label.length <= 20 ? label : role;
}

interface CardState {
  decorations: DecorationSet;
  active: number;
}

/**
 * Elk conflict als kaart in het resultaat (canvas D41): de markeringen van git blijven de enige bron in de tekst, maar
 * staan niet meer in beeld. De kaart toont beide kanten in kleur, met de keuzes erboven. Een conflict dat je met de hand
 * bewerkt, staat als gewone tekst met markeringen, met een regel erboven om terug te gaan naar de kaart.
 */
export function conflictCards(context: () => CardContext, actions: CardActions): Extension {

  const build = (state: EditorState): CardState => {
    const doc = state.doc.toString();
    const blocks = parseConflicts(doc);
    const ctx = context();
    const active = activeIndex(blocks, state.selection.main.head);
    const ranges: Range<Decoration>[] = [];

    blocks.forEach((block, index) => {
      const key = blockKey(block);
      const props: CardProps = { index, total: blocks.length, block, ctx, active: index === active, suggestion: ctx.suggestions.get(key) ?? null };

      if (ctx.editing.has(key)) {
        ranges.push(Decoration.widget({ widget: new EditingLine(props, actions), block: true, side: -1 }).range(block.from));
      } else {
        const end = doc.charAt(block.to - 1) === '\n' ? block.to - 1 : block.to;

        ranges.push(Decoration.replace({ widget: new ConflictCard(props, actions), block: true }).range(block.from, end));
      }
    });

    return { decorations: Decoration.set(ranges, true), active };
  };

  const field = StateField.define<CardState>({
    create: build,
    update: (value, tr) => {
      if (tr.docChanged || tr.effects.some((effect) => effect.is(refreshCards))) {
        return build(tr.state);
      }

      if (tr.selection === undefined) {
        return value;
      }

      // Alleen de cursor bewoog: opnieuw tekenen als hij in een ander conflict kwam.
      const active = activeIndex(parseConflicts(tr.state.doc.toString()), tr.state.selection.main.head);

      return active === value.active ? value : build(tr.state);
    },
    provide: (f) => [EditorView.decorations.from(f, (value) => value.decorations), EditorView.atomicRanges.of((view) => view.state.field(f).decorations)],
  });

  return [field, cardTheme];
}

interface CardProps {
  index: number;
  total: number;
  block: ConflictBlock;
  ctx: CardContext;
  active: boolean;
  suggestion: CardSuggestion | null;
}

function signature(props: CardProps): string {

  const { index, total, block, ctx, active, suggestion } = props;

  return JSON.stringify([index, total, block.line, block.ours.text, block.base?.text ?? null, block.theirs.text, ctx.oursLabel, ctx.theirsLabel, ctx.busy, active, suggestion]);
}

class ConflictCard extends WidgetType {

  private readonly key: string;

  constructor(private readonly props: CardProps, private readonly actions: CardActions) {

    super();
    this.key = signature(props);
  }

  override eq(other: ConflictCard): boolean {

    return other.key === this.key;
  }

  override ignoreEvent(): boolean {

    return true;
  }

  override toDOM(): HTMLElement {

    const { index, total, block, ctx, active, suggestion } = this.props;
    const ours = shortLabel(ctx.oursLabel, 'current');
    const theirs = shortLabel(ctx.theirsLabel, 'incoming');
    const card = element('div', 'cm-merge-card');

    card.classList.toggle('cm-merge-card--active', active);
    card.classList.toggle('cm-merge-card--claude', suggestion !== null);
    card.setAttribute('role', 'group');
    card.setAttribute('aria-label', `Conflict ${index + 1} of ${total}`);

    const head = element('div', 'cm-merge-card__head');

    head.append(element('span', 'cm-merge-card__title', `Conflict ${index + 1} of ${total}`), element('span', 'cm-merge-card__line', `line ${block.line}`));

    if (suggestion !== null) {
      head.append(element('span', 'cm-merge-card__chip', 'Claude suggests'));
    }

    head.append(element('span', 'cm-merge-card__spacer'));

    if (suggestion !== null) {
      head.append(this.button('Accept', 'button--primary cm-merge-card__accept', "Use Claude's suggestion for this conflict", () => this.actions.accept(index)));
    }

    head.append(
      this.button(`Use ${ours}`, 'cm-merge-card__use cm-merge-card__use--ours', `The lines from ${ctx.oursLabel}`, () => this.actions.choose(index, 'ours')),
      this.button(`Use ${theirs}`, 'cm-merge-card__use cm-merge-card__use--theirs', `The lines from ${ctx.theirsLabel}`, () => this.actions.choose(index, 'theirs')),
      this.both(index, ours, theirs, block.base !== null),
      this.button('Edit by hand', 'cm-merge-card__edit', "Show the lines with git's markers and type the result yourself", () => this.actions.edit(index, true)),
    );
    card.append(head, side('ours', ctx.oursLabel, 'current', block.ours.text, block.theirs.text), side('theirs', ctx.theirsLabel, 'incoming', block.theirs.text, block.ours.text));

    if (suggestion !== null) {
      const claude = side('claude', "Claude's suggestion", '', suggestion.text, null);

      if (suggestion.explanation !== '') {
        const why = element('p', 'cm-merge-card__why');

        why.append(element('strong', '', 'Why: '), document.createTextNode(suggestion.explanation));
        claude.append(why);
      }

      if (suggestion.intentsExclude) {
        const warning = element('p', 'cm-merge-card__warning', 'The intents of both sides exclude each other, so they cannot both hold. Claude kept one side: decide for yourself which one you want.');

        warning.setAttribute('role', 'alert');
        claude.append(warning);
      }

      card.append(claude);
    }

    return wrap(card);
  }

  /** "Both ▾": beide kanten in een volgorde, of de basis. */
  private both(index: number, ours: string, theirs: string, hasBase: boolean): HTMLElement {

    const details = element('details', 'cm-merge-card__both');
    const summary = element('summary', 'button button--small', 'Both ▾');
    const menu = element('div', 'cm-merge-card__menu');
    const pick = (choice: BlockChoice) => (): void => {
      details.removeAttribute('open');
      this.actions.choose(index, choice);
    };

    summary.title = 'Keep both sides, or the version from before both changes';
    menu.append(
      this.button(`Both, ${ours} first`, 'cm-merge-card__menu-item', '', pick('ours-theirs')),
      this.button(`Both, ${theirs} first`, 'cm-merge-card__menu-item', '', pick('theirs-ours')),
      this.button('Base, from before both changes', 'cm-merge-card__menu-item', hasBase ? '' : 'Git did not record the base for this conflict', pick('base'), !hasBase),
    );
    details.append(summary, menu);

    return details;
  }

  private button(label: string, extra: string, title: string, run: () => void, disabled = false): HTMLButtonElement {

    const button = element('button', `button button--small ${extra}`, label);

    button.type = 'button';
    button.disabled = disabled || this.props.ctx.busy;

    if (title !== '') {
      button.title = title;
    }

    button.addEventListener('click', (event) => {
      event.preventDefault();
      run();
    });

    return button;
  }
}

/** Boven een conflict dat je met de hand bewerkt: wat er aan de hand is, en terug naar de kaart. */
class EditingLine extends WidgetType {

  private readonly key: string;

  constructor(private readonly props: CardProps, private readonly actions: CardActions) {

    super();
    this.key = signature(props);
  }

  override eq(other: EditingLine): boolean {

    return other.key === this.key;
  }

  override ignoreEvent(): boolean {

    return true;
  }

  override toDOM(): HTMLElement {

    const { index, total } = this.props;
    const line = element('div', 'cm-merge-edit');
    const back = element('button', 'button button--small', 'Show as card');

    line.append(
      element('span', 'cm-merge-edit__title', `Conflict ${index + 1} of ${total}`),
      element('span', 'cm-merge-edit__text', "Editing by hand: remove git's markers when you are done."),
      element('span', 'cm-merge-card__spacer'),
      back,
    );
    back.type = 'button';
    back.addEventListener('click', (event) => {
      event.preventDefault();
      this.actions.edit(index, false);
    });

    return wrap(line, 'cm-merge-wrap--edit');
  }
}

/** Eén kant van een conflict: de naam, en de regels; een regel die de andere kant niet heeft, valt op. */
function side(kind: 'ours' | 'theirs' | 'claude', label: string, role: string, text: string, other: string | null): HTMLElement {

  const section = element('div', `cm-merge-card__side cm-merge-card__side--${kind}`);
  const head = element('div', 'cm-merge-card__label', label);
  const code = element('div', 'cm-merge-card__code');
  const lines = linesOf(text);
  const others = new Set(other === null ? [] : linesOf(other));

  if (role !== '') {
    head.append(element('span', 'cm-merge-card__role', role));
  }

  if (lines.length === 0) {
    code.append(element('div', 'cm-merge-card__empty', '(no lines)'));
  }

  for (const line of lines) {
    const row = element('div', 'cm-merge-card__code-line', line === '' ? ' ' : line);

    row.classList.toggle('cm-merge-card__code-line--only', other !== null && line.trim() !== '' && !others.has(line));
    code.append(row);
  }

  section.append(head, code);

  return section;
}

/** Ruimte rond een kaart als padding en niet als marge: CodeMirror meet de hoogte van een blok zonder marges. */
function wrap(child: HTMLElement, extra = ''): HTMLElement {

  const outer = element('div', `cm-merge-wrap ${extra}`.trim());

  outer.append(child);

  return outer;
}

function linesOf(text: string): string[] {

  if (text === '') {
    return [];
  }

  const lines = text.split('\n').map((line) => (line.endsWith('\r') ? line.slice(0, -1) : line));

  return text.endsWith('\n') ? lines.slice(0, -1) : lines;
}

function element<K extends keyof HTMLElementTagNameMap>(tag: K, className: string, text?: string): HTMLElementTagNameMap[K] {

  const node = document.createElement(tag);

  if (className !== '') {
    node.className = className;
  }

  if (text !== undefined) {
    node.textContent = text;
  }

  return node;
}

const CURRENT = 'var(--color-accent)';
const INCOMING = 'var(--color-success)';
const CLAUDE = 'var(--graph-4, #8250df)';

/** De kaarten in de kleuren van de app: huidig blauw, binnenkomend groen, Claude paars. */
const cardTheme = EditorView.theme({
  '.cm-merge-wrap': { padding: '6px 16px 6px 4px' },
  '.cm-merge-wrap--edit': { padding: '6px 16px 2px 4px' },
  '.cm-merge-card': {
    overflow: 'hidden',
    border: '1px solid var(--color-border)',
    borderRadius: '9px',
    backgroundColor: 'var(--color-bg)',
    fontFamily: 'var(--font-sans)',
    fontSize: '12.5px',
    lineHeight: '1.45',
    whiteSpace: 'normal',
  },
  '.cm-merge-card--active': { borderColor: CURRENT, boxShadow: `0 0 0 1px ${CURRENT}` },
  '.cm-merge-card--claude': { borderColor: CLAUDE, boxShadow: `0 0 0 1px ${CLAUDE}` },
  '.cm-merge-card__head': {
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: '6px',
    padding: '6px 10px',
    borderBottom: '1px solid var(--color-border)',
    backgroundColor: 'var(--color-bg-subtle)',
  },
  '.cm-merge-card__title': { fontWeight: '600' },
  '.cm-merge-card__line': { color: 'var(--color-text-muted)' },
  '.cm-merge-card__chip': {
    padding: '1px 7px',
    borderRadius: '5px',
    backgroundColor: `color-mix(in srgb, ${CLAUDE} 14%, transparent)`,
    color: CLAUDE,
    fontSize: '11.5px',
    fontWeight: '500',
  },
  '.cm-merge-card__spacer': { flex: '1' },
  '.cm-merge-card__use--ours': { color: CURRENT },
  '.cm-merge-card__use--theirs': { color: INCOMING },
  '.cm-merge-card__accept': { borderColor: CLAUDE, backgroundColor: CLAUDE, color: '#fff' },
  '.cm-merge-card__both': { position: 'relative' },
  '.cm-merge-card__both > summary': { listStyle: 'none', cursor: 'pointer' },
  '.cm-merge-card__both > summary::-webkit-details-marker': { display: 'none' },
  '.cm-merge-card__menu': {
    position: 'absolute',
    zIndex: '5',
    top: 'calc(100% + 4px)',
    right: '0',
    display: 'flex',
    flexDirection: 'column',
    minWidth: '220px',
    padding: '4px',
    border: '1px solid var(--color-border)',
    borderRadius: '8px',
    backgroundColor: 'var(--color-bg)',
    boxShadow: '0 8px 24px rgba(0, 0, 0, 0.16)',
  },
  '.cm-merge-card__menu-item': { justifyContent: 'flex-start', border: '0', backgroundColor: 'transparent', textAlign: 'left' },
  '.cm-merge-card__menu-item:hover:not(:disabled)': { backgroundColor: 'var(--color-bg-sunken)' },
  '.cm-merge-card__side--ours': { backgroundColor: `color-mix(in srgb, ${CURRENT} 6%, transparent)` },
  '.cm-merge-card__side--theirs': { backgroundColor: `color-mix(in srgb, ${INCOMING} 6%, transparent)` },
  '.cm-merge-card__side--claude': { backgroundColor: `color-mix(in srgb, ${CLAUDE} 6%, transparent)`, borderTop: `1px solid color-mix(in srgb, ${CLAUDE} 25%, transparent)` },
  '.cm-merge-card__label': { display: 'flex', gap: '6px', padding: '4px 10px 0', fontSize: '11.5px', fontWeight: '600' },
  '.cm-merge-card__side--ours .cm-merge-card__label': { color: CURRENT },
  '.cm-merge-card__side--theirs .cm-merge-card__label': { color: INCOMING },
  '.cm-merge-card__side--claude .cm-merge-card__label': { color: CLAUDE },
  '.cm-merge-card__role': { fontWeight: '500', opacity: '0.75' },
  '.cm-merge-card__code': { padding: '2px 0 6px', fontFamily: 'var(--font-mono)', fontSize: '12px', lineHeight: '1.5', whiteSpace: 'pre', overflowX: 'auto' },
  '.cm-merge-card__code-line': { padding: '0 10px' },
  '.cm-merge-card__side--ours .cm-merge-card__code-line--only': { backgroundColor: `color-mix(in srgb, ${CURRENT} 14%, transparent)` },
  '.cm-merge-card__side--theirs .cm-merge-card__code-line--only': { backgroundColor: `color-mix(in srgb, ${INCOMING} 14%, transparent)` },
  '.cm-merge-card__empty': { padding: '0 10px', color: 'var(--color-text-muted)', fontFamily: 'var(--font-sans)', fontStyle: 'italic' },
  '.cm-merge-card__why': { margin: '0', padding: '6px 10px 8px', color: 'var(--color-text)' },
  '.cm-merge-card__warning': { margin: '0 10px 8px', padding: '6px 8px', border: '1px solid var(--color-warning)', borderRadius: '6px', color: 'var(--color-text)' },
  '.cm-merge-edit': {
    display: 'flex',
    alignItems: 'center',
    gap: '8px',
    padding: '4px 8px',
    borderRadius: '7px',
    backgroundColor: 'var(--color-bg-sunken)',
    fontFamily: 'var(--font-sans)',
    fontSize: '12px',
  },
  '.cm-merge-edit__title': { fontWeight: '600' },
  '.cm-merge-edit__text': { color: 'var(--color-text-muted)' },
});
