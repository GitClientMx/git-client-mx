import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, SigningInfo, SigningMethod } from '../../core/wails/backend';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** Waar de tag op komt. */
export interface CreateTagOptions {
  /** De korte hash van de commit. */
  commit: string;
}

/** Wat de gebruiker koos; de hash van de commit voegt de aanroeper toe. */
export interface CreateTagResult {
  name: string;
  /** Leeg is een lichte tag; met tekst een geannoteerde. */
  message: string;
  sign: boolean;
}

/**
 * Kan er een tag ondertekend worden? Dat hoeft commit.gpgsign niet aan te hebben: git ondertekent een
 * tag met `-s` zodra er een sleutel is (`user.signingkey`) en, bij SSH, die sleutel te lezen is.
 */
export function canSignTags(info: SigningInfo): boolean {

  return info.effective.key !== '' && (info.effective.format !== 'ssh' || info.keyProblem === '');
}

/**
 * Vraagt hoe een tag moet worden: naam, eventueel een bericht (dan is hij geannoteerd) en eventueel
 * een handtekening. Het vinkje om te ondertekenen staat alleen als er een sleutel is ingesteld, en
 * staat standaard aan als de gebruiker zijn commits al ondertekent.
 */
@Component({
  selector: 'app-create-tag-dialog',
  template: `
    <form class="dialog dialog--narrow" (submit)="submit($event)">
      <h2 id="create-tag-title" class="dialog__title">Create tag at {{ options.commit }}</h2>
      <label class="dialog__hint" for="tag-name">Name</label>
      <input id="tag-name" class="field__input" autocomplete="off" spellcheck="false" cdkFocusInitial [value]="name()" (input)="name.set(text($event))" />
      <p class="dialog__hint">For example v1.2.0.</p>
      <label class="dialog__hint" for="tag-message">Message{{ sign() ? '' : ' (optional)' }}</label>
      <textarea id="tag-message" class="field__input tag__message" rows="3" spellcheck="true" [value]="message()" (input)="message.set(text($event))"></textarea>
      <p class="dialog__hint">With a message the tag is annotated: it keeps who made it and when.</p>
      @if (canSign()) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="sign()" (change)="sign.set($any($event.target).checked)" />
          {{ signLabel() }}
        </label>
      } @else if (signing() !== null) {
        <p class="dialog__hint">To sign tags, choose a signing key under Settings › Credentials › Commit signing.</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!valid()">Create</button>
      </div>
    </form>
  `,
  styles: `
    .tag__message {
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CreateTagDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly options = inject<CreateTagOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<CreateTagResult | null>>(DialogRef);

  protected readonly name = signal('');
  protected readonly message = signal('');
  protected readonly sign = signal(false);
  /** De instellingen voor ondertekenen; `null` zolang ze nog niet binnen zijn, of als ze niet te lezen zijn. */
  protected readonly signing = signal<SigningInfo | null>(null);

  protected readonly canSign = computed(() => {
    const info = this.signing();

    return info !== null && canSignTags(info);
  });

  protected readonly signLabel = computed(() => {
    const info = this.signing();

    return info !== null && info.effective.format === 'ssh' && info.keyName !== '' ? `Sign with your SSH key "${info.keyName}"` : 'Sign the tag';
  });

  /** Een naam is genoeg; een ondertekende tag heeft ook een bericht. */
  protected readonly valid = computed(() => this.name().trim() !== '' && (!this.sign() || this.message().trim() !== ''));

  constructor() {

    void this.loadSigning();
  }

  protected text(event: Event): string {

    return inputValue(event);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.valid()) {
      this.ref.close({ name: this.name().trim(), message: this.message().trim(), sign: this.sign() });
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
      // Zonder de instellingen kan er niet ondertekend worden; een lichte of geannoteerde tag kan wel.
    }
  }
}

/**
 * Vraagt hoe een tag moet worden.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askCreateTag(dialog: Dialog, options: CreateTagOptions): Promise<CreateTagResult | null> {

  return (await openDialog<CreateTagResult | null, CreateTagOptions>(dialog, CreateTagDialog, { data: options, ariaLabelledBy: 'create-tag-title' })) ?? null;
}
