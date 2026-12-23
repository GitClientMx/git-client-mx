import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { OperationOutcome, OperationStore } from '../../core/state/operation-store';
import { PreviewStore } from '../../core/state/preview-store';
import { PreviewKind } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { confirmMerge } from './merge-dialog';
import { showConflicts } from '../operation/show-conflicts';

/**
 * Een branch of tag mergen in de huidige branch, de huidige branch rebasen, en een commit cherry-picken: de acties
 * van de weergave Branches en van slepen in de graph, met één bevestiging en één pad naar de backend. De backend legt
 * zelf de snapshot vast, dus Ongedaan maken werkt hetzelfde, hoe de actie ook begon.
 */
@Injectable({ providedIn: 'root' })
export class IntegrateActions {

  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly branches = inject(BranchStore);
  private readonly operations = inject(OperationStore);
  private readonly preview = inject(PreviewStore);

  /** Merget `source` in `into` (de branch waar HEAD nu op staat), na een dialoog met de voorspelling en de keuze voor --no-ff. */
  async merge(source: string, into: string): Promise<void> {

    const shown = this.preview.show(`Merge ${source} into ${into}`, { kind: PreviewKind.PreviewMerge, ref: source });
    const outlook = await this.operations.predictMerge(source);
    const choice = await confirmMerge(this.dialog, source, into, outlook, this.preview.dialogPosition());

    this.preview.clear(shown);

    if (choice !== null) {
      await this.afterOperation(await this.operations.mergeAs(source, choice));
    }
  }

  /** Bouwt `branch` (waar HEAD nu op staat) opnieuw op bovenop `onto`, na een bevestiging. */
  async rebase(branch: string, onto: string): Promise<void> {

    const info = this.branches.local().find((candidate) => candidate.name === branch);
    const pushed = info !== undefined && info.upstream !== '' && !info.upstreamGone;
    const shown = this.preview.show(`Rebase ${branch} onto ${onto}`, { kind: PreviewKind.PreviewRebase, ref: onto });
    const question = {
      title: `Rebase ${branch} onto ${onto}?`,
      message:
        `The commits that are only on ${branch} are reapplied on top of ${onto} and get new hashes.` +
        (pushed ? `\nIf they're already on ${info.upstream}, you'll need a force push afterwards: Outgoing has Force push….` : ''),
      confirm: 'Rebase',
    };
    const ok = await confirm(this.dialog, question, this.preview.dialogPosition());

    this.preview.clear(shown);

    if (ok) {
      await this.afterOperation(await this.operations.rebase(onto));
    }
  }

  /** Past een commit toe op de branch waar HEAD nu op staat. */
  async cherryPick(hash: string): Promise<void> {

    await this.afterOperation(await this.operations.cherryPick(hash));
  }

  /** Bij conflicten naar Wijzigingen: daar staan ze, met de balk om verder te gaan. */
  private afterOperation(outcome: OperationOutcome): Promise<void> {

    return showConflicts(this.router, outcome);
  }
}
