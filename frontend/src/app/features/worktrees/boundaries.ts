import { Dialog } from '@angular/cdk/dialog';

import { BoundaryFile, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';

/**
 * De grenzen voor agents in de cockpit: wat de lijst en het detailpaneel zeggen over een worktree
 * die bestanden binnen een grens raakt, en de extra vraag bij mergen. De app kan een agent niet
 * tegenhouden als hij schrijft; hij meldt het, en vraagt het nog eens voordat het in de basis komt.
 */

/** Zoveel bestanden noemt de vraag bij mergen bij naam; de rest telt hij. */
const MAX_NAMED_FILES = 10;

/** Kort voor in de lijst: "Inside a boundary: composer.lock" of "Inside a boundary: 3 files". */
export function boundaryText(files: readonly BoundaryFile[]): string {

  const what = files.length === 1 ? files[0].file : plural(files.length, 'file');

  return `Inside a boundary: ${what}`;
}

/** Eén bestand met de reden en de grens, zoals "composer.lock: Only I update dependencies (composer.lock)". */
export function boundaryLine(file: BoundaryFile): string {

  return file.reason === '' ? `${file.file} (${file.pattern})` : `${file.file}: ${file.reason} (${file.pattern})`;
}

/** Hoe de worktree het bestand verandert: dat bepaalt of het met een merge meekomt. */
export function boundaryChange(file: BoundaryFile): string {

  if (file.committed && file.uncommitted) {
    return 'committed, and changed again since';
  }

  return file.committed ? 'committed' : 'not committed yet';
}

/**
 * De bestanden binnen een grens die een merge van de worktree binnenbrengt: wat in zijn eigen
 * commits zit. Wat nog niet gecommit is, komt niet mee.
 */
export function mergedBoundaryFiles(worktree: WorktreeInfo | undefined): BoundaryFile[] {

  return worktree?.boundaries.filter((file) => file.committed) ?? [];
}

/**
 * De extra vraag voordat `branch` in de basis komt, als hij bestanden binnen een grens verandert:
 * met de bestanden en de redenen, en rood, want daar wilde de gebruiker zelf over beslissen.
 *
 * @returns `true` als er geen bestanden binnen een grens zijn, of als de gebruiker toch wil mergen.
 */
export async function confirmBoundaries(dialog: Dialog, branch: string, files: readonly BoundaryFile[]): Promise<boolean> {

  if (files.length === 0) {
    return true;
  }

  const named = files.slice(0, MAX_NAMED_FILES).map(boundaryLine);

  if (files.length > MAX_NAMED_FILES) {
    named.push(`and ${plural(files.length - MAX_NAMED_FILES, 'more file')}`);
  }

  const what = files.length === 1 ? 'a file' : plural(files.length, 'file');
  const message = [`${branch} changes ${what} inside the boundaries you set for agents:`, named.join('\n'), 'Look at these changes before you merge.'];

  return confirm(dialog, { title: 'Merge changes inside a boundary?', message: message.join('\n\n'), confirm: 'Merge anyway', danger: true });
}
