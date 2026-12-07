import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Operation, SpecDraft } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { showSent } from '../assistant/sent-dialog';
import { specCriteria, specProblem } from './spec-text';

/** Waar de dialoog mee begint: een beschrijving, of een spec die al in het vak staat. */
export interface SpecData {
  root: string;
  description: string;
  text: string;
}

/** Een opmerking bij een regel; `source` is de regel waar hij bij gemaakt werd. */
interface LineNote {
  source: string;
  comment: string;
}

/**
 * Spec eerst (ROADMAP 101): Claude schrijft uit een korte beschrijving een spec met acceptatiecriteria. Je past hem
 * zelf aan, of zet opmerkingen bij regels en laat Claude herzien. "Use this spec" zet hem in het vak voor de agent;
 * starten doe je daar zelf.
 */
@Component({
  selector: 'app-spec-dialog',
  imports: [InputText],
  template: `
    <div class="dialog dialog--wide spec">
      <h2 id="spec-title" class="dialog__title">Spec first</h2>

      @if (text() === '') {
        <label class="dialog__message" for="spec-description">Describe the feature in a few sentences. Claude writes a spec with acceptance criteria; it sees no code.</label>
        <textarea id="spec-description" class="field__input spec__text" rows="5" cdkFocusInitial [value]="description()" (appInput)="description.set($event)"></textarea>
      } @else {
        <span class="view-switch" role="radiogroup" aria-label="How to change the spec">
          <button type="button" role="radio" class="view-switch__option view-switch__option--text" [attr.aria-checked]="!commenting()" (click)="commenting.set(false)">Edit</button>
          <button type="button" role="radio" class="view-switch__option view-switch__option--text" [attr.aria-checked]="commenting()" (click)="commenting.set(true)">Comment</button>
        </span>

        @if (commenting()) {
          <ol class="spec__lines">
            @for (line of lines(); track $index) {
              <li class="spec__line">
                @if (line.trim() !== '') {
                  <button type="button" class="quiet spec__source" [attr.aria-label]="'Comment on line ' + ($index + 1)" (click)="addNote($index, line)">{{ line }}</button>
                }
                @if (noteAt($index, line); as note) {
                  <input
                    class="field__input"
                    placeholder="What should change here?"
                    [attr.aria-label]="'Comment for line ' + ($index + 1)"
                    [value]="note.comment"
                    (appInput)="setNote($index, line, $event)"
                  />
                }
              </li>
            }
          </ol>
        } @else {
          <textarea class="field__input spec__text mono" rows="16" spellcheck="false" aria-label="The spec" [value]="text()" (appInput)="text.set($event)"></textarea>
        }

        @if (problem(); as error) {
          <p class="dialog__hint dialog__error">{{ error }}</p>
        } @else {
          <p class="dialog__hint">{{ plural(criteriaCount(), 'acceptance criterion', 'acceptance criteria') }}. They become the steps you check when the agent is done.</p>
        }
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        @if (busy()) {
          <button type="button" class="button" (click)="stop()">Stop</button>
        }
        @if (text() === '') {
          <button type="button" class="button button--primary" [disabled]="busy() || description().trim() === ''" (click)="write()">
            {{ busy() ? 'Writing…' : 'Write spec' }}
          </button>
        } @else {
          <button type="button" class="button" [disabled]="busy() || comments().length === 0" (click)="write()">
            {{ busy() ? 'Revising…' : 'Revise with Claude' }}
          </button>
          <button type="button" class="button button--primary" [disabled]="busy() || problem() !== null" (click)="ref.close(text().trim())">Use this spec</button>
        }
      </div>
    </div>
  `,
  styleUrl: './spec-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SpecDialog {

  private readonly data = inject<SpecData>(DIALOG_DATA);
  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);
  protected readonly plural = plural;

  protected readonly description = signal(this.data.description);
  protected readonly text = signal(this.data.text);
  protected readonly commenting = signal(false);
  protected readonly busy = signal(false);
  private readonly notes = signal<ReadonlyMap<number, LineNote>>(new Map());

  protected readonly lines = computed(() => this.text().split('\n'));
  protected readonly problem = computed(() => specProblem(this.text()));
  protected readonly criteriaCount = computed(() => specCriteria(this.text()).length);
  /** De opmerkingen die nog bij hun regel horen; wie de regel aanpaste, heeft de opmerking verwerkt. */
  protected readonly comments = computed(() => {
    const lines = this.lines();

    return [...this.notes()]
      .filter(([index, note]) => lines[index] === note.source && note.comment.trim() !== '')
      .map(([index, note]) => ({ line: index + 1, comment: note.comment.trim() }));
  });

  private running: Operation<SpecDraft> | null = null;
  private closed = false;


  constructor() {

    inject(DestroyRef).onDestroy(() => {
      this.closed = true;
      this.stop();
    });
  }

  protected noteAt(index: number, line: string): LineNote | null {

    const note = this.notes().get(index);

    return note?.source === line ? note : null;
  }

  protected addNote(index: number, line: string): void {

    if (this.noteAt(index, line) === null) {
      this.setNote(index, line, '');
    }
  }

  protected setNote(index: number, source: string, comment: string): void {

    this.notes.update((current) => new Map(current).set(index, { source, comment }));
  }

  protected stop(): void {

    this.running?.cancel();
    this.running = null;
  }

  /** Schrijft of herziet: eerst de preview van wat verstuurd wordt, als de repository daarom vraagt. */
  protected async write(): Promise<void> {

    const { root } = this.data;

    this.busy.set(true);

    try {
      const preview = await this.backend.previewSpec(root, { description: this.description(), text: this.text(), comments: this.comments() });
      let excluded: string[] = [];

      if (preview.confirm) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return;
        }

        excluded = choice.excluded;
      }

      if (this.closed) {
        return;
      }

      const running = this.backend.sendSpec(root, preview.prompt.id, excluded);

      this.running = running;

      const draft = await running.result;

      // Na Stop telt een laat antwoord niet meer.
      if (this.running === running) {
        this.text.set(draft.text);
        this.notes.set(new Map());
        this.commenting.set(false);
      }
    } catch (error) {
      const failure = toAppError(error);

      if (failure.code !== 'cancelled') {
        this.toasts.failure(failure);
      }
    } finally {
      this.running = null;
      this.busy.set(false);
    }
  }
}

/**
 * Opent de spec-dialoog. Escape en klikken ernaast sluiten hem niet: dan was de spec weg.
 *
 * @returns de spec, of `null` bij annuleren.
 */
export async function askSpec(dialog: Dialog, data: SpecData): Promise<string | null> {

  return (await openDialog<string | null, SpecData>(dialog, SpecDialog, { data, ariaLabelledBy: 'spec-title', disableClose: true })) ?? null;
}
