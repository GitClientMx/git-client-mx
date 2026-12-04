import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import {
  ChangeDetectionStrategy,
  Component,
  DOCUMENT,
  DestroyRef,
  ElementRef,
  Injector,
  ViewEncapsulation,
  afterNextRender,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import type * as Monaco from 'monaco-editor/editor/editor.api';

import { openContextMenu } from '../ui/context-menu';
import { Icon } from '../ui/icon';
import { matchDecorations } from './decorations';
import { languageForPath } from './languages';
import { MonacoApi, MonacoLoader } from './monaco-loader';
import { viewerTheme } from './theme';

/** De editor met wat erbij hoort, zodra Monaco geladen is. */
interface View {
  monaco: MonacoApi;
  editor: Monaco.editor.IStandaloneCodeEditor;
  decorations: Monaco.editor.IEditorDecorationsCollection;
}

/** Telt de modellen, zodat elk een eigen adres heeft. */
let models = 0;

/**
 * Een bestand in Monaco: regelnummers, kleur naar de extensie, folding. Alleen-lezen, tot `editable` aanstaat; dan meldt
 * `textChange` elke wijziging. Er is één editor; een ander bestand of een andere tekst vervangt alleen het model. `found` zijn de regels (vanaf 0) die gemarkeerd worden; de eerste komt in beeld.
 * `lineClick` geeft de regel (vanaf 1) waarop geklikt is.
 *
 * Monaco tekent zijn eigen selectie, die het contextmenu van de app niet ziet; daarom staat hier een eigen Copy.
 *
 * Zonder view encapsulation: de elementen die Monaco maakt, krijgen de attributen van Angular niet. Alles in de stijlen begint
 * daarom met `app-code-viewer`.
 */
@Component({
  selector: 'app-code-viewer',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon],
  template: `
    @if (failed()) {
      <p class="code-viewer__message" role="alert">The file viewer could not be loaded. Open the file again to retry.</p>
    }
    <div #box class="code-viewer__box" (contextmenu)="openMenu($event)"></div>
    <!-- Leeg en zonder afmetingen: het menu opent vanuit openMenu op de plek van de muis. -->
    <span #anchor [cdkContextMenuTriggerFor]="menu"></span>

    <ng-template #menu>
      <div class="menu code-viewer__menu" cdkMenu>
        <button type="button" class="menu__item" cdkMenuItem [disabled]="selectedText() === ''" (cdkMenuItemTriggered)="copy()">
          <app-icon name="copy" [size]="14" />
          <span>Copy</span>
        </button>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="selectAll()">
          <app-icon name="select-all" [size]="14" />
          <span>Select all</span>
        </button>
      </div>
    </ng-template>
  `,
  styles: `
    app-code-viewer {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-width: 0;
      min-height: 0;

      .code-viewer__box {
        flex: 1;
        min-height: 0;
        overflow: hidden;
      }

      .code-viewer__message {
        padding: var(--space-3);
        color: var(--color-text-muted);
      }

      .code-viewer__match {
        background: color-mix(in srgb, var(--color-warning) 18%, transparent);
      }
    }

    // Het menu staat in de overlay, buiten het component.
    .code-viewer__menu {
      min-width: 160px;
    }
  `,
  encapsulation: ViewEncapsulation.None,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CodeViewer {

  /** De inhoud van het bestand. */
  readonly text = input.required<string>();
  /** Het pad in de repository; de extensie bepaalt de taal. */
  readonly path = input.required<string>();
  /** De te markeren regels, geteld vanaf 0. */
  readonly found = input<ReadonlySet<number>>(new Set());
  /** Of er in het bestand getypt kan worden. */
  readonly editable = input(false);
  /** De hele tekst, na elke wijziging door de gebruiker. */
  readonly textChange = output<string>();
  /** De regel waarop geklikt is, geteld vanaf 1. */
  readonly lineClick = output<number>();

  private readonly loader = inject(MonacoLoader);
  private readonly clipboard = inject(Clipboard);
  private readonly document = inject(DOCUMENT);
  private readonly injector = inject(Injector);
  private readonly box = viewChild.required<ElementRef<HTMLElement>>('box');
  private readonly anchor = viewChild.required<ElementRef<HTMLElement>>('anchor');
  private readonly menu = viewChild(CdkMenu);

  private readonly view = signal<View | null>(null);
  /** Het model dat in de editor staat; de markeringen horen bij een model, en komen na een wissel opnieuw. */
  private readonly model = signal<Monaco.editor.ITextModel | null>(null);
  protected readonly failed = signal(false);
  protected readonly selectedText = signal('');
  private destroyed = false;
  private shownPath = '';
  private stopWatchingTheme = (): void => undefined;

  constructor() {

    afterNextRender(() => void this.create());

    effect(() => {
      const view = this.view();
      const text = this.text();
      const path = this.path();

      if (view !== null) {
        untracked(() => this.show(view, text, path));
      }
    });

    effect(() => {
      const view = this.view();
      const editable = this.editable();

      // Alleen-lezen gaat Tab de editor in en er weer uit; bij bewerken typt het een tab (Ctrl+M wisselt).
      view?.editor.updateOptions({ readOnly: !editable, domReadOnly: !editable, tabFocusMode: !editable });
    });

    effect(() => {
      const view = this.view();
      const model = this.model();
      const found = this.found();

      if (view !== null && model !== null) {
        untracked(() => this.mark(view, found));
      }
    });

    inject(DestroyRef).onDestroy(() => this.dispose());
  }

  protected openMenu(event: MouseEvent): void {

    // Met Shift blijft het menu van de webview, zoals overal in de app.
    if (event.shiftKey) {
      return;
    }

    event.preventDefault();
    event.stopPropagation();

    const editor = this.view()?.editor;
    const selection = editor?.getSelection();

    if (editor === undefined || selection === null || selection === undefined) {
      return;
    }

    this.selectedText.set(editor.getModel()?.getValueInRange(selection) ?? '');
    openContextMenu(this.anchor().nativeElement, event);
    afterNextRender(() => this.menu()?.focusFirstItem('mouse'), { injector: this.injector });
  }

  protected copy(): void {

    this.clipboard.copy(this.selectedText());
    this.view()?.editor.focus();
  }

  protected selectAll(): void {

    const editor = this.view()?.editor;
    const range = editor?.getModel()?.getFullModelRange();

    if (editor !== undefined && range !== undefined) {
      editor.setSelection(range);
      editor.focus();
    }
  }

  private async create(): Promise<void> {

    let monaco: MonacoApi;

    try {
      monaco = await this.loader.load();
    } catch (error) {
      console.error('Monaco could not be loaded', error);
      this.failed.set(true);

      return;
    }

    // Een snelle klik verder: het component is er niet meer.
    if (this.destroyed) {
      return;
    }

    this.watchTheme(monaco);

    const tokens = getComputedStyle(this.document.documentElement);
    const editor = monaco.editor.create(this.box().nativeElement, {
      model: null,
      readOnly: true,
      domReadOnly: true,
      tabFocusMode: true,
      // Met een gewoon tekstvak ziet de app dat de focus in een editor staat, en doen haar sneltoetsen daar niets.
      editContext: false,
      automaticLayout: true,
      lineNumbers: 'on',
      minimap: { enabled: false },
      wordWrap: 'off',
      folding: true,
      contextmenu: false,
      scrollBeyondLastLine: false,
      renderLineHighlight: 'none',
      // De strook rechts met streepjes zegt hier niets: er zijn geen fouten of wijzigingen te tonen.
      overviewRulerLanes: 0,
      overviewRulerBorder: false,
      hideCursorInOverviewRuler: true,
      occurrencesHighlight: 'off',
      selectionHighlight: false,
      bracketPairColorization: { enabled: false },
      stickyScroll: { enabled: false },
      fontFamily: tokens.getPropertyValue('--font-mono').trim() || undefined,
      fontSize: parseFloat(tokens.getPropertyValue('--font-size-sm')) || 12,
    });

    editor.onMouseDown((event) => {
      const line = event.target.position?.lineNumber;

      if (event.event.leftButton && line !== undefined) {
        this.lineClick.emit(line);
      }
    });

    this.view.set({ monaco, editor, decorations: editor.createDecorationsCollection() });
  }

  /** Zet een nieuw model in de editor en ruimt het vorige op. */
  private show(view: View, text: string, path: string): void {

    const previous = this.model();

    // De eigen wijziging die als invoer terugkomt: een nieuw model zou de cursor en Ctrl+Z kwijtraken.
    if (previous !== null && path === this.shownPath && previous.getValue() === text) {
      return;
    }

    const uri = view.monaco.Uri.from({ scheme: 'inmemory', authority: 'browse', path: `/${++models}/${path}` });
    const model = view.monaco.editor.createModel(text, languageForPath(path), uri);

    // Hetzelfde bestand dat elders veranderde: de cursor en de plek in beeld blijven.
    const place = path === this.shownPath ? view.editor.saveViewState() : null;

    model.onDidChangeContent(() => this.textChange.emit(model.getValue()));
    this.shownPath = path;
    view.editor.setModel(model);
    view.editor.restoreViewState(place);
    view.editor.updateOptions({ ariaLabel: `Contents of ${path}` });
    previous?.dispose();
    this.model.set(model);
  }

  private mark(view: View, found: ReadonlySet<number>): void {

    const decorations = matchDecorations(found);

    view.decorations.set(decorations);

    if (decorations.length > 0) {
      view.editor.revealLineInCenterIfOutsideViewport(decorations[0].range.startLineNumber);
    }
  }

  /**
   * Zet het thema van Monaco, en opnieuw als de app van thema wisselt: door een keuze van de gebruiker (`data-theme` op de
   * root) of, met "systeem", door het besturingssysteem.
   */
  private watchTheme(monaco: MonacoApi): void {

    const root = this.document.documentElement;
    const system = this.document.defaultView?.matchMedia?.('(prefers-color-scheme: dark)');
    const apply = (): void => {

      const chosen = root.dataset['theme'];
      const dark = chosen === undefined ? system?.matches === true : chosen === 'dark';
      const name = dark ? 'app-dark' : 'app-light';
      const tokens = getComputedStyle(root);

      monaco.editor.defineTheme(name, viewerTheme((property) => tokens.getPropertyValue(property), dark));
      monaco.editor.setTheme(name);
    };
    const observer = new MutationObserver(apply);

    apply();
    observer.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
    system?.addEventListener('change', apply);

    this.stopWatchingTheme = (): void => {

      observer.disconnect();
      system?.removeEventListener('change', apply);
    };
  }

  private dispose(): void {

    this.destroyed = true;
    this.stopWatchingTheme();
    this.view()?.editor.dispose();
    this.model()?.dispose();
  }
}
