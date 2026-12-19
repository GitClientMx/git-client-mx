import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { SubmoduleStore } from '../../core/state/submodule-store';
import { heldToast } from '../../shared/ui/held-toast';
import { LFS_MISSING } from '../health/health-report';

/**
 * De melding rechtsonder (canvas D51) als de repository Git LFS gebruikt maar git-lfs niet geïnstalleerd is: wat er dan
 * misgaat en hoe je het oplost. **Check again** kijkt opnieuw, na het installeren. Zelf tekent de component niets.
 */
@Component({
  selector: 'app-lfs-notice',
  template: `
    <ng-template #actions>
      <button type="button" class="button button--small" (click)="store.checkLfs()">Check again</button>
    </ng-template>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LfsNotice {

  protected readonly store = inject(SubmoduleStore);
  protected readonly text = LFS_MISSING;
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');

  constructor() {

    // Canvas D51: zolang de component er is (git-lfs ontbreekt), staat dit rechtsonder als waarschuwing.
    heldToast(() => ({ kind: 'warning', title: 'Git LFS is not installed', message: this.text, actions: this.actions() }));
  }
}
