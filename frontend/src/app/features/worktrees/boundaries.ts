import { BoundaryFile, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * De grenzen voor agents in de cockpit: wat de lijst en het detailpaneel zeggen over een worktree
 * die bestanden binnen een grens raakt, en welke daarvan een merge binnenbrengt. De app kan een
 * agent niet tegenhouden als hij schrijft; hij meldt het, en het merge-dossier vraagt een extra
 * vinkje voordat het in de basis komt (zie MergeDossierDialog).
 */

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
