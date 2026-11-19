import { ChangeDetectionStrategy, Component, input, signal } from '@angular/core';

import { ImagePair } from '../../core/wails/backend';

/**
 * Een gewijzigde afbeelding: voor en na naast elkaar, op een geblokte achtergrond zodat
 * doorzichtige delen te zien zijn, met de afmetingen eronder.
 */
@Component({
  selector: 'app-image-diff',
  template: `
    @if (pair().tooLarge) {
      <p class="images__message">This image is too large to show here.</p>
    } @else if (pair().lfsMissing) {
      <p class="images__message">
        This image is in Git LFS and has not been downloaded. Use Pull LFS files in Changes to get it.
      </p>
    } @else {
      <div class="images">
        <figure class="image">
          <figcaption class="image__caption">Before{{ size(before()) }}</figcaption>
          @if (pair().before) {
            <img class="image__picture" alt="The image before the change" [src]="pair().before" (load)="measure($event, before)" />
          } @else {
            <p class="images__message">New file</p>
          }
        </figure>
        <figure class="image">
          <figcaption class="image__caption">After{{ size(after()) }}</figcaption>
          @if (pair().after) {
            <img class="image__picture" alt="The image after the change" [src]="pair().after" (load)="measure($event, after)" />
          } @else {
            <p class="images__message">Deleted</p>
          }
        </figure>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
      overflow: auto;
    }

    .images {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--space-3);
      padding: var(--space-3);
    }

    .image {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      min-width: 0;
      margin: 0;
    }

    .image__caption {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .image__picture {
      align-self: flex-start;
      max-width: 100%;
      border: 1px solid var(--color-border);
      background: repeating-conic-gradient(var(--color-bg-sunken) 0% 25%, var(--color-bg) 0% 50%) 0 0 / 16px 16px;
    }

    .images__message {
      padding: var(--space-3);
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ImageDiff {

  readonly pair = input.required<ImagePair>();

  protected readonly before = signal<{ width: number; height: number } | null>(null);
  protected readonly after = signal<{ width: number; height: number } | null>(null);

  protected measure(event: Event, target: typeof this.before): void {

    const image = event.target as HTMLImageElement;

    target.set({ width: image.naturalWidth, height: image.naturalHeight });
  }

  protected size(dimensions: { width: number; height: number } | null): string {

    return dimensions === null ? '' : ` · ${dimensions.width} × ${dimensions.height}`;
  }
}
