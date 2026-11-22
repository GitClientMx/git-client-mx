import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';

import { StashStore } from '../../core/state/stash-store';
import { Icon } from '../../shared/ui/icon';
import { Lookup } from './lookup';
import { LOOKUPS } from './lookups';

/** De lijst in het zijpaneel Look up: alles wat je kunt opzoeken, met een zin wat het is. */
@Component({
  selector: 'app-lookup-index',
  imports: [Icon, RouterLink],
  templateUrl: './lookup-index.html',
  styleUrl: './lookup-index.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LookupIndex {

  protected readonly lookup = inject(Lookup);
  protected readonly stashes = inject(StashStore);
  protected readonly lookups = LOOKUPS;
}
