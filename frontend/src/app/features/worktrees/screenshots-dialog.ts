import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, RouteShots, ShotMark, Shots } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { InputText } from '../../shared/ui/field-events';
import { ReviewComments } from '../review/review-comments';
import { Area, diffPixels, PixelDiff } from './pixel-diff';
import { PixelReader } from './pixel-reader';

/** Wat de dialoog nodig heeft: de foto's, waar ze van zijn, en met welke route hij opent. */
export interface ShotsData {
  shots: Shots;
  root: string;
  path: string;
  route: number;
}

/** Waarschuwing bij een worktree die commits van de hoofdwerkmap mist; leeg als die er niet zijn. */
export function behindNote(shots: Shots): string {

  if (shots.behind === 0) {
    return '';
  }

  return `This branch is ${plural(shots.behind, 'commit')} behind ${shots.baseBranch || 'the main folder'}: differences can come from there too.`;
}

/** De uitslag van de pixelvergelijking in één zin. */
function diffNote(diff: PixelDiff): string {

  if (diff.changed === 0) {
    return 'No difference: before and after are identical.';
  }

  const share = (diff.changed / (diff.width * diff.height)) * 100;

  return `${plural(diff.areas.length, 'changed area')}, ${share < 0.1 ? 'less than 0.1' : share.toFixed(1)}% of the pixels.`;
}

/** Een kant van de dialoog, met de maten van de foto zodra die gelezen is. */
interface Side {
  name: string;
  shot: RouteShots['before'];
  size?: { width: number; height: number };
}

/** Wat de vergelijking opleverde; `areas` is leeg zolang er niets te markeren is. */
interface Comparison {
  note: string;
  sizes: string;
  areas: Area[];
}

/** Een gesleept gebied op een foto, in pixels van die foto, met haar maten. */
interface Selection extends ShotMark {
  side: string;
  imageWidth: number;
  imageHeight: number;
}

const WHOLE: ShotMark = { x: 0, y: 0, width: 0, height: 0 };

/** Voor en na van een route groot naast elkaar, met een opmerking voor de agent bij een gebied. */
@Component({
  selector: 'app-screenshots-dialog',
  imports: [InputText],
  template: `
    <div class="dialog shots">
      <h2 id="shots-title" class="dialog__title">Before and after</h2>
      <p id="shots-message" class="dialog__message">
        Before is {{ shots.baseBranch || 'the main folder' }} as your main folder is now, uncommitted changes included.
      </p>
      @if (behind) {
        <p class="shots__behind">{{ behind }}</p>
      }
      @if (shots.routes.length > 1) {
        <div class="shots__routes" role="group" aria-label="Route">
          @for (option of shots.routes; track $index; let r = $index) {
            <button type="button" class="button button--small" [class.button--primary]="index() === r" [attr.aria-pressed]="index() === r" (click)="select(r)">
              {{ name(option) }}
            </button>
          }
        </div>
      }
      <div class="shots__diff">
        <p class="shots__note" role="status">{{ comparison().note }}</p>
        @if (comparison().areas.length > 0) {
          <label class="shots__mark">
            <input type="checkbox" [checked]="marked()" (change)="marked.set(!marked())" />
            Mark changes
          </label>
        }
        <button type="button" class="button button--small shots__ask" [attr.aria-pressed]="commenting()" (click)="toggleComment()">Comment for the agent</button>
      </div>
      @if (comparison().sizes) {
        <p class="shots__behind">{{ comparison().sizes }}</p>
      }
      <div class="shots__pair" [class.shots__pair--full]="full() !== null" [class.shots__pair--mark]="commenting()">
        @for (side of visible(); track side.name) {
          <figure class="shots__side">
            <figcaption>{{ side.name }}</figcaption>
            @if (side.shot.image) {
              <button
                type="button"
                class="shots__zoom"
                [attr.aria-pressed]="full() === side.name"
                [title]="zoomTitle()"
                (click)="toggle(side.name)"
              >
                <span
                  class="shots__frame"
                  (pointerdown)="dragStart(side.name, $event)"
                  (pointermove)="dragMove($event)"
                  (pointerup)="dragEnd()"
                  (pointerleave)="dragEnd()"
                >
                  <img class="shots__image" draggable="false" [src]="side.shot.image" [alt]="side.name + ' screenshot'" />
                  @if (marked() && side.size; as size) {
                    @for (area of comparison().areas; track $index) {
                      <span
                        class="shots__area"
                        aria-hidden="true"
                        [style.left.%]="(area.x / size.width) * 100"
                        [style.top.%]="(area.y / size.height) * 100"
                        [style.width.%]="(area.width / size.width) * 100"
                        [style.height.%]="(area.height / size.height) * 100"
                      ></span>
                    }
                  }
                  @if (selection(); as area) {
                    @if (area.side === side.name) {
                      <span
                        class="shots__draft"
                        aria-hidden="true"
                        [style.left.%]="(area.x / area.imageWidth) * 100"
                        [style.top.%]="(area.y / area.imageHeight) * 100"
                        [style.width.%]="(area.width / area.imageWidth) * 100"
                        [style.height.%]="(area.height / area.imageHeight) * 100"
                      ></span>
                    }
                  }
                </span>
              </button>
            } @else {
              <p class="shots__problem selectable">{{ side.shot.problem }}</p>
              @if (side.shot.output) {
                <pre class="shots__output mono selectable">{{ side.shot.output }}</pre>
              }
            }
          </figure>
        }
      </div>
      @if (commenting()) {
        <div class="shots__comment">
          <p class="shots__note">{{ target() }}</p>
          <textarea class="field__input" rows="3" aria-label="Comment for the agent" [value]="body()" (appInput)="body.set($event)"></textarea>
          <button type="button" class="button button--small button--primary shots__send" [disabled]="!sendable()" (click)="send()">Send to agent</button>
        </div>
      }
      <div class="dialog__actions">
        <button type="button" class="button button--primary" (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .shots {
      width: min(1400px, 95vw);
      max-width: none;
      max-height: 90vh;
      overflow: auto;

      &__behind {
        margin: 0;
        color: var(--color-warning);
      }

      &__pair {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: var(--space-3);
      }

      // Eén foto op ware grootte; wat niet past, schuift in het venster.
      &__pair--full {
        grid-template-columns: 1fr;
        overflow: auto;

        .shots__frame,
        .shots__image {
          max-width: none;
        }

        .shots__zoom {
          cursor: zoom-out;
        }
      }

      &__zoom {
        align-self: flex-start;
        max-width: 100%;
        padding: 0;
        border: 0;
        background: none;
        cursor: zoom-in;
      }

      &__side {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        min-width: 0;
        margin: 0;
      }

      &__diff {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-3);
      }

      &__note {
        margin: 0;
      }

      // De rand zit om het kader, zodat de percentages van de vlakken precies op de foto vallen.
      &__frame {
        position: relative;
        display: inline-block;
        max-width: 100%;
        overflow: hidden;
        border: 1px solid var(--color-border);
        vertical-align: top;
      }

      &__image {
        display: block;
        max-width: 100%;
      }

      &__pair--mark .shots__zoom {
        cursor: crosshair;
      }

      &__draft {
        position: absolute;
        border: 2px dashed var(--color-accent);
      }

      &__routes {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
      }

      &__comment {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);

        .button {
          align-self: flex-start;
        }
      }

      &__area {
        position: absolute;
        border: 2px solid var(--color-danger);
        background: color-mix(in srgb, var(--color-danger) 20%, transparent);
      }

      &__problem {
        margin: 0;
        color: var(--color-danger);
      }

      &__output {
        max-height: 240px;
        margin: 0;
        overflow: auto;
        white-space: pre-wrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ScreenshotsDialog {

  private readonly data = inject<ShotsData>(DIALOG_DATA);
  private readonly reader = inject(PixelReader);
  private readonly backend = inject(Backend);
  private readonly agents = inject(AgentModelStore);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly reviews = inject(ReviewComments);
  private readonly toasts = inject(ToastStore);

  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  protected readonly shots = this.data.shots;
  protected readonly behind = behindNote(this.shots);

  protected readonly index = signal(this.data.route);
  private readonly route = computed(() => this.shots.routes[this.index()]);
  private readonly sizes = signal<{ width: number; height: number }[]>([]);
  private readonly sides = computed<Side[]>(() => [
    { name: 'Before', shot: this.route().before, size: this.sizes().at(0) },
    { name: 'After', shot: this.route().after, size: this.sizes().at(1) },
  ]);

  protected readonly comparison = signal<Comparison>({ note: 'Comparing…', sizes: '', areas: [] });
  protected readonly marked = signal(true);

  /** De kant die op ware grootte staat; `null` is voor en na naast elkaar. */
  protected readonly full = signal<string | null>(null);
  protected readonly visible = computed(() => this.sides().filter((side) => this.full() === null || side.name === this.full()));

  protected readonly commenting = signal(false);
  protected readonly selection = signal<Selection | null>(null);
  protected readonly body = signal('');
  private readonly sending = signal(false);
  private anchor: { x: number; y: number; image: HTMLImageElement } | null = null;

  /** De kant waar de opmerking over gaat: waar gesleept is, anders After, of Before als alleen die er is. */
  private readonly commented = computed(() => this.selection()?.side ?? (this.route().after.image ? 'After' : 'Before'));
  protected readonly target = computed(() => {

    const area = this.selection();

    if (area === null) {
      return `Drag over a picture to point at an area. Without one the comment is about the whole ${this.commented()} picture.`;
    }

    return `About ${area.width}×${area.height} pixels of the ${area.side} picture, at ${area.x}, ${area.y}.`;
  });
  protected readonly sendable = computed(() => !this.sending() && this.body().trim() !== '' && (this.route().after.image !== '' || this.route().before.image !== ''));
  protected readonly zoomTitle = computed(() => {

    if (this.commenting()) {
      return 'Drag to point at an area';
    }

    return this.full() === null ? 'Show at full size' : 'Show both again';
  });

  constructor() {

    void this.compare();
  }

  protected name(route: RouteShots): string {

    const page = route.page || 'Start page';

    return route.steps === 0 ? page : `${page} (${plural(route.steps, 'step')})`;
  }

  protected select(index: number): void {

    this.index.set(index);
    this.full.set(null);
    this.selection.set(null);
    this.sizes.set([]);
    this.comparison.set({ note: 'Comparing…', sizes: '', areas: [] });
    void this.compare();
  }

  protected toggle(name: string): void {

    // Bij het aanwijzen van een gebied eindigt slepen ook in een klik.
    if (!this.commenting()) {
      this.full.update((current) => (current === null ? name : null));
    }
  }

  protected toggleComment(): void {

    this.commenting.update((on) => !on);
    this.selection.set(null);
  }

  protected dragStart(side: string, event: PointerEvent): void {

    const image = (event.currentTarget as HTMLElement).querySelector('img');

    if (!this.commenting() || image === null) {
      return;
    }

    event.preventDefault();

    const { x, y } = this.point(image, event);

    this.anchor = { x, y, image };
    this.selection.set({ side, x, y, width: 0, height: 0, imageWidth: image.naturalWidth, imageHeight: image.naturalHeight });
  }

  protected dragMove(event: PointerEvent): void {

    const anchor = this.anchor;

    if (anchor === null) {
      return;
    }

    const { x, y } = this.point(anchor.image, event);

    this.selection.update((area) => area && { ...area, x: Math.min(x, anchor.x), y: Math.min(y, anchor.y), width: Math.abs(x - anchor.x), height: Math.abs(y - anchor.y) });
  }

  /** Een klik zonder slepen wijst niets aan. */
  protected dragEnd(): void {

    if (this.anchor === null) {
      return;
    }

    this.anchor = null;
    this.selection.update((area) => (area === null || area.width === 0 || area.height === 0 ? null : area));
  }

  /** Bewaart de opmerking bij de branch en geeft haar meteen aan de agent, zoals een opmerking bij een regel. */
  protected async send(): Promise<void> {

    const { root, path } = this.data;
    const route = this.route();
    const side = this.commented();
    const area = this.selection();
    const picture = side === 'Before' ? route.before.image : route.after.image;
    const mark = area === null ? WHOLE : { x: area.x, y: area.y, width: area.width, height: area.height };

    this.sending.set(true);

    try {
      const thread = await this.backend.addScreenshotComment(root, path, route.page, side.toLowerCase(), picture, mark, this.body());
      const delivery = await this.backend.sendLocalReview(root, path, [thread.id]);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent the comment to ${this.agents.nameAt(path)}.`,
        what: 'the task',
        copied: `Copied the task for your comment: paste it into the ${this.agents.nameAt(path)} session of this branch.`,
      });
      this.reviews.saved.update((count) => count + 1);
      this.body.set('');
      this.selection.set(null);
    } catch (error) {
      this.toasts.failure(toAppError(error));
    } finally {
      this.sending.set(false);
    }
  }

  /** De plek van de muis in pixels van de foto, binnen haar randen. */
  private point(image: HTMLImageElement, event: PointerEvent): { x: number; y: number } {

    const box = image.getBoundingClientRect();
    const within = (value: number, size: number, max: number): number => Math.round(Math.min(Math.max(value / size, 0), 1) * max);

    return { x: within(event.clientX - box.left, box.width, image.naturalWidth), y: within(event.clientY - box.top, box.height, image.naturalHeight) };
  }

  /** Alles blijft in het geheugen: bij elke keer openen of wisselen van route wordt opnieuw vergeleken. */
  private async compare(): Promise<void> {

    const index = this.index();
    const route = this.route();
    const failed = this.sides().filter((side) => !side.shot.image);

    if (failed.length > 0) {
      const names = failed.map((side) => side.name.toLowerCase()).join(' and ');

      this.comparison.set({ note: `No comparison: the ${names} screenshot failed.`, sizes: '', areas: [] });

      return;
    }

    try {
      const [before, after] = await Promise.all([this.reader.read(route.before.image), this.reader.read(route.after.image)]);

      // Intussen een andere route gekozen: die vergelijkt zelf.
      if (index !== this.index()) {
        return;
      }

      const diff = diffPixels(before, after);
      const same = before.width === after.width && before.height === after.height;
      const sizes = same
        ? ''
        : `The sizes differ (before ${before.width}×${before.height}, after ${after.width}×${after.height}). ` +
          'They are compared from the top left; what only one of them has counts as changed.';

      this.sizes.set([before, after]);
      this.comparison.set({ note: diffNote(diff), sizes, areas: diff.areas });
    } catch {
      if (index === this.index()) {
        this.comparison.set({ note: 'The screenshots could not be compared.', sizes: '', areas: [] });
      }
    }
  }
}
