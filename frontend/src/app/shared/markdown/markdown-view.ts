import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, output, signal, untracked } from '@angular/core';

import { DocBlock, DocInline, parseDocument } from './markdown-document';

/** Haalt de afbeelding achter `src` uit een Markdown-bestand als data-URL; null als die hier niet te tonen is. */
export type ImageLoader = (src: string) => Promise<string | null>;

/**
 * Een heel Markdown-bestand, zoals een README, gerenderd als gewone Angular-elementen (`parseDocument`): nooit als HTML,
 * zodat niets uit het bestand als opmaak of script kan gaan werken. Een link heeft geen `href`, zodat de webview er nooit
 * zelf heen gaat: een anker in dit document scrollt erheen, de rest gaat naar `follow` en de pagina beslist. Een afbeelding
 * komt via `loadImage`; zonder die, of als die null geeft, staat de alt-tekst er.
 */
@Component({
  selector: 'app-markdown-view',
  imports: [NgTemplateOutlet],
  templateUrl: './markdown-view.html',
  styleUrl: './markdown-view.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MarkdownView {

  readonly text = input.required<string>();
  readonly loadImage = input<ImageLoader | null>(null);
  /** Een link die niet naar een kopje in dit document gaat. */
  readonly follow = output<string>();

  protected readonly blocks = computed(() => parseDocument(this.text()));

  /** De afbeeldingen per `src`: een data-URL, null als die niet te tonen is; ontbreekt zolang die nog komt. */
  protected readonly images = signal<ReadonlyMap<string, string | null>>(new Map());
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private loader: ImageLoader | null = null;
  private readonly asked = new Set<string>();

  constructor() {

    effect(() => {
      const loader = this.loadImage();
      const sources = imageSources(this.blocks());

      untracked(() => this.fetchImages(loader, sources));
    });
  }

  /** Scrollt naar het kopje met dit anker; false als het er niet is. */
  scrollToAnchor(anchor: string): boolean {

    const wanted = anchor.toLowerCase();
    const heading = Array.from(this.host.querySelectorAll<HTMLElement>('[data-anchor]')).find((element) => element.dataset['anchor'] === wanted);

    heading?.scrollIntoView({ block: 'start' });

    return heading !== undefined;
  }

  protected open(href: string, event: Event): void {

    event.preventDefault();

    if (!href.startsWith('#') || !this.scrollToAnchor(decodeAnchor(href.slice(1)))) {
      this.follow.emit(href);
    }
  }

  private fetchImages(loader: ImageLoader | null, sources: readonly string[]): void {

    // Een andere loader hoort bij een ander bestand of een andere commit: wat er al was, telt niet meer.
    if (loader !== this.loader) {
      this.loader = loader;
      this.asked.clear();
      this.images.set(new Map());
    }

    for (const src of sources) {
      if (this.asked.has(src)) {
        continue;
      }

      this.asked.add(src);

      const settle = (url: string | null): void => {

        if (this.loader === loader) {
          this.images.update((images) => new Map(images).set(src, url));
        }
      };

      if (loader === null) {
        settle(null);
      } else {
        loader(src).then(settle, () => settle(null));
      }
    }
  }
}

function decodeAnchor(anchor: string): string {

  try {
    return decodeURIComponent(anchor);
  } catch {
    return anchor;
  }
}

/** Elke `src` van een afbeelding in het document, één keer. */
function imageSources(blocks: readonly DocBlock[]): string[] {

  const sources = new Set<string>();
  const inline = (parts: readonly DocInline[]): void => {
    for (const part of parts) {
      if (part.kind === 'image') {
        sources.add(part.src);
      } else if (part.kind === 'strong' || part.kind === 'em' || part.kind === 'del' || part.kind === 'link') {
        inline(part.children);
      }
    }
  };
  const visit = (list: readonly DocBlock[]): void => {
    for (const block of list) {
      switch (block.kind) {
        case 'heading':
        case 'paragraph':
        case 'plain':
          inline(block.inline);
          break;
        case 'quote':
          visit(block.blocks);
          break;
        case 'list':
          block.items.forEach((item) => visit(item.blocks));
          break;
        case 'table':
          [block.header, ...block.rows].forEach((row) => row.forEach(inline));
          break;
        default:
          break;
      }
    }
  };

  visit(blocks);

  return [...sources];
}
