import { Dialog } from '@angular/cdk/dialog';

import { ChangesStore } from '../../core/state/changes-store';
import { StashStore } from '../../core/state/stash-store';
import { ChangeKind } from '../../core/wails/backend';
import { prompt } from '../../shared/ui/prompt-dialog';

/**
 * Vraagt een omschrijving en of niet-gevolgde bestanden mee moeten, en bergt de lokale
 * wijzigingen op. Die keuze staat aan als er niet-gevolgde bestanden zijn.
 *
 * @returns of er opgeborgen is.
 */
export async function stashChanges(dialog: Dialog, stash: StashStore, changes: ChangesStore): Promise<boolean> {

  const status = changes.status();
  const branch = status?.head.branch;
  const hasUntracked = changes.unstaged().some((file) => file.unstaged === ChangeKind.ChangeUntracked);
  const answer = await prompt(dialog, {
    title: 'Wijzigingen opbergen',
    label: 'Omschrijving',
    value: branch ? `Werk op ${branch}` : 'Opgeborgen werk',
    confirm: 'Opbergen',
    checkbox: { label: 'Ook niet-gevolgde bestanden', value: hasUntracked },
    hint: 'Gestagede en niet-gestagede wijzigingen gaan naar een stash; de werkmap is daarna schoon.',
  });

  if (answer === null) {
    return false;
  }

  return (await stash.push(answer.value, answer.checked)) !== null;
}
