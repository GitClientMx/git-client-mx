import { ChangeDetectionStrategy, Component, computed, inject, linkedSignal } from '@angular/core';

import { EditorPreference } from '../../core/state/editor-preference';
import { InputText } from '../../shared/ui/field-events';

/** Bij Instellingen: in welke editor "Open in editor" een bestand opent. */
@Component({
  selector: 'app-editor-settings',
  imports: [InputText],
  template: `
    <div class="editor__row">
      <label class="editor__field">
        Editor command
        <input type="text" spellcheck="false" placeholder="code" [value]="draft()" (appInput)="draft.set($event)" />
      </label>
      <button type="button" class="button button--small" [disabled]="!dirty()" (click)="save()">Save</button>
    </div>

    <p class="editor__hint">
      The command of the editor that Open in editor starts, for example <code>code</code> or
      <code>"C:\\Program Files\\Notepad++\\notepad++.exe"</code>; the file is added as the last argument. Leave it empty to use the
      program your system knows for the file type. There is no shell: <code>&amp;</code> and <code>|</code> are just text.
    </p>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .editor__row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
    }

    .editor__field {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-2);

      input {
        flex: 1;
        min-width: 12rem;
        font-family: var(--font-mono);
      }
    }

    .editor__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class EditorSettings {

  private readonly preference = inject(EditorPreference);

  protected readonly draft = linkedSignal(() => this.preference.command());
  protected readonly dirty = computed(() => this.draft().trim() !== this.preference.command());

  protected save(): void {

    this.preference.command.set(this.draft().trim());
  }
}
