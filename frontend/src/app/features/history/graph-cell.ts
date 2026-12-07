import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { GraphRow } from '../../core/wails/backend';
import { LANE_WIDTH, NODE_RADIUS, ROW_HEIGHT, graphColor, graphPaths, laneX } from './graph-paths';

/**
 * Het stukje graph van één commit: lijnen per baan en het bolletje van de commit. Een merge
 * krijgt een open bolletje.
 */
@Component({
  selector: 'app-graph-cell',
  template: `
    <svg [attr.width]="width()" [attr.height]="rowHeight" [attr.viewBox]="'0 0 ' + width() + ' ' + rowHeight" aria-hidden="true">
      @for (path of paths(); track $index) {
        <path [attr.d]="path.d" [attr.stroke]="color(path.color)" fill="none" stroke-width="2" [attr.stroke-dasharray]="shadow() ? '3 3' : null" />
      }
      <circle
        [attr.cx]="nodeX()"
        [attr.cy]="rowHeight / 2"
        [attr.r]="radius"
        [attr.stroke]="color(row().color)"
        [attr.fill]="merge() || shadow() ? 'var(--color-bg)' : color(row().color)"
        stroke-width="2"
        [attr.stroke-dasharray]="shadow() ? '2 2' : null"
      />
    </svg>
  `,
  styles: `
    :host {
      display: block;
      height: 100%;
    }

    svg {
      display: block;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GraphCell {

  readonly row = input.required<GraphRow>();
  /** Aantal banen waarvoor ruimte is; zo is de graph in elke rij even breed. */
  readonly lanes = input.required<number>();
  readonly merge = input(false);
  /** Een schaduwcommit uit een voorvertoning: grijs en gestippeld. */
  readonly shadow = input(false);

  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly radius = NODE_RADIUS;
  protected readonly width = computed(() => this.lanes() * LANE_WIDTH);
  protected readonly paths = computed(() => graphPaths(this.row()));
  protected readonly nodeX = computed(() => laneX(this.row().column));

  protected color(color: number): string {

    return this.shadow() ? 'var(--color-text-muted)' : graphColor(color);
  }
}
