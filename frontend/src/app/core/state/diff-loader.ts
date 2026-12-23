import { effect, inject, signal, untracked } from '@angular/core';

import { DiffPreferences, isImagePath } from '../../shared/diff/diff-preferences';
import { AppError, toAppError } from '../wails/app-error';
import { FileDiff, ImagePair } from '../wails/backend';
import { Latest } from './latest';

/** Wat er voor een gekozen bestand opgehaald is: de diff, en bij een afbeelding de twee plaatjes. */
export interface LoadedDiff {
  diff: FileDiff;
  images: ImagePair | null;
}

/** Haalt de diff van één bestand op, met of zonder verschillen in witruimte. */
export type DiffTask = (ignoreWhitespace: boolean) => Promise<LoadedDiff>;

/**
 * De diff met de plaatjes erbij, als het bestand een afbeelding is die git als binair of via LFS bewaart. Lukken de
 * plaatjes niet, dan blijft de diff gewoon staan.
 */
export async function withImages(diff: FileDiff, path: string, images: () => Promise<ImagePair>): Promise<LoadedDiff> {

  const image = (diff.binary || diff.lfs !== null) && isImagePath(path);

  return { diff, images: image ? await images().catch(() => null) : null };
}

/**
 * De diff van het gekozen bestand: de diff zelf, de plaatjes, of er geladen wordt en waarom het niet lukte. Alleen het
 * antwoord op de laatste vraag telt, ook als twee keer hetzelfde bestand gevraagd werd (witruimte snel aan en uit).
 * Gaat witruimte negeren aan of uit, dan haalt hij de getoonde diff zelf opnieuw op. Maak hem in een injectiecontext.
 */
export class DiffLoader {

  private readonly preferences = inject(DiffPreferences);
  private readonly request = new Latest();
  private readonly diffState = signal<FileDiff | null>(null);
  private readonly imagesState = signal<ImagePair | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);

  /** De taak van de getoonde diff, en met welke witruimte-keuze die liep; `null` als er niets getoond wordt. */
  private shown: { task: DiffTask; ignoreWhitespace: boolean } | null = null;

  readonly diff = this.diffState.asReadonly();
  readonly images = this.imagesState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();

  /** @param replacing loopt vlak voor een andere diff de huidige vervangt (`null` na een fout). */
  constructor(private readonly replacing: (next: FileDiff | null) => void = () => undefined) {

    // Alleen een andere keuze dan waarmee de diff geladen is: de eerste keer, of een load() die het effect voor was, niet.
    effect(() => {
      const ignoreWhitespace = this.preferences.ignoreWhitespace();

      untracked(() => {
        if (this.shown !== null && this.shown.ignoreWhitespace !== ignoreWhitespace) {
          void this.load(this.shown.task);
        }
      });
    });
  }

  /** Haalt een diff op; de vorige blijft staan tot de nieuwe er is. */
  async load(task: DiffTask): Promise<void> {

    const isCurrent = this.request.next();
    const ignoreWhitespace = this.preferences.ignoreWhitespace();

    this.shown = { task, ignoreWhitespace };
    this.loadingState.set(true);
    this.errorState.set(null);

    try {
      const { diff, images } = await task(ignoreWhitespace);

      if (isCurrent()) {
        this.replacing(diff);
        this.diffState.set(diff);
        this.imagesState.set(images);
      }
    } catch (error) {
      if (isCurrent()) {
        this.replacing(null);
        this.diffState.set(null);
        this.imagesState.set(null);
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }

  /** Niets gekozen: geen diff, geen fout, en wat nog onderweg is telt niet meer. */
  clear(): void {

    this.request.invalidate();
    this.shown = null;
    this.diffState.set(null);
    this.imagesState.set(null);
    this.loadingState.set(false);
    this.errorState.set(null);
  }

  /** Een fout van iets dat aan de diff voorafgaat, zoals de bestanden van een commit ophalen. */
  fail(error: unknown): void {

    this.errorState.set(toAppError(error));
  }
}
