import { Directive, input, model } from '@angular/core';

const KEY_STEP = 16;

/**
 * Een versleepbare scheidingslijn tussen twee panelen. De richtlijn rekent alleen de nieuwe
 * breedte uit en zet die in `size`; de ouder bepaalt wat er met die breedte gebeurt.
 *
 * Toetsenbord: pijl links/rechts verschuift, Home/End gaat naar minimum/maximum.
 */
@Directive({
  selector: '[appSplitter]',
  host: {
    role: 'separator',
    tabindex: '0',
    'aria-orientation': 'vertical',
    '[attr.aria-valuenow]': 'size()',
    '[attr.aria-valuemin]': 'min()',
    '[attr.aria-valuemax]': 'max()',
    '(pointerdown)': 'start($event)',
    '(pointermove)': 'move($event)',
    '(pointerup)': 'end($event)',
    '(pointercancel)': 'end($event)',
    '(keydown)': 'key($event)',
  },
})
export class Splitter {

  /** De breedte van het paneel links van de lijn, in pixels. */
  readonly size = model.required<number>();
  readonly min = input(160);
  readonly max = input(480);

  private drag: { pointerId: number; startX: number; startSize: number } | null = null;

  protected start(event: PointerEvent): void {

    if (event.button !== 0) {
      return;
    }

    // Met pointer capture blijven de events komen, ook als de muis even buiten de lijn schiet.
    (event.currentTarget as Element).setPointerCapture(event.pointerId);
    this.drag = { pointerId: event.pointerId, startX: event.clientX, startSize: this.size() };
    event.preventDefault();
  }

  protected move(event: PointerEvent): void {

    if (this.drag?.pointerId !== event.pointerId) {
      return;
    }

    this.size.set(this.clamp(this.drag.startSize + event.clientX - this.drag.startX));
  }

  protected end(event: PointerEvent): void {

    if (this.drag?.pointerId === event.pointerId) {
      this.drag = null;
    }
  }

  protected key(event: KeyboardEvent): void {

    const next = {
      ArrowLeft: this.size() - KEY_STEP,
      ArrowRight: this.size() + KEY_STEP,
      Home: this.min(),
      End: this.max(),
    }[event.key];

    if (next !== undefined) {
      this.size.set(this.clamp(next));
      event.preventDefault();
    }
  }

  private clamp(value: number): number {

    return Math.round(Math.min(this.max(), Math.max(this.min(), value)));
  }
}
