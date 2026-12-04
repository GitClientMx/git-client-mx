import { ChangeDetectionStrategy, Component, computed, input, linkedSignal, output, signal } from '@angular/core';

import { ImageContent } from '../../core/wails/backend';
import { formatSize } from '../../shared/format';
import { baseName } from '../../shared/paths';

/** De afmetingen van een afbeelding in pixels. */
export interface ImageDimensions {
  width: number;
  height: number;
}

/**
 * Een afbeelding in Browse files: passend in het vak en nooit groter dan 100 %, of met "Actual size" 1:1 met scrollen,
 * op een geblokte achtergrond. Eronder de afmetingen en de grootte. Altijd als `<img>`: daarin voert een browser geen
 * scripts van een SVG uit.
 */
@Component({
  selector: 'app-browse-image',
  template: `
    @if (image().tooLarge) {
      <p class="message">This image is too large to show here ({{ size() }}).</p>
    } @else if (image().lfsMissing) {
      <p class="message">This image is in Git LFS and has not been downloaded. Use Pull LFS files in Changes to get it.</p>
    } @else if (broken() === image().dataUrl) {
      <p class="message">This file cannot be shown as an image ({{ size() }}).</p>
    } @else {
      <div class="stage" [class.stage--actual]="actual()" [attr.tabindex]="actual() ? 0 : null">
        <img
          class="stage__picture"
          [src]="image().dataUrl"
          [alt]="name()"
          [style.width.px]="actual() ? width() : null"
          [style.max-width]="!actual() && width() ? 'min(100%, ' + width() + 'px)' : null"
          (load)="measure($event)"
          (error)="broken.set(image().dataUrl)"
        />
      </div>
      <div class="foot">
        <span class="foot__facts">
          @if (dimensions(); as shown) {
            {{ shown.width }} × {{ shown.height }} ·
          }
          {{ size() }}
        </span>
        <button type="button" class="button button--small" (click)="actual.set(!actual())">{{ actual() ? 'Fit' : 'Actual size' }}</button>
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex: 1;
      flex-direction: column;
      min-height: 0;
    }

    .message {
      padding: var(--space-3);
      color: var(--color-text-muted);
    }

    .stage {
      display: grid;
      flex: 1;
      grid-template: minmax(0, 1fr) / minmax(0, 1fr);
      place-items: center;
      min-height: 0;
      padding: var(--space-3);
      overflow: auto;
    }

    .stage__picture {
      max-width: 100%;
      max-height: 100%;
      /* Een outline neemt geen ruimte in: de breedte is precies die van de afbeelding. */
      outline: 1px solid var(--color-border);
      background: var(--checkerboard);
    }

    /* Met een marge "auto" staat een kleine afbeelding in het midden, en blijft van een grote ook het begin te scrollen. */
    .stage--actual {
      display: flex;
      align-items: flex-start;
    }

    .stage--actual .stage__picture {
      flex: none;
      max-width: none;
      max-height: none;
      margin: auto;
    }

    .foot {
      display: flex;
      flex: none;
      align-items: center;
      justify-content: space-between;
      gap: var(--space-2);
      padding: var(--space-2) var(--space-3);
      border-top: 1px solid var(--color-border);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BrowseImage {

  readonly image = input.required<ImageContent>();
  /** Het pad van het bestand, voor de alt-tekst. */
  readonly path = input.required<string>();
  /** De afmetingen, zodra de afbeelding geladen is. */
  readonly dimensions = input<ImageDimensions | null>(null);
  readonly measured = output<ImageDimensions>();

  protected readonly name = computed(() => baseName(this.path()));
  /** Een SVG met alleen een viewBox rekt anders uit tot het vak: deze breedte is zijn 100 %. */
  protected readonly width = computed(() => this.dimensions()?.width || null);
  protected readonly size = computed(() => formatSize(this.image().size));
  /** 1:1 in plaats van passend; een ander bestand begint weer passend. */
  protected readonly actual = linkedSignal({ source: this.path, computation: () => false });
  /** De data-URL die de browser niet als afbeelding kon lezen. */
  protected readonly broken = signal<string | null>(null);

  protected measure(event: Event): void {

    const picture = event.target as HTMLImageElement;

    this.measured.emit({ width: picture.naturalWidth, height: picture.naturalHeight });
  }
}
