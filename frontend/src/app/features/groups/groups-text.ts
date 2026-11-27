import { GroupFetch, GroupFetchProgress, GroupFolder } from '../../core/wails/backend';

/** De regel onder een map met wat het ophalen deed; leeg zolang er niets gemeld is. */
export function fetchLabel(progress: GroupFetchProgress | undefined): string {

  if (progress === undefined) {
    return '';
  }

  switch (progress.state) {
    case 'waiting':
      return 'Waiting…';
    case 'fetching':
      return 'Fetching…';
    case 'done':
      return progress.detail === '' ? 'Fetched' : `Fetched (${progress.detail})`;
    case 'failed':
      return `Failed: ${progress.detail}`;
    default:
      return `Skipped: ${progress.detail}`;
  }
}

/** Wat er met een map aan de hand is, of leeg als hij een repository is. */
export function folderProblem(folder: GroupFolder): string {

  switch (folder.status) {
    case 'missing':
      return 'This folder no longer exists. It stays in the group until you remove it.';
    case 'not-repository':
      return 'This folder is no longer a git repository. It stays in the group until you remove it.';
    default:
      return '';
  }
}

/** De samenvatting van het ophalen van een groep in één zin. */
export function fetchSummary(summary: GroupFetch): string {

  const parts = [`${summary.fetched} fetched`];

  if (summary.failed > 0) {
    parts.push(`${summary.failed} failed`);
  }

  if (summary.skipped > 0) {
    parts.push(`${summary.skipped} skipped`);
  }

  return parts.join(' · ');
}
