import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { Icon } from '../../shared/ui/icon';
import { Lookup } from './lookup';
import { LOOKUP_INDEX } from './lookups';

/**
 * Het zijpaneel Look up over de weergave heen: een kop met terug naar de lijst, Open as page en
 * sluiten, en daaronder de outlet `lookup`. Een klik ernaast of Esc sluit het, behalve als er een
 * dialoog open is.
 */
@Component({
  selector: 'app-lookup-sheet',
  imports: [Icon, RouterOutlet],
  templateUrl: './lookup-sheet.html',
  styleUrl: './lookup-sheet.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:keydown.escape)': 'onEscape($event)' },
})
export class LookupSheet {

  protected readonly lookup = inject(Lookup);
  private readonly dialog = inject(Dialog);
  protected readonly index = LOOKUP_INDEX;

  protected onEscape(event: Event): void {

    if (this.lookup.isOpen() && !event.defaultPrevented && this.dialog.openDialogs.length === 0) {
      event.preventDefault();
      void this.lookup.close();
    }
  }
}
