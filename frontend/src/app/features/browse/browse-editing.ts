import { Signal, computed, effect, inject, signal, untracked } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, FileContent } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { isImagePath } from '../../shared/diff/diff-preferences';
import { hasText } from './browse-text';
import { FileDraft, FileDrafts } from './file-drafts';

/** Wat `BrowseEditing` van de pagina leest. */
export interface EditingContext {
  root: Signal<string>;
  /** Het open bestand; null bij een map. */
  file: Signal<FileContent | null>;
  /** Of de commit de nieuwste is: alleen dan staat het bestand op schijf en is het te bewerken. */
  latest: Signal<boolean>;
}

/**
 * Het bewerken van het open bestand in Browse. Op de nieuwste commit staat het bestand uit de werkmap er meteen om te
 * bewerken; wat je typt, slaat `FileDrafts` vanzelf op. Een nieuwe status leest het opnieuw van schijf zolang er niets getypt
 * is, en terwijl het open staat volgt de backend wat anderen eraan veranderen (`watched`). Wie wegklikt, slaat meteen op.
 * Maak hem in een injectiecontext.
 */
export class BrowseEditing {

  private readonly backend = inject(Backend);
  private readonly drafts = inject(FileDrafts);
  private readonly changes = inject(ChangesStore);

  /** De bewerking van het open bestand; alleen op de nieuwste commit, want opslaan gaat naar de werkmap. */
  readonly draft = computed<FileDraft | null>(() => {
    const path = this.context.file()?.path;

    return path === undefined || !this.context.latest() ? null : this.drafts.get(this.context.root(), path);
  });

  readonly dirty = computed(() => {
    const draft = this.draft();

    return draft !== null && draft.text !== draft.saved;
  });

  /** Het pad dat de backend volgt: een tekstbestand of afbeelding op de nieuwste commit; anders leeg. */
  readonly watched = computed(() => {
    const file = this.context.file();

    return file !== null && (isImagePath(file.path) || hasText(file)) && this.context.latest() ? file.path : '';
  });

  /** Waarom een bestand op de nieuwste commit toch niet te bewerken is. */
  private readonly refusal = signal<{ path: string; why: string } | null>(null);

  readonly readOnlyReason = computed(() => {
    const refusal = this.refusal();

    return refusal !== null && refusal.path === this.context.file()?.path && this.context.latest() ? refusal.why : '';
  });

  constructor(private readonly context: EditingContext) {

    effect(() => {
      const root = this.context.root();
      const file = this.context.file();
      const latest = this.context.latest();

      this.changes.refreshed();

      if (latest && file !== null && hasText(file)) {
        untracked(() => void this.open(root, file.path));
      }
    });

    effect((onCleanup) => {
      const root = this.context.root();
      const path = this.watched();

      if (path === '') {
        return;
      }

      // Zonder watch blijft het bestand bijgewerkt worden bij een nieuwe status, zoals na focus.
      untracked(() => void this.backend.watchFile(root, path).catch((error: unknown) => console.warn('The file is not watched', error)));
      onCleanup(() => {
        void this.drafts.save(root, path);
        void this.backend.unwatchFile(root, path);
      });
    });
  }

  /** Wat er getypt is in het open bestand. */
  changed(text: string): void {

    const path = this.context.file()?.path;

    if (path !== undefined && this.draft() !== null) {
      this.drafts.edit(this.context.root(), path, text);
    }
  }

  /** Slaat meteen op, zonder op de pauze na het typen te wachten (Ctrl+S). */
  async save(): Promise<void> {

    const path = this.context.file()?.path;

    if (path !== undefined && this.draft() !== null) {
      await this.drafts.save(this.context.root(), path);
    }
  }

  /** Gooit de getypte tekst weg en toont wat er nu op schijf staat. */
  async reload(): Promise<void> {

    const root = this.context.root();
    const path = this.context.file()?.path;

    if (path !== undefined) {
      this.drafts.remove(root, path);
      await this.open(root, path);
    }
  }

  /** Slaat op en vergeet de bewerking van het open bestand, voor het weggaat (zoals voor het verwijderen). */
  async close(): Promise<void> {

    await this.save();

    const path = this.context.file()?.path;

    if (path !== undefined) {
      this.drafts.remove(this.context.root(), path);
    }
  }

  /** Zet het bestand zoals het nu in de werkmap staat klaar om te bewerken; niet-opgeslagen tekst blijft staan. */
  async open(root: string, path: string): Promise<void> {

    const before = this.drafts.get(root, path)?.version;
    // Intussen getypt of opgeslagen: wat er dan gelezen is, is niet meer van nu.
    const overtaken = (): boolean => {
      const draft = this.drafts.get(root, path);

      return draft?.version !== before || (draft !== null && draft.text !== draft.saved);
    };

    if (overtaken()) {
      return;
    }

    let why: string;

    try {
      const content = await this.backend.workingFile(root, path);

      if (overtaken()) {
        return;
      }

      if (content.binary) {
        why = 'This file is not UTF-8 text, so it cannot be edited here.';
      } else if (content.tooLarge) {
        why = 'This file is too large to edit here.';
      } else {
        if (before !== content.version) {
          this.drafts.set(root, path, { text: content.text, saved: content.text, version: content.version, problem: null });
        }

        this.refusal.set(null);

        return;
      }
    } catch (error) {
      if (overtaken()) {
        return;
      }

      why = describeError(toAppError(error));
    }

    this.drafts.remove(root, path);
    this.refusal.set({ path, why });
  }
}
