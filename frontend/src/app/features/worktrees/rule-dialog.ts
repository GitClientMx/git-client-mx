import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { LessonStore } from '../../core/state/lesson-store';
import { describeCaught } from '../../core/wails/error-messages';
import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { sentGate } from '../assistant/sent-dialog';
import { AssistantStore } from '../../core/state/assistant-store';

/** Zo lang mag een regel zijn (MaxAdoptedRule in internal/services/lessons_rules.go). */
const MAX_RULE = 300;

/** De keuze uit de dialoog. */
export interface RuleChoice {
  rule: string;
  commit: boolean;
}

/**
 * Een regel voor CLAUDE.md maken, uit een notitie of met de hand. De notitie staat erboven; een korte notitie van één regel
 * staat ook al in het veld. Phrase with Claude vervangt het veld door een voorstel van Claude.
 */
@Component({
  selector: 'app-rule-dialog',
  imports: [CtrlEnter, InputText],
  template: `
    <form class="dialog dialog--wide rule-dialog" (submit)="submit($event, true)">
      <h2 id="rule-title" class="dialog__title">{{ note ? 'Make a rule for CLAUDE.md' : 'Add a rule to CLAUDE.md' }}</h2>
      @if (note) {
        <p class="rule-dialog__note selectable">{{ note }}</p>
      }
      <label class="dialog__hint" for="rule-text">The rule, as agents will read it</label>
      <textarea
        id="rule-text"
        class="field__input"
        rows="3"
        cdkFocusInitial
        placeholder="One sentence, such as: Run the tests before you report done."
        [maxLength]="maxRule"
        [value]="rule()"
        (appInput)="rule.set($event)"
        (appCtrlEnter)="submit($event, true)"
      ></textarea>
      <div class="rule-dialog__phrase">
        <button type="button" class="button button--small" [disabled]="!canPhrase()" [attr.aria-busy]="phrasing()" (click)="phrase()">
          {{ phrasing() ? 'Asking ' + ai.heavyLabel() + '…' : 'Phrase with ' + ai.heavyLabel() }}
        </button>
        @if (message(); as text) {
          <p class="dialog__hint" role="alert">{{ text }}</p>
        }
      </div>
      <p class="dialog__hint">It goes under "Rules from rejected agent work", with a restore point first. Add and commit commits only CLAUDE.md.</p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button" [disabled]="!canSubmit()" (click)="submit($event, false)">Add to CLAUDE.md</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">Add and commit</button>
      </div>
    </form>
  `,
  styles: `
    .rule-dialog__note {
      max-height: 120px;
      margin: 0;
      overflow: auto;
      white-space: pre-wrap;
      color: var(--color-text-muted);
    }

    .rule-dialog__phrase {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-1);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RuleDialog {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly lessons = inject(LessonStore);
  private readonly dialog = inject(Dialog);

  protected readonly note = inject<string>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<RuleChoice | null>>(DialogRef);
  protected readonly maxRule = MAX_RULE;
  protected readonly rule = signal(this.note.includes('\n') || this.note.length > MAX_RULE ? '' : this.note);
  protected readonly phrasing = signal(false);
  protected readonly message = signal('');
  protected readonly canSubmit = computed(() => this.rule().trim() !== '');
  /** Zonder notitie heeft Claude alleen de eigen woorden in het veld. */
  protected readonly canPhrase = computed(() => !this.phrasing() && (this.note !== '' || this.canSubmit()));

  protected async phrase(): Promise<void> {

    this.phrasing.set(true);
    this.message.set('');

    try {
      // Wat in het veld staat gaat voor: zo kan de gebruiker zijn eigen woorden aanscherpen.
      const rule = await this.lessons.phrase(this.rule().trim() || this.note, sentGate(this.dialog));

      if (rule === '') {
        this.message.set(`${this.ai.heavyLabel()} sees no general rule in this, or CLAUDE.md already says it.`);
      } else if (rule !== null) {
        this.rule.set(rule);
      }
    } catch (error) {
      this.message.set(describeCaught(error));
    } finally {
      this.phrasing.set(false);
    }
  }

  protected submit(event: Event, commit: boolean): void {

    event.preventDefault();

    if (this.canSubmit()) {
      this.ref.close({ rule: this.rule().trim(), commit });
    }
  }
}

/**
 * Vraagt de regel voor `note` (leeg: een eigen regel) en zet hem in CLAUDE.md. `event` is het id van de notitie, waarmee
 * ze van het bord gaat. Alleen annuleren doet niets.
 */
export async function makeRule(dialog: Dialog, lessons: LessonStore, note: string, event = ''): Promise<void> {

  const choice = await openDialog<RuleChoice | null, string>(dialog, RuleDialog, { data: note, ariaLabelledBy: 'rule-title' });

  if (choice) {
    await lessons.add(choice.rule, note, choice.commit, event);
  }
}
