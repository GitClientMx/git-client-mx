import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';

import { HistoryStore } from '../../core/state/history-store';
import { HistoryQuery } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { Splitter } from '../../shared/ui/splitter';
import { CommitDetailsView } from './commit-details';
import { CommitList } from './commit-list';

const LIST_HEIGHT_KEY = 'history-list-height';
const DETAILS_WIDTH_KEY = 'history-details-width';

/** Zo lang na de laatste toetsaanslag wordt er pas gezocht. */
const SEARCH_DELAY = 300;

type SearchField = keyof Pick<HistoryQuery, 'text' | 'author' | 'path'>;

/**
 * De weergave Historie: boven de commits met graph, onder de gekozen commit met zijn bestanden en
 * de diff van het gekozen bestand.
 */
@Component({
  selector: 'app-history-page',
  imports: [CommitList, CommitDetailsView, DiffPanel, Splitter],
  templateUrl: './history-page.html',
  styleUrl: './history-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--list-height.px]': 'listHeight()',
    '[style.--details-width.px]': 'detailsWidth()',
  },
})
export class HistoryPage {

  protected readonly store = inject(HistoryStore);

  protected readonly listHeight = signal(Number(read(LIST_HEIGHT_KEY)) || 360);
  protected readonly detailsWidth = signal(Number(read(DETAILS_WIDTH_KEY)) || 380);

  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly detailsErrorMessage = computed(() => {
    const error = this.store.detailsError();

    return error === null ? null : describeError(error);
  });
  protected readonly diffLabel = computed(() => this.store.selected()?.slice(0, 7) ?? '');

  private readonly timers = new Map<SearchField, ReturnType<typeof setTimeout>>();

  constructor() {

    this.store.activate();

    effect(() => write(LIST_HEIGHT_KEY, String(this.listHeight())));
    effect(() => write(DETAILS_WIDTH_KEY, String(this.detailsWidth())));

    inject(DestroyRef).onDestroy(() => this.timers.forEach((timer) => clearTimeout(timer)));
  }

  protected toggleAll(): void {

    this.store.setQuery({ all: !this.store.query().all });
  }

  /** Zoekt pas als er even niet getypt wordt, anders draait git bij elke letter. */
  protected onSearch(field: SearchField, event: Event): void {

    const value = (event.target as HTMLInputElement).value.trim();

    clearTimeout(this.timers.get(field));
    this.timers.set(
      field,
      setTimeout(() => this.store.setQuery({ [field]: value }), SEARCH_DELAY),
    );
  }

  protected select(hash: string): void {

    void this.store.select(hash);
  }

  protected loadMore(): void {

    void this.store.loadMore();
  }
}

function read(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
