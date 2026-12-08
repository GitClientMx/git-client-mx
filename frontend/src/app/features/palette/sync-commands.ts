import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { plural } from '../../shared/format';
import { forcePushWithPreview } from '../sync/force-push-dialog';
import { pullWithChoice } from '../sync/pull-strategy-dialog';
import { pushOrPublish } from '../sync/push-or-publish';
import { Command, CommandFactory } from './command';

/** Fetch, pull en push in de palette, met wat ze nu zouden doen. */
@Injectable({ providedIn: 'root' })
export class SyncCommands {

  private readonly factory = inject(CommandFactory);
  private readonly dialog = inject(Dialog);
  private readonly sync = inject(SyncStore);
  private readonly repositories = inject(RepositoryStore);

  fetch(busy: boolean, upstream: string): Command {

    const remote = upstream.split('/')[0];

    return {
      ...this.factory.command('sync.fetch', 'Fetch', 'Sync', () => this.sync.fetch()),
      disabled: busy,
      detail: remote ? `Asks ${remote} what is new; changes nothing here` : 'Asks the remotes what is new; changes nothing here',
      reason: 'Wait for the running fetch, pull or push',
    };
  }

  pull(busy: boolean, onBranch: boolean, branch: string, upstream: string, ahead: number, behind: number): Command {

    return {
      ...this.factory.command('sync.pull', 'Pull', 'Sync', () => pullWithChoice(this.dialog, this.sync, ahead, behind)),
      disabled: busy || !onBranch || upstream === '',
      detail: behind > 0 ? `Brings ${plural(behind, 'commit')} from ${upstream} into ${branch}` : `${branch} has everything from ${upstream} (as of the last fetch)`,
      reason: busy ? 'Wait for the running fetch, pull or push' : !onBranch ? 'Not on a branch' : `${branch} has no upstream to pull from; publish it first`,
    };
  }

  push(busy: boolean, onBranch: boolean, branch: string, upstream: string, ahead: number): Command {

    let detail = `Puts ${branch} on the remote for the first time`;

    if (upstream !== '') {
      detail = ahead > 0 ? `Sends ${plural(ahead, 'commit')} from ${branch} to ${upstream}` : `Nothing new to push: ${upstream} has everything`;
    }

    return {
      ...this.factory.command('sync.push', upstream ? 'Push' : 'Publish', 'Sync', () => pushOrPublish(this.dialog, this.sync, this.repositories.repository())),
      disabled: busy || !onBranch,
      detail,
      reason: busy ? 'Wait for the running fetch, pull or push' : 'Not on a branch',
    };
  }

  forcePush(busy: boolean, root: string, upstream: string): Command {

    return {
      ...this.factory.command('sync.forcePush', 'Force push…', 'Sync', () => forcePushWithPreview(this.dialog, this.sync, root)),
      disabled: busy || root === '' || upstream === '',
      detail: 'After a rebase or amend: shows what would disappear first',
      reason: busy ? 'Wait for the running fetch, pull or push' : 'The branch has no upstream',
    };
  }
}
