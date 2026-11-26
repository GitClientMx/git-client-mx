import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import {
  Backend,
  BackportCheck,
  BackportPendingState,
  BackportResult,
  BackportStatus,
  BackportTarget,
  PendingBackport,
} from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { olderFirst } from '../compare/compare-link';

/** Zo veel commits gaan er hoogstens in één backport; de backend weigert er meer. */
export const MAX_BACKPORT_COMMITS = 50;

/** De commits die naar een andere tak moeten, de oudste eerst. */
export interface BackportOptions {
  commits: { hash: string; subject: string }[];
  /** Hoeveel merge-commits uit de keuze zijn weggelaten: een merge laat zich niet cherry-picken. */
  skippedMerges?: number;
}

/** Een commit zoals Historie hem in de lijst heeft. */
export interface BackportEntry {
  hash: string;
  parents: string[];
  subject: string;
}

/**
 * De commits tussen twee gekozen commits in de lijst (met de nieuwste bovenaan), allebei inbegrepen, de oudste
 * eerst. Merge-commits vallen weg en worden geteld.
 */
export function backportRange(entries: readonly BackportEntry[], first: string, second: string): BackportOptions {

  const { a, b } = olderFirst(entries.map((entry) => entry.hash), first, second);
  const newest = entries.findIndex((entry) => entry.hash === b);
  const oldest = entries.findIndex((entry) => entry.hash === a);

  if (newest < 0 || oldest < 0) {
    return { commits: [], skippedMerges: 0 };
  }

  const range = entries.slice(newest, oldest + 1).reverse();
  const picks = range.filter((entry) => entry.parents.length <= 1);

  return { commits: picks.map((entry) => ({ hash: entry.hash, subject: entry.subject })), skippedMerges: range.length - picks.length };
}

/** Een korte naam voor in de branchnaam, uit het onderwerp van de eerste commit. */
export function backportSlug(subject: string, hash: string): string {

  const slug = subject
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 30)
    .replace(/-+$/, '');

  return slug === '' ? hash.slice(0, 7) : slug;
}

/** Het bericht onder de uitkomst van een backport. */
export function describeBackport(result: BackportResult): string {

  switch (result.status) {
    case BackportStatus.BackportClean:
      return `Done: branch ${result.branch} is ready, on top of ${result.target}. ${result.target} itself and your working tree were not touched. `
        + 'Inspect the branch under Branches, then merge it into the target yourself.';
    case BackportStatus.BackportConflict:
      return `Conflict in ${result.files.join(', ')} (commit ${result.failedCommit.slice(0, 7)}). The cherry-pick is stopped halfway in a temporary worktree, `
        + `on branch ${result.branch}. Resolve it in a new tab with the merge editor and continue the cherry-pick there, or abort this backport. `
        + `${result.target} and your working tree are not touched.`;
    default:
      return `Nothing to do: ${result.target} already has this change.`;
  }
}

/** Wat er van de testronde van een backport te zeggen is; leeg als er niet om gevraagd was. */
export function describeTests(result: BackportResult, asked: boolean): string {

  if (!asked || result.status !== BackportStatus.BackportClean) {
    return '';
  }

  if (result.testError !== '') {
    return `The tests could not run: ${result.testError} The backport itself is made.`;
  }

  const test = result.test;

  if (test === null) {
    return 'No test command is set for this repository, so nothing was tested.';
  }

  const where = test.wsl ? ` in WSL${test.distro === '' ? '' : ` (${test.distro})`}` : '';

  if (test.passed) {
    return `Tests passed${where}.`;
  }

  return test.timedOut ? `Tests timed out${where}.` : `Tests failed${where} (exit code ${test.exitCode}).`;
}

/** Het bericht bij één tak van een backport naar meerdere takken: de uitkomst, of waarom het niet lukte, en de tests. */
export function describeRun(result: BackportResult, asked: boolean): string {

  if (result.error !== '') {
    return `${result.target}: no backport was made. ${result.error}`;
  }

  return [describeBackport(result), describeTests(result, asked)].filter((part) => part !== '').join(' ');
}

/** Wat er van een achtergebleven backport te zeggen is. */
export function describePending(item: PendingBackport): string {

  switch (item.state) {
    case BackportPendingState.BackportPendingConflict:
      return `Conflict in ${item.files.join(', ')}: the cherry-pick is waiting for you.`;
    case BackportPendingState.BackportPendingMissing:
      return 'The temporary worktree is gone; only the leftovers can be cleaned up.';
    default:
      return 'The cherry-pick is finished. Finish the backport to remove the temporary worktree and keep the branch.';
  }
}

/** Dezelfde map, ongeacht scheidingstekens en hoofdletters (Windows). */
function samePath(a: string, b: string): boolean {

  const key = (path: string): string => path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

  return key(a) === key(b);
}

/**
 * Backport naar een doeltak (roadmap 86): kies de tak, zie of hij de wijziging al heeft (85), en laat de app de
 * cherry-picks in een wegwerp-worktree doen. De doeltak en de werkmap blijven ongemoeid; de uitkomst is een nieuwe
 * branch, of een conflict dat de gebruiker in een nieuwe tab met de merge-editor oplost, of dat de wijziging er al is.
 * Backports die half af bleven (ook na een herstart van de app) staan bovenaan, met opruimen als keuze.
 */
@Component({
  selector: 'app-backport-dialog',
  template: `
    <div class="dialog" role="group">
      <h2 id="backport-title" class="dialog__title">Backport {{ options.commits.length === 1 ? 'this commit' : options.commits.length + ' commits' }}</h2>
      @if (items().length > 0) {
        <section class="backport__pending" aria-label="Unfinished backports">
          @if (result() === null) {
            <p class="dialog__hint">Unfinished backports. Nothing is removed unless you choose to.</p>
          }
          @for (item of items(); track item.worktree) {
            <div class="backport__item">
              <strong>{{ item.branch }}</strong>
              <span class="dialog__hint">{{ describePending(item) }}</span>
              <div class="backport__buttons">
                @if (item.state === states.BackportPendingConflict) {
                  <button type="button" class="button button--primary" [disabled]="busy()" (click)="resolve(item)">Resolve in a new tab</button>
                } @else if (item.state === states.BackportPendingReady) {
                  <button type="button" class="button button--primary" [disabled]="busy()" (click)="finish(item)">Finish backport</button>
                }
                <button type="button" class="button" [disabled]="busy()" (click)="abort(item)">{{ item.state === states.BackportPendingMissing ? 'Clean up' : 'Abort this backport' }}</button>
              </div>
            </div>
          }
        </section>
      }
      @if (result() === null) {
        <label class="dialog__hint" for="backport-target">Target branch</label>
        <select id="backport-target" class="field__input" cdkFocusInitial [value]="target()" (change)="choose(text($event))">
          <option value="">Choose a branch…</option>
          @for (item of targets(); track item.name) {
            <option [value]="item.name">{{ item.name }}{{ item.release ? ' (release)' : '' }}</option>
          }
        </select>
        <label class="dialog__hint" for="backport-name">Branch name</label>
        <input id="backport-name" class="field__input" autocomplete="off" spellcheck="false" [value]="name()" (input)="name.set(text($event))" />
        @if (otherTargets().length > 0) {
          <fieldset class="backport__more">
            <legend class="dialog__hint">Also backport to</legend>
            @for (item of otherTargets(); track item.name) {
              <label class="backport__option">
                <input type="checkbox" [checked]="extra().includes(item.name)" (change)="toggle(item.name)" />
                {{ item.name }}{{ item.release ? ' (release)' : '' }}
              </label>
            }
          </fieldset>
        }
        <label class="backport__option">
          <input type="checkbox" [checked]="runTests()" (change)="runTests.set(!runTests())" />
          Run the tests of this repository on each clean result
        </label>
        <p class="dialog__hint">
          The result is {{ allTargets().length > 1 ? 'a new branch per target, such as' : 'a new branch' }} {{ branchPreview() }}.
          Each commit is added with a reference to where it came from (cherry-pick -x), oldest first.
        </p>
        @if (skippedMerges() > 0) {
          <p class="dialog__hint backport__merges" role="status">
            {{ skippedMerges() === 1 ? '1 merge commit was' : skippedMerges() + ' merge commits were' }} left out of the selection: a merge cannot be cherry-picked.
          </p>
        }
        @if (tooMany()) {
          <p class="dialog__error" role="alert">That is more than {{ max }} commits. Select a smaller range.</p>
        }
        @if (check() !== null) {
          <ul class="backport__commits">
            @for (item of check()!.commits; track item.hash) {
              <li>
                <code>{{ item.hash.slice(0, 7) }}</code> {{ item.subject }}
                @if (item.alreadyThere) {
                  <strong class="backport__there">already in {{ check()!.target }} (same change)</strong>
                } @else if (item.refs.length > 0) {
                  <span class="dialog__hint">in {{ item.refs.join(', ') }}</span>
                }
                @if (item.sameChangeIn.length > 0) {
                  <span class="dialog__hint backport__same">same change in {{ item.sameChangeIn.join(', ') }}</span>
                }
              </li>
            }
          </ul>
        }
        @if (error() !== '') {
          <p class="dialog__error" role="alert">{{ error() }}</p>
        }
        <p class="dialog__hint">The target branch and your working tree are never changed: the work happens in a temporary worktree.</p>
        <div class="dialog__actions">
          <button type="button" class="button" (click)="ref.close()">Cancel</button>
          <button type="button" class="button button--primary" [disabled]="!canRun()" (click)="run()">{{ busy() ? 'Working…' : 'Backport' }}</button>
        </div>
      } @else {
        @for (line of messages(); track $index) {
          <p class="dialog__message" role="status">{{ line }}</p>
        }
        @if (error() !== '') {
          <p class="dialog__error" role="alert">{{ error() }}</p>
        }
        <div class="dialog__actions">
          <button type="button" class="button" (click)="ref.close()">{{ items().length > 0 ? 'Decide later' : 'Close' }}</button>
        </div>
      }
    </div>
  `,
  styles: `
    .backport__commits {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding-left: var(--space-4);
      overflow-wrap: anywhere;
    }

    .backport__there {
      color: var(--color-success);
    }

    .backport__more {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      border: 0;
      padding: 0;
    }

    .backport__option {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .backport__pending {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .backport__item {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      overflow-wrap: anywhere;
    }

    .backport__buttons {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BackportDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly router = inject(Router);

  /** De repository waar de backport bij hoort; vast, ook als een andere tab actief wordt. */
  private readonly root = this.repositories.repository()?.root;

  protected readonly options = inject<BackportOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  protected readonly max = MAX_BACKPORT_COMMITS;
  protected readonly describePending = describePending;
  protected readonly states = BackportPendingState;

  protected readonly targets = signal<BackportTarget[]>([]);
  protected readonly target = signal('');
  protected readonly name = signal(backportSlug(this.options.commits[0]?.subject ?? '', this.options.commits[0]?.hash ?? ''));
  protected readonly check = signal<BackportCheck | null>(null);
  protected readonly result = signal<BackportResult | null>(null);
  /** De uitkomst per tak bij een backport naar meerdere takken of met testronde; anders leeg en geldt `result`. */
  protected readonly results = signal<BackportResult[]>([]);
  /** De doeltakken naast `target` waar de backport ook naartoe gaat. */
  protected readonly extra = signal<string[]>([]);
  protected readonly runTests = signal(false);
  /** Of de testronde gevraagd was bij de backport die nu zijn uitkomst toont. */
  private readonly testsAsked = signal(false);
  protected readonly pending = signal<PendingBackport[]>([]);
  protected readonly error = signal('');
  protected readonly busy = signal(false);

  protected readonly skippedMerges = computed(() => this.options.skippedMerges ?? 0);
  protected readonly tooMany = computed(() => this.options.commits.length > MAX_BACKPORT_COMMITS);

  protected readonly otherTargets = computed(() => (this.target() === '' ? [] : this.targets().filter((item) => item.name !== this.target())));
  protected readonly allTargets = computed(() => (this.target() === '' ? [] : [this.target(), ...this.extra().filter((name) => name !== this.target())]));

  /** Vooraf alle achtergebleven backports; na een conflict alleen die van deze poging. */
  protected readonly items = computed(() => {
    const result = this.result();

    if (result === null) {
      return this.pending();
    }

    const worktrees = (this.results().length > 0 ? this.results() : [result]).map((item) => item.worktree);

    return this.pending().filter((item) => worktrees.some((worktree) => worktree !== '' && samePath(item.worktree, worktree)));
  });

  protected readonly messages = computed(() => {
    const result = this.result();

    if (result === null) {
      return [];
    }

    return this.results().length > 0 ? this.results().map((item) => describeRun(item, this.testsAsked())) : [describeBackport(result)];
  });

  protected readonly branchPreview = computed(() => {
    const target = this.target();
    const short = this.isRemote() ? target.slice(target.indexOf('/') + 1) : target;

    return `backport/${short === '' ? '<target>' : short}/${this.name()}`;
  });

  /** Kan hij beginnen: een doel, een naam, en minstens één commit die er nog niet staat. */
  protected readonly canRun = computed(() => {
    const check = this.check();

    return !this.busy() && !this.tooMany() && this.target() !== '' && this.name().trim() !== '' && check !== null && check.commits.some((item) => !item.alreadyThere);
  });

  constructor() {

    void this.loadTargets();
    void this.loadPending();
  }

  protected text(event: Event): string {

    return inputValue(event);
  }

  protected async choose(target: string): Promise<void> {

    this.target.set(target);
    this.check.set(null);
    this.error.set('');

    if (this.root === undefined || target === '' || this.tooMany()) {
      return;
    }

    try {
      const check = await this.backend.backportCheck(this.root, target, this.options.commits.map((commit) => commit.hash));

      if (this.target() === target) {
        this.check.set(check);
      }
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    }
  }

  protected toggle(name: string): void {

    this.extra.update((names) => (names.includes(name) ? names.filter((item) => item !== name) : [...names, name]));
  }

  protected async run(): Promise<void> {

    if (this.root === undefined || !this.canRun()) {
      return;
    }

    this.busy.set(true);
    this.error.set('');

    try {
      const commits = this.options.commits.map((commit) => commit.hash);

      if (this.allTargets().length > 1 || this.runTests()) {
        // Meerdere takken of een testronde: één aanroep, één uitkomst per tak.
        const results = await this.backend.backportRunMany(this.root, {
          targets: this.allTargets(),
          commits,
          name: this.name().trim(),
          test: this.runTests(),
        });

        this.testsAsked.set(this.runTests());
        this.results.set(results);
        this.result.set(results[0] ?? null);
      } else {
        this.result.set(await this.backend.backportRun(this.root, { target: this.target(), commits, name: this.name().trim() }));
      }

      await this.loadPending();
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    } finally {
      this.busy.set(false);
    }
  }

  /** Opent de wegwerp-worktree als tab: daar werkt de merge-editor, en daar zet Continue de cherry-pick voort. */
  protected async resolve(item: PendingBackport): Promise<void> {

    this.busy.set(true);
    this.error.set('');

    try {
      if (await this.repositories.open(item.worktree)) {
        this.ref.close();
        await this.router.navigateByUrl('/changes');
      } else {
        this.error.set('The worktree could not be opened as a tab.');
      }
    } finally {
      this.busy.set(false);
    }
  }

  /** Rondt een opgeloste backport af: de worktree gaat weg, de branch blijft. */
  protected async finish(item: PendingBackport): Promise<void> {

    await this.remove(item, (root) => this.backend.backportFinish(root, item.worktree));
  }

  /** Breekt de backport af: de cherry-pick, de worktree en de branch gaan weg. Een open tab van de worktree gaat eerst dicht. */
  protected async abort(item: PendingBackport): Promise<void> {

    await this.remove(item, (root) => this.backend.backportAbort(root, item.worktree));
  }

  private async remove(item: PendingBackport, action: (root: string) => Promise<void>): Promise<void> {

    if (this.root === undefined) {
      return;
    }

    this.busy.set(true);
    this.error.set('');

    try {
      const tab = this.repositories.tabs().find((candidate) => samePath(candidate.root, item.worktree));

      if (tab !== undefined) {
        await this.repositories.close(tab.root);
      }

      await action(this.root);

      if (tab !== undefined) {
        await this.repositories.forgetRecent(tab.root);
      }
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    } finally {
      await this.loadPending();
      this.busy.set(false);
    }
  }

  private isRemote(): boolean {

    return this.targets().some((item) => item.name === this.target() && item.remote);
  }

  private async loadTargets(): Promise<void> {

    if (this.root === undefined) {
      return;
    }

    try {
      this.targets.set(await this.backend.backportTargets(this.root));
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    }
  }

  private async loadPending(): Promise<void> {

    if (this.root === undefined) {
      return;
    }

    try {
      this.pending.set(await this.backend.backportPending(this.root));
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    }
  }
}

/**
 * Opent de backport-dialoog en wacht tot hij sluit.
 *
 * @param dialog de Dialog-service.
 * @param options de commits, de oudste eerst.
 */
export async function askBackport(dialog: Dialog, options: BackportOptions): Promise<void> {

  await openDialog<void, BackportOptions>(dialog, BackportDialog, { data: options, ariaLabelledBy: 'backport-title' });
}
