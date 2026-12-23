import { Signal, computed, effect, inject, signal, untracked } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { Resource } from '../../core/state/resource';
import { sameValue } from '../../core/state/same-value';
import { Backend, FileContent, ImageContent } from '../../core/wails/backend';
import { isImagePath } from '../../shared/diff/diff-preferences';
import { linkTarget } from '../../shared/markdown/markdown-document';
import { ImageLoader } from '../../shared/markdown/markdown-view';
import { ImageDimensions } from './browse-image';
import { isMarkdownPath } from './browse-text';

/** Wat `BrowsePicture` van de pagina leest. */
export interface PictureContext {
  root: Signal<string>;
  rev: Signal<string>;
  /** Het open bestand; null bij een map. */
  file: Signal<FileContent | null>;
  /** Of de commit de nieuwste is: dan komt een afbeelding uit de werkmap. */
  latest: Signal<boolean>;
  /** Of bekend is of de commit de nieuwste is; tot dan wacht de afbeelding. */
  settled: Signal<boolean>;
}

/**
 * De afbeelding van het open bestand in Browse, en de afbeeldingen in een Markdown-bestand. Op de nieuwste commit komen ze
 * uit de werkmap (en opnieuw bij een nieuwe status), anders uit de commit; van buiten de repository komt niets. Maak hem in
 * een injectiecontext: hij laadt zelf met een effect.
 */
export class BrowsePicture {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);
  private readonly loaded = new Resource<{ key: string; content: ImageContent } | null>(null, { clearOnError: true });
  private readonly measurement = signal<{ key: string; size: ImageDimensions } | null>(null);

  /**
   * Waar de afbeelding van het open bestand vandaan komt, of `waiting` zolang onbekend is of de commit de nieuwste is. Een
   * nieuw object met dezelfde inhoud laadt niet opnieuw; zonder te wachten haalde ze eerst die van de commit en meteen daarna
   * die uit de werkmap.
   */
  private readonly source = computed(
    () => {
      const file = this.context.file();

      if (file === null || !isImagePath(file.path)) {
        return null;
      }

      if (!this.context.settled()) {
        return 'waiting';
      }

      return { root: this.context.root(), key: imageKey(file), latest: this.fromWorkingTree(file) };
    },
    { equal: sameValue },
  );

  /** De afbeelding van het open bestand; null zolang die er niet is. */
  readonly image = computed(() => {
    const file = this.context.file();
    const loaded = this.loaded.value();

    return file !== null && loaded?.key === imageKey(file) ? loaded.content : null;
  });

  readonly error = this.loaded.error;

  /** Hoe groot de getoonde afbeelding is, zodra `BrowseImage` haar gemeten heeft. */
  readonly dimensions = computed(() => {
    const file = this.context.file();
    const measurement = this.measurement();

    return file !== null && this.image()?.dataUrl && measurement?.key === imageKey(file) ? measurement.size : null;
  });

  /** Haalt een afbeelding uit het open Markdown-bestand, op dezelfde manier als een afbeelding die je opent. */
  readonly markdownImages = computed<ImageLoader | null>(() => {
    const file = this.context.file();

    if (file === null || !isMarkdownPath(file.path)) {
      return null;
    }

    const root = this.context.root();
    const latest = this.fromWorkingTree(file);

    return async (src) => {
      const target = linkTarget(src, file.path);

      if (target.kind !== 'repository' || target.directory || !isImagePath(target.path)) {
        return null;
      }

      const committed = (): Promise<ImageContent> => this.backend.browseImage(root, file.hash, target.path);
      const image = latest ? await this.backend.workingImage(root, target.path).catch(committed) : await committed();

      return image.dataUrl === '' ? null : image.dataUrl;
    };
  });

  constructor(private readonly context: PictureContext) {

    // Opnieuw bij een andere commit, en op de nieuwste commit bij een nieuwe status. Uit een oudere commit verandert ze niet.
    effect(() => {
      const source = this.source();

      if (source === 'waiting') {
        return;
      }

      if (source?.latest === true) {
        this.changes.refreshed();
      }

      untracked(() => void this.load());
    });
  }

  /** Onthoudt de maat die `BrowseImage` mat, bij het bestand dat nu open is. */
  measured(size: ImageDimensions): void {

    const file = this.context.file();

    if (file !== null) {
      this.measurement.set({ key: imageKey(file), size });
    }
  }

  /**
   * Haalt de afbeelding van het open bestand: op de nieuwste commit uit de werkmap, anders uit de commit. Staat ze niet
   * (meer) in de werkmap of volgt git haar niet, dan komt die van de commit.
   */
  async load(): Promise<void> {

    const file = this.context.file();

    if (file === null || !isImagePath(file.path)) {
      this.loaded.reset();

      return;
    }

    const root = this.context.root();
    const latest = this.fromWorkingTree(file);
    const committed = (): Promise<ImageContent> => this.backend.browseImage(root, file.hash, file.path);

    await this.loaded.load(async () => ({
      key: imageKey(file),
      content: latest ? await this.backend.workingImage(root, file.path).catch(committed) : await committed(),
    }));
  }

  private fromWorkingTree(file: FileContent): boolean {

    return this.context.latest() && file.hash === this.context.rev();
  }
}

function imageKey(file: FileContent): string {

  return `${file.hash}\n${file.path}`;
}
