import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, CIState, ReleaseBump, ReleasePlan, SigningInfo, SigningMethod } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { canSignTags } from '../history/create-tag-dialog';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Wat de gebruiker koos. */
export interface ReleaseChoice {
  tag: string;
  message: string;
  sign: boolean;
  /** De notes van agents meepushen en hun vragen in de release-notes zetten. */
  shareNotes: boolean;
}

/**
 * Release…: de volgende versie, de notes vooraf, en wat er mis kan zijn (CI die faalt of nog loopt,
 * een commit die nog niet op de remote staat, ongecommitte wijzigingen). De knop maakt de tag en
 * pusht hem; dat laat zich niet ongedaan maken, dus het staat er duidelijk bij.
 */
@Component({
  selector: 'app-release-dialog',
  imports: [InputText, ChangedChecked, ShortHashPipe],
  template: `
    <form class="dialog dialog--wide" (submit)="submit($event)">
      <h2 id="release-title" class="dialog__title">Release {{ plan.branch }}</h2>
      <p class="dialog__hint">
        @if (plan.previous) {
          {{ plan.since }} {{ plan.since === 1 ? 'commit' : 'commits' }} since <span class="mono">{{ plan.previous }}</span>.
        } @else {
          This is the first release.
        }
      </p>

      @if (plan.since === 0 && plan.previous) {
        <p class="release__warning" role="alert">Nothing changed since {{ plan.previous }}: this release would be the same code.</p>
      }
      @if (plan.ci === ci.CIFailed) {
        <p class="release__warning" role="alert">CI failed on this commit. Releasing it means shipping a build that does not pass.</p>
      } @else if (plan.ci === ci.CIRunning) {
        <p class="release__warning" role="status">CI is still running on this commit.</p>
      } @else if (plan.ci === ci.CIPassed) {
        <p class="release__ok" role="status">CI passed on this commit.</p>
      } @else if (!plan.published) {
        <p class="release__warning" role="status">This commit is not on the remote yet. It is pushed together with the tag, and CI has not seen it.</p>
      }
      @if (plan.dirty) {
        <p class="release__warning" role="status">You have uncommitted changes. They are not part of the release.</p>
      }

      <fieldset class="release__bumps">
        <legend class="dialog__hint">Next version</legend>
        @for (option of plan.options; track option.bump) {
          <label class="release__bump">
            <input type="radio" name="bump" [checked]="tag() === option.tag" (change)="choose(option.tag)" />
            {{ option.bump }} <span class="mono">{{ option.tag }}</span>
          </label>
        }
      </fieldset>

      <label class="dialog__hint" for="release-tag">Tag</label>
      <input id="release-tag" class="field__input mono" autocomplete="off" spellcheck="false" cdkFocusInitial [value]="tag()" (appInput)="setTag($event)" />
      <label class="dialog__hint" for="release-message">Message</label>
      <textarea id="release-message" class="field__input release__message" rows="2" spellcheck="true" [value]="message()" (appInput)="editMessage($event)"></textarea>

      @if (plan.questions > 0 || plan.shareNotes) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="shareNotes()" (appChecked)="shareNotes.set($event)" />
          Add the questions agents worked on to the release notes ({{ plan.questions }}), and push the notes they are kept in
        </label>
        @if (shareNotes()) {
          <p class="release__warning" role="note">
            The questions are pushed to <span class="mono">{{ plan.remote || 'the remote' }}</span> as <span class="mono">refs/notes/agents</span> and
            appear on the release page. Anyone who can read the repository can read them. Read them below first.
          </p>
        }
      }
      <p class="dialog__hint">Release notes, as the release workflow builds them:</p>
      <pre class="release__notes selectable" tabindex="0">{{ shareNotes() ? plan.notesWithQuestions : plan.notes }}</pre>

      @if (canSign()) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="sign()" (appChecked)="sign.set($event)" />
          {{ signLabel() }}
        </label>
      }
      <p class="dialog__hint">
        The tag is created on <span class="mono">{{ plan.commit | shortHash }}</span> and pushed to
        <span class="mono">{{ plan.remote || 'the remote' }}</span>. A pushed tag cannot be undone from the app.
      </p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!valid()">Create tag and push</button>
      </div>
    </form>
  `,
  styles: `
    .release__bumps {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-3);
      margin: 0;
      padding: 0;
      border: 0;
    }

    .release__bump {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
    }

    .release__message {
      resize: vertical;
    }

    .release__notes {
      max-height: 200px;
      margin: 0;
      padding: var(--space-2);
      overflow: auto;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg-subtle);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
    }

    .release__warning {
      margin: 0;
      color: var(--color-warning);
    }

    .release__ok {
      margin: 0;
      color: var(--color-success);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReleaseDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly plan = inject<ReleasePlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<ReleaseChoice | null>>(DialogRef);
  protected readonly ci = CIState;

  /** De minor-versie is het voorstel: een patch is zelden wat een release rechtvaardigt. */
  protected readonly tag = signal(this.plan.options.find((option) => option.bump === ReleaseBump.BumpMinor)?.tag ?? this.plan.options[0]?.tag ?? '');
  protected readonly message = signal('');
  protected readonly sign = signal(false);
  /** Standaard uit, tenzij de gebruiker het voor deze repository eerder koos. */
  protected readonly shareNotes = signal(this.plan.shareNotes);
  private readonly signing = signal<SigningInfo | null>(null);
  /** Het bericht volgt de tag zolang de gebruiker het niet zelf veranderde. */
  private messageEdited = false;

  protected readonly canSign = computed(() => {
    const info = this.signing();

    return info !== null && canSignTags(info);
  });
  protected readonly signLabel = computed(() => {
    const info = this.signing();

    return info !== null && info.effective.format === 'ssh' && info.keyName !== '' ? `Sign with your SSH key "${info.keyName}"` : 'Sign the tag';
  });
  protected readonly valid = computed(() => this.tag().trim() !== '' && this.message().trim() !== '');

  constructor() {

    this.message.set(`Release ${this.tag()}`);
    void this.loadSigning();
  }

  protected editMessage(message: string): void {

    this.messageEdited = true;
    this.message.set(message);
  }

  protected choose(tag: string): void {

    this.setTag(tag);
  }

  protected setTag(tag: string): void {

    this.tag.set(tag);

    if (!this.messageEdited) {
      this.message.set(`Release ${tag}`);
    }
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.valid()) {
      this.ref.close({ tag: this.tag().trim(), message: this.message().trim(), sign: this.sign(), shareNotes: this.shareNotes() });
    }
  }

  private async loadSigning(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const info = await this.backend.signing(root);

      this.signing.set(info);
      this.sign.set(canSignTags(info) && info.method !== SigningMethod.SigningOff);
    } catch {
      // Zonder de instellingen is er geen ondertekening; een geannoteerde tag kan wel.
    }
  }
}

/**
 * Toont het plan van een release.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askRelease(dialog: Dialog, plan: ReleasePlan): Promise<ReleaseChoice | null> {

  return (await openDialog<ReleaseChoice | null, ReleasePlan>(dialog, ReleaseDialog, { data: plan, ariaLabelledBy: 'release-title' })) ?? null;
}
