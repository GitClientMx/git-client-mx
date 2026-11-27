import { AcrossForge, AcrossLocal, AcrossRepository } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De lokale stand in één regel: de branch, wat er onopgeslagen is en hoe ver hij van zijn upstream staat. */
export function localText(local: AcrossLocal): string {

  const parts = [local.detached ? 'detached HEAD' : local.branch === '' ? 'no commits yet' : local.branch];

  parts.push(local.changes === 0 ? 'clean' : plural(local.changes, 'changed file'));

  if (local.upstream === '') {
    parts.push('no upstream');
  } else if (local.ahead === 0 && local.behind === 0) {
    parts.push('in sync with ' + local.upstream);
  } else {
    parts.push([local.ahead > 0 ? `${local.ahead} ahead` : '', local.behind > 0 ? `${local.behind} behind` : ''].filter((part) => part !== '').join(' · '));
  }

  return parts.join(' · ');
}

/** Wat er met een map aan de hand is die geen repository is, of leeg. */
export function problemText(repository: AcrossRepository): string {

  switch (repository.problem) {
    case 'missing':
      return 'This folder no longer exists.';
    case 'not-repository':
      return 'This folder is no longer a git repository.';
    default:
      return '';
  }
}

/** Waarom er geen (volledig) forge-deel is; leeg als alles gelukt is. */
export function reasonText(forge: AcrossForge): string {

  const host = forge.host === '' ? 'the forge' : forge.host;

  switch (forge.reason) {
    case 'no-forge':
      return 'No forge behind the remote, so there is no CI, review or issue to show. The local state above is all there is.';
    case 'no-token':
      return `No token for ${host}, so the app does not know who you are there. Add one under Settings → Credentials → Forge tokens.`;
    case 'no-access':
      return `${host} did not accept the token. Check it under Settings → Credentials → Forge tokens.`;
    case 'rate-limited':
      return `${host} asked the app to slow down (rate limited). What is shown may be out of date or incomplete; press Refresh later.`;
    case 'unreachable':
      return `${host} did not answer in time. What is shown may be out of date or incomplete; press Refresh to try again.`;
    default:
      return '';
  }
}

/** Of de forge iets te tonen heeft, ook als het niet helemaal klopt (een beperking of een time-out laat oude lijsten staan). */
export function hasForgePart(forge: AcrossForge): boolean {

  return forge.user !== '' && forge.reason !== 'no-access' && forge.reason !== 'no-token' && forge.reason !== 'no-forge';
}

/** De CI van de hoofdbranch in woorden. */
export function ciText(forge: AcrossForge): string {

  if (forge.base === '') {
    return 'No main branch found';
  }

  if (forge.ci === null) {
    return `No CI run on ${forge.base}`;
  }

  switch (forge.ci.state) {
    case 'passed':
      return `${forge.base} passed`;
    case 'failed':
      return `${forge.base} failed`;
    case 'running':
      return `${forge.base} is running`;
    default:
      return `${forge.base}: no verdict`;
  }
}
