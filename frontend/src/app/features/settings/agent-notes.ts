import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { AgentNote, Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { InputText } from '../../shared/ui/field-events';
import { inputChecked } from '../../shared/format';
import { NoteSuggestions } from './note-suggestions';

/** De grenzen van de backend (services.MaxNoteTopic en MaxNoteText). */
export const MAX_NOTE_TOPIC = 80;
export const MAX_NOTE_TEXT = 4000;

/** De waarde van `editing` terwijl het formulier voor een nieuwe notitie openstaat. */
const NEW_NOTE = 'new';

/**
 * Bij Instellingen (MCP): het gedeelde notitieblok van agents voor de open repository. De gebruiker leest de notities,
 * voegt er zelf een toe (of leest het CLAUDE.md van de repository in), bewerkt ze en wist ze met één klik; een notitie is achtergrond voor een volgende agent, nooit een opdracht.
 */
@Component({
  selector: 'app-agent-notes',
  imports: [DatePipe, NgTemplateOutlet, InputText, NoteSuggestions],
  template: `
    <ng-template #noteForm let-note>
      <form class="notes__form" (submit)="save($event, note)">
        <input class="notes__topic" type="text" aria-label="Topic" placeholder="Topic" [maxLength]="maxTopic" [value]="topic()" (appInput)="topic.set($event)" />
        <textarea
          class="notes__text"
          rows="5"
          aria-label="Note"
          placeholder="What should the next agent know?"
          [maxLength]="maxText"
          [value]="text()"
          (appInput)="text.set($event)"
        ></textarea>
        <div class="notes__actions">
          <button type="submit" class="button button--small button--primary" [disabled]="busy() || topic().trim() === '' || text().trim() === ''">Save</button>
          <button type="button" class="button button--small" (click)="cancel()">Cancel</button>
        </div>
      </form>
    </ng-template>

    @if (root() === null) {
      <p class="notes__hint">Open a repository to see the notes agents wrote for it.</p>
    } @else {
      <label class="notes__share">
        <input type="checkbox" [checked]="shared()" [disabled]="busy()" (change)="setShared($event)" />
        Give new agents the topics of these notes in their first prompt
      </label>
      <p class="notes__hint">
        Only the topics go along, never the text; an agent reads a note itself with <span class="mono">recall</span>. Off by default. It applies to agents you start
        after this, and only when they start with a task.
      </p>

      <app-note-suggestions (approved)="reload()" />

      @if (notes().length === 0 && editing() !== newNote) {
        <p class="notes__hint">No notes yet. When you allow “Write notes” above, agents can leave notes here for each other. You can also add one yourself.</p>
      }

      @if (editing() === newNote) {
        <div class="notes__item">
          <ng-container [ngTemplateOutlet]="noteForm" [ngTemplateOutletContext]="{ $implicit: null }" />
        </div>
      } @else {
        <div class="notes__actions">
          <button type="button" class="button button--small" [disabled]="busy()" (click)="add()">Add note</button>
          <button
            type="button"
            class="button button--small"
            [disabled]="busy()"
            title="Copy the CLAUDE.md of this repository into a note, so agents can recall it"
            (click)="importClaudeMd()"
          >Import CLAUDE.md</button>
        </div>
      }

      <ul class="notes__list">
        @for (note of notes(); track note.id) {
          <li class="notes__item">
            @if (editing() === note.id) {
              <ng-container [ngTemplateOutlet]="noteForm" [ngTemplateOutletContext]="{ $implicit: note }" />
            } @else {
              <div class="notes__head">
                <strong class="notes__title">{{ note.topic }}</strong>
                <span class="notes__meta">{{ note.byUser ? 'you' : note.agent || 'you or an unknown agent' }}, {{ note.updated | date: 'yyyy-MM-dd HH:mm' }}</span>
              </div>
              <p class="notes__body">{{ note.text }}</p>
              <div class="notes__actions">
                <button type="button" class="button button--small" [disabled]="busy()" (click)="edit(note)">Edit</button>
                <button type="button" class="button button--small" [disabled]="busy()" (click)="remove(note)">Delete</button>
              </div>
            }
          </li>
        }
      </ul>
    }

    @if (errorMessage(); as message) {
      <p class="notes__error" role="alert">{{ message }}</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .notes__hint,
    .notes__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .notes__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .notes__item {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
    }

    .notes__head {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-2);
    }

    .notes__body {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .notes__form {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .notes__actions {
      display: flex;
      gap: var(--space-2);
    }

    .notes__share {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .notes__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentNotes {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly maxTopic = MAX_NOTE_TOPIC;
  protected readonly maxText = MAX_NOTE_TEXT;
  protected readonly newNote = NEW_NOTE;
  protected readonly shared = signal(false);

  protected readonly root = () => this.repositories.repository()?.root ?? null;
  protected readonly notes = signal<AgentNote[]>([]);
  protected readonly editing = signal<string | null>(null);
  protected readonly topic = signal('');
  protected readonly text = signal('');
  /** Een actie die mislukt, komt als toast; het formulier houdt dan zijn tekst, om het opnieuw te proberen. */
  private readonly state = ActionState.toasting(inject(ToastStore));
  /** Waarom lezen niet lukte; los van de fout van een actie, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.state.busy;
  protected readonly error = this.loadError.asReadonly();

  protected readonly errorMessage = () => {
    const error = this.error();

    return error === null ? null : describeError(error);
  };

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.editing.set(null);
        void this.load(root);
      });
    });
  }

  protected add(): void {

    this.editing.set(NEW_NOTE);
    this.topic.set('');
    this.text.set('');
  }

  protected async setShared(event: Event): Promise<void> {

    const root = this.root();
    const on = inputChecked(event);

    if (root === null) {
      return;
    }

    await this.run(async () => {
      await this.backend.setAgentNotesShared(root, on);
      this.shared.set(await this.backend.agentNotesShared(root));
    });
  }

  /** Leest het CLAUDE.md van de repository in als notitie; een tweede keer ververst het die notitie. */
  protected async importClaudeMd(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    await this.run(async () => {
      await this.backend.importClaudeMd(root);
      this.notes.set(await this.backend.agentNotes(root));
    });
  }

  protected edit(note: AgentNote): void {

    this.editing.set(note.id);
    this.topic.set(note.topic);
    this.text.set(note.text);
  }

  protected cancel(): void {

    this.editing.set(null);
  }

  /** Bewaart de notitie in het formulier: `note` is de notitie die bewerkt wordt, of null bij een nieuwe. */
  protected async save(event: Event, note: AgentNote | null): Promise<void> {

    event.preventDefault();

    const root = this.root();

    if (root === null) {
      return;
    }

    await this.run(async () => {
      if (note === null) {
        await this.backend.addAgentNote(root, this.topic().trim(), this.text().trim());
      } else {
        await this.backend.updateAgentNote(root, note.id, this.topic().trim(), this.text().trim());
      }

      this.editing.set(null);
      this.notes.set(await this.backend.agentNotes(root));
    });
  }

  protected async remove(note: AgentNote): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    await this.run(async () => {
      await this.backend.deleteAgentNote(root, note.id);
      this.notes.set(await this.backend.agentNotes(root));
    });
  }

  /** Na een goedgekeurd voorstel staat er een notitie bij. */
  protected reload(): void {

    void this.load(this.root());
  }

  private async load(root: string | null): Promise<void> {

    this.loadError.set(null);
    this.state.clear();

    if (root === null) {
      this.notes.set([]);
      this.shared.set(false);

      return;
    }

    try {
      this.shared.set(await this.backend.agentNotesShared(root));
      this.notes.set(await this.backend.agentNotes(root));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }

  private async run(action: () => Promise<void>): Promise<void> {

    this.loadError.set(null);

    await this.state.run(action);
  }
}
