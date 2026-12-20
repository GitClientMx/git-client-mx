import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';

import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { previewedRun } from '../assistant/previewed-run';
import { isSpec } from '../dossiers/spec-text';
import { MAX_TASK } from './agent-rules';
import { AssistantStore } from '../../core/state/assistant-store';

/** Wat de knop verving en waardoor: terugzetten kan zolang de uitgewerkte tekst nog onveranderd in het veld staat. */
interface Replaced {
  before: string;
  after: string;
}

/**
 * "Work out with Claude": maakt van een ingesproken of vlug getypte opdracht een opdracht met doel, klaar als, grenzen en
 * open vragen. Claude krijgt alleen de tekst, geen code. De uitkomst komt in hetzelfde veld, met Undo ernaast; er start niets.
 */
@Component({
  selector: 'app-task-draft',
  template: `
    @if (busy()) {
      <span class="draft__busy" role="status">Working it out…</span>
      <button type="button" class="quiet" (click)="stop()">Stop</button>
    } @else {
      @if (canUndo()) {
        <button type="button" class="quiet" (click)="undo()">Undo</button>
      }
      <button type="button" class="quiet" [disabled]="!canWork()" [title]="title()" (click)="work()">Work out with {{ ai.heavyLabel() }}</button>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--font-size-sm);
    }

    .draft__busy {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TaskDraft {

  readonly task = input.required<string>();
  readonly root = input.required<string>();
  /** De nieuwe tekst voor het veld: de uitgewerkte opdracht, of bij Undo die van ervoor. */
  readonly drafted = output<string>();

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly sending = previewedRun();
  protected readonly busy = this.sending.running;
  private readonly replaced = signal<Replaced | null>(null);

  protected readonly canUndo = computed(() => this.replaced()?.after === this.task());
  /** Een spec heeft zijn eigen vorm (en zijn eigen knop); herschrijven zou die breken. */
  protected readonly canWork = computed(() => {
    const text = this.task().trim();

    return text !== '' && [...text].length <= MAX_TASK && !isSpec(text) && this.root() !== '';
  });
  protected readonly title = computed(() => (isSpec(this.task().trim())
    ? 'This is a spec already; change it with Spec first'
    : `${this.ai.heavyLabel()} turns your text into a task with a goal, when it is done and open questions. It gets only this text, no code.`));

  protected async work(): Promise<void> {

    const root = this.root();
    const text = this.task().trim();

    try {
      const draft = await this.sending.run({
        root,
        preview: () => this.backend.previewBrief(root, text),
        send: (id, excluded) => this.backend.sendBrief(root, id, excluded),
      });

      // Ondertussen van repository gewisseld: dan hoort het antwoord niet in dit veld.
      if (draft === null || this.root() !== root) {
        return;
      }

      // `before` is wat er nu staat, niet wat verstuurd is: wie tijdens het wachten doortypte, krijgt dat met Undo terug.
      this.replaced.set({ before: this.task(), after: draft.text });
      this.drafted.emit(draft.text);
    } catch (error) {
      this.toasts.failure(toAppError(error));
    }
  }

  protected stop(): void {

    this.sending.stop();
  }

  protected undo(): void {

    const replaced = this.replaced();

    if (replaced !== null) {
      this.replaced.set(null);
      this.drafted.emit(replaced.before);
    }
  }
}
