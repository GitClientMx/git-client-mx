import { ReleaseWatch } from '../../core/state/release-store';
import { plural } from '../../shared/format';

/** Wat de balk van een release zegt over CI, en over de release op de forge zodra die er is; leeg zonder release. */
export function releaseText(watch: ReleaseWatch | null): string {

  const page = watch?.page;
  const onForge = page ? ` The release is on the forge${page.draft ? ' as a draft' : ''} with ${plural(page.assets, 'file')}.` : '';

  return [ciText(watch) + onForge, ...(watch?.warnings ?? [])].join(' ');
}

function ciText(watch: ReleaseWatch | null): string {

  switch (watch?.ci) {
    case 'passed':
      return `Release ${watch.tag} is pushed, and CI passed.`;
    case 'failed':
      return `Release ${watch.tag} is pushed, but CI failed on it. Look at the forge.`;
    case 'running':
      return `Release ${watch.tag} is pushed. CI is running…`;
    case 'unknown':
      return `Release ${watch.tag} is pushed. The app stopped waiting for CI; History shows its status.`;
    default:
      return watch ? `Release ${watch.tag} is pushed. Waiting for CI to start…` : '';
  }
}
