import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { CUSTOM_DIFF_TOOL, DIFF_TOOL_PRESETS, DiffToolPreference } from '../../core/state/diff-tool-preference';
import { ChangedText, InputText } from '../../shared/ui/field-events';

/** Bij Instellingen: in welke tool "Open in diff tool" en "Open in merge tool" een bestand openen. */
@Component({
  selector: 'app-diff-tool-settings',
  imports: [InputText, ChangedText],
  template: `
    <label class="tool__field">
      Tool
      <select [value]="preference.tool()" (appChange)="preference.tool.set($event)">
        <option value="">None</option>
        @for (preset of presets; track preset.id) {
          <option [value]="preset.id">{{ preset.name }}</option>
        }
        <option [value]="custom">Other program…</option>
      </select>
    </label>

    @if (isCustom()) {
      <label class="tool__field">
        Diff command
        <input
          type="text"
          spellcheck="false"
          placeholder="meld {local} {remote}"
          [value]="preference.customDiff()"
          (appInput)="preference.customDiff.set($event)"
        />
      </label>
      <label class="tool__field">
        Merge command
        <input
          type="text"
          spellcheck="false"
          placeholder="meld {local} {base} {remote} --output {merged}"
          [value]="preference.customMerge()"
          (appInput)="preference.customMerge.set($event)"
        />
      </label>
    } @else if (preference.diffCommand()) {
      <p class="tool__command mono selectable">{{ preference.diffCommand() }}</p>
      <p class="tool__command mono selectable">{{ preference.mergeCommand() }}</p>
    }

    <p class="tool__hint">
      The tool starts from here, never from the diff.tool or merge.tool of a repository. It needs to be on the PATH, or give its full path in
      quotes. <code>{{ '{local}' }}</code> is the old side and <code>{{ '{remote}' }}</code> the new side; for a merge there are also
      <code>{{ '{base}' }}</code> and <code>{{ '{merged}' }}</code>, the file for the result. There is no shell: <code>&amp;</code> and
      <code>|</code> are just text.
    </p>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .tool__field {
      display: flex;
      align-items: center;
      gap: var(--space-2);

      input {
        flex: 1;
        min-width: 12rem;
        font-family: var(--font-mono);
      }
    }

    .tool__command {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .tool__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DiffToolSettings {

  protected readonly preference = inject(DiffToolPreference);
  protected readonly presets = DIFF_TOOL_PRESETS;
  protected readonly custom = CUSTOM_DIFF_TOOL;
  protected readonly isCustom = computed(() => this.preference.tool() === CUSTOM_DIFF_TOOL);
}
