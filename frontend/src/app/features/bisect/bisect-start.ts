import { Dialog } from '@angular/cdk/dialog';

import { BisectVerdict } from '../../core/wails/backend';
import { prompt } from '../../shared/ui/prompt-dialog';
import { shortHash } from '../../shared/format';

/** De commit waarmee een bisect begint, zoals het menu van Historie hem kent. */
export interface BisectStartCommit {
  hash: string;
  subject: string;
}

/** Wat de gebruiker koos: de andere kant van de bisect, of leeg om die later te markeren. */
export interface BisectStartChoice {
  other: string;
}

/**
 * Vraagt bij "Mark as bad (start bisect)" om een goede commit, en andersom. Leeg mag: dan markeert
 * de gebruiker de andere kant later in Historie. `suggestion` vult het veld vooraf, zoals de
 * huidige branch als foute kant. `null` als de gebruiker annuleerde.
 */
export async function askBisectStart(
  dialog: Dialog,
  verdict: BisectVerdict.BisectBad | BisectVerdict.BisectGood,
  commit: BisectStartCommit,
  suggestion = '',
): Promise<BisectStartChoice | null> {

  const bad = verdict === BisectVerdict.BisectBad;
  const short = shortHash(commit.hash);
  const answer = await prompt(dialog, {
    title: `Start bisect: ${short} is ${bad ? 'bad' : 'good'}`,
    label: bad ? 'Good commit (optional)' : 'Bad commit (optional)',
    value: suggestion,
    confirm: 'Start bisect',
    optional: true,
    hint:
      `Bisect checks out commits between a good and a bad one, until it finds the first bad commit. ${short} "${commit.subject}" ` +
      (bad ? 'has the problem; give a branch, tag or hash without it' : "doesn't have the problem; give a branch, tag or hash with it") +
      ', or leave this empty and mark one in History later.',
  });

  return answer === null ? null : { other: answer.value.trim() };
}
