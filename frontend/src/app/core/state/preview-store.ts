import { Overlay } from '@angular/cdk/overlay';
import { DestroyRef, Injectable, inject, signal } from '@angular/core';

import { DialogPosition } from '../../shared/ui/open-dialog';
import { ActionPreview, Backend, PreviewKind, PreviewRequest } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** De voorvertoning die in beeld is. */
export interface ShownPreview {
  /** De actie in woorden, zoals "Rebase feature onto main". */
  title: string;
  result: ActionPreview;
  /** De lijst mag naar de schaduwcommits scrollen; niet bij alleen aanwijzen. */
  reveal: boolean;
}

/** Wat een aanroeper moet noemen; de rest van het verzoek staat uit. */
export type PreviewAsk = Pick<PreviewRequest, 'kind' | 'ref'>;

interface Asked {
  id: number;
  root: string;
  title: string;
  reveal: boolean;
  request: PreviewRequest;
}

/**
 * De voorvertoning van merge, rebase, cherry-pick of reset in de graph. Alleen zolang er een graph is die hem toont
 * (`watch`); anders doet `show` niets. Een voorvertoning is een hulp: lukt hij niet, dan is er gewoon geen.
 */
@Injectable({ providedIn: 'root' })
export class PreviewStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly overlay = inject(Overlay);

  private readonly shownState = signal<ShownPreview | null>(null);
  private readonly latest = new Latest();
  private watchers = 0;
  private asked: Asked | null = null;
  private lastId = 0;

  readonly shown = this.shownState.asReadonly();

  /** Een graph die de voorvertoning toont, meldt zich; alleen in een injectiecontext. */
  watch(): void {

    this.watchers++;
    inject(DestroyRef).onDestroy(() => {
      this.watchers--;
      this.clear();
    });
  }

  /**
   * Vraagt en toont de voorvertoning.
   *
   * @returns een nummer waarmee `clear` alleen deze weghaalt, niet een die later kwam
   */
  show(title: string, ask: PreviewAsk, reveal = true): number {

    const id = ++this.lastId;
    const root = this.repositories.repository()?.root;

    if (this.watchers === 0 || root === undefined) {
      return id;
    }

    this.asked = { id, root, title, reveal, request: { noFF: false, squash: false, favor: '', ...ask } };
    this.shownState.set(null);
    void this.load(this.asked);

    return id;
  }

  /** De keuzes uit de merge-dialoog: vraagt de voorvertoning van een merge opnieuw als ze anders zijn. */
  update(choice: Pick<PreviewRequest, 'noFF' | 'squash' | 'favor'>): void {

    const asked = this.asked;

    if (asked === null || asked.request.kind !== PreviewKind.PreviewMerge) {
      return;
    }

    const { noFF, squash, favor } = asked.request;

    if (noFF !== choice.noFF || squash !== choice.squash || favor !== choice.favor) {
      this.asked = { ...asked, request: { ...asked.request, ...choice } };
      void this.load(this.asked);
    }
  }

  /** Haalt de voorvertoning weg; met `id` alleen als het nog die is. */
  clear(id?: number): void {

    if (id !== undefined && id !== this.asked?.id) {
      return;
    }

    this.latest.invalidate();
    this.asked = null;
    this.shownState.set(null);
  }

  /** Een vraag over een actie met een voorvertoning staat onderaan, zodat de bovenkant van de graph zichtbaar blijft. */
  dialogPosition(): DialogPosition {

    if (this.asked === null) {
      return {};
    }

    return { positionStrategy: this.overlay.position().global().centerHorizontally().bottom('24px'), backdropClass: 'preview-backdrop' };
  }

  private async load(asked: Asked): Promise<void> {

    const isCurrent = this.latest.next();
    let shown: ShownPreview | null = null;

    try {
      shown = { title: asked.title, reveal: asked.reveal, result: await this.backend.preview(asked.root, asked.request) };
    } catch {
      // Geen voorvertoning; de actie zelf meldt zijn eigen fouten.
    }

    if (isCurrent()) {
      this.shownState.set(shown);
    }
  }
}
