import { Dialog } from '@angular/cdk/dialog';
import { Router } from '@angular/router';

import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';

/**
 * Zet een stash terug; met `pop` wordt hij daarna weggegooid. Bij een conflict gaat de app naar
 * Wijzigingen, waar het conflict op te lossen is. Voor de knoppen bij de stash en het menu in de
 * lijst.
 */
export async function applyStash(store: StashStore, router: Router, stash: Stash, pop: boolean): Promise<void> {

  if ((await store.apply(stash, pop)) === 'conflict') {
    await router.navigateByUrl('/changes');
  }
}

/** Gooit een stash weg na een vraag; `files` is het aantal bestanden erin, `null` als dat nog laadt. */
export async function dropStash(dialog: Dialog, store: StashStore, stash: Stash, files: number | null): Promise<void> {

  const contents = files === null ? '' : `, along with ${files === 1 ? 'the file' : `the ${plural(files, 'file')}`} in it`;
  const ok = await confirm(dialog, {
    title: 'Drop stash?',
    message: `"${stashTitle(stash)}" is deleted${contents}. This can't be undone.`,
    confirm: 'Drop',
    danger: true,
  });

  if (ok) {
    await store.drop(stash);
  }
}
