import { Dialog } from '@angular/cdk/dialog';

import { ChangesStore } from '../../core/state/changes-store';
import { StashStore } from '../../core/state/stash-store';
import { ChangeKind, LineSelection } from '../../core/wails/backend';
import { plural } from '../../shared/format';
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
    title: 'Stash changes',
    label: 'Message',
    value: branch ? `Work on ${branch}` : 'Stashed work',
    confirm: 'Stash',
    checkbox: { label: 'Include untracked files', value: hasUntracked },
    hint: 'Staged and unstaged changes go into a stash, leaving the working tree clean.',
  });

  if (answer === null) {
    return false;
  }

  return (await stash.push(answer.value, answer.checked)) !== null;
}

/**
 * Vraagt een omschrijving en bergt alleen de wijzigingen van `paths` op, gestaged en niet gestaged.
 *
 * @returns of er opgeborgen is.
 */
export async function stashFiles(dialog: Dialog, stash: StashStore, changes: ChangesStore, paths: string[]): Promise<boolean> {

  const branch = changes.status()?.head.branch;
  const answer = await prompt(dialog, {
    title: paths.length === 1 ? 'Stash file' : `Stash ${plural(paths.length, 'file')}`,
    label: 'Message',
    value: branch ? `Work on ${branch}` : 'Stashed work',
    confirm: 'Stash',
    hint: `${paths.length === 1 ? `${paths[0]} goes` : 'The selected files go'} into a stash, staged and unstaged changes alike. Everything else stays as it is.`,
  });

  if (answer === null) {
    return false;
  }

  return (await stash.pushPaths(answer.value, paths)) !== null;
}

/**
 * Vraagt een omschrijving en bergt alleen de gekozen ongestagede regels van `path` op.
 *
 * @returns of er opgeborgen is.
 */
export async function stashLines(
  dialog: Dialog,
  stash: StashStore,
  changes: ChangesStore,
  path: string,
  selection: LineSelection[],
): Promise<boolean> {

  const branch = changes.status()?.head.branch;
  const answer = await prompt(dialog, {
    title: 'Stash lines',
    label: 'Message',
    value: branch ? `Work on ${branch}` : 'Stashed work',
    confirm: 'Stash',
    hint: `Only the chosen changes in ${path} go into a stash. Everything else stays as it is. To put them back, the file must not have other uncommitted changes.`,
  });

  if (answer === null) {
    return false;
  }

  return (await stash.pushLines(answer.value, path, selection)) !== null;
}
