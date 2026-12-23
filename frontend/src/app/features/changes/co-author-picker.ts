import { ChangeDetectionStrategy, Component, computed, effect, inject, model, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { CoAuthorEntry, formatCoAuthor, parseCoAuthor } from '../../shared/co-authors';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { CoAuthorSuggestions } from './recent-co-authors';

/**
 * De mede-auteurs van de commit die je maakt, als chips met een veld eronder: typ `Naam <adres>` of kies uit eerder gekozen
 * en wie recent committe (`CoAuthorSuggestions`). Ze komen als trailer Co-authored-by onder het bericht. `authors` is de
 * lijst, in twee richtingen gebonden.
 */
@Component({
  selector: 'app-co-author-picker',
  imports: [Icon, InputText],
  template: `
    @if (authors().length > 0) {
      <ul class="coauthors">
        @for (author of authors(); track author.email) {
          <li class="coauthors__item">
            <span class="coauthors__text" [title]="formatCoAuthor(author)">{{ author.name }}</span>
            <button type="button" class="coauthors__remove" [attr.aria-label]="'Remove ' + author.name" (click)="remove(author)">
              <app-icon name="close" [size]="12" />
            </button>
          </li>
        }
      </ul>
    }

    <div class="coauthors__add">
      <input
        class="coauthors__input"
        type="text"
        list="commit-coauthor-options"
        placeholder="Name <email> or pick from the list"
        aria-label="Add a co-author"
        [value]="text()"
        (appInput)="onInput($event)"
        (keydown)="onKeydown($event)"
      />
      <datalist id="commit-coauthor-options">
        @for (option of options(); track option.email) {
          <option [value]="formatCoAuthor(option)"></option>
        }
      </datalist>
      <button type="button" class="button button--small" [disabled]="text().trim() === ''" (click)="add()">Add</button>
    </div>

    @if (problem(); as message) {
      <p class="problem" role="alert">{{ message }}</p>
    } @else if (authors().length > 0) {
      <p class="hint">Added to the message as Co-authored-by lines.</p>
    }
  `,
  styleUrl: './co-author-picker.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CoAuthorPicker {

  private readonly suggestions = inject(CoAuthorSuggestions);

  readonly authors = model<CoAuthorEntry[]>([]);

  protected readonly text = signal('');
  protected readonly problem = signal('');
  protected readonly formatCoAuthor = formatCoAuthor;

  /** Keuzes voor het veld, zonder wie al in de lijst staat. */
  protected readonly options = computed(() => {
    const chosen = new Set(this.authors().map((author) => author.email.toLowerCase()));

    return this.suggestions.all().filter((author) => !chosen.has(author.email.toLowerCase()));
  });

  constructor() {

    const repositories = inject(RepositoryStore);

    effect(() => {
      repositories.root();
      untracked(() => void this.suggestions.load());
    });
  }

  /** Zet wat in het veld staat in de lijst. */
  /** Leegt het veld en de melding, zoals na een commit. */
  clear(): void {

    this.text.set('');
    this.problem.set('');
  }

  protected add(): void {

    const text = this.text().trim();

    if (text === '') {
      return;
    }

    const author = parseCoAuthor(text, this.options());

    if (author === null) {
      this.problem.set('Use the form Name <email@example.org>, or pick someone from the list.');

      return;
    }

    this.problem.set('');
    this.text.set('');

    if (!this.authors().some((existing) => existing.email.toLowerCase() === author.email.toLowerCase())) {
      this.authors.update((list) => [...list, author]);
    }
  }

  protected remove(author: CoAuthorEntry): void {

    this.authors.update((list) => list.filter((existing) => existing !== author));
  }

  protected onInput(value: string): void {

    this.text.set(value);
    this.problem.set('');
  }

  protected onKeydown(event: KeyboardEvent): void {

    if (event.key === 'Enter' && !event.ctrlKey && !event.metaKey) {
      event.preventDefault();
      this.add();
    }
  }
}
