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
 * Eén melding. Houdt zijn eigen klok bij, zodat pauzeren (muis erop, focus erin, venster op de
 * achtergrond) de resterende tijd bewaart in plaats van opnieuw te beginnen.
 */
@Component({
  selector: 'app-toast-item',
  imports: [Icon],
  template: `
    <span class="toast__icon">
      <app-icon [name]="toast().kind === 'error' ? 'close' : 'check'" [size]="14" />
    </span>
    <div class="toast__body">
      @if (toast().title; as title) {
        <p class="toast__title">{{ title }}</p>
      }
      <!-- Een lange fout scrollt binnen de melding: anders groeit hij boven het venster uit, met het kruisje erbij. -->
      <p class="toast__message selectable">{{ toast().message }}</p>
      @if (toast().detail) {
        <p class="toast__detail mono selectable">{{ toast().detail }}</p>
      }
    </div>
    <button type="button" class="toast__close" aria-label="Close" title="Close" (click)="closed.emit()">
      <app-icon name="close" [size]="13" />
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: var(--space-2);
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 24px rgb(0 0 0 / 25%);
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
      border-color: var(--color-danger);

      .toast__icon {
        color: var(--color-danger);
      }
    }

    :host([data-kind='success']) .toast__icon {
      color: var(--color-success);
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
        flex: none;
        margin-top: 2px;
      }

      &__body {
        flex: 1;
        min-width: 0;
      }

      &__title {
        margin: 0 0 2px;
        font-weight: 600;
      }

      &__message {
        max-height: min(18rem, 40vh);
        margin: 0;
        overflow-y: auto;
        color: var(--color-text-muted);
        overflow-wrap: anywhere;
        white-space: pre-line;
      }

      &__detail {
        max-height: 120px;
        margin: var(--space-1) 0 0;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }

      &__close {
        display: inline-flex;
        flex: none;
        margin: -2px -4px 0 0;
        padding: 2px;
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
    '[attr.role]': "toast().kind === 'error' ? 'alert' : 'status'",
    '[attr.aria-live]': "toast().kind === 'error' ? 'assertive' : 'polite'",
    'aria-atomic': 'true',
    '[attr.data-kind]': 'toast().kind',
    '[attr.data-state]': "toast().closing ? 'closed' : 'open'",
    // Dezelfde duur als waarna ToastStore de melding uit de lijst haalt, zodat de animatie klaar is als hij weg is.
    '[style.--toast-close-ms]': "closeMs + 'ms'",
    tabindex: '0',
    '(keydown.escape)': 'closed.emit()',
  },
})
class ToastItem {

  protected readonly closeMs = TOAST_CLOSE_MS;

  readonly toast = input.required<Toast>();
  /** Of de klok stil staat: de muis staat erop, de focus zit erin of het venster is niet actief. */
  readonly paused = input(false);
  readonly closed = output();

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
 * app, in de shell.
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
      width: 380px;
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
