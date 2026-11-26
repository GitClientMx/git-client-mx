import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { AgentTag, tagText } from './agent-lanes';

/**
 * Het label bij de kop van een agent-branch in de graph: de naam van de agent en zijn stand, met zijn
 * vaste kleur als stip en rand. De stand staat als tekst, dus de kleur is alleen steun. Een klik opent
 * het dossier (de lijst vangt de klik op via `data-agent-path`).
 */
@Component({
  selector: 'app-agent-label',
  template: `<span class="agent__dot" aria-hidden="true"></span>{{ text() }}`,
  styles: `
    :host {
      display: inline-block;
      flex: none;
      max-width: 260px;
      overflow: hidden;
      padding: 0 var(--space-1);
      border: 1px solid var(--agent-color);
      border-radius: var(--radius-sm);
      font-size: var(--font-size-sm);
      line-height: 16px;
      text-overflow: ellipsis;
      white-space: nowrap;
      cursor: pointer;

      &:hover {
        background: var(--color-bg-hover);
      }
    }

    .agent__dot {
      display: inline-block;
      width: 8px;
      height: 8px;
      margin-right: var(--space-1);
      border-radius: 50%;
      background: var(--agent-color);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'button',
    '[attr.data-agent-path]': 'tag().path',
    '[attr.aria-label]': 'title()',
    '[attr.title]': 'title()',
    '[style.--agent-color]': 'color()',
  },
})
export class AgentLabel {

  readonly tag = input.required<AgentTag>();

  /** Het label van een keten-kind op de commit waar hij van zijn ouder afsplitste (de ouder-kindlijn). */
  readonly fork = input(false);

  protected readonly text = computed(() => (this.fork() ? `↳ ${this.tag().name} branches off here` : tagText(this.tag())));
  protected readonly title = computed(() => `${this.text()} (${this.tag().branch}). Click to open the dossier.`);
  protected readonly color = computed(() => `var(--agent-lane-${this.tag().color})`);
}
