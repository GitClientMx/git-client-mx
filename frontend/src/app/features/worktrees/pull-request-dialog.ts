import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** Wat de dialoog toont. */
export interface PullRequestOptions {
  /** "pull request" of "merge request", zoals de forge het noemt. */
  name: string;
  /** De forge, zoals github.com. */
  host: string;
  /** De branch die gepusht wordt. */
  branch: string;
  base: string;
  title: string;
  body: string;
}

/** Wat de gebruiker koos. */
export interface PullRequestChoice {
  base: string;
  title: string;
  body: string;
  /** Een concept: nog niet klaar voor review. */
  draft: boolean;
  /** Namen van labels die al bestaan bij de repository. */
  labels: string[];
  /** Gebruikersnamen. */
  reviewers: string[];
}

/** Maakt van "a, b,, c" de lijst ["a", "b", "c"]. */
export function splitNames(text: string): string[] {

  return text.split(',').map((name) => name.trim()).filter((name) => name !== '');
}

/**
 * Vraagt de titel, de beschrijving en de basis van een pull of merge request. De beschrijving is
 * het merge-dossier van de branch (wat er gevraagd werd en wat de agent deed), om aan te passen.
 */
@Component({
  selector: 'app-pull-request-dialog',
  template: `
    <form class="dialog dialog--wide" (submit)="submit($event)">
      <h2 id="pull-request-title" class="dialog__title">Create a {{ options.name }}</h2>
      <p class="dialog__hint">
        <span class="mono">{{ options.branch }}</span> is pushed to the remote, and {{ options.host || 'the forge' }} gets a {{ options.name }} for it.
      </p>
      <label class="dialog__hint" for="pr-title">Title</label>
      <input id="pr-title" class="field__input" autocomplete="off" spellcheck="true" cdkFocusInitial [value]="title()" (input)="title.set(text($event))" />
      <label class="dialog__hint" for="pr-base">Into branch</label>
      <input id="pr-base" class="field__input" autocomplete="off" spellcheck="false" [value]="base()" (input)="base.set(text($event))" />
      <label class="dialog__hint" for="pr-body">Description</label>
      <textarea id="pr-body" class="field__input pr__body" rows="8" spellcheck="true" [value]="body()" (input)="body.set(text($event))"></textarea>
      <label class="dialog__option">
        <input type="checkbox" [checked]="draft()" (change)="draft.set($any($event.target).checked)" />
        Create as a draft
      </label>
      <label class="dialog__hint" for="pr-labels">Labels (optional, separated by commas; they must exist already)</label>
      <input id="pr-labels" class="field__input" autocomplete="off" spellcheck="false" [value]="labels()" (input)="labels.set(text($event))" />
      <label class="dialog__hint" for="pr-reviewers">Reviewers (optional, user names separated by commas)</label>
      <input id="pr-reviewers" class="field__input" autocomplete="off" spellcheck="false" [value]="reviewers()" (input)="reviewers.set(text($event))" />
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!valid()">Push and create</button>
      </div>
    </form>
  `,
  styles: `
    .pr__body {
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PullRequestDialog {

  protected readonly options = inject<PullRequestOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<PullRequestChoice | null>>(DialogRef);

  protected readonly title = signal(this.options.title);
  protected readonly base = signal(this.options.base);
  protected readonly body = signal(this.options.body);
  protected readonly draft = signal(false);
  protected readonly labels = signal('');
  protected readonly reviewers = signal('');

  protected readonly valid = computed(() => this.title().trim() !== '' && this.base().trim() !== '' && this.base().trim() !== this.options.branch);

  protected text(event: Event): string {

    return inputValue(event);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.valid()) {
      this.ref.close({
        base: this.base().trim(),
        title: this.title().trim(),
        body: this.body().trim(),
        draft: this.draft(),
        labels: splitNames(this.labels()),
        reviewers: splitNames(this.reviewers()),
      });
    }
  }
}

/**
 * Vraagt de titel, de beschrijving en de basis van een pull of merge request.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askPullRequest(dialog: Dialog, options: PullRequestOptions): Promise<PullRequestChoice | null> {

  return (await openDialog<PullRequestChoice | null, PullRequestOptions>(dialog, PullRequestDialog, { data: options, ariaLabelledBy: 'pull-request-title' })) ?? null;
}
