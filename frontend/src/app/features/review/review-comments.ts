import { Injectable, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, FileDiff, LocalThread, LocalThreadStatus } from '../../core/wails/backend';
import { DiffMenuAction } from '../../shared/diff/diff-panel';
import { DiffLines } from '../../shared/diff/diff-rows';
import { plural } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { LineSpot, RequestActions } from '../requests/request-actions';
import { ReviewTarget, reviewTarget } from './review-target';

/** Een commentaar dat de gebruiker aan het schrijven is: bij welke branch, welk bestand en welke regels. */
export interface ReviewDraft {
  branch: string;
  path: string;
  target: ReviewTarget;
}

/** Een bestaand gesprek dat de gebruiker in de diff aanklikte, om het te lezen, te markeren of te verwijderen. */
export interface OpenThread {
  branch: string;
  id: string;
}

/** De regels in woorden, voor de kop van de composer: `line 12` of `lines 12 to 15`. */
export function draftLines(target: ReviewTarget): string {

  const lines = target.endLine > 0 ? `lines ${target.line} to ${target.endLine}` : `line ${target.line}`;

  return target.side === 'old' ? `${lines} (old version)` : lines;
}

/**
 * Commentaar bij regels van de diff van een branch (nice 65). Schrijven begint met de `+` in de kantlijn, de toets C of
 * "Comment on these lines" in het contextmenu; het veld staat in de ReviewComposer onder de diff, niet in een dialoog.
 * Het commentaar wordt lokaal bij de branch bewaard; Send to agent staat in het review-dossier (zie LocalReview).
 */
@Injectable({ providedIn: 'root' })
export class ReviewComments {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly requests = inject(RequestActions);
  private readonly toasts = inject(ToastStore);
  private readonly agentDelivery = inject(AgentDelivery);

  /** Telt de wijzigingen aan de gesprekken: lijsten en rijen in de diff lezen opnieuw als dit verandert. */
  readonly saved = signal(0);
  /** Het commentaar in wording; `null` als de composer niets schrijft. */
  readonly draft = signal<ReviewDraft | null>(null);
  /** Het gesprek dat de composer toont; `null` als er geen is aangeklikt. */
  readonly opened = signal<OpenThread | null>(null);

  /**
   * De acties voor het contextmenu bij de geselecteerde regels van `path` in `diff`, voor `branch`; geen actie
   * zonder regels.
   */
  actions(branch: string, path: string, diff: FileDiff | null, lines: DiffLines): DiffMenuAction[] {

    const target = diff === null ? null : reviewTarget(diff, lines);

    if (target === null) {
      return [];
    }

    const many = target.endLine > 0;
    const hint = many ? `${target.line} to ${target.endLine}` : `${target.line}`;

    return [
      {
        label: many ? 'Comment on these lines…' : 'Comment on this line…',
        icon: 'plus',
        hint,
        run: () => this.begin({ branch, path, target }),
      },
      {
        label: 'Comment on the pull request…',
        icon: 'plus',
        hint,
        run: () => void this.postToForge(branch, { path, line: target.line, endLine: target.endLine, side: target.side, text: '' }),
      },
    ];
  }

  /** Begint een commentaar bij deze regels; zonder regels (een klik op een hunk-kop) gebeurt er niets. */
  start(branch: string, path: string, diff: FileDiff | null, lines: DiffLines): void {

    const target = diff === null ? null : reviewTarget(diff, lines);

    if (target !== null) {
      this.begin({ branch, path, target });
    }
  }

  /** Toont een bestaand gesprek in de composer, in plaats van een commentaar in wording. */
  open(branch: string, id: string): void {

    this.draft.set(null);
    this.opened.set({ branch, id });
  }

  /** Sluit de composer; een half geschreven commentaar vervalt. */
  close(): void {

    this.draft.set(null);
    this.opened.set(null);
  }

  /** Bewaart het commentaar in wording met `text`. Geeft `true` als het bewaard is; lege tekst bewaart niets. */
  async save(text: string): Promise<boolean> {

    const draft = this.draft();
    const root = this.repositories.repository()?.root;

    if (draft === null || root === undefined || text.trim() === '') {
      return false;
    }

    const { branch, path, target } = draft;

    try {
      await this.backend.addLocalReviewComment(root, branch, path, target.line, target.endLine, target.side, target.code, text);
      this.draft.set(null);
      this.changed();

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }
  }

  /**
   * Geeft de agent in de worktree op `path` de gesprekken `ids` als één opdracht. Draait hij in een terminal van de app,
   * dan zet Go de opdracht daar in; anders gaat hij naar het klembord. Geeft `true` als het lukte (ook via het klembord).
   */
  async send(path: string, ids: readonly string[]): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || ids.length === 0) {
      return false;
    }

    try {
      const delivery = await this.backend.sendLocalReview(root, path, [...ids]);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent ${plural(ids.length, 'comment')} to Claude Code.`,
        what: 'the task',
        copied: `Copied the task for ${plural(ids.length, 'comment')}: paste it into the Claude Code session of this branch.`,
      });
      this.changed();

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }
  }

  /** Zegt de lijsten en de rijen in de diff dat de gesprekken veranderden. */
  changed(): void {

    this.saved.update((count) => count + 1);
  }

  /**
   * De gesprekken van `branch`. Het dossier, de lijst eronder, de composer en de dossierlijst vragen ze na een wijziging tegelijk:
   * zolang er een ophaalronde voor dezelfde branch en dezelfde stand van `saved` loopt, krijgen ze die, in plaats van elk een eigen.
   */
  threads(root: string, branch: string): Promise<LocalThread[]> {

    return this.shared('threads', root, branch, () => this.backend.localReviewThreads(root, branch));
  }

  /** De stand van elk gesprek van `branch`, in de volgorde van `threads`; gedeeld zoals `threads`. */
  statuses(root: string, branch: string): Promise<LocalThreadStatus[]> {

    return this.shared('statuses', root, branch, () => this.backend.localReviewStatuses(root, branch));
  }

  /** Lopende ophaalrondes. De stand van `saved` zit in de sleutel: na een wijziging begint er altijd een nieuwe. */
  private readonly reading = new Map<string, Promise<unknown>>();

  private shared<T>(kind: string, root: string, branch: string, load: () => Promise<T>): Promise<T> {

    const key = `${kind}\u0000${root}\u0000${branch}\u0000${this.saved()}`;
    const running = this.reading.get(key) as Promise<T> | undefined;

    if (running !== undefined) {
      return running;
    }

    const started = load();

    this.reading.set(key, started);
    void started.then(
      () => this.reading.delete(key),
      () => this.reading.delete(key),
    );

    return started;
  }

  private begin(draft: ReviewDraft): void {

    this.opened.set(null);
    this.draft.set(draft);
  }

  /** Zet een reactie bij deze regels op de pull of merge request van de branch, na een bevestiging. */
  private async postToForge(branch: string, spot: LineSpot): Promise<void> {

    const outcome = await this.requests.commentOnLine(branch, spot);

    if (outcome !== null) {
      this.toasts.outcome(outcome);
    }
  }
}
