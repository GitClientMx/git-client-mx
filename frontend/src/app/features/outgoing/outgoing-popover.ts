import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';

import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { Check } from './outgoing-summary';
import { OutgoingStore } from './outgoing-store';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Hoeveel commits het venster noemt; de rest staat op de pagina Outgoing. */
const SHOWN = 5;

/**
 * Het venster onder het aantal op Push (canvas D16): hoeveel commits er naar de upstream gaan, de nieuwste, en de
 * controles als chips. Daaronder pushen, of eerst alles bekijken op de pagina Outgoing.
 */
@Component({
  selector: 'app-outgoing-popover',
  imports: [ShortHashPipe],
  template: `
    <div class="pop" role="dialog" aria-label="What goes out">
      @if (store.error(); as failure) {
        <p class="pop__error" role="alert">{{ describe(failure) }}</p>
      } @else if (store.outgoing(); as out) {
        @if (out.commits.length === 0) {
          <p class="pop__empty">Nothing to push: {{ out.branch }} is even with {{ out.upstream || 'its remote' }}.</p>
        } @else {
          <div class="pop__head">
            <span class="pop__title">
              {{ count(out.commits.length) }} {{ out.commits.length === 1 ? 'goes' : 'go' }} to <span class="mono">{{ out.upstream }}</span>
            </span>
            <span class="pop__sub">
              {{ plural(out.files.length, 'file') }} · <span class="added">+{{ out.added.toLocaleString('en-US') }}</span>
              <span class="deleted">−{{ out.deleted.toLocaleString('en-US') }}</span>
            </span>
          </div>
          <ul class="pop__commits">
            @for (commit of out.commits.slice(0, shown); track commit.hash) {
              <li class="pop__commit">
                <span class="mono pop__hash">{{ commit.hash | shortHash }}</span>
                <span class="pop__subject" [title]="commit.subject">{{ commit.subject }}</span>
                <span class="pop__lines"><span class="added">+{{ commit.added }}</span> <span class="deleted">−{{ commit.deleted }}</span></span>
              </li>
            }
          </ul>
          @if (out.commits.length > shown) {
            <span class="pop__more">and {{ out.commits.length - shown }} more</span>
          }
          <div class="pop__chips">
            @for (check of chips(); track check.title) {
              <span class="chip" [class]="'chip chip--' + check.kind" [title]="check.detail">{{ check.kind === 'ok' ? '✓ ' : '' }}{{ check.title }}</span>
            }
          </div>
          <div class="pop__actions">
            <button type="button" class="button button--small button--primary" [disabled]="out.behind > 0" (click)="pushAll.emit()">
              Push {{ count(out.commits.length) }}
            </button>
            <button type="button" class="button button--small" (click)="review.emit()">Review before pushing…</button>
          </div>
        }
      } @else {
        <p class="pop__empty" role="status">Looking at what goes out…</p>
      }
    </div>
  `,
  styleUrl: './outgoing-popover.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OutgoingPopover {

  protected readonly store = inject(OutgoingStore);
  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly shown = SHOWN;

  readonly pushAll = output();
  readonly review = output();

  constructor() {

    void this.store.load();
  }

  protected count(n: number): string {

    return plural(n, 'commit');
  }

  /** De controles als chips: wat goed is kort, en alles wat aandacht vraagt. */
  protected chips(): Check[] {

    return this.store.checks().filter((check) => check.kind !== 'ok' || check.title === 'No secrets' || check.title === 'Fast-forward');
  }
}
