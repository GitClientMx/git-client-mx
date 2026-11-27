import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { IssueStore } from '../../core/state/issue-store';
import { Backend } from '../../core/wails/backend';
import { linkIssues } from '../issue-links';

/**
 * Tekst waarin verwijzingen naar issues (`#123`, `PROJ-45`) een link zijn naar de issue op de forge of de tracker. De
 * link opent in de browser, niet in de app. Zonder forge en zonder trackers is het gewone tekst.
 */
@Component({
  selector: 'app-linked-text',
  // Elke tag staat strak om zijn tekst: een spatie of regeleinde erbinnen zou als spatie in de tekst terechtkomen.
  template: `
    @for (part of parts(); track $index) {
      @if (part.url; as url) {
        <a
          class="issue-link"
          [href]="url"
          [title]="titles()[part.text] ?? 'Open ' + part.text + ' in the browser'"
          (click)="open($event, url)"
          (mouseenter)="describe(part.text)"
          (focus)="describe(part.text)"
          >{{ part.text }}</a
        >
      } @else {
        <ng-container>{{ part.text }}</ng-container>
      }
    }
  `,
  styles: `
    :host {
      white-space: pre-wrap;
    }

    .issue-link {
      color: var(--color-accent);
      cursor: pointer;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LinkedText {

  private readonly backend = inject(Backend);
  private readonly issues = inject(IssueStore);

  readonly text = input.required<string>();

  protected readonly parts = computed(() => linkIssues(this.text(), this.issues.config()));
  /** De tooltip per verwijzing, zodra de forge de titel gaf. */
  protected readonly titles = signal<Record<string, string>>({});

  /**
   * Vraagt de titel en de stand van `#123` bij de forge, of van `PROJ-45` bij de tracker, de eerste keer dat de muis erop
   * komt. Een tracker zonder API-koppeling houdt zijn gewone tooltip.
   */
  protected async describe(reference: string): Promise<void> {

    if (reference in this.titles()) {
      return;
    }

    const number = /^#(\d{1,9})$/.exec(reference)?.[1];
    const isKey = number === undefined && this.issues.readsTracker(reference);

    if (number === undefined && !isKey) {
      return;
    }

    const details = number === undefined ? await this.issues.trackerDetails(reference.toUpperCase()) : await this.issues.details(Number(number));

    if (details !== null) {
      const state = details.status === '' ? details.state : details.status;

      this.titles.update((titles) => ({ ...titles, [reference]: `${reference} ${details.title} (${state})` }));
    }
  }

  protected open(event: Event, url: string): void {

    event.preventDefault();
    event.stopPropagation();
    void this.backend.openUrl(url).catch(() => undefined);
  }
}
