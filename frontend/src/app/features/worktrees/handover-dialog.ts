import { Clipboard } from '@angular/cdk/clipboard';
import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, Handover } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { agentNameError, taskError, MAX_TASK } from './new-agent-dialog';

/** Wat de dialoog nodig heeft: de agent die overdraagt. */
export interface HandoverContext {
  root: string;
  /** De worktree van de agent die overdraagt. */
  path: string;
  name: string;
  /** Of daar nu een agent draait: dan kan de nieuwe niet in dezelfde worktree starten. */
  locked: boolean;
}

/** Waar de nieuwe agent start: in een nieuwe worktree op de branch van de oude, of in dezelfde worktree. */
export type HandoverTarget = 'new' | 'same';

/** De keuze om een nieuwe agent te starten. */
export interface HandoverChoice {
  /** De notitie zoals de gebruiker hem liet staan: de eerste opdracht van de nieuwe agent. */
  note: string;
  target: HandoverTarget;
  /** De naam van de nieuwe worktree; leeg bij `same`. */
  name: string;
}

/**
 * Een overdracht tussen agents (ROADMAP 83): de app stelt uit wat ze al weet een notitie samen
 * (opdracht, commits, ongecommitte wijzigingen, laatste opdrachten, laatste fout uit de wachtrij) en
 * toont hem als tekst om aan te passen. Kopiëren om zelf in een terminal te plakken, of een nieuwe
 * agent starten met de notitie als eerste opdracht. Wat de app niet weet, staat er niet in.
 */
@Component({
  selector: 'app-handover-dialog',
  template: `
    <form class="dialog dialog--wide handover" (submit)="start($event)">
      <h2 id="handover-title" class="dialog__title">Hand over {{ context.name }}</h2>
      <p id="handover-message" class="dialog__message">
        This note is put together from what the app recorded: nothing is guessed, and what is missing is left out. Secrets are removed. Change it
        before you use it.
      </p>

      @if (loadError(); as error) {
        <p class="dialog__hint dialog__error" role="alert">{{ error }}</p>
      } @else if (loading()) {
        <p class="dialog__hint" role="status">Reading what the app knows…</p>
      } @else if (note() === '' && !edited()) {
        <p class="dialog__hint">The app has nothing recorded for this agent yet: no task, commits, changes or prompts.</p>
      }

      <label class="field">
        Handover note
        <textarea
          class="field__input handover__note"
          rows="14"
          spellcheck="false"
          [value]="note()"
          [disabled]="loading()"
          (input)="edit($event)"
        ></textarea>
      </label>
      @if (truncated()) {
        <p class="dialog__hint">Parts were cut or left out to keep the note within {{ maxTask }} characters.</p>
      }
      @if (noteProblem(); as problem) {
        <p class="dialog__hint dialog__error" role="alert">{{ problem }}</p>
      }

      <fieldset class="choice">
        <legend class="dialog__hint">Start a new agent</legend>
        <label class="choice__option">
          <input type="radio" name="handover-target" [checked]="target() === 'new'" (change)="target.set('new')" />
          In a new worktree, on the branch of {{ context.name }}
        </label>
        <label class="choice__option">
          <input type="radio" name="handover-target" [checked]="target() === 'same'" [disabled]="context.locked" (change)="target.set('same')" />
          In this worktree{{ context.locked ? ' (an agent is still running here)' : '' }}
        </label>
      </fieldset>

      @if (target() === 'new') {
        <label class="field">
          Name of the new worktree
          <input class="field__input" autocomplete="off" spellcheck="false" [value]="name()" (input)="name.set(value($event))" />
        </label>
        @if (nameProblem(); as problem) {
          <p class="dialog__hint dialog__error">{{ problem }}</p>
        }
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button" [disabled]="note().trim() === ''" (click)="copy()">{{ copied() ? 'Copied' : 'Copy' }}</button>
        <button type="submit" class="button button--primary" [disabled]="!canStart()">Start new agent</button>
      </div>
    </form>
  `,
  styles: `
    .handover {
      &__note {
        min-height: 14lh;
        resize: vertical;
        font-family: var(--font-mono);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HandoverDialog implements OnInit {

  protected readonly context = inject<HandoverContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<HandoverChoice | null>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);

  protected readonly maxTask = MAX_TASK;
  protected readonly value = inputValue;

  protected readonly note = signal('');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<string | null>(null);
  protected readonly truncated = signal(false);
  protected readonly edited = signal(false);
  protected readonly copied = signal(false);
  protected readonly target = signal<HandoverTarget>(this.context.locked ? 'new' : 'same');
  protected readonly name = signal(`${this.context.name}-next`.slice(0, 60));

  protected readonly noteProblem = computed(() => {

    const text = this.note().trim();

    return text === '' ? null : taskError(text);
  });
  protected readonly nameProblem = computed(() => (this.name().trim() === '' ? 'Give the new worktree a name.' : agentNameError(this.name().trim(), 1)));
  protected readonly canStart = computed(
    () => !this.loading() && this.note().trim() !== '' && this.noteProblem() === null && (this.target() === 'same' || this.nameProblem() === null),
  );

  ngOnInit(): void {

    void this.load();
  }

  private async load(): Promise<void> {

    try {
      const handover: Handover = await this.backend.handoverNote(this.context.root, this.context.path);

      this.note.set(handover.note);
      this.truncated.set(handover.truncated);
    } catch (error) {
      this.loadError.set(describeError(toAppError(error)));
    } finally {
      this.loading.set(false);
    }
  }

  protected edit(event: Event): void {

    this.edited.set(true);
    this.copied.set(false);
    this.note.set(inputValue(event));
  }

  protected copy(): void {

    this.copied.set(this.clipboard.copy(this.note().trim()));
  }

  protected start(event: Event): void {

    event.preventDefault();

    if (this.canStart()) {
      this.ref.close({ note: this.note().trim(), target: this.target(), name: this.target() === 'new' ? this.name().trim() : '' });
    }
  }
}

/**
 * Toont de overdrachtsnotitie van een agent.
 *
 * @returns de keuze om een nieuwe agent te starten, of `null` bij sluiten of na alleen kopiëren.
 */
export async function askHandover(dialog: Dialog, context: HandoverContext): Promise<HandoverChoice | null> {

  return (await openDialog<HandoverChoice | null, HandoverContext>(dialog, HandoverDialog, {
    data: context,
    role: 'dialog',
    ariaLabelledBy: 'handover-title',
    ariaDescribedBy: 'handover-message',
  })) ?? null;
}
