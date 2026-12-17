import { Clipboard } from '@angular/cdk/clipboard';
import { CdkPortalOutlet } from '@angular/cdk/portal';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';

import { TOAST_CLOSE_MS, Toast, ToastStore } from '../../core/state/toast-store';
import { Icon } from './icon';

/**
 * Eén melding (canvas D51): een kaart in de toon van zijn soort, met waar hij vandaan komt klein boven de titel, het kruisje
 * rechtsboven, de uitleg eronder, wat git zei ingeklapt, en de knoppen rechtsonder. Houdt zijn eigen klok bij, zodat
 * pauzeren (muis erop, focus erin, venster op de achtergrond) de resterende tijd bewaart in plaats van opnieuw te beginnen.
 */
@Component({
  selector: 'app-toast-item',
  imports: [CdkPortalOutlet, Icon],
  template: `
    <span class="toast__icon" aria-hidden="true">
      @switch (toast().kind) {
        @case ('success') {
          <app-icon name="check" [size]="13" />
        }
        @case ('info') {
          i
        }
        @default {
          !
        }
      }
    </span>
    <div class="toast__body">
      @if (toast().context) {
        <p class="toast__context">{{ toast().context }}</p>
      }
      @if (toast().title; as title) {
        <p class="toast__title">{{ title }}</p>
      }
      <!-- Een lange fout scrollt binnen de melding: anders groeit hij boven het venster uit, met het kruisje erbij. -->
      @if (toast().message) {
        <p class="toast__message selectable" [class.toast__message--lead]="!toast().title">{{ toast().message }}</p>
      }
      @if (toast().detail) {
        <button type="button" class="toast__fold" [attr.aria-expanded]="open()" (click)="open.set(!open())">
          {{ open() ? 'Hide the details' : 'Show the details' }}
          <app-icon name="chevron" [size]="11" />
        </button>
        @if (open()) {
          <div class="toast__output">
            <div class="toast__caption">
              Details
              <button type="button" class="toast__copy" (click)="copy()">{{ copied() ? 'Copied' : 'Copy' }}</button>
            </div>
            <p class="toast__detail mono selectable">{{ toast().detail }}</p>
          </div>
        }
      }
      @if (toast().actions; as actions) {
        <div class="toast__actions">
          <ng-template [cdkPortalOutlet]="actions" />
        </div>
      }
    </div>
    @if (toast().closable) {
      <button type="button" class="toast__close" aria-label="Close" title="Close" (click)="closed.emit()">
        <app-icon name="close" [size]="13" />
      </button>
    }
  `,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: 10px;
      padding: 12px 10px 12px 14px;
      border: 1px solid var(--color-border);
      border-radius: 10px;
      background: var(--color-bg);
      box-shadow: inset 3px 0 0 var(--toast-tone), 0 10px 28px rgb(0 0 0 / 22%);
      color: var(--color-text);
      font-size: var(--font-size-md);
      pointer-events: auto;
      transition: opacity var(--toast-close-ms) ease, translate var(--toast-close-ms) ease;

      @starting-style {
        opacity: 0;
        translate: 0 8px;
      }
    }

    :host([data-kind='error']) {
      --toast-tone: var(--color-danger);
    }

    :host([data-kind='warning']) {
      --toast-tone: var(--color-warning);
    }

    :host([data-kind='info']) {
      --toast-tone: var(--color-accent);
    }

    :host([data-kind='success']) {
      --toast-tone: var(--color-success);
    }

    :host([data-state='closed']) {
      opacity: 0;
      translate: 16px 0;
    }

    :host(:focus-visible) {
      outline: 2px solid var(--color-focus);
      outline-offset: 2px;
    }

    .toast {
      &__icon {
        display: flex;
        flex: none;
        align-items: center;
        justify-content: center;
        width: 24px;
        height: 24px;
        border-radius: 7px;
        background: color-mix(in srgb, var(--toast-tone) 14%, transparent);
        color: var(--toast-tone);
        font-size: 13px;
        font-weight: 700;

        app-icon[data-icon] {
          color: inherit;
        }
      }

      &__body {
        display: flex;
        flex: 1;
        flex-direction: column;
        gap: 3px;
        min-width: 0;
      }

      &__context {
        margin: 0;
        color: var(--color-text-muted);
        font-size: 10.5px;
        font-weight: 600;
        letter-spacing: 0.05em;
        text-transform: uppercase;
      }

      &__title {
        margin: 0;
        font-weight: 600;
        line-height: 1.4;
        overflow-wrap: anywhere;
      }

      &__message {
        max-height: min(18rem, 40vh);
        margin: 0;
        overflow-y: auto;
        color: var(--color-text-muted);
        overflow-wrap: anywhere;
        white-space: pre-line;

        &--lead {
          color: var(--color-text);
        }
      }

      &__fold {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        align-self: flex-start;
        padding: 0;
        border: 0;
        background: none;
        color: var(--color-accent);
        font: inherit;
        font-size: var(--font-size-sm);
        cursor: pointer;

        app-icon[data-icon] {
          color: inherit;
        }

        &[aria-expanded='true'] app-icon {
          rotate: 180deg;
        }
      }

      &__output {
        margin-top: 2px;
        padding: 6px 8px;
        border: 1px solid var(--color-border);
        border-radius: 7px;
        background: var(--color-bg-subtle);
      }

      &__caption {
        display: flex;
        align-items: center;
        justify-content: space-between;
        color: var(--color-text-muted);
        font-size: 10.5px;
        font-weight: 600;
        letter-spacing: 0.06em;
        text-transform: uppercase;
      }

      &__copy {
        padding: 0;
        border: 0;
        background: none;
        color: var(--color-accent);
        font: inherit;
        letter-spacing: 0;
        text-transform: none;
        cursor: pointer;
      }

      &__detail {
        max-height: 160px;
        margin: 4px 0 0;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
        overflow-wrap: anywhere;
      }

      &__actions {
        display: flex;
        flex-wrap: wrap;
        justify-content: flex-end;
        gap: 6px;
        margin-top: 6px;
      }

      &__close {
        display: inline-flex;
        flex: none;
        padding: 4px;
        border: 0;
        border-radius: var(--radius-sm);
        background: none;
        color: var(--color-text-muted);
        cursor: pointer;

        &:hover {
          background: var(--color-bg-hover);
          color: var(--color-text);
        }
      }
    }

    @media (prefers-reduced-motion: reduce) {
      :host {
        transition: none;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[attr.role]': "toast().kind === 'error' || toast().kind === 'warning' ? 'alert' : 'status'",
    '[attr.aria-live]': "toast().kind === 'error' ? 'assertive' : 'polite'",
    'aria-atomic': 'true',
    '[attr.data-kind]': 'toast().kind',
    '[attr.data-state]': "toast().closing ? 'closed' : 'open'",
    // Dezelfde duur als waarna ToastStore de melding uit de lijst haalt, zodat de animatie klaar is als hij weg is.
    '[style.--toast-close-ms]': "closeMs + 'ms'",
    tabindex: '0',
    '(keydown.escape)': 'toast().closable && closed.emit()',
  },
})
class ToastItem {

  protected readonly closeMs = TOAST_CLOSE_MS;

  private readonly clipboard = inject(Clipboard);

  readonly toast = input.required<Toast>();
  /** Of de klok stil staat: de muis staat erop, de focus zit erin of het venster is niet actief. */
  readonly paused = input(false);
  readonly closed = output();

  /** Of wat git zei open staat. */
  protected readonly open = signal(false);
  protected readonly copied = signal(false);

  protected copy(): void {

    this.copied.set(this.clipboard.copy(this.toast().detail));
  }

  private remaining: number | null = null;
  private startedAt = 0;
  private timer: ReturnType<typeof setTimeout> | null = null;

  constructor() {

    effect(() => {
      const { timeout, closing } = this.toast();

      this.stop();

      // 0: blijft staan tot je hem sluit. Een fout moet je gezien hebben.
      if (timeout === 0 || closing || this.paused()) {
        return;
      }

      this.remaining ??= timeout;
      this.startedAt = Date.now();
      this.timer = setTimeout(() => this.closed.emit(), this.remaining);
    });

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /** Zet de klok stil en onthoudt hoeveel tijd er nog over was. */
  private stop(): void {

    if (this.timer === null) {
      return;
    }

    clearTimeout(this.timer);
    this.timer = null;
    this.remaining = Math.max(0, (this.remaining ?? 0) - (Date.now() - this.startedAt));
  }
}

/**
 * Waar de meldingen van ToastStore verschijnen: rechtsonder, boven de statusbalk. Eén keer in de
 * app, in de shell. Ook de meldingen die pagina's vasthouden (fouten met hun knoppen, waarschuwingen) staan hier.
 *
 * Nooit hoger dan het venster: wordt de stapel te hoog, dan scrollt hij vanaf de onderkant
 * (`column-reverse`), zodat de nieuwste in beeld blijft. Boven de overlays van CDK, zodat een fout
 * ook te zien is als er een dialoog open staat.
 *
 * F8 zet de focus op de meldingen, Escape sluit de melding met focus, en zolang de muis erop staat
 * of de focus erin zit, lopen de klokken niet. Een venster op de achtergrond pauzeert ook: dan heb
 * je de melding nog niet kunnen lezen.
 */
@Component({
  selector: 'app-toast-viewport',
  imports: [ToastItem],
  template: `
    <section
      #region
      class="toasts"
      tabindex="-1"
      aria-label="Notifications (F8)"
      (mouseenter)="hovered.set(true)"
      (mouseleave)="hovered.set(false)"
      (focusin)="focused.set(true)"
      (focusout)="focused.set(false)"
    >
      <ol class="toasts__list">
        @for (toast of store.toasts(); track toast.id) {
          <li class="toasts__item">
            <app-toast-item [toast]="toast" [paused]="hovered() || focused() || !windowActive()" (closed)="store.close(toast.id)" />
          </li>
        }
      </ol>
    </section>
  `,
  styles: `
    .toasts {
      position: fixed;
      right: var(--space-1);
      bottom: 24px;
      z-index: 1010;
      display: flex;
      flex-direction: column-reverse;
      width: 460px;
      max-width: calc(100vw - 2 * var(--space-1));
      max-height: calc(100vh - 32px);
      padding: var(--space-3);
      overflow-y: auto;
      outline: none;
      pointer-events: none;

      &__list {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        margin: 0;
        padding: 0;
        list-style: none;
      }

      &__item {
        display: contents;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '(document:keydown.f8)': 'focus()',
    '(window:blur)': 'windowActive.set(false)',
    '(window:focus)': 'windowActive.set(true)',
  },
})
export class ToastViewport {

  protected readonly store = inject(ToastStore);

  constructor() {

    // Zolang de viewport er is, tonen pagina's hun meldingen hier en niet meer zelf (canvas D51).
    inject(DestroyRef).onDestroy(this.store.host());
  }

  protected readonly hovered = signal(false);
  protected readonly focused = signal(false);
  protected readonly windowActive = signal(true);

  private readonly region = viewChild.required<ElementRef<HTMLElement>>('region');

  /** Zet de focus op de eerste melding, of op de plek ervan als er geen is. */
  protected focus(): void {

    const first = this.region().nativeElement.querySelector<HTMLElement>('app-toast-item');

    (first ?? this.region().nativeElement).focus();
  }
}
