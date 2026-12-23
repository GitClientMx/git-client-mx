import { Clipboard } from '@angular/cdk/clipboard';
import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { sendGated } from '../../core/state/prompt-gate';
import { Backend, Handover } from '../../core/wails/backend';
import { describeCaught, errorText } from '../../core/wails/error-messages';
import { sentGate } from '../assistant/sent-dialog';
import { openDialog } from '../../shared/ui/open-dialog';
import { agentNameError, taskError, MAX_TASK } from './agent-rules';
import { InputText } from '../../shared/ui/field-events';
import { AssistantStore } from '../../core/state/assistant-store';
import { CopiedFlag } from '../../shared/ui/copied-flag';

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

/** De kop van de samenvatting van Claude in de notitie; Go (`assistant.HandoverSummaryTitle`) schrijft dezelfde kop. */
const SUMMARY_HEADING = '## Summary by Claude';

/**
 * Zet de samenvatting van Claude in de notitie, vóór het eerste deel; een eerdere samenvatting vervangt hij. De
 * notitie bestaat uit blokken gescheiden door een lege regel; de samenvatting is één blok.
 */
export function withSummary(note: string, summary: string): string {

  const blocks = note.split('\n\n').filter((block) => !block.startsWith(SUMMARY_HEADING));
  const first = blocks.findIndex((block) => block.startsWith('## '));

  if (first < 0) {
    // Een notitie zonder delen (of een die de gebruiker herschreef): de samenvatting komt erachter.
    return [...blocks, summary].filter((block) => block.trim() !== '').join('\n\n');
  }

  blocks.splice(first, 0, summary);

  return blocks.join('\n\n');
}

/**
 * Een overdracht tussen agents (ROADMAP 83): de app stelt uit wat ze al weet een notitie samen
 * (opdracht, commits, ongecommitte wijzigingen, laatste opdrachten, laatste fout uit de wachtrij) en
 * toont hem als tekst om aan te passen. Kopiëren om zelf in een terminal te plakken, of een nieuwe
 * agent starten met de notitie als eerste opdracht. Wat de app niet weet, staat er niet in.
 */
@Component({
  selector: 'app-handover-dialog',
  imports: [InputText],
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
          (appInput)="edit($event)"
        ></textarea>
      </label>
      <div class="handover__summary">
        <button type="button" class="button" [disabled]="loading() || summarizing() || note().trim() === ''" (click)="summarize()">
          {{ summarizing() ? 'Summarizing…' : 'Summarize with ' + ai.heavyLabel() }}
        </button>
        <span class="dialog__hint">
          {{ ai.heavyLabel() }} reads what the app recorded, not your edits, and adds what is done, what fails and what was tried. You see what is sent first.
        </span>
      </div>
      @if (summaryError(); as error) {
        <p class="dialog__hint dialog__error" role="alert">{{ error }}</p>
      }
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
          <input
            class="field__input"
            autocomplete="off"
            spellcheck="false"
            [value]="name()"
            [attr.aria-describedby]="nameProblem() === null ? null : 'handover-name-error'"
            (appInput)="name.set($event)"
          />
        </label>
        @if (nameProblem(); as problem) {
          <p id="handover-name-error" class="dialog__hint dialog__error">{{ problem }}</p>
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

      &__summary {
        display: flex;
        align-items: center;
        gap: var(--space-3);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HandoverDialog implements OnInit {

  protected readonly context = inject<HandoverContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<HandoverChoice | null>>(DialogRef);
  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);

  protected readonly maxTask = MAX_TASK;

  protected readonly note = signal('');
  protected readonly loading = signal(true);
  protected readonly loadError = signal<string | null>(null);
  protected readonly truncated = signal(false);
  protected readonly edited = signal(false);
  private readonly copiedFlag = new CopiedFlag();
  protected readonly copied = this.copiedFlag.key;
  private readonly summary = new ActionState();
  protected readonly summarizing = this.summary.busy;
  protected readonly summaryError = errorText(this.summary.error);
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
      this.loadError.set(describeCaught(error));
    } finally {
      this.loading.set(false);
    }
  }

  protected edit(value: string): void {

    this.edited.set(true);
    this.copiedFlag.clear();
    this.note.set(value);
  }

  /**
   * Laat Claude de notitie samenvatten en zet het antwoord erin. Vraagt de repository om bevestiging, dan toont `sentGate`
   * eerst wat er naar Claude gaat; sluiten daarvan is niets versturen.
   */
  protected async summarize(): Promise<void> {

    if (this.summarizing()) {
      return;
    }

    const { root, path } = this.context;

    const result = await this.summary.run(() => sendGated(this.backend, root, sentGate(this.dialog), {
      preview: () => this.backend.previewHandoverSummary(root, path),
      send: (id, excluded) => this.backend.sendHandoverSummary(root, id, excluded),
      direct: () => this.backend.summarizeHandover(root, path),
    }));

    if (result.ok && result.value !== null) {
      const { text } = result.value;

      this.note.update((note) => withSummary(note, text));
      this.edited.set(true);
      this.copiedFlag.clear();
    }
  }

  protected copy(): void {

    if (this.clipboard.copy(this.note().trim())) {

      this.copiedFlag.show(true);

    }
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
