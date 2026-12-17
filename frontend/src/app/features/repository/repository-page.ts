import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ForgeStore } from '../../core/state/forge-store';
import { LandingStore } from '../../core/state/landing-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { RemotesModel } from '../remotes/remotes-model';
import { RemotesView } from '../remotes/remotes-view';
import { RepositoryActions } from './repository-actions';
import { Chosen, RepositoryAside } from './repository-aside';
import { CommitRuns, RunState, fixedBy, greenSince, groupRuns, lanesOf, shortTime } from './repository-runs';
import { readStored, writeStored } from '../../shared/storage';
import { shortHash } from '../../shared/format';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Welke lijsten links staan. */
export type RepositoryView = 'everything' | 'issues' | 'requests' | 'runs';

/** Wat de tab laat zien: wat er op de forge gebeurt, of de remotes (canvas D35). */
export type RepositoryPageView = 'activity' | 'remotes';

const VIEW_KEY = 'repository-view';
const PAGE_KEY = 'repository-page';

/** Wat de tab zegt als de forge niet alles laat zien, per `reason` van de backend. */
const REASONS: Record<string, { title: string; text: string }> = {
  'no-access': { title: 'The forge did not let the app in', text: 'Add a token under Settings to see more.' },
  'rate-limited': { title: 'The forge asked the app to slow down', text: 'The lists may be out of date; it tries again by itself.' },
  unreachable: { title: 'did not answer', text: 'The lists may be incomplete or out of date; the app tries again by itself.' },
};

/**
 * De tab Repository (canvas D19): de forge achter de remote in één zin, de stand van CI per branch, en links de open issues,
 * pull requests en de runs per commit. Wat je kiest staat rechts als dossier (`RepositoryAside`), met wat je ermee kunt.
 * De tab ververst zolang hij open is, en sneller zolang er een run loopt.
 */
@Component({
  selector: 'app-repository-page',
  imports: [ErrorBanner, Icon, PluralPipe, RemotesView, RepositoryAside, ShortHashPipe],
  templateUrl: './repository-page.html',
  styleUrl: './repository-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [RepositoryActions, RemotesModel],
})
export class RepositoryPage {

  protected readonly store = inject(RepositoryActivityStore);
  protected readonly actions = inject(RepositoryActions);
  protected readonly remoteModel = inject(RemotesModel);
  private readonly forge = inject(ForgeStore);
  private readonly landing = inject(LandingStore);
  private readonly branches = inject(BranchStore);
  private readonly repositories = inject(RepositoryStore);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly shortTime = shortTime;

  private readonly route = inject(ActivatedRoute);

  /** Activity of Remotes; `?view=remotes` (zoals het palet het vraagt) opent Remotes. */
  protected readonly page = signal<RepositoryPageView>(this.route.snapshot.queryParamMap.get('view') === 'remotes' ? 'remotes' : readPage());
  /** Een klik op de pagina Across repositories opent de tab bij de juiste lijst (`?view=requests`) en het juiste ding (`&choose=request:12`). */
  protected readonly view = signal<RepositoryView>(requestedView(this.route) ?? readView());
  /** In Runs alleen de commits met een run die faalde. */
  protected readonly onlyFailed = signal(false);
  /** Wat gekozen is, als sleutel: `issue:7`, `request:12` of `run:<sha>`. */
  private readonly chosenKey = signal<string | null>(this.route.snapshot.queryParamMap.get('choose'));

  protected readonly host = computed(() => this.store.activity().host || 'the forge');
  protected readonly requestName = computed(() => this.store.activity().name);
  /** "Pull requests" of "Merge requests", voor de wissel. */
  protected readonly requestsLabel = computed(() => `${this.requestName().charAt(0).toUpperCase()}${this.requestName().slice(1)}s`);
  protected readonly repositoryName = computed(() => this.repositories.repository()?.name ?? 'Repository');
  protected readonly groups = computed(() => groupRuns(this.store.runs()));
  protected readonly lanes = computed(() => lanesOf(this.groups()));
  protected readonly failedCount = computed(() => this.groups().filter((group) => group.state === 'failed').length);
  protected readonly shownGroups = computed(() => (this.onlyFailed() ? this.groups().filter((group) => group.state === 'failed') : this.groups()));
  protected readonly reason = computed(() => REASONS[this.store.activity().reason] ?? null);
  /** Of de forge issues heeft; zonder laat de tab ze overal weg. */
  protected readonly hasIssues = computed(() => !this.store.activity().noIssues);
  /** De gekozen lijst; "Issues" van een eerdere repository valt terug op alles als deze forge geen issues heeft. */
  protected readonly shownView = computed<RepositoryView>(() => (!this.hasIssues() && this.view() === 'issues' ? 'everything' : this.view()));

  /** De naam van de forge uit de host: "forgejo.thuisserver.local" heet Forgejo, "github.com" GitHub. */
  protected readonly forgeName = computed(() => forgeName(this.store.activity().host));

  /** De zin onder de naam: hoe het met de hoofdbranch staat, en wat er open is. */
  protected readonly headline = computed(() => {
    const base = this.landing.base();
    const lane = this.lanes().find((candidate) => candidate.ref === base);
    const activity = this.store.activity();
    const open = [
      ...(activity.noIssues ? [] : [countText(activity.issues.length, 'open issue', 'open issues', 'no open issues')]),
      countText(activity.requests.length, `open ${activity.name}`, `open ${activity.name}s`, `no open ${activity.name}s`),
    ];

    return { base, state: lane?.state ?? 'none', text: laneText(base, lane?.commit ?? null, greenSince(this.groups(), base)), open: open.join(' · ') };
  });

  /** Wat er rechts staat: wat gekozen is, of anders het eerste van de lijst. */
  protected readonly chosen = computed<Chosen>(() => {
    const key = this.chosenKey() ?? this.firstKey();

    if (key === null) {
      return null;
    }

    const [kind, id] = splitKey(key);
    const activity = this.store.activity();

    if (kind === 'issue') {
      const item = activity.issues.find((issue) => String(issue.number) === id);

      return item === undefined ? null : { kind, item };
    }

    if (kind === 'request') {
      const item = activity.requests.find((request) => String(request.number) === id);

      return item === undefined ? null : { kind, item, runs: this.groups().filter((group) => group.refs.includes(item.head)) };
    }

    const group = this.groups().find((candidate) => candidate.sha === id);

    return group === undefined ? null : { kind: 'run', group, fixedBy: group.state === 'failed' ? fixedBy(this.groups(), group) : null };
  });

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());
    effect(() => writeStored(VIEW_KEY, this.view()));
    effect(() => writeStored(PAGE_KEY, this.page()));
    // De kop noemt de hoofdbranch, en die komt uit de branches: ook als die weergave nog niet open geweest is.
    effect(() => {
      this.repositories.repository();
      untracked(() => this.branches.activate());
    });

    // Het palet kan Remotes vragen terwijl de tab al open is; dan maakt Angular de pagina niet opnieuw.
    this.route.queryParamMap.pipe(takeUntilDestroyed()).subscribe((params) => {
      const view = params.get('view');

      if (view === 'remotes') {
        this.page.set('remotes');
      } else if (view !== null) {
        this.page.set('activity');
      }
    });
  }

  protected setPage(page: RepositoryPageView): void {

    this.page.set(page);
  }

  protected setView(view: RepositoryView): void {

    this.view.set(view);
    this.chosenKey.set(null);
  }

  protected choose(key: string): void {

    this.chosenKey.set(key);
  }

  protected isChosen(key: string): boolean {

    return (this.chosenKey() ?? this.firstKey()) === key;
  }

  protected show(section: Exclude<RepositoryView, 'everything'>): boolean {

    if (section === 'issues' && !this.hasIssues()) {
      return false;
    }

    return this.shownView() === 'everything' || this.shownView() === section;
  }

  protected refresh(): void {

    void this.store.refreshNow();
  }

  protected stateMark(state: RunState): string {

    return { failed: '✕', running: '●', passed: '✓', none: '–' }[state];
  }

  /** De sleutel van het eerste in de lijst links, voor als er niets gekozen is. */
  private firstKey(): string | null {

    const activity = this.store.activity();

    if (this.show('issues') && activity.issues.length > 0) {
      return `issue:${activity.issues[0].number}`;
    }

    if (this.show('requests') && activity.requests.length > 0) {
      return `request:${activity.requests[0].number}`;
    }

    const group = this.show('runs') ? this.shownGroups().at(0) : undefined;

    return group === undefined ? null : `run:${group.sha}`;
  }
}

function splitKey(key: string): [string, string] {

  const colon = key.indexOf(':');

  return [key.slice(0, colon), key.slice(colon + 1)];
}

/** "main is green since 13:00", "main is red: CI failed on c1fa3b9", of wat er loopt. */
function laneText(base: string, commit: CommitRuns | null, since: string): string {

  if (commit === null) {
    return base === '' ? 'No runs yet' : `No runs on ${base} yet`;
  }

  const failed = commit.workflows.filter((workflow) => workflow.state === 'failed').map((workflow) => workflow.name);

  switch (commit.state) {
    case 'passed':
      return `${base} is green${since === '' ? '' : ` since ${shortTime(since)}`}`;
    case 'failed':
      return `${base} is red: ${failed.join(', ')} failed on ${shortHash(commit.sha)}`;
    case 'running':
      return `CI is running on ${base}`;
    default:
      return `${base} has runs without a verdict`;
  }
}

function countText(count: number, one: string, many: string, none: string): string {

  return count === 0 ? none : `${count} ${count === 1 ? one : many}`;
}

function forgeName(host: string): string {

  const lower = host.toLowerCase();

  for (const [needle, name] of [['github', 'GitHub'], ['gitlab', 'GitLab'], ['bitbucket', 'Bitbucket'], ['codeberg', 'Codeberg'], ['forgejo', 'Forgejo'], ['gitea', 'Gitea']]) {
    if (lower.includes(needle)) {
      return name;
    }
  }

  return 'the forge';
}

/** De pagina van de vorige keer; Activity als er niets bewaard is. */
function readPage(): RepositoryPageView {

  return readStored(PAGE_KEY) === 'remotes' ? 'remotes' : 'activity';
}

/** De lijst die een link vroeg met `?view=`; `null` zonder, of als de naam niet bestaat. */
function requestedView(route: ActivatedRoute): RepositoryView | null {

  const value = route.snapshot.queryParamMap.get('view');

  return value === 'issues' || value === 'requests' || value === 'runs' || value === 'everything' ? value : null;
}

function readView(): RepositoryView {

  const value = readStored(VIEW_KEY);

  return value === 'issues' || value === 'requests' || value === 'runs' ? value : 'everything';
}
