import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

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
        <a class="issue-link" [href]="url" [title]="'Open ' + part.text + ' in the browser'" (click)="open($event, url)">{{ part.text }}</a>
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

  protected open(event: Event, url: string): void {

    event.preventDefault();
    event.stopPropagation();
    void this.backend.openUrl(url);
  }
}
