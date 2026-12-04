import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, inject, signal, viewChild } from '@angular/core';

import { openContextMenu } from './context-menu';
import { Icon } from './icon';
import { canReadClipboard, readClipboardText, selectedTextAt } from './selection';

/** Een veld waarin het menu kan knippen en plakken. */
type Field = HTMLInputElement | HTMLTextAreaElement;

/** Invoervelden met tekst; een vinkje of een kleurkiezer heeft niets te knippen of te plakken. */
const TEXT_TYPES = new Set(['text', 'search', 'url', 'tel', 'email', 'password', 'number']);

/** Waar de rechtsklik op viel, vastgelegd voordat het menu de focus pakt. */
interface Target {
  /** Het veld onder de muis, of `null` bij geselecteerde tekst. */
  field: Field | null;
  /** De geselecteerde tekst. */
  text: string;
  /** De selectie in het veld; `null` als het veld die niet kent (een getal). */
  start: number | null;
  end: number | null;
}

/**
 * Het contextmenu waar een paneel zelf geen menu heeft. Het menu van de webview (Terug, Opnieuw
 * laden, Inspecteren) hoort niet in een desktop-app: dat komt hier nooit. Op een invoerveld staan
 * Knippen, Kopiëren, Plakken en Alles selecteren, op geselecteerde tekst Kopiëren; elders niets.
 *
 * Een paneel met een eigen menu (CDK) stopt de rechtsklik, dus die komt hier niet aan. Met Shift
 * ingedrukt blijft het menu van de webview: in een ontwikkelbuild staat daar Inspecteren in.
 */
@Component({
  selector: 'app-text-menu',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon],
  template: `
    <!-- Leeg en zonder afmetingen: het menu opent vanuit onContextMenu op de plek van de muis. -->
    <span #anchor [cdkContextMenuTriggerFor]="menu"></span>

    <ng-template #menu>
      <div class="menu text-menu" cdkMenu>
        @if (target(); as t) {
          @if (t.field) {
            <button type="button" class="menu__item" cdkMenuItem [disabled]="!canCopy() || t.field.readOnly" (cdkMenuItemTriggered)="cut(t)">
              <app-icon name="cut" [size]="14" />
              <span>Cut</span>
            </button>
          }
          <button type="button" class="menu__item" cdkMenuItem [disabled]="!canCopy()" (cdkMenuItemTriggered)="copy(t)">
            <app-icon name="copy" [size]="14" />
            <span>Copy</span>
          </button>
          @if (t.field) {
            <button type="button" class="menu__item" cdkMenuItem [disabled]="t.field.readOnly || !pasteAllowed()" (cdkMenuItemTriggered)="paste(t)">
              <app-icon name="paste" [size]="14" />
              <span>Paste</span>
              @if (!pasteAllowed() && !t.field.readOnly) {
                <span class="menu__hint">Paste with the keyboard</span>
              }
            </button>
            <div class="menu__separator" role="separator"></div>
            <button type="button" class="menu__item" cdkMenuItem [disabled]="t.field.value === ''" (cdkMenuItemTriggered)="selectAll(t)">
              <app-icon name="select-all" [size]="14" />
              <span>Select all</span>
            </button>
          }
        }
      </div>
    </ng-template>
  `,
  styles: `
    // Smaller dan de menu's met acties: vier korte woorden.
    .text-menu {
      min-width: 160px;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:contextmenu)': 'onContextMenu($event)' },
})
export class TextMenu {

  private readonly clipboard = inject(Clipboard);
  private readonly injector = inject(Injector);
  private readonly trigger = viewChild.required(CdkContextMenuTrigger);
  private readonly anchor = viewChild.required<ElementRef<HTMLElement>>('anchor');
  private readonly menu = viewChild(CdkMenu);

  protected readonly target = signal<Target | null>(null);
  protected readonly pasteAllowed = signal(true);
  /** Een wachtwoord kopieer je niet, net als in een browser. */
  protected readonly canCopy = computed(() => {
    const target = this.target();

    return target !== null && target.text !== '' && target.field?.type !== 'password';
  });

  protected onContextMenu(event: MouseEvent): void {

    if (event.shiftKey || event.defaultPrevented) {
      return;
    }

    // De runtime van Wails heeft op window een eigen handler die over het menu van de webview
    // beslist; dat doet dit menu al, dus die hoeft de rechtsklik niet meer te zien.
    event.preventDefault();
    event.stopPropagation();

    const element = event.target instanceof Element ? event.target : null;

    // Een rechtsklik in een open menu doet niets.
    if (element === null || element.closest('.menu') !== null) {
      return;
    }

    const target = targetOf(element, event);

    if (target === null) {
      return;
    }

    this.target.set(target);

    if (target.field !== null) {
      void canReadClipboard().then((allowed) => this.pasteAllowed.set(allowed));
    }

    openContextMenu(this.anchor().nativeElement, event);
    // Met de focus in het menu werken de pijltjes en Escape, zoals bij de andere menu's.
    afterNextRender(() => this.menu()?.focusFirstItem('mouse'), { injector: this.injector });
  }

  constructor() {

    // Escape sluit alleen dit menu. Een dialoog eronder (zoals Stash changes) luistert op body
    // ook naar Escape, en CdkMenu houdt die niet tegen; daarom hier vooraan, in de capture-fase.
    const onKeydown = (event: KeyboardEvent): void => this.onKeydown(event);

    window.addEventListener('keydown', onKeydown, true);
    inject(DestroyRef).onDestroy(() => window.removeEventListener('keydown', onKeydown, true));
  }

  /** Escape: het menu dicht en terug naar het veld, met de selectie zoals hij was. */
  private onKeydown(event: KeyboardEvent): void {

    if (event.key !== 'Escape' || !this.trigger().isOpen()) {
      return;
    }

    event.stopPropagation();
    event.preventDefault();
    this.trigger().close();

    const target = this.target();

    if (target !== null) {
      restore(target);
    }
  }

  protected copy(target: Target): void {

    this.clipboard.copy(target.text);
    restore(target);
  }

  protected cut(target: Target): void {

    this.clipboard.copy(target.text);

    // execCommand en niet value aanpassen: zo kan Ctrl+Z het terugdraaien en hoort Angular het.
    if (restore(target)) {
      document.execCommand('delete');
    }
  }

  protected async paste(target: Target): Promise<void> {

    const text = await readClipboardText();

    if (restore(target) && text !== null) {
      document.execCommand('insertText', false, text);
    }
  }

  protected selectAll(target: Target): void {

    target.field?.focus();
    target.field?.select();
  }
}

function targetOf(element: Element, event: MouseEvent): Target | null {

  const field = element instanceof HTMLTextAreaElement || (element instanceof HTMLInputElement && TEXT_TYPES.has(element.type)) ? element : null;

  if (field === null) {
    const text = selectedTextAt(event);

    return text === '' ? null : { field: null, text, start: null, end: null };
  }

  if (field.disabled) {
    return null;
  }

  const start = field.selectionStart;
  const end = field.selectionEnd;
  const text = start === null || end === null ? '' : field.value.slice(start, end);

  return { field, text, start, end };
}

/** Zet de focus en de selectie terug in het veld; `false` bij gewone tekst. */
function restore(target: Target): boolean {

  const field = target.field;

  if (field === null) {
    return false;
  }

  field.focus();

  if (target.start !== null && target.end !== null) {
    field.setSelectionRange(target.start, target.end);
  }

  return true;
}
