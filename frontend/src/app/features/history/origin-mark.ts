import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { Origin } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';

/** Wie de commit schreef, in een paar woorden: "Written by Claude Code (claude-opus-4)". */
export function originLabel(origin: Origin): string {

  return origin.model === '' ? `Written by ${origin.agent}` : `Written by ${origin.agent} (${origin.model})`;
}

/**
 * De herkomst van een commit als klein icoon: de commit ontstond in een agent-worktree (ROADMAP 71). De naam van de
 * agent en het model staan in de tooltip.
 */
@Component({
  selector: 'app-origin-mark',
  imports: [Icon],
  template: `<app-icon name="sparkles" [size]="size()" />`,
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      color: var(--color-accent);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'img',
    class: 'origin',
    '[attr.aria-label]': 'label()',
    '[attr.title]': 'label()',
  },
})
export class OriginMark {

  readonly origin = input.required<Origin>();
  readonly size = input(12);

  protected readonly label = computed(() => originLabel(this.origin()));
}
