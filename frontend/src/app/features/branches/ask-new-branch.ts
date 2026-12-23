import { Dialog } from '@angular/cdk/dialog';

import { PromptOptions, prompt } from '../../shared/ui/prompt-dialog';

/** Wat de vraag om een nieuwe branch op deze plek anders maakt. */
export interface NewBranchQuestion {
  /** Standaard "New branch". */
  title?: string;
  /** Standaard "Name". */
  label?: string;
  /** Een voorgestelde naam. */
  value?: string;
  /** Standaard "Create". */
  confirm?: string;
  hint?: string;
  /** Of het vinkje om naar de nieuwe branch te wisselen vooraf aan staat; standaard aan. */
  switchTo?: boolean;
  /** Een knop die een naam voorstelt. */
  suggest?: PromptOptions['suggest'];
}

/** De gekozen naam, zonder spaties eromheen, en of de gebruiker er meteen naartoe wil. */
export interface NewBranchAnswer {
  name: string;
  switchTo: boolean;
}

/**
 * Vraagt de naam van een nieuwe branch, met het vinkje om er meteen naartoe te wisselen. Dezelfde vraag vanuit
 * Branches, Historie, het branchmenu, het commandopalet en Lost & found; `null` als de gebruiker annuleert.
 */
export async function askNewBranch(dialog: Dialog, question: NewBranchQuestion = {}): Promise<NewBranchAnswer | null> {

  const answer = await prompt(dialog, {
    title: question.title ?? 'New branch',
    label: question.label ?? 'Name',
    value: question.value,
    confirm: question.confirm ?? 'Create',
    hint: question.hint,
    checkbox: { label: 'Switch to the new branch', value: question.switchTo ?? true },
    suggest: question.suggest,
  });

  return answer === null ? null : { name: answer.value.trim(), switchTo: answer.checked };
}
