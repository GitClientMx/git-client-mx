import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { QueueFinding, QueueSmell, QueueSmellVerdict } from '../../core/wails/backend';
import { smellLabel, smellLocation, verdictText } from './merge-queue-text';

/**
 * Een smell uit de wachtrij (ROADMAP 21): wat het is, waar en het patroon, met eronder wat de AI-review ervan vond (55).
 * `line` houdt hem op één regel, met de regel zelf ingekort (de tooltip heeft hem), zoals op de smalle kaart; `wrap`
 * laat hem doorlopen, zoals in het merge-dossier.
 */
@Component({
  selector: 'app-queue-smell',
  template: `
    <p class="smell" [class.smell--wrap]="layout() === 'wrap'">
      <span class="smell__kind">{{ label() }}</span>
      <span class="mono selectable">{{ location() }}</span>
      @if (smell().pattern) {
        <code class="smell__pattern">{{ smell().pattern }}</code>
      }
      @if (layout() === 'line' && smell().text) {
        <span class="smell__text mono selectable" [title]="smell().text">{{ smell().text }}</span>
      }
    </p>
    @if (verdict(); as current) {
      <p class="verdict" [class.verdict--warranted]="current.warranted">{{ verdictLine() }}</p>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .smell {
      display: flex;
      gap: var(--space-2);
      align-items: baseline;
      min-width: 0;
      margin: 0;
      padding: 3px 0;
      font-size: var(--font-size-sm);
      white-space: nowrap;

      &--wrap {
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1) var(--space-2);
        padding: 0;
        white-space: normal;
        overflow-wrap: anywhere;
      }
    }

    .smell__kind {
      color: var(--color-warning);
    }

    .smell__pattern {
      padding: 0 var(--space-1);
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
    }

    .smell__text {
      min-width: 0;
      overflow: hidden;
      color: var(--color-text-muted);
      text-overflow: ellipsis;
    }

    // Ingesprongen onder het teken; terecht valt op, onschuldig is gedempt.
    .verdict {
      margin: 0 0 var(--space-1) var(--space-3);
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);

      &--warranted {
        color: var(--color-warning);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class QueueSmellLine {

  readonly smell = input.required<QueueSmell>();
  /** Wat de AI-review van deze smell vond; `undefined` als die er (nog) niets over zei. */
  readonly verdict = input<QueueSmellVerdict | undefined>(undefined);
  readonly layout = input<'line' | 'wrap'>('line');

  protected readonly label = computed(() => smellLabel(this.smell()));
  protected readonly location = computed(() => smellLocation(this.smell()));
  protected readonly verdictLine = computed(() => {
    const verdict = this.verdict();

    return verdict === undefined ? '' : verdictText(verdict);
  });
}

/** Een bevinding van de AI-review in de wachtrij: waar (als dat bekend is) en wat; een fout of waarschuwing in kleur. */
@Component({
  selector: 'app-queue-finding',
  template: `
    <p class="finding" [class]="'finding finding--' + finding().severity">
      @if (finding().file) {
        <span class="mono">{{ finding().file }}{{ finding().line > 0 ? ':' + finding().line : '' }}</span>
      }
      {{ finding().message }}
    </p>
  `,
  styles: `
    :host {
      display: contents;
    }

    .finding {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-1) var(--space-2);
      align-items: baseline;
      margin: 0;
      padding: 3px 0;
      font-size: var(--font-size-sm);
      overflow-wrap: anywhere;

      &--error {
        color: var(--color-danger);
      }

      &--warning {
        color: var(--color-warning);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class QueueFindingLine {

  readonly finding = input.required<QueueFinding>();
}
