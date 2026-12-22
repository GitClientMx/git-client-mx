import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError } from '../wails/app-error';
import { Backend, UndoItem, UndoKind } from '../wails/backend';
import { describeError } from '../wails/error-messages';
import { ActionState } from './action-state';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { Latest } from './latest';
import { onRepositorySwitch } from './on-repository-switch';
import { ToastStore } from './toast-store';
import { whenRepositoryChanged } from './when-repository-changed';

/**
 * Zo lang staat het aanbod om de laatste actie ongedaan te maken in beeld. De toast houdt de tijd bij (UndoOffer), zodat de
 * klok stilstaat zolang de muis erop staat, net als bij elke andere melding.
 */
export const UNDO_OFFER_MS = 30_000;

const BLOCKED: Record<string, string> = {
  head_moved: 'Since then, another commit was made, or HEAD was switched or reset.',
  file_changed: 'The file has changed again since then.',
  branch_exists: 'A branch with that name exists again.',
  operation: 'A merge or rebase is in progress.',
  stash_back: 'The stash is already back.',
  worktree_changed: 'The working tree has new changes since then.',
  tag_moved: 'The tag is gone or now points to a different commit.',
  tag_exists: 'There is a tag with that name again.',
  config_changed: 'The setting has been changed again since then.',
  index_changed: 'What is staged has changed since you undid this.',
  commit_gone: 'The commit no longer exists.',
  file_in_way: 'A file that git does not track would be overwritten.',
};

const EFFECTS: Record<string, string> = {
  [UndoKind.UndoCommit]: 'The commit is removed; its changes are staged again.',
  [UndoKind.UndoAmend]: 'The commit from before the amend comes back; the amended changes are staged again.',
  [UndoKind.UndoFixup]: 'The branch goes back to where it was before the fixup; the fixed-up changes are staged again.',
  [UndoKind.UndoSplit]: 'The branch goes back to the original commits. Your files and staged changes stay as they are.',
  [UndoKind.UndoDiscard]: 'The discarded content comes back.',
  [UndoKind.UndoDeleteBranch]: 'The branch comes back on the same commit.',
  [UndoKind.UndoMerge]: 'The branch goes back to where it was before the merge; local changes are kept.',
  [UndoKind.UndoRebase]: 'The branch goes back to where it was before the rebase; local changes are kept.',
  [UndoKind.UndoPull]: 'The branch goes back to where it was before the pull; local changes are kept.',
  [UndoKind.UndoDropStash]: 'The stash comes back in the list.',
  [UndoKind.UndoCherryPick]: 'The branch goes back to where it was before the cherry-pick.',
  [UndoKind.UndoRevert]: 'The branch goes back to where it was before the revert.',
  [UndoKind.UndoReset]: 'The branch goes back to where it was before the reset; after a hard reset, your changes come back too.',
  [UndoKind.UndoCreateTag]: 'The tag is removed again.',
  [UndoKind.UndoBackport]: 'The backport branch is deleted. The target branch and your working tree were never touched.',
  [UndoKind.UndoSignTag]: 'The tag goes back to how it was before it was signed.',
  [UndoKind.UndoRestoreSnapshot]: 'The files go back to how they were before the snapshot was restored.',
  [UndoKind.UndoLongPaths]: 'core.longpaths goes back to how it was before; it only changes this repository.',
  [UndoKind.UndoGitattributes]: 'The .gitattributes file goes back to how it was, or is removed if it did not exist.',
  [UndoKind.UndoRepoConfig]: 'The setting goes back to how it was before; it only changes this repository.',
  [UndoKind.UndoSparse]: 'Sparse checkout goes back to the folders it had before, or is turned off if it was off. Files come and go in your working folder.',
  [UndoKind.UndoMaintenance]: 'Maintenance in the background is started or stopped again for this repository.',
};

/** Waarom ongedaan maken of opnieuw doen niet kan, voor de gebruiker. */
export function describeBlocked(reason: string): string {

  return BLOCKED[reason] ?? 'This is no longer possible.';
}

/** Wat ongedaan maken doet, als uitleg bij de knop. */
export function describeUndo(item: UndoItem): string {

  return EFFECTS[item.kind] ?? '';
}

/** Welke acties er vóór een actie terug konden (zie `UndoStore.mark`); `null` als dat niet bekend is. */
export type UndoMark = ReadonlySet<string> | null;

/** De soorten waarbij opnieuw doen alleen de branch verzet. */
const BRANCH_ONLY: readonly UndoKind[] = [UndoKind.UndoCommit, UndoKind.UndoAmend, UndoKind.UndoFixup, UndoKind.UndoSplit];

/** Wat opnieuw doen doet, als uitleg bij de knop. */
export function describeRedo(item: UndoItem): string {

  if (BRANCH_ONLY.includes(item.kind)) {
    return 'The branch moves to the commit again. Your files stay as they are.';
  }

  return 'The branch goes back to where this action had left it. Nothing of yours is overwritten.';
}

/**
 * Ongedaan maken: de acties die terug kunnen (de backend legt ze vast), en het aanbod om de
 * laatste actie meteen terug te draaien.
 *
 * Wat ongedaan gemaakt is en HEAD verplaatste, kan opnieuw (de backend bepaalt welke).
 *
 * Een nieuwe actie herkent de store aan een id die hij nog niet kende; wat er al stond bij het
 * openen van de repository, wordt niet opnieuw aangeboden.
 *
 * Een actie die zelf iets te melden heeft (waar, hoeveel), zet dat met `mark` en `announce` in haar aanbod: één melding
 * met Undo in plaats van twee naast elkaar.
 */
@Injectable({ providedIn: 'root' })
export class UndoStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);
  private readonly action = ActionState.toasting(this.toasts);

  private readonly itemsState = signal<UndoItem[]>([]);
  private readonly offerState = signal<UndoItem | null>(null);
  private readonly redoState = signal<UndoItem[]>([]);
  /** Wat een actie zelf over haar aanbod zegt (zie `announce`), bij het id van haar item. */
  private readonly noteState = signal<{ readonly id: string; readonly message: string } | null>(null);

  private readonly root = this.repositories.root;
  private known = new Set<string>();
  private primed = false;
  private readonly request = new Latest();

  /** De acties, de nieuwste eerst. */
  readonly items = this.itemsState.asReadonly();
  /** Wat opnieuw gedaan kan worden, de laatst ongedaan gemaakte eerst. */
  readonly redoItems = this.redoState.asReadonly();
  /** De actie die net gebeurde en terug kan, of `null`. */
  readonly offer = this.offerState.asReadonly();
  /** Wat het aanbod zegt: de melding van de actie zelf (`announce`), anders de titel van het item; `null` zonder aanbod. */
  readonly offerText = computed(() => {
    const offer = this.offerState();
    const note = this.noteState();

    if (offer === null) {
      return null;
    }

    return note?.id === offer.id ? note.message : `${offer.title}.`;
  });
  readonly busy = this.action.busy;

  constructor() {

    // Een andere repository: wat van de vorige was, weg. Laden doet de status hieronder zodra die van de nieuwe er is;
    // ook nog bij de wissel zelf laden en bij de lege status ertussen, liet de lijst drie keer ophalen.
    onRepositorySwitch(this.root, () => this.reset());

    // Na elke actie ververst de status; weggooien raakt alleen de werkmap en geeft geen repository:changed.
    effect(() => {
      if (this.changes.status() !== null) {
        untracked(() => void this.load());
      }
    });

    // Een tag, een verwijderde branch of een andere actie die de status niet verandert, staat er toch.
    whenRepositoryChanged(this.root, () => this.load());
  }

  /** Haalt de lijst op, en biedt een nieuwe actie aan. */
  async load(): Promise<void> {

    const root = this.root();
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    let items: UndoItem[];
    let redoItems: UndoItem[];

    try {
      [items, redoItems] = await Promise.all([this.backend.undoList(root), this.backend.redoList(root)]);
    } catch {
      return;
    }

    if (!isCurrent()) {
      return;
    }

    this.itemsState.set(items);
    this.redoState.set(redoItems);

    const fresh = this.primed ? items.find((item) => !this.known.has(item.id)) : undefined;

    items.forEach((item) => this.known.add(item.id));
    this.primed = true;

    if (fresh !== undefined && fresh === items[0] && fresh.blocked === '') {
      this.offerState.set(fresh);
    }

    // Het aanbod vervalt als de actie niet meer terug kan of weg is.
    const offer = this.offerState();

    if (offer !== null && !items.some((item) => item.id === offer.id && item.blocked === '')) {
      this.offerState.set(null);
    }
  }

  /** Draait een actie terug. */
  undo(item: UndoItem): Promise<boolean> {

    return this.perform((root) => this.backend.undo(root, item.id), `Undone: ${item.title}.`);
  }

  /** Doet een ongedaan gemaakte actie opnieuw. */
  redo(item: UndoItem): Promise<boolean> {

    return this.perform((root) => this.backend.redo(root, item.id), `Redone: ${item.title}.`);
  }

  private async perform(call: (root: string) => Promise<void>, done: string): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(
      async () => {
        await call(root);
        this.offerState.set(null);
        this.toasts.success(done);
      },
      {
        report: (error) => this.reportBlocked(error),
        after: async () => {
          await this.changes.refresh();
          await this.load();
        },
      },
    );

    return result.ok;
  }

  /**
   * Bij undo_blocked en redo_blocked zegt de reden (een code) wat er in de weg zit; die komt in gewone woorden achter
   * de melding. Een andere fout laat dit aan ActionState over.
   *
   * @returns of ActionState de fout zelf moet tonen
   */
  private reportBlocked(error: AppError): boolean {

    if (error.code !== 'undo_blocked' && error.code !== 'redo_blocked') {
      return true;
    }

    this.toasts.error(`${describeError(error)} ${describeBlocked(error.detail)}`);

    return false;
  }

  dismissOffer(): void {

    this.offerState.set(null);
  }

  /**
   * Wat er nu terug kan, vóór een actie opgehaald: daarmee herkent `announce` erna het item van die actie. Vraagt het de
   * backend zelf, want de lijst hier kan achterlopen.
   */
  async mark(): Promise<UndoMark> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    try {
      return new Set((await this.backend.undoList(root)).map((item) => item.id));
    } catch {
      return null;
    }
  }

  /**
   * Zet `message` in het aanbod van de actie die na `mark` gebeurde, in plaats van als eigen toast ernaast. Gaf de actie
   * geen nieuw item dat terug kan (of is `mark` `null`), dan wordt het een gewone succes-toast.
   */
  async announce(mark: UndoMark, message: string): Promise<void> {

    const root = this.root();
    let newest: UndoItem | undefined;

    if (root !== null && mark !== null) {
      try {
        newest = (await this.backend.undoList(root))[0];
      } catch {
        newest = undefined;
      }
    }

    if (newest === undefined || mark === null || mark.has(newest.id) || newest.blocked !== '' || this.root() !== root) {
      this.toasts.success(message);

      return;
    }

    // De lijst kan het item al aangeboden hebben (met zijn eigen titel); dan krijgt dat aanbod nu deze tekst.
    this.noteState.set({ id: newest.id, message });
    this.known.add(newest.id);
    this.offerState.set(newest);
    await this.load();
  }

  private reset(): void {

    this.request.invalidate();
    this.known = new Set();
    this.primed = false;
    this.itemsState.set([]);
    this.redoState.set([]);
    this.offerState.set(null);
    this.noteState.set(null);
  }
}
