import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, RequestAbilities, RequestInfo } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { ActionOutcome, RequestActions } from './request-actions';
import { RequestComments } from './request-comments';

/** Wat een oordeel van een reviewer in woorden is. */
const VERDICTS: Readonly<Record<string, string>> = {
  pending: 'asked',
  approved: 'approved',
  changes: 'asked for changes',
  commented: 'commented',
};

/** Wat de uitslag van de checks in woorden is. */
const CHECKS: Readonly<Record<string, string>> = {
  passed: 'Checks passed',
  failed: 'Checks failed',
  running: 'Checks running',
};

/** Wat "te mergen" in woorden is. */
const MERGEABLE: Readonly<Record<string, string>> = {
  ready: 'Ready to merge',
  conflicts: 'Has conflicts',
  blocked: 'Not ready to merge yet',
};

/**
 * De pull of merge request die bij een branch hoort (ROADMAP 55): titel, status, reviewers, checks en of hij te mergen
 * is. Alleen lezen: reageren op de request of hem mergen doet de gebruiker op de forge, via de knop die hem opent. Bij
 * een forge die de app niet kan lezen, of een remote zonder forge, laat het paneel zich niet zien.
 */
@Component({
  selector: 'app-request-status',
  imports: [Icon, RequestComments],
  templateUrl: './request-status.html',
  styleUrl: './request-status.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RequestStatus {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly actions = inject(RequestActions);

  /** De branch waarvan de request gezocht wordt. */
  readonly branch = input.required<string>();
  /** De worktree van de agent van deze branch; met hem kunnen opmerkingen naar de agent. */
  readonly path = input('');
  protected readonly showComments = signal(false);
  /** Wat de laatste handeling op de forge opleverde, en of het mislukte. */
  protected readonly notice = signal('');
  protected readonly noticeFailed = signal(false);
  protected readonly acting = signal(false);

  protected readonly info = signal<RequestInfo | null>(null);
  /** Wat de forge via de app toelaat: bepaalt welke knoppen er zijn. */
  protected readonly abilities = signal<RequestAbilities | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly describe = describeError;
  protected readonly plural = plural;

  /** Het paneel is er alleen als de forge de request kan geven, of dat nog gevraagd wordt. */
  protected readonly visible = computed(() => this.loading() || this.error() !== null || this.info()?.supported === true);

  /** De regels onder de titel: wie, hoeveel opmerkingen, checks en of hij te mergen is. */
  protected readonly facts = computed(() => {
    const info = this.info();

    if (info === null || !info.found) {
      return [];
    }

    const facts = [`by ${info.author || 'unknown'}`, `${info.head} → ${info.base}`];

    if (info.comments > 0) {
      facts.push(plural(info.comments, 'comment'));
    }

    if (info.ci !== '') {
      facts.push(CHECKS[info.ci] ?? info.ci);
    }

    if (info.state === 'open' && info.mergeable !== '') {
      facts.push(MERGEABLE[info.mergeable] ?? info.mergeable);
    }

    return facts;
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const branch = this.branch();

      untracked(() => void this.load(root, branch));
    });
  }

  /** De zin voor een reviewer: "bob approved". */
  protected verdict(name: string, verdict: string): string {

    return `${name} ${VERDICTS[verdict] ?? verdict}`;
  }

  /** Haalt de stand opnieuw op. */
  protected refresh(): void {

    void this.load(this.repositories.repository()?.root, this.branch());
  }

  /** Merget de request na een bevestiging; daarna wordt de stand opnieuw gelezen. */
  protected async merge(info: RequestInfo): Promise<void> {

    await this.act(() => this.actions.merge(info));
  }

  private async act(run: () => Promise<ActionOutcome | null>): Promise<void> {

    this.acting.set(true);

    try {
      const outcome = await run();

      if (outcome !== null) {
        this.notice.set(outcome.message);
        this.noticeFailed.set(outcome.failed);

        if (outcome.changed) {
          this.refresh();
        }
      }
    } finally {
      this.acting.set(false);
    }
  }

  /** Keurt de request goed na een bevestiging. */
  protected async approve(info: RequestInfo): Promise<void> {

    await this.act(() => this.actions.approve(info));
  }

  /** Vraagt om wijzigingen na een bevestiging, met een toelichting. */
  protected async requestChanges(info: RequestInfo): Promise<void> {

    await this.act(() => this.actions.requestChanges(info));
  }

  /** Zet een algemene reactie onder de request na een bevestiging. */
  protected async comment(info: RequestInfo): Promise<void> {

    await this.act(() => this.actions.comment(info));
  }

  protected open(url: string): void {

    void this.backend.openUrl(url);
  }

  private async load(root: string | undefined, branch: string): Promise<void> {

    this.error.set(null);

    if (root === undefined || branch === '') {
      this.info.set(null);

      return;
    }

    this.loading.set(true);

    try {
      const info = await this.backend.pullRequestStatus(root, branch);

      if (branch === this.branch()) {
        this.info.set(info);
      }

    } catch (error) {
      if (branch === this.branch()) {
        this.info.set(null);
        this.error.set(toAppError(error));
      }
    } finally {
      this.loading.set(false);
    }

    // Wat de forge toelaat is er zonder verzoek naar de forge; zonder lukt het lezen van de stand toch.
    const abilities = await this.backend.requestAbilities(root).catch(() => null);

    if (branch === this.branch()) {
      this.abilities.set(abilities);
    }
  }
}
