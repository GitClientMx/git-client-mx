import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, UndoItem, UndoKind } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';

/** Zo lang staat het aanbod om de laatste actie ongedaan te maken in beeld. */
const OFFER_MS = 30_000;

const BLOCKED: Record<string, string> = {
  head_moved: 'Er is intussen een andere commit gemaakt, gewisseld of gereset.',
  file_changed: 'Het bestand is intussen weer veranderd.',
  branch_exists: 'Er is weer een branch met die naam.',
  operation: 'Er loopt een merge of rebase.',
  stash_back: 'De stash staat er al weer.',
  worktree_changed: 'Er zijn intussen nieuwe wijzigingen in de werkmap.',
  tag_moved: 'De tag is weg of wijst intussen naar een andere commit.',
};

const EFFECTS: Record<string, string> = {
  [UndoKind.UndoCommit]: 'De commit verdwijnt; de wijzigingen staan weer gestaged.',
  [UndoKind.UndoAmend]: 'De commit van voor de aanpassing komt terug; de aanpassing staat weer gestaged.',
  [UndoKind.UndoDiscard]: 'De weggegooide inhoud komt terug.',
  [UndoKind.UndoDeleteBranch]: 'De branch komt terug op dezelfde commit.',
  [UndoKind.UndoMerge]: 'De branch gaat terug naar waar hij voor de merge stond; lokale wijzigingen blijven.',
  [UndoKind.UndoRebase]: 'De branch gaat terug naar waar hij voor de rebase stond; lokale wijzigingen blijven.',
  [UndoKind.UndoPull]: 'De branch gaat terug naar waar hij voor de pull stond; lokale wijzigingen blijven.',
  [UndoKind.UndoDropStash]: 'De stash komt terug in de lijst.',
  [UndoKind.UndoCherryPick]: 'De branch gaat terug naar waar hij voor de cherry-pick stond.',
  [UndoKind.UndoRevert]: 'De branch gaat terug naar waar hij voor de revert stond.',
  [UndoKind.UndoReset]: 'De branch gaat terug naar waar hij voor de reset stond; na een harde reset ook je wijzigingen.',
  [UndoKind.UndoCreateTag]: 'De tag verdwijnt weer.',
};

/** Waarom een actie niet meer ongedaan gemaakt kan worden, voor de gebruiker. */
export function describeBlocked(reason: string): string {

  return BLOCKED[reason] ?? 'Het kan niet meer.';
}

/** Wat ongedaan maken doet, als uitleg bij de knop. */
export function describeUndo(item: UndoItem): string {

  return EFFECTS[item.kind] ?? '';
}

/**
 * Ongedaan maken: de acties die terug kunnen (de backend legt ze vast), en het aanbod om de
 * laatste actie meteen terug te draaien.
 *
 * Een nieuwe actie herkent de store aan een id die hij nog niet kende; wat er al stond bij het
 * openen van de repository, wordt niet opnieuw aangeboden.
 */
@Injectable({ providedIn: 'root' })
export class UndoStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);

  private readonly itemsState = signal<UndoItem[]>([]);
  private readonly offerState = signal<UndoItem | null>(null);
  private readonly noticeState = signal<string | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly busyState = signal(false);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private known = new Set<string>();
  private primed = false;
  private request = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** De acties, de nieuwste eerst. */
  readonly items = this.itemsState.asReadonly();
  /** De actie die net gebeurde en terug kan, of `null`. */
  readonly offer = this.offerState.asReadonly();
  /** Wat er net ongedaan gemaakt is. */
  readonly notice = this.noticeState.asReadonly();
  readonly error = this.errorState.asReadonly();
  readonly busy = this.busyState.asReadonly();

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      untracked(() => {
        if (root !== lastRoot) {
          lastRoot = root;
          this.reset();
        }

        void this.load();
      });
    });

    // Na elke actie ververst de status; weggooien raakt alleen de werkmap en geeft geen repo:changed.
    effect(() => {
      this.changes.status();
      untracked(() => void this.load());
    });

    const stopListening = this.backend.onRepositoryChanged((root) => {
      if (root === this.root()) {
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stopListening();
      clearTimeout(this.timer);
    });
  }

  /** Haalt de lijst op, en biedt een nieuwe actie aan. */
  async load(): Promise<void> {

    const root = this.root();
    const request = ++this.request;

    if (root === null) {
      return;
    }

    let items: UndoItem[];

    try {
      items = await this.backend.undoList(root);
    } catch {
      return;
    }

    if (request !== this.request) {
      return;
    }

    this.itemsState.set(items);

    const fresh = this.primed ? items.find((item) => !this.known.has(item.id)) : undefined;

    items.forEach((item) => this.known.add(item.id));
    this.primed = true;

    if (fresh !== undefined && fresh === items[0] && fresh.blocked === '') {
      this.showOffer(fresh);
    }

    // Het aanbod vervalt als de actie niet meer terug kan of weg is.
    const offer = this.offerState();

    if (offer !== null && !items.some((item) => item.id === offer.id && item.blocked === '')) {
      this.offerState.set(null);
    }
  }

  /** Draait een actie terug. */
  async undo(item: UndoItem): Promise<boolean> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return false;
    }

    this.busyState.set(true);
    this.errorState.set(null);
    this.noticeState.set(null);

    try {
      await this.backend.undo(root, item.id);
      this.offerState.set(null);
      this.noticeState.set(`Ongedaan gemaakt: ${item.title}.`);

      return true;
    } catch (error) {
      this.errorState.set(toAppError(error));

      return false;
    } finally {
      this.busyState.set(false);
      await this.changes.refresh();
      await this.load();
    }
  }

  dismissOffer(): void {

    this.offerState.set(null);
  }

  dismissNotice(): void {

    this.noticeState.set(null);
  }

  dismissError(): void {

    this.errorState.set(null);
  }

  private showOffer(item: UndoItem): void {

    this.offerState.set(item);
    this.noticeState.set(null);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => {
      if (this.offerState()?.id === item.id) {
        this.offerState.set(null);
      }
    }, OFFER_MS);
  }

  private reset(): void {

    this.request++;
    this.known = new Set();
    this.primed = false;
    this.itemsState.set([]);
    this.offerState.set(null);
    this.noticeState.set(null);
    this.errorState.set(null);
  }
}
