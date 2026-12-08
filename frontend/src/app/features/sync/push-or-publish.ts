import { Dialog } from '@angular/cdk/dialog';

import { SyncStore } from '../../core/state/sync-store';
import { Repository } from '../../core/wails/backend';
import { publishRepository } from '../publish/publish-dialog';

/**
 * Pusht de huidige branch. Heeft de repository nog geen remote, dan is er niets om naar te pushen: dan opent
 * "Publish to…", dat hem op een forge aanmaakt.
 */
export async function pushOrPublish(dialog: Dialog, sync: SyncStore, repository: Repository | null): Promise<void> {

  if ((await sync.push()) || sync.error()?.code !== 'no_remote' || repository === null) {
    return;
  }

  sync.dismiss();
  await publishRepository(dialog, { root: repository.root, name: repository.name, branch: repository.head.branch });
}
