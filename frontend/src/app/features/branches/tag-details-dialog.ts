import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, Signature, TagDetails } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { SignatureMark, signatureLabel } from '../history/signature-mark';
import { explanation } from '../history/signature-details';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Welke tag de dialoog toont. */
export interface TagDetailsOptions {
  name: string;
}

/** De naam van het formaat van een handtekening, zoals de gebruiker hem kent. */
function formatName(format: string): string {

  return format === 'ssh' ? 'SSH' : format === 'x509' ? 'X.509' : 'OpenPGP';
}

/**
 * De details van een tag: de commit, het volledige bericht, wie hem maakte en wanneer, en bij een
 * ondertekende tag de handtekening met de uitslag van de controle. Een lichte tag heeft geen
 * bericht en geen tagger; dat staat er dan ook zo.
 */
@Component({
  selector: 'app-tag-details-dialog',
  imports: [DatePipe, SignatureMark, ShortHashPipe],
  template: `
    <div class="dialog dialog--wide">
      <h2 id="tag-details-title" class="dialog__title">Tag {{ options.name }}</h2>
      @if (problem(); as text) {
        <p class="dialog__message" role="alert">{{ text }}</p>
      } @else if (details(); as tag) {
        <dl class="tag">
          <dt>Commit</dt>
          <dd>
            <span class="mono selectable">{{ tag.commit | shortHash }}</span> {{ tag.subject }}
          </dd>
          <dt>Type</dt>
          <dd>{{ tag.annotated ? 'Annotated' : 'Lightweight: no message and no tagger' }}</dd>
          @if (tag.annotated) {
            <dt>Tagger</dt>
            <dd>
              {{ tag.taggerName }}
              @if (tag.taggerEmail !== '') {
                <span class="tag__muted selectable">&lt;{{ tag.taggerEmail }}&gt;</span>
              }
              <span class="tag__muted">{{ tag.taggerTime | date: 'd MMM y, HH:mm' }}</span>
            </dd>
            <dt>Message</dt>
            <dd class="tag__message selectable">{{ tag.message }}</dd>
          }
          <dt>Signature</dt>
          <dd>
            @if (tag.signed === '') {
              Not signed.
            } @else if (signature(); as sig) {
              <span class="tag__title">
                <app-signature-mark [signature]="sig" [size]="14" />
                {{ label() }}
              </span>
              <span class="tag__muted">{{ explanation() }}</span>
            } @else {
              Signed ({{ format() }}); checking…
            }
          </dd>
          @if (signature(); as sig) {
            <dt>Format</dt>
            <dd>{{ format() }}</dd>
            @if (sig.signer !== '') {
              <dt>Signer</dt>
              <dd class="selectable">{{ sig.signer }}</dd>
            }
            @if (sig.key !== '') {
              <dt>Key</dt>
              <dd>
                <span class="mono selectable">{{ sig.key }}</span>
              </dd>
            }
            <dt>Your key</dt>
            <dd>{{ sig.ownKey !== '' ? 'Yes, ' + sig.ownKey + ' in ~/.ssh' : 'No' }}</dd>
          }
        </dl>
      } @else {
        <p class="dialog__message">Loading…</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .tag {
      display: grid;
      grid-template-columns: max-content 1fr;
      gap: var(--space-1) var(--space-3);
      margin: 0;
      font-size: var(--font-size-sm);

      dt {
        color: var(--color-text-muted);
      }

      dd {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        margin: 0;
        min-width: 0;
        overflow-wrap: anywhere;
      }

      &__title {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        font-weight: 600;
      }

      &__muted {
        color: var(--color-text-muted);
      }

      &__message {
        white-space: pre-wrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TagDetailsDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly options = inject<TagDetailsOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly details = signal<TagDetails | null>(null);
  protected readonly signature = signal<Signature | null>(null);
  protected readonly problem = signal('');

  protected readonly label = computed(() => {
    const signature = this.signature();

    return signature === null ? '' : signatureLabel(signature);
  });
  protected readonly explanation = computed(() => {
    const signature = this.signature();

    return signature === null ? '' : explanation(signature, 'tag');
  });
  protected readonly format = computed(() => formatName(this.signature()?.format ?? this.details()?.signed ?? ''));

  constructor() {

    void this.load();
  }

  private async load(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const details = await this.backend.tagDetails(root, this.options.name);

      this.details.set(details);

      if (details.signed !== '') {
        // Start ssh-keygen of gpg; een fout geeft geen uitslag, dan blijft het bij "checking…".
        this.signature.set((await this.backend.tagSignatures(root, [details.name]))[details.name] ?? null);
      }
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }
}

/** Toont de details van een tag. */
export async function showTagDetails(dialog: Dialog, name: string): Promise<void> {

  await openDialog<void, TagDetailsOptions>(dialog, TagDetailsDialog, { data: { name }, ariaLabelledBy: 'tag-details-title' });
}
