import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, DestroyRef, effect, inject, input, output, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, BackendEvent, LocalThread, LocalThreadStatus } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { plural, shortHash, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { RequestActions } from '../requests/request-actions';
import { MAX_SEND } from '../requests/request-comments';
import { ReviewComments } from './review-comments';

/** Waar een lokaal gesprek staat, in woorden: `internal/a.go, lines 12 to 15`. */
export function localPlace(thread: LocalThread): string {

  // Een gebied op een schermafbeelding heeft geen regel.
  if (thread.side === 'screenshot') {
    return thread.path;
  }

  const side = thread.side === 'old' ? ' (old version)' : '';

  if (thread.endLine > thread.line) {
    return `${thread.path}, lines ${thread.line} to ${thread.endLine}${side}`;
  }

  return `${thread.path}, line ${thread.line}${side}`;
}

/** Welke gesprekken de lijst toont. */
export type ThreadFilter = 'all' | 'open' | 'addressed';

/** De filters, met hun opschrift. */
export const THREAD_FILTERS: readonly { readonly id: ThreadFilter; readonly label: string }[] = [
  { id: 'open', label: 'Open' },
  { id: 'addressed', label: 'Addressed' },
  { id: 'all', label: 'All' },
];

/**
 * De geldende stand van een gesprek. Ontbreekt de stand (hij kon niet gelezen worden), dan is hij `unknown`: een stand
 * verzinnen we niet.
 */
export function threadState(status: LocalThreadStatus | undefined): string {

  return status?.state ?? 'unknown';
}

/** Of een gesprek bij het filter hoort. Een gesprek waarvan de stand onbekend is, hoort bij Open: het vraagt aandacht. */
export function matchesFilter(status: LocalThreadStatus | undefined, filter: ThreadFilter): boolean {

  const state = threadState(status);

  switch (filter) {
    case 'open':
      return state !== 'addressed';
    case 'addressed':
      return state === 'addressed';
    default:
      return true;
  }
}

/** De stand in woorden voor onder het gesprek: `addressed in 1a2b3c4 Fix it`, `unknown: the file is binary`. */
export function describeStatus(status: LocalThreadStatus | undefined): string {

  if (status === undefined) {
    return 'unknown: the state could not be read';
  }

  const by = status.manual ? ' (set by you)' : '';

  switch (status.state) {
    case 'addressed':
      return (status.commit === '' ? 'addressed' : `addressed in ${shortHash(status.commit)} ${status.subject}`.trimEnd()) + by;
    case 'open':
      return 'still open' + by;
    default:
      return `unknown: ${status.reason}` + by;
  }
}

/** Of een gesprek ooit naar de agent ging: Go geeft de nultijd (jaar 1) als dat niet zo is. */
export function wasSent(thread: LocalThread): boolean {

  return thread.sent.getFullYear() > 1971;
}

/**
 * De regel onder een gesprek (canvas D49): of het naar de agent ging en wanneer, en wat ervan werd. "Open" staat al in het
 * label erboven, dus een open gesprek zonder meer zegt alleen of het verstuurd is.
 */
export function threadFoot(thread: LocalThread, status: LocalThreadStatus | undefined, now: Date = new Date()): string {

  const state = threadState(status);
  const sent = wasSent(thread) ? `Sent to the agent ${timeAgo(thread.sent, now)}` : state === 'addressed' ? '' : 'Not sent yet';
  const outcome = state === 'open' ? (status?.manual ? 'reopened by you' : '') : describeStatus(status);

  return [sent, outcome].filter((part) => part !== '').join(' · ');
}

/** Wat nog naar de agent moet: niet afgehandeld en nooit verstuurd, zoals Send N comments in het review-dossier. */
export function unsentThreads(threads: readonly LocalThread[], statuses: ReadonlyMap<string, LocalThreadStatus>): string[] {

  return threads.filter((thread) => !wasSent(thread) && threadState(statuses.get(thread.id)) !== 'addressed').map((thread) => thread.id);
}

/**
 * De gesprekken die de gebruiker zelf bij een agent-branch schreef (nice 65; canvas D49): commentaar bij regels in de diff,
 * lokaal bewaard bij de branch. Wat nog open is staat bovenaan in oranje, wat de agent afhandelde eronder in groen. Elk
 * gesprek heeft één knop (Mark addressed of Reopen) en een menu met de rest: alleen dit gesprek naar de agent sturen, op de
 * forge zetten, weghalen. Alle open gesprekken die de agent nog niet had gaan samen naar de agent: in het review-dossier met
 * de knop in de balk onderaan, elders (`sendHere`) met de knop onder de lijst. De tekst van de gebruiker staat als gewone
 * tekst, nooit als HTML.
 */
@Component({
  selector: 'app-local-review',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, Icon],
  templateUrl: './local-review.html',
  styleUrl: './local-review.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LocalReview {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly reviews = inject(ReviewComments);
  private readonly requests = inject(RequestActions);

  /** De branch waarvan de gesprekken getoond worden. */
  readonly branch = input.required<string>();
  /** De worktree van de agent van deze branch; versturen gaat daarheen. */
  readonly path = input.required<string>();
  /** Of de plaats van een gesprek een knop is die naar zijn regel in de diff springt (review-dossier). */
  readonly jumps = input(false);
  /** Of de lijst zelf een knop heeft om de open gesprekken te versturen; het review-dossier heeft die in zijn balk. */
  readonly sendHere = input(true);

  /** Een klik op de plaats van een gesprek, als `jumps` aan staat. */
  readonly jump = output<LocalThread>();

  protected readonly threads = signal<LocalThread[]>([]);
  protected readonly statuses = signal<ReadonlyMap<string, LocalThreadStatus>>(new Map());
  protected readonly filter = signal<ThreadFilter>('all');
  protected readonly error = signal<string | null>(null);
  protected readonly sending = signal(false);
  protected readonly filters = THREAD_FILTERS;
  protected readonly place = localPlace;

  /** Open eerst (ook wat onbekend is: dat vraagt aandacht), dan wat afgehandeld is; elk in de volgorde van schrijven. */
  private readonly sorted = computed(() => {
    const done = (thread: LocalThread): boolean => this.state(thread) === 'addressed';

    return [...this.threads().filter((thread) => !done(thread)), ...this.threads().filter(done)];
  });
  protected readonly counts = computed<Record<ThreadFilter, number>>(() => {
    const addressed = this.threads().filter((thread) => this.state(thread) === 'addressed').length;

    return { open: this.threads().length - addressed, addressed, all: this.threads().length };
  });
  /** De gesprekken die het filter toont. */
  protected readonly visible = computed(() => this.sorted().filter((thread) => matchesFilter(this.statuses().get(thread.id), this.filter())));
  /** Waar in de lijst de kop "Addressed" komt: bij All, voor het eerste afgehandelde gesprek als er ook open zijn. */
  protected readonly firstDone = computed(() => {
    if (this.filter() !== 'all' || this.counts().open === 0) {
      return null;
    }

    return this.visible().find((thread) => this.state(thread) === 'addressed')?.id ?? null;
  });
  /** Wat de knop onder de lijst verstuurt: de open gesprekken die de agent nog niet had, hoogstens `MAX_SEND`. */
  protected readonly unsent = computed(() => unsentThreads(this.threads(), this.statuses()).slice(0, MAX_SEND));

  constructor() {

    effect(() => {
      const root = this.repositories.root();
      const branch = this.branch();

      untracked(() => void this.read(root, branch));
    });

    // Een gesprek dat elders (in de diff) is geschreven: de lijst leest opnieuw.
    effect(() => {
      const saved = this.reviews.saved();
      const root = this.repositories.root();
      const branch = this.branch();

      if (saved > 0) {
        untracked(() => void this.read(root, branch));
      }
    });

    // De agent van deze branch antwoordt met reply_to_comment en meldt daarna zijn status: dan staan de antwoorden er.
    // Een melding van een andere agent raakt deze gesprekken niet.
    const stop = this.backend.on(BackendEvent.WorktreeStatus, (path) => {
      if (path === this.path()) {
        void this.read(this.repositories.root(), this.branch());
      }
    });

    inject(DestroyRef).onDestroy(stop);
  }

  /** Zet een lokaal gesprek als reactie bij de regel op de forge, na een bevestiging die bestand, regel en request noemt. */
  protected async postToForge(thread: LocalThread): Promise<void> {

    const outcome = await this.requests.commentOnLine(this.branch(), {
      path: thread.path,
      line: thread.line,
      endLine: thread.endLine,
      side: thread.side,
      text: thread.body,
    });

    if (outcome !== null) {
      this.toasts.outcome(outcome);
    }
  }

  protected state(thread: LocalThread): string {

    return threadState(this.statuses().get(thread.id));
  }

  protected foot(thread: LocalThread): string {

    return threadFoot(thread, this.statuses().get(thread.id));
  }

  protected written(thread: LocalThread): string {

    return thread.created.getFullYear() > 1971 ? timeAgo(thread.created) : '';
  }

  protected filterLabel(id: ThreadFilter, label: string): string {

    return `${label} · ${this.counts()[id]}`;
  }

  /** Zet de stand van een gesprek met de hand. */
  protected async mark(id: string, state: 'open' | 'addressed'): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.markLocalReview(root, this.branch(), id, state);
      // De rijen in de diff en de composer volgen; deze lijst leest daardoor zelf ook opnieuw.
      this.reviews.changed();
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  protected async remove(id: string): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.deleteLocalReviewComment(root, this.branch(), id);
      this.reviews.changed();
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  /**
   * Geeft de agent gesprekken als één opdracht: alle open die hij nog niet had, of één uit het menu. Draait hij in een terminal
   * van de app, dan zet Go de opdracht daar in; anders gaat hij naar het klembord.
   */
  protected async send(ids: string[] = this.unsent()): Promise<void> {

    if (ids.length === 0) {
      return;
    }

    this.sending.set(true);

    try {
      // Na het versturen leest de lijst opnieuw via ReviewComments.saved; de regel "Sent to the agent" volgt daaruit.
      await this.reviews.send(this.path(), ids);
    } finally {
      this.sending.set(false);
    }
  }

  protected sendLabel(): string {

    return `Send ${plural(this.unsent().length, 'open comment')} to the agent`;
  }

  /** Leest de gesprekken en hun stand. */
  private async read(root: string | null, branch: string): Promise<void> {

    this.error.set(null);

    if (root === null || branch === '') {
      this.threads.set([]);
      this.statuses.set(new Map());

      return;
    }

    try {
      const [found, states] = await Promise.all([this.reviews.threads(root, branch), this.readStatuses(root, branch)]);

      if (branch === this.branch()) {
        this.threads.set(found);
        this.statuses.set(states);
      }
    } catch (error) {
      if (branch === this.branch()) {
        this.threads.set([]);
        this.error.set(describeCaught(error));
      }
    }
  }

  /** De standen per gesprek; lukt het volgen niet, dan blijven ze weg en meldt de lijst `unknown`. */
  private async readStatuses(root: string, branch: string): Promise<ReadonlyMap<string, LocalThreadStatus>> {

    try {
      const found = await this.reviews.statuses(root, branch);

      return new Map(found.map((status) => [status.id, status]));
    } catch (error) {
      this.toasts.failure(error);

      return new Map();
    }
  }
}
