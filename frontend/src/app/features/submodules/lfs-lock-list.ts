import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { LfsLockStore } from '../../core/state/lfs-lock-store';
import { LFSLockInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';

/**
 * De sloten van Git LFS onder de bestanden in Wijzigingen: wie welk bestand heeft vastgelegd, sinds
 * wanneer, en **Unlock**. Een slot van de gebruiker zelf heft git-lfs op zoals het is, behalve bij een
 * bestand met ongecommitte wijzigingen: dan vraagt de lijst of het toch moet. Een slot van een ander
 * kan alleen met een bevestiging (**Force unlock**): die ander kan er op dat moment aan werken.
 *
 * Of een slot van de gebruiker is, weet alleen de server; zegt die het niet, dan staat er alleen de naam
 * van de eigenaar en beslist de server bij het ontgrendelen. Weigert de server, dan vraagt de lijst met
 * de naam van het slot of het toch moet (force): het kan van een ander zijn.
 *
 * Daaronder staan de lockable bestanden die alleen-lezen staan en nergens vastliggen, met **Lock**: dat
 * zijn de bestanden die git-lfs alleen-lezen zette tot je ze vastlegt.
 */
@Component({
  selector: 'app-lfs-lock-list',
  imports: [DatePipe],
  templateUrl: './lfs-lock-list.html',
  styleUrl: './lfs-lock-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LfsLockList {

  protected readonly store = inject(LfsLockStore);
  private readonly dialog = inject(Dialog);

  protected readonly errorMessage = errorText(this.store.error, true);
  protected readonly actionMessage = errorText(this.store.actionError, true);

  /** De naam bij het slot: "You" voor een eigen slot, anders de naam van de eigenaar. */
  protected owner(lock: LFSLockInfo): string {

    return lock.mine ? 'You' : lock.owner;
  }

  /** Het slot is van een ander, en de server zegt dat ook. */
  protected isOthers(lock: LFSLockInfo): boolean {

    return this.store.ownershipKnown() && !lock.mine;
  }

  protected label(lock: LFSLockInfo): string {

    return this.isOthers(lock) ? 'Force unlock' : 'Unlock';
  }

  protected title(lock: LFSLockInfo): string {

    return this.isOthers(lock)
      ? `Remove the lock of ${lock.owner}. They may be working on this file right now.`
      : 'Release the lock, so that others can change this file again';
  }

  /** Legt een slot op een lockable bestand dat alleen-lezen staat. */
  protected lockFile(file: string): void {

    void this.store.lock(file);
  }

  protected async unlock(lock: LFSLockInfo): Promise<void> {

    if (this.isOthers(lock)) {
      const confirmed = await confirm(this.dialog, {
        title: `Force unlock ${lock.path}?`,
        message: `${lock.owner} locked this file. Unlocking it lets anyone change it, and ${lock.owner} may be working on it right now.`,
        confirm: 'Force unlock',
        danger: true,
      });

      if (confirmed) {
        await this.store.unlock(lock, true);
      }

      return;
    }

    const outcome = await this.store.unlock(lock, false);

    if (outcome === 'refused') {
      const confirmed = await confirm(this.dialog, {
        title: `Force unlock ${lock.path}?`,
        message:
          `The LFS server did not unlock this file. It does not say whose locks they are, so the lock by ${lock.owner} may belong to someone else, ` +
          `who may be working on the file right now. Unlocking it anyway lets anyone change it.`,
        confirm: 'Force unlock',
        danger: true,
      });

      if (confirmed) {
        await this.store.unlock(lock, true);
      }

      return;
    }

    if (outcome !== 'uncommitted') {
      return;
    }

    const confirmed = await confirm(this.dialog, {
      title: `Unlock ${lock.path} anyway?`,
      message:
        `${lock.path} has changes that are not committed yet. Once it is unlocked, others can change it ` +
        'while your changes are not saved in a commit. Commit or discard them first, or unlock it anyway.',
      confirm: 'Unlock anyway',
      danger: true,
    });

    if (confirmed) {
      await this.store.unlock(lock, true);
    }
  }
}
