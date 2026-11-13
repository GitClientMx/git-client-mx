import { Directive, computed, input, model } from '@angular/core';

const KEY_STEP = 16;

/**
 * Een versleepbare scheidingslijn tussen twee panelen. De richtlijn rekent alleen de nieuwe
 * maat uit en zet die in `size`; de ouder bepaalt wat er met die maat gebeurt.
 *
 * `vertical` (de standaard) is een staande lijn tussen links en rechts, en `size` is de breedte
 * van het linkerpaneel. `horizontal` ligt tussen boven en onder, en `size` is de hoogte van het
 * bovenste paneel.
 *
 * Toetsenbord: de pijltjes in de richting van de lijn verschuiven, Home/End gaat naar
 * minimum/maximum.
 */
@Directive({
  selector: '[appSplitter]',
  host: {
    role: 'separator',
    tabindex: '0',
    '[attr.aria-orientation]': 'orientation()',
    '[attr.aria-valuenow]': 'size()',
    '[attr.aria-valuemin]': 'min()',
    '[attr.aria-valuemax]': 'max()',
    '[class.splitter--horizontal]': "orientation() === 'horizontal'",
    '(pointerdown)': 'start($event)',
    '(pointermove)': 'move($event)',
    '(pointerup)': 'end($event)',
    '(pointercancel)': 'end($event)',
    '(keydown)': 'key($event)',
  },
})
export class Splitter {

  /** De maat van het paneel links van (of boven) de lijn, in pixels. */
  readonly size = model.required<number>();
  readonly min = input(160);
  readonly max = input(480);
  readonly orientation = input<'vertical' | 'horizontal'>('vertical');

  private readonly horizontal = computed(() => this.orientation() === 'horizontal');
  private drag: { pointerId: number; start: number; startSize: number } | null = null;

  protected start(event: PointerEvent): void {

    if (event.button !== 0) {
      return;
    }

    // Met pointer capture blijven de events komen, ook als de muis even buiten de lijn schiet.
    (event.currentTarget as Element).setPointerCapture(event.pointerId);
    this.drag = { pointerId: event.pointerId, start: this.position(event), startSize: this.size() };
    event.preventDefault();
  }

  protected move(event: PointerEvent): void {

    if (this.drag?.pointerId !== event.pointerId) {
      return;
    }

    this.size.set(this.clamp(this.drag.startSize + this.position(event) - this.drag.start));
  }

  protected end(event: PointerEvent): void {

    if (this.drag?.pointerId === event.pointerId) {
      this.drag = null;
    }
  }

  protected key(event: KeyboardEvent): void {

    const [smaller, larger] = this.horizontal() ? ['ArrowUp', 'ArrowDown'] : ['ArrowLeft', 'ArrowRight'];
    const next: number | undefined = {
      [smaller]: this.size() - KEY_STEP,
      [larger]: this.size() + KEY_STEP,
      Home: this.min(),
      End: this.max(),
    }[event.key];

    if (next !== undefined) {
      this.size.set(this.clamp(next));
      event.preventDefault();
    }
  }

  private position(event: PointerEvent): number {

    return this.horizontal() ? event.clientY : event.clientX;
  }

  private clamp(value: number): number {

    return Math.round(Math.min(this.max(), Math.max(this.min(), value)));
  }
}
