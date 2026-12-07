import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, Injectable, computed, inject, input, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Shots, WorktreeInfo, WorktreeSetup } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { WorktreeActions } from './worktree-actions';
import { InputText } from '../../shared/ui/field-events';
import { Area, diffPixels, PixelDiff } from './pixel-diff';
import { PixelReader } from './pixel-reader';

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

/** Waarschuwing bij een worktree die commits van de hoofdwerkmap mist; leeg als die er niet zijn. */
function behindNote(shots: Shots): string {

  if (shots.behind === 0) {
    return '';
  }

  return `This branch is ${plural(shots.behind, 'commit')} behind ${shots.baseBranch || 'the main folder'}: differences can come from there too.`;
}

/** De uitslag van de pixelvergelijking in één zin. */
function diffNote(diff: PixelDiff): string {

  if (diff.changed === 0) {
    return 'No difference: before and after are identical.';
  }

  const share = (diff.changed / (diff.width * diff.height)) * 100;

  return `${plural(diff.areas.length, 'changed area')}, ${share < 0.1 ? 'less than 0.1' : share.toFixed(1)}% of the pixels.`;
}

/** Een kant van de dialoog, met de maten van de foto zodra die gelezen is. */
interface Side {
  name: string;
  shot: Shots['before'];
  size?: { width: number; height: number };
}

/** Wat de vergelijking opleverde; `areas` is leeg zolang er niets te markeren is. */
interface Comparison {
  note: string;
  sizes: string;
  areas: Area[];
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
      @if (behind) {
        <p class="shots__behind">{{ behind }}</p>
      }
      <div class="shots__diff">
        <p class="shots__note" role="status">{{ comparison().note }}</p>
        @if (comparison().areas.length > 0) {
          <label class="shots__mark">
            <input type="checkbox" [checked]="marked()" (change)="marked.set(!marked())" />
            Mark changes
          </label>
        }
      </div>
      @if (comparison().sizes) {
        <p class="shots__behind">{{ comparison().sizes }}</p>
      }
      <div class="shots__pair" [class.shots__pair--full]="full() !== null">
        @for (side of visible(); track side.name) {
          <figure class="shots__side">
            <figcaption>{{ side.name }}</figcaption>
            @if (side.shot.image) {
              <button
                type="button"
                class="shots__zoom"
                [attr.aria-pressed]="full() === side.name"
                [title]="full() === null ? 'Show at full size' : 'Show both again'"
                (click)="toggle(side.name)"
              >
                <span class="shots__frame">
                  <img class="shots__image" [src]="side.shot.image" [alt]="side.name + ' screenshot'" />
                  @if (marked() && side.size; as size) {
                    @for (area of comparison().areas; track $index) {
                      <span
                        class="shots__area"
                        aria-hidden="true"
                        [style.left.%]="(area.x / size.width) * 100"
                        [style.top.%]="(area.y / size.height) * 100"
                        [style.width.%]="(area.width / size.width) * 100"
                        [style.height.%]="(area.height / size.height) * 100"
                      ></span>
                    }
                  }
                </span>
              </button>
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

      &__behind {
        margin: 0;
        color: var(--color-warning);
      }

      &__pair {
        display: grid;
        grid-template-columns: 1fr 1fr;
        gap: var(--space-3);
      }

      // Eén foto op ware grootte; wat niet past, schuift in het venster.
      &__pair--full {
        grid-template-columns: 1fr;
        overflow: auto;

        .shots__frame,
        .shots__image {
          max-width: none;
        }

        .shots__zoom {
          cursor: zoom-out;
        }
      }

      &__zoom {
        align-self: flex-start;
        max-width: 100%;
        padding: 0;
        border: 0;
        background: none;
        cursor: zoom-in;
      }

      &__side {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        min-width: 0;
        margin: 0;
      }

      &__diff {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-3);
      }

      &__note {
        margin: 0;
      }

      // De rand zit om het kader, zodat de percentages van de vlakken precies op de foto vallen.
      &__frame {
        position: relative;
        display: inline-block;
        max-width: 100%;
        overflow: hidden;
        border: 1px solid var(--color-border);
        vertical-align: top;
      }

      &__image {
        display: block;
        max-width: 100%;
      }

      &__area {
        position: absolute;
        border: 2px solid var(--color-danger);
        background: color-mix(in srgb, var(--color-danger) 20%, transparent);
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
  protected readonly behind = behindNote(this.shots);

  private readonly reader = inject(PixelReader);

  private readonly sides = signal<Side[]>([
    { name: 'Before', shot: this.shots.before },
    { name: 'After', shot: this.shots.after },
  ]);

  protected readonly comparison = signal<Comparison>({ note: 'Comparing…', sizes: '', areas: [] });
  protected readonly marked = signal(true);

  /** De kant die op ware grootte staat; `null` is voor en na naast elkaar. */
  protected readonly full = signal<string | null>(null);
  protected readonly visible = computed(() => this.sides().filter((side) => this.full() === null || side.name === this.full()));

  constructor() {

    void this.compare();
  }

  protected toggle(name: string): void {

    this.full.update((current) => (current === null ? name : null));
  }

  /** Alles blijft in het geheugen: bij elke keer openen wordt opnieuw vergeleken. */
  private async compare(): Promise<void> {

    const failed = this.sides().filter((side) => !side.shot.image);

    if (failed.length > 0) {
      const names = failed.map((side) => side.name.toLowerCase()).join(' and ');

      this.comparison.set({ note: `No comparison: the ${names} screenshot failed.`, sizes: '', areas: [] });

      return;
    }

    try {
      const [before, after] = await Promise.all([this.reader.read(this.shots.before.image), this.reader.read(this.shots.after.image)]);
      const diff = diffPixels(before, after);
      const same = before.width === after.width && before.height === after.height;
      const sizes = same
        ? ''
        : `The sizes differ (before ${before.width}×${before.height}, after ${after.width}×${after.height}). ` +
          'They are compared from the top left; what only one of them has counts as changed.';
      const measured = [before, after];

      this.sides.update((sides) => sides.map((side, index) => ({ ...side, size: measured[index] })));
      this.comparison.set({ note: diffNote(diff), sizes, areas: diff.areas });
    } catch {
      this.comparison.set({ note: 'The screenshots could not be compared.', sizes: '', areas: [] });
    }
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
        <button type="button" class="screens__thumbs" title="Show before and after" (click)="show()">
          @for (shot of [shots.before, shots.after]; track $index) {
            @if (shot.image) {
              <img class="screens__thumb" [src]="shot.image" [alt]="$index === 0 ? 'Before' : 'After'" />
            } @else {
              <span class="screens__thumb screens__thumb--failed">{{ $index === 0 ? 'Before' : 'After' }} failed</span>
            }
          }
        </button>
        @if (behind()) {
          <p class="screens__behind">{{ behind() }}</p>
        }
      }
      <label class="field">
        Page (web pages only)
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="/login" [value]="state().page" (appInput)="setPage($event)" />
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
