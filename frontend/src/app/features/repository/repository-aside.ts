import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { CopiedFlag } from '../../shared/ui/copied-flag';
import { FileNavigation } from '../../core/state/file-navigation';
import { IssueStore } from '../../core/state/issue-store';
import { Latest } from '../../core/state/latest';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, IssueDetails, IssueItem, LogEntry, RequestItem } from '../../core/wails/backend';
import { Markdown } from '../../shared/markdown/markdown';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { openCompare } from '../compare/compare-link';
import { issueTask } from '../worktrees/issue-task';
import { RepositoryActions } from './repository-actions';
import { CommitRuns, RunState, shortTime } from './repository-runs';
import { Icon } from '../../shared/ui/icon';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Wat rechts staat: een issue, een pull request (met de runs van zijn branch) of de runs van een commit. */
export type Chosen =
  | { kind: 'issue'; item: IssueItem }
  | { kind: 'request'; item: RequestItem; runs: CommitRuns[] }
  | { kind: 'run'; group: CommitRuns; fixedBy: CommitRuns | null }
  | null;

/** Hoeveel commits die naar een issue verwijzen het dossier toont. */
const MENTIONS = 3;

/**
 * Het gekozen ding van de tab Repository als dossier (canvas D19): een issue met zijn beschrijving en de commits die ernaar
 * verwijzen, een pull request met zijn branch en runs, of een commit met zijn workflows en of een latere hem weer groen
 * maakte. Onderaan wat je ermee kunt, met één hoofdknop.
 */
@Component({
  selector: 'app-repository-aside',
  imports: [Icon, Markdown, PluralPipe, ShortHashPipe],
  templateUrl: './repository-aside.html',
  styleUrl: './repository-aside.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'region', 'aria-label': 'Chosen item' },
})
export class RepositoryAside {

  readonly chosen = input.required<Chosen>();
  /** "Forgejo", "GitHub" of "the forge", voor de knoppen. */
  readonly forgeName = input('the forge');

  protected readonly actions = inject(RepositoryActions);
  protected readonly store = inject(RepositoryActivityStore);
  private readonly issues = inject(IssueStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly router = inject(Router);
  private readonly clipboard = inject(Clipboard);

  protected readonly shortTime = shortTime;

  /** De issue zoals de forge hem nu geeft: `undefined` zolang hij laadt, `null` als dat niet lukte. */
  protected readonly details = signal<IssueDetails | null | undefined>(undefined);
  /** De commits die naar de gekozen issue verwijzen. */
  protected readonly mentions = signal<LogEntry[]>([]);
  private readonly feedback = new CopiedFlag();
  protected readonly copied = this.feedback.key;
  private readonly latest = new Latest();

  /** Het nummer van de gekozen issue, zodat een nieuwe poll van dezelfde issue niet opnieuw laadt. */
  private readonly issueNumber = computed(() => {
    const chosen = this.chosen();

    return chosen?.kind === 'issue' ? chosen.item.number : null;
  });

  /** De gekozen issue zoals de lijst hem kent. */
  protected readonly issueItem = computed(() => {
    const chosen = this.chosen();

    return chosen?.kind === 'issue' ? chosen.item : null;
  });

  /** De issue met zijn beschrijving, of zolang die er niet is wat de lijst al wist. */
  protected readonly issue = computed<IssueDetails | null>(() => {
    const chosen = this.chosen();

    if (chosen?.kind !== 'issue') {
      return null;
    }

    return (
      this.details() ?? {
        supported: true, found: true, number: chosen.item.number, url: chosen.item.url, title: chosen.item.title, body: '', state: 'open',
        author: chosen.item.author, key: '', status: '', hidden: false,
      }
    );
  });

  /** De run om als eerste te openen: de mislukte, anders de nieuwste. */
  protected readonly mainRun = computed(() => {
    const chosen = this.chosen();

    if (chosen?.kind !== 'run') {
      return null;
    }

    return chosen.group.workflows.find((workflow) => workflow.state === 'failed') ?? chosen.group.workflows.at(0) ?? null;
  });

  constructor() {

    effect(() => {
      const number = this.issueNumber();

      this.feedback.clear();
      void this.load(number);
    });
  }

  protected stateMark(state: RunState): string {

    return { failed: '✕', running: '●', passed: '✓', none: '–' }[state];
  }

  protected stateWord(state: RunState): string {

    return { failed: 'Failed', running: 'Running', passed: 'Passed', none: 'No verdict' }[state];
  }

  protected async showCommit(sha: string): Promise<void> {

    await this.navigation.showCommit(sha);
  }

  /** Compare van de ene naar de andere: van de mislukte commit naar de commit die hem weer groen maakte, of van base naar head. */
  protected async compare(a: string, b: string): Promise<void> {

    await openCompare(this.router, a, b);
  }

  protected copy(text: string): void {

    if (text !== '' && this.clipboard.copy(text)) {
      this.feedback.show(true);
    }
  }

  protected copyTask(issue: IssueDetails): void {

    this.copy(issueTask(issue));
  }

  /** Laadt de beschrijving van de issue vers van de forge, en de commits die er in deze repository naar verwijzen. */
  private async load(number: number | null): Promise<void> {

    const isCurrent = this.latest.next();

    this.details.set(undefined);
    this.mentions.set([]);

    const root = this.repositories.repository()?.root;

    if (number === null || root === undefined) {
      return;
    }

    const [details, log] = await Promise.all([
      this.issues.details(number, true).catch(() => null),
      this.backend.log(root, { all: true, text: `#${number}`, author: '', path: '', content: '', contentRegex: false, hiddenRefs: [], pinnedRefs: [], onlyRefs: [] }, 0, 20).catch(() => null),
    ]);

    if (!isCurrent()) {
      return;
    }

    this.details.set(details);
    this.mentions.set((log?.entries ?? []).filter((entry) => mentions(entry.subject, number)).slice(0, MENTIONS));
  }
}

/**
 * Of een commit naar issue `number` verwijst. git zoekt "#2" ook in "#20"; staat het nummer in het onderwerp, dan telt
 * alleen "#2" zelf. Staat het er niet in, dan stond het in de rest van het bericht en telt het.
 */
function mentions(subject: string, number: number): boolean {

  const exact = new RegExp(`#${number}(?!\\d)`);

  return exact.test(subject) || !subject.includes(`#${number}`);
}
