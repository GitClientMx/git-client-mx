import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, Injectable, computed, inject, input, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Shots, WorktreeInfo, WorktreeSetup } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { WorktreeActions } from './worktree-actions';
import { InputText } from '../../shared/ui/field-events';
import { askRoutes } from './routes-dialog';
import { behindNote, ScreenshotsDialog, ShotsData } from './screenshots-dialog';

/** De foto's van een worktree: bezig, of het laatste resultaat. */
interface ShotState {
  busy: boolean;
  page: string;
  shots: Shots | null;
}

/** Of de instelling te weinig heeft voor schermafbeeldingen. */
function incomplete(setup: WorktreeSetup): boolean {

  return setup.run === '' || (setup.window !== true && setup.url === '');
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

/** Schermbewijs voor en na (ROADMAP 99): de app start voor en na, en fotografeert beide. */
@Component({
  selector: 'app-screenshots',
  imports: [Icon, InputText],
  template: `
    <section class="screens" aria-label="Screenshots">
      <h3 class="screens__title">Screenshots</h3>
      @if (state().shots; as shots) {
        @for (route of shots.routes; track $index; let r = $index) {
          @if (shots.routes.length > 1) {
            <span class="mono">{{ route.page || 'Start page' }}</span>
          }
          <button type="button" class="screens__thumbs" title="Show before and after" (click)="show(r)">
            @for (shot of [route.before, route.after]; track $index) {
              @if (shot.image) {
                <img class="screens__thumb" [src]="shot.image" [alt]="$index === 0 ? 'Before' : 'After'" />
              } @else {
                <span class="screens__thumb screens__thumb--failed">{{ $index === 0 ? 'Before' : 'After' }} failed</span>
              }
            }
          </button>
        }
        @if (behind()) {
          <p class="screens__behind">{{ behind() }}</p>
        }
      }
      <label class="field">
        Page (web pages only; empty takes your routes)
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="/login" [value]="state().page" (appInput)="setPage($event)" />
      </label>
      <button type="button" class="button button--small" [disabled]="state().busy" title="Run your main folder and this worktree one after the other, and take a picture of each" (click)="take()">
        <app-icon name="terminal" [size]="12" />
        {{ label() }}
      </button>
      <button type="button" class="button button--small" title="Which pages to picture, and what to do on them first" (click)="editRoutes()">Routes and steps…</button>
    </section>
  `,
  styles: `
    .screens {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      padding: var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-card);

      &__behind {
        margin: 0;
        color: var(--color-warning);
      }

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
  protected readonly behind = computed(() => {

    const shots = this.state().shots;

    return shots === null ? '' : behindNote(shots);
  });
  protected readonly label = computed(() => {

    if (this.state().busy) {
      return 'Taking screenshots…';
    }

    return this.state().shots === null ? 'Take screenshots' : 'Take again';
  });

  protected setPage(value: string): void {

    this.states.patch(this.worktree().path, { page: value });
  }

  protected show(route: number): void {

    const shots = this.state().shots;
    const root = this.repositories.repository()?.root;

    if (shots !== null && root !== undefined) {
      const data: ShotsData = { shots, root, path: this.worktree().path, route };

      void openDialog<void, ShotsData>(this.dialog, ScreenshotsDialog, { data, role: 'dialog', ariaLabelledBy: 'shots-title', ariaDescribedBy: 'shots-message' });
    }
  }

  protected async editRoutes(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const [setup, file] = await Promise.all([this.backend.worktreeSetup(root), this.backend.worktreeSetupFile()]);
      const routes = await askRoutes(this.dialog, { routes: setup.routes ?? [], file });

      if (routes !== null) {
        await this.backend.setWorktreeSetup(root, { ...setup, routes });
      }
    } catch (error) {
      this.toasts.failure(toAppError(error));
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

      // Zonder startcommando (en bij een webpagina een adres) valt er niets te fotograferen: eerst de instelling.
      if (incomplete(setup)) {
        await this.actions.editSetup();
        setup = await this.backend.worktreeSetup(root);

        if (incomplete(setup)) {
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
