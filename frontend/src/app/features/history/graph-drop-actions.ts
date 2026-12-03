import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { confirm } from '../../shared/ui/confirm-dialog';
import { IntegrateActions } from '../branches/integrate-actions';
import { DropAction, GraphDrop } from './graph-drop';
import { shortHash } from '../../shared/format';

/**
 * Voert de keuze uit het menu na een sleep uit, via dezelfde acties als de menu's (IntegrateActions): dezelfde
 * bevestiging, dezelfde snapshot en dezelfde Ongedaan maken. Het enige dat erbij komt is het wisselen van branch.
 *
 * De volgorde is vast: eerst vraagt de app of hij mag wisselen, dan wisselt hij, en pas dan begint de actie met haar
 * eigen bevestiging. Mislukt het wisselen (bijvoorbeeld door lokale wijzigingen), dan stopt alles daar: de actie
 * begint niet, en de fout staat in de balk van de pagina.
 */
@Injectable({ providedIn: 'root' })
export class GraphDropActions {

  private readonly dialog = inject(Dialog);
  private readonly branches = inject(BranchStore);
  private readonly integrate = inject(IntegrateActions);

  /** Doet `action` voor een sleep die op een branch is losgelaten. */
  async run(drop: GraphDrop, action: DropAction): Promise<void> {

    const { source, target } = drop;

    if (action === 'cherry-pick' && source.kind === 'commit') {
      if (await this.switchTo(target.name, target.current, `Cherry-pick ${shortHash(source.hash)} onto ${target.name}`, 'then cherry-picks the commit')) {
        await this.integrate.cherryPick(source.hash);
      }

      return;
    }

    if (source.kind !== 'branch') {
      return;
    }

    if (action === 'merge') {
      if (await this.switchTo(target.name, target.current, `Merge ${source.name} into ${target.name}`, 'then asks you to confirm the merge')) {
        await this.integrate.merge(source.name, target.name);
      }
    } else if (action === 'rebase') {
      // Een rebase van A op B bouwt A opnieuw op: A is de branch waar de app op moet staan.
      if (await this.switchTo(source.name, source.current, `Rebase ${source.name} onto ${target.name}`, 'then asks you to confirm the rebase')) {
        await this.integrate.rebase(source.name, target.name);
      }
    }
  }

  /** Staat `name` al uitgecheckt, dan `true`; anders na een vraag en een geslaagde wissel. Bij nee of een fout: `false`. */
  private async switchTo(name: string, current: boolean, what: string, next: string): Promise<boolean> {

    if (current) {
      return true;
    }

    const ok = await confirm(this.dialog, {
      title: `Switch to ${name} first?`,
      message: `${what} works on ${name}, which is not checked out. The app switches to ${name}, ${next}. If you cancel after the switch, ${name} stays checked out.`,
      confirm: 'Switch and continue',
    });

    return ok && (await this.branches.switchTo(name));
  }
}
