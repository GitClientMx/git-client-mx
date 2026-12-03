import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, Injectable, computed, inject, input, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Shots, WorktreeInfo } from '../../core/wails/backend';
import { inputValue } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { WorktreeActions } from './worktree-actions';

/** De foto's van een worktree: bezig, of het laatste resultaat. */
interface ShotState {
  busy: boolean;
  page: string;
  shots: Shots | null;
}

const EMPTY: ShotState = { busy: false, page: '', shots: null };

/**
 * Per worktree, buiten de component: het maken duurt even en wisselen van agent wist niets. Alleen
 * in het geheugen.
 */
@Injectable({ providedIn: 'root' })
export class ShotStates {

  private readonly states = signal<ReadonlyMap<string, ShotState>>(new Map());

  get(path: string): ShotState {

    return this.states().get(path) ?? EMPTY;
  }

  patch(path: string, change: Partial<ShotState>): void {

    this.states.update((current) => new Map(current).set(path, { ...(current.get(path) ?? EMPTY), ...change }));
  }
}

/** Voor en na groot naast elkaar. */
@Component({
  selector: 'app-screenshots-dialog',
  template: `
    <div class="dialog shots">
      <h2 id="shots-title" class="dialog__title">Before and after</h2>
      <p id="shots-message" class="dialog__message">
        Before is {{ shots.baseBranch || 'the main folder' }} as your main folder is now, uncommitted changes included.
      </p>
      <div class="shots__pair">
        @for (side of sides; track side.name) {
          <figure class="shots__side">
            <figcaption>{{ side.name }}</figcaption>
            @if (side.shot.image) {
              <img class="shots__image" [src]="side.shot.image" [alt]="side.name + ' screenshot'" />
            } @else {
              <p class="shots__problem selectable">{{ side.shot.problem }}</p>
              @if (side.shot.output) {
                <pre class="shots__output mono selectable">{{ side.shot.output }}</pre>
              }
            }
          </figure>
        }
      </div>
      <div class="dialog__actions">
        <button type="button" class="button button--primary" (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .shots {
      width: min(1400px, 95vw);
      max-width: none;
      max-height: 90vh;
      overflow: auto;

      &__pair {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: var(--space-3);
      }

      &__side {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        min-width: 0;
        margin: 0;
      }

      &__image {
        max-width: 100%;
        border: 1px solid var(--color-border);
      }

      &__problem {
        margin: 0;
        color: var(--color-danger);
      }

      &__output {
        max-height: 240px;
        margin: 0;
        overflow: auto;
        white-space: pre-wrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ScreenshotsDialog {

  protected readonly shots = inject<Shots>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly sides = [
    { name: 'Before', shot: this.shots.before },
    { name: 'After', shot: this.shots.after },
  ];
}

/** Schermbewijs voor en na (ROADMAP 99): de app start voor en na, en fotografeert beide. */
@Component({
  selector: 'app-screenshots',
  imports: [Icon],
  template: `
    <section class="screens" aria-label="Screenshots">
      <h3 class="screens__title">Screenshots</h3>
      @if (state().shots; as shots) {
        <button type="button" class="screens__thumbs" title="Show before and after" (click)="show()">
          @for (shot of [shots.before, shots.after]; track $index) {
            @if (shot.image) {
              <img class="screens__thumb" [src]="shot.image" [alt]="$index === 0 ? 'Before' : 'After'" />
            } @else {
              <span class="screens__thumb screens__thumb--failed">{{ $index === 0 ? 'Before' : 'After' }} failed</span>
            }
          }
        </button>
      }
      <label class="field">
        Page (optional)
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="/login" [value]="state().page" (input)="setPage($event)" />
      </label>
      <button type="button" class="button button--small" [disabled]="state().busy" title="Run your main folder and this worktree one after the other, and take a picture of each" (click)="take()">
        <app-icon name="terminal" [size]="12" />
        {{ label() }}
      </button>
    </section>
  `,
  styles: `
    .screens {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);

      &__title {
        margin: 0;
        font-size: inherit;
      }

      &__thumbs {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: var(--space-2);
        padding: 0;
        border: 0;
        background: none;
        color: inherit;
        cursor: pointer;
      }

      &__thumb {
        width: 100%;
        border: 1px solid var(--color-border);

        &--failed {
          padding: var(--space-2);
          color: var(--color-danger);
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Screenshots {

  private readonly states = inject(ShotStates);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly actions = inject(WorktreeActions);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly state = computed(() => this.states.get(this.worktree().path));
  protected readonly label = computed(() => {

    if (this.state().busy) {
      return 'Taking screenshots…';
    }

    return this.state().shots === null ? 'Take screenshots' : 'Take again';
  });

  protected setPage(event: Event): void {

    this.states.patch(this.worktree().path, { page: inputValue(event) });
  }

  protected show(): void {

    const shots = this.state().shots;

    if (shots !== null) {
      void openDialog<void, Shots>(this.dialog, ScreenshotsDialog, { data: shots, role: 'dialog', ariaLabelledBy: 'shots-title', ariaDescribedBy: 'shots-message' });
    }
  }

  protected async take(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const { path, name } = this.worktree();

    if (root === undefined) {
      return;
    }

    try {
      let setup = await this.backend.worktreeSetup(root);

      // Zonder startcommando en adres valt er niets te fotograferen: eerst de instelling.
      if (setup.run === '' || setup.url === '') {
        await this.actions.editSetup();
        setup = await this.backend.worktreeSetup(root);

        if (setup.run === '' || setup.url === '') {
          return;
        }
      }

      this.states.patch(path, { busy: true });

      const shots = await this.backend.worktreeScreenshots(root, path, this.state().page.trim());

      this.states.patch(path, { shots });
      this.toasts.success(`Screenshots of ${name} are ready.`);
    } catch (error) {
      this.toasts.failure(toAppError(error));
    } finally {
      this.states.patch(path, { busy: false });
    }
  }
}
