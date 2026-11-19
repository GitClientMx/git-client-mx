import { Dialog } from '@angular/cdk/dialog';

import { LfsLockStore } from '../../core/state/lfs-lock-store';
import { prompt } from '../../shared/ui/prompt-dialog';

/** Vraagt om een bestand en legt er een slot op (Git LFS). Voor Changes en de command palette. */
export async function lockFileWithPrompt(dialog: Dialog, store: LfsLockStore): Promise<boolean> {

  const answer = await prompt(dialog, {
    title: 'Lock a file',
    label: 'Path',
    confirm: 'Lock',
    hint: 'A file in this repository, relative to its folder, such as art/logo.psd. Others cannot change it until you unlock it.',
  });

  return answer === null ? false : store.lock(answer.value);
}
