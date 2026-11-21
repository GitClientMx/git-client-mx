import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, BackportCheck, BackportResult, BackportStatus, BackportTarget } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** De commits die naar een andere tak moeten, de oudste eerst. */
export interface BackportOptions {
  commits: { hash: string; subject: string }[];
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
      return `Conflict in ${result.files.join(', ')} (commit ${result.failedCommit.slice(0, 7)}). The attempt was cancelled and nothing was left behind. `
        + `To resolve it, check out ${result.target} and cherry-pick the commit there; the merge editor opens on the conflict.`;
    default:
      return `Nothing to do: ${result.target} already has this change.`;
  }
}

/**
 * Backport naar een doeltak (roadmap 86): kies de tak, zie of hij de wijziging al heeft (85), en laat de app de
 * cherry-picks in een wegwerp-worktree doen. De doeltak en de werkmap blijven ongemoeid; de uitkomst is een nieuwe
 * branch, of een melding over het conflict, of dat de wijziging er al is.
 */
@Component({
  selector: 'app-backport-dialog',
  template: `
    <div class="dialog" role="group">
      <h2 id="backport-title" class="dialog__title">Backport {{ options.commits.length === 1 ? 'this commit' : options.commits.length + ' commits' }}</h2>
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
        <p class="dialog__hint">The result is a new branch {{ branchPreview() }}. Each commit is added with a reference to where it came from (cherry-pick -x).</p>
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
        <p class="dialog__message" role="status">{{ message() }}</p>
        <div class="dialog__actions">
          <button type="button" class="button button--primary" (click)="ref.close()">Close</button>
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
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BackportDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly options = inject<BackportOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly targets = signal<BackportTarget[]>([]);
  protected readonly target = signal('');
  protected readonly name = signal(backportSlug(this.options.commits[0]?.subject ?? '', this.options.commits[0]?.hash ?? ''));
  protected readonly check = signal<BackportCheck | null>(null);
  protected readonly result = signal<BackportResult | null>(null);
  protected readonly error = signal('');
  protected readonly busy = signal(false);

  protected readonly message = computed(() => {
    const result = this.result();

    return result === null ? '' : describeBackport(result);
  });

  protected readonly branchPreview = computed(() => {
    const target = this.target();
    const short = this.isRemote() ? target.slice(target.indexOf('/') + 1) : target;

    return `backport/${short === '' ? '<target>' : short}/${this.name()}`;
  });

  /** Kan hij beginnen: een doel, een naam, en minstens één commit die er nog niet staat. */
  protected readonly canRun = computed(() => {
    const check = this.check();

    return !this.busy() && this.target() !== '' && this.name().trim() !== '' && check !== null && check.commits.some((item) => !item.alreadyThere);
  });

  constructor() {

    void this.loadTargets();
  }

  protected text(event: Event): string {

    return inputValue(event);
  }

  protected async choose(target: string): Promise<void> {

    this.target.set(target);
    this.check.set(null);
    this.error.set('');

    const root = this.repositories.repository()?.root;

    if (root === undefined || target === '') {
      return;
    }

    try {
      const check = await this.backend.backportCheck(root, target, this.options.commits.map((commit) => commit.hash));

      if (this.target() === target) {
        this.check.set(check);
      }
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    }
  }

  protected async run(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || !this.canRun()) {
      return;
    }

    this.busy.set(true);
    this.error.set('');

    try {
      this.result.set(await this.backend.backportRun(root, {
        target: this.target(),
        commits: this.options.commits.map((commit) => commit.hash),
        name: this.name().trim(),
      }));
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    } finally {
      this.busy.set(false);
    }
  }

  private isRemote(): boolean {

    return this.targets().some((item) => item.name === this.target() && item.remote);
  }

  private async loadTargets(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      this.targets.set(await this.backend.backportTargets(root));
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
