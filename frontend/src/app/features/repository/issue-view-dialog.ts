import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { IssueDetails, IssueItem } from '../../core/wails/backend';
import { Markdown } from '../../shared/markdown/markdown';
import { openDialog } from '../../shared/ui/open-dialog';
import { PluralPipe } from '../../shared/ui/plural-pipe';

/** Wat de dialoog nodig heeft: de regel uit de lijst, en de issue zoals de forge hem nu geeft (`null` als dat niet lukte). */
export interface IssueViewData {
  item: IssueItem;
  details: Promise<IssueDetails | null>;
}

/** Wat de gebruiker koos: de issue op de forge openen, sluiten, of er een agent op zetten. */
export type IssueViewChoice = { action: 'forge' } | { action: 'close' } | { action: 'agent'; issue: IssueDetails };

/**
 * Een issue lezen zonder de app te verlaten: de titel, wie hem opende en de beschrijving. Van hieruit kan een agent hem
 * oppakken (New agent, met de issue als opdracht), gaat hij dicht (Close issue…, met een bevestiging), of opent hij op de
 * forge, waar ook de reacties staan. De beschrijving is
 * van een derde: Markdown toont hem als tekst, zonder HTML of links uit te voeren.
 */
@Component({
  selector: 'app-issue-view-dialog',
  imports: [Markdown, PluralPipe],
  template: `
    <div class="dialog dialog--wide issue-view">
      <h2 id="issue-view-title" class="dialog__title">
        <span class="issue-view__number">#{{ issue().number }}</span>
        {{ issue().title }}
      </h2>
      <p class="issue-view__meta">
        @if (issue().state === 'closed') {
          <span class="issue-view__state issue-view__state--closed">Closed</span>
        } @else {
          <span class="issue-view__state issue-view__state--open">Open</span>
        }
        @if (issue().author) {
          · by {{ issue().author }}
        }
        @if (data.item.comments > 0) {
          · {{ data.item.comments | plural: 'comment' }} on the forge
        }
      </p>

      @switch (phase()) {
        @case ('loading') {
          <p class="dialog__message" role="status">Reading the issue…</p>
        }
        @case ('failed') {
          <p class="dialog__message" role="status">The description could not be read. Open the issue on the forge to see it.</p>
        }
        @default {
          @if (issue().body.trim() !== '') {
            <app-markdown class="issue-view__body selectable" [text]="issue().body" />
          } @else {
            <p class="dialog__message">No description.</p>
          }
        }
      }

      <div class="dialog__actions">
        @if (issue().state !== 'closed') {
          <button type="button" class="button issue-view__close" (click)="ref.close({ action: 'close' })">Close issue…</button>
        }
        <button type="button" class="button" (click)="ref.close(null)">Close</button>
        <button type="button" class="button" (click)="ref.close({ action: 'forge' })">Open on the forge</button>
        <button type="button" class="button button--primary" [disabled]="phase() === 'loading'" (click)="agent()">New agent from this issue…</button>
      </div>
    </div>
  `,
  styles: `
    // De beschrijving scrollt zelf; de titel en de knoppen blijven staan.
    .dialog {
      max-height: calc(100vh - 64px);
      overflow: hidden;
    }

    .issue-view {
      &__number {
        color: var(--color-text-muted);
        font-weight: 400;
      }

      &__meta {
        margin: 0;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
      }

      // Het woord zegt het; de kleur helpt alleen (docs/ONTWERPTAAL.md).
      &__state {
        font-weight: 600;

        &--open {
          color: var(--color-success);
        }

        &--closed {
          color: var(--color-text-muted);
        }
      }

      // Links, apart van de knoppen die de dialoog sluiten of verder gaan: deze verandert de issue op de forge.
      &__close {
        margin-right: auto;
      }

      &__body {
        min-height: 0;
        overflow: auto;
        padding: var(--space-2) var(--space-3);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm);
        background: var(--color-bg-subtle);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueViewDialog {

  protected readonly data = inject<IssueViewData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<IssueViewChoice | null>>(DialogRef);

  /** `undefined` zolang de forge nog niet antwoordde, `null` als het niet lukte. */
  private readonly loaded = signal<IssueDetails | null | undefined>(undefined);

  protected readonly phase = computed(() => {
    const loaded = this.loaded();

    return loaded === undefined ? 'loading' : loaded === null ? 'failed' : 'ready';
  });
  /** De issue van de forge; zolang die er niet is, of als hij niet te lezen was, wat de lijst al wist. */
  protected readonly issue = computed(() => this.loaded() ?? fromItem(this.data.item));

  constructor() {

    void this.data.details.then(
      (details) => this.loaded.set(details),
      () => this.loaded.set(null),
    );
  }

  /** Een agent kan ook zonder beschrijving: de opdracht heeft dan de titel en het adres, en de gebruiker vult aan. */
  protected agent(): void {

    this.ref.close({ action: 'agent', issue: this.issue() });
  }
}

/** Een issue uit wat de lijst al weet, zonder beschrijving. */
function fromItem(item: IssueItem): IssueDetails {

  return { supported: true, found: true, number: item.number, url: item.url, title: item.title, body: '', state: 'open', author: item.author };
}

/**
 * Toont een issue uit de lijst, met de beschrijving zodra de forge hem geeft.
 *
 * @returns wat de gebruiker koos, of `null` bij sluiten.
 */
export async function viewIssue(dialog: Dialog, item: IssueItem, details: Promise<IssueDetails | null>): Promise<IssueViewChoice | null> {

  return (await openDialog<IssueViewChoice | null, IssueViewData>(dialog, IssueViewDialog, { ariaLabelledBy: 'issue-view-title', data: { item, details } })) ?? null;
}
