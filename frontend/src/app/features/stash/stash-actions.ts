import { Dialog } from '@angular/cdk/dialog';
import { Router } from '@angular/router';

import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { showConflicts } from '../operation/show-conflicts';

/**
 * Zet een stash terug; met `pop` wordt hij daarna weggegooid. Bij een conflict gaat de app naar
 * Wijzigingen, waar het conflict op te lossen is. Voor de knoppen bij de stash en het menu in de
 * lijst.
 */
export async function applyStash(store: StashStore, router: Router, stash: Stash, pop: boolean): Promise<void> {

  await showConflicts(router, await store.apply(stash, pop));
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

/** Vraagt een naam en maakt van de stash een branch; lukt dat, dan staat Wijzigingen open. */
export async function branchFromStash(dialog: Dialog, store: StashStore, router: Router, stash: Stash): Promise<void> {

  const answer = await prompt(dialog, {
    title: 'Create branch from stash',
    label: 'Branch name',
    confirm: 'Create branch',
    hint: `The new branch starts at the commit "${stashTitle(stash)}" was made on, with its changes. The stash is then removed.`,
  });

  if (answer !== null && (await store.branchFrom(stash, answer.value.trim()))) {
    await router.navigateByUrl('/changes');
  }
}
