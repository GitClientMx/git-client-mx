import { DestroyRef, Injectable, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';

/** Hoe lang na de laatste toetsaanslag het bestand opgeslagen wordt, in milliseconden. */
export const SAVE_DELAY = 800;

/** Een bestand dat in de editor openstaat om te bewerken. */
export interface FileDraft {
  /** Wat er nu in de editor staat. */
  text: string;
  /** Wat er op schijf stond bij het openen of na het laatste opslaan, en de versie die daarbij hoort. */
  saved: string;
  version: string;
  /** Waarom opslaan niet lukte; met `stale` staat er op schijf iets anders en slaat de app niet meer vanzelf op. */
  problem: { why: string; stale: boolean } | null;
}

/**
 * De bestanden die in Browse files bewerkt worden, per repository en pad, en het vanzelf opslaan ervan: na een pauze in het
 * typen, en meteen als het venster de focus verliest. Ze staan hier en niet in de pagina, zodat opslaan doorgaat als je
 * wegklikt. Wat niet opgeslagen kon worden, is weg als de app sluit.
 */
@Injectable({ providedIn: 'root' })
export class FileDrafts {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);

  private readonly drafts = signal<ReadonlyMap<string, FileDraft>>(new Map());
  private readonly timers = new Map<string, ReturnType<typeof setTimeout>>();
  private readonly writing = new Set<string>();

  constructor() {

    // Wie naar een terminal of editor gaat, vindt daar wat hij net typte.
    const flush = (): void => {

      for (const name of [...this.timers.keys()]) {
        const [root, path] = name.split('\n');

        void this.save(root, path);
      }
    };

    window.addEventListener('blur', flush);
    inject(DestroyRef).onDestroy(() => {
      window.removeEventListener('blur', flush);
      this.timers.forEach((timer) => clearTimeout(timer));
    });
  }

  get(root: string, path: string): FileDraft | null {

    return this.drafts().get(key(root, path)) ?? null;
  }

  set(root: string, path: string, draft: FileDraft): void {

    this.drafts.update((drafts) => new Map(drafts).set(key(root, path), draft));
  }

  remove(root: string, path: string): void {

    this.cancel(key(root, path));
    this.drafts.update((drafts) => {
      const kept = new Map(drafts);

      kept.delete(key(root, path));

      return kept;
    });
  }

  /** De gebruiker typte: bewaar de tekst en sla straks op. */
  edit(root: string, path: string, text: string): void {

    const draft = this.get(root, path);

    if (draft !== null) {
      this.set(root, path, { ...draft, text, problem: draft.problem?.stale ? draft.problem : null });
      this.schedule(root, path);
    }
  }

  /** Slaat nu op, als er iets te slaan is. */
  async save(root: string, path: string): Promise<void> {

    const name = key(root, path);
    const draft = this.get(root, path);

    this.cancel(name);

    // Loopt er al een, dan plant die na afloop de rest.
    if (draft === null || draft.text === draft.saved || draft.problem?.stale || this.writing.has(name)) {
      return;
    }

    this.writing.add(name);
    let retry = true;

    try {
      const written = await this.backend.saveFile(root, path, draft.text, draft.version);
      // Tijdens het opslaan kan er verder getypt zijn: die tekst blijft staan.
      const now = this.get(root, path);

      if (now !== null) {
        this.set(root, path, { text: now.text, saved: draft.text, version: written.version, problem: null });
      }

      void this.changes.refresh();
    } catch (error) {
      const failure = toAppError(error);
      const now = this.get(root, path);

      // Een git-actie die loopt is zo klaar; dan opnieuw. De rest wacht op de gebruiker.
      if (failure.code !== 'busy' && now !== null) {
        retry = false;
        this.set(root, path, { ...now, problem: { why: describeError(failure), stale: failure.code === 'stale_file' } });
      }
    } finally {
      this.writing.delete(name);
    }

    const after = this.get(root, path);

    if (retry && after !== null && after.text !== after.saved) {
      this.schedule(root, path);
    }
  }

  private schedule(root: string, path: string): void {

    const name = key(root, path);

    this.cancel(name);
    this.timers.set(name, setTimeout(() => void this.save(root, path), SAVE_DELAY));
  }

  private cancel(name: string): void {

    clearTimeout(this.timers.get(name));
    this.timers.delete(name);
  }
}

function key(root: string, path: string): string {

  return `${root}\n${path}`;
}
