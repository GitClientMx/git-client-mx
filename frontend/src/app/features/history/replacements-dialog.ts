import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, ReplacementInfo } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** De vervangingen (git replace): zien, er een maken en ze weghalen. */
@Component({
  selector: 'app-replacements-dialog',
  imports: [InputText, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide">
      <h2 id="replacements-title" class="dialog__title">Replaced commits</h2>
      <p class="dialog__hint">Git shows the replacement wherever the original is used, in this repository only. History is not rewritten and a push does not send it.</p>
      @if (list(); as items) {
        <ul class="replaced" aria-label="Replaced commits">
          @for (item of items; track item.original.hash) {
            <li class="replaced__row">
              <span>
                <code>{{ item.original.hash | shortHash }}</code> {{ item.original.subject }}
                → <code>{{ item.replacement.hash | shortHash }}</code> {{ item.replacement.subject }}
              </span>
              <button type="button" class="button button--small" [disabled]="busy()" (click)="remove(item.original.hash)">Remove</button>
            </li>
          } @empty {
            <li class="dialog__hint">Nothing is replaced.</li>
          }
        </ul>
      }
      <form class="replaced__add" (submit)="add($event)">
        <label class="dialog__hint" for="replace-original">Commit to replace (hash, branch or tag)</label>
        <input id="replace-original" class="field__input mono" autocomplete="off" spellcheck="false" cdkFocusInitial [value]="original()" (appInput)="original.set($event)" />
        <label class="dialog__hint" for="replace-with">Show this commit instead</label>
        <input id="replace-with" class="field__input mono" autocomplete="off" spellcheck="false" [value]="replacement()" (appInput)="replacement.set($event)" />
        <button type="submit" class="button button--primary" [disabled]="busy() || !complete()">Replace</button>
      </form>
      @if (error(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .replaced {
      margin: 0;
      padding: 0;
      list-style: none;
      max-height: 240px;
      overflow: auto;

      &__row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--space-2);
        padding: 2px 0;
      }

      &__add {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);

        .button {
          align-self: flex-start;
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReplacementsDialog {

  private readonly backend = inject(Backend);
  private readonly history = inject(HistoryStore);
  private readonly action = new ActionState();
  private readonly root = inject(RepositoryStore).repository()?.root ?? '';

  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  /** `null` zolang de lijst niet opgehaald is. */
  protected readonly list = signal<ReplacementInfo[] | null>(null);
  protected readonly original = signal('');
  protected readonly replacement = signal('');
  protected readonly complete = computed(() => this.original().trim() !== '' && this.replacement().trim() !== '');
  protected readonly busy = this.action.busy;
  protected readonly error = signal<string | null>(null);

  constructor() {

    void this.run(() => Promise.resolve());
  }

  protected add(event: Event): void {

    event.preventDefault();

    if (this.complete()) {
      void this.run(async () => {
        await this.backend.replaceCommit(this.root, this.original().trim(), this.replacement().trim());
        this.original.set('');
        this.replacement.set('');
        await this.history.reload();
      });
    }
  }

  protected remove(original: string): void {

    void this.run(async () => {
      await this.backend.removeReplacement(this.root, original);
      await this.history.reload();
    });
  }

  /** Voert `task` uit en haalt daarna de lijst opnieuw op, ook als het mislukte. */
  private async run(task: () => Promise<void>): Promise<void> {

    this.error.set(null);

    const result = await this.action.run(task);

    if (!result.ok) {
      const failure = this.action.error();

      this.error.set(failure === null ? null : describeErrorDetailed(failure));
    }

    try {
      this.list.set(await this.backend.replacements(this.root));
    } catch {
      // De fout van de actie zelf staat er al.
    }
  }
}

/** Opent de lijst van vervangingen. */
export function openReplacements(dialog: Dialog): void {

  void openDialog<void, null>(dialog, ReplacementsDialog, { data: null, role: 'dialog', ariaLabelledBy: 'replacements-title' });
}
