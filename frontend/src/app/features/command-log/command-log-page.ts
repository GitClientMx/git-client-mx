import { Clipboard } from '@angular/cdk/clipboard';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, inject, signal } from '@angular/core';

import { CommandLogStore } from '../../core/state/command-log-store';
import { CommandEntry } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';

/** Hoe vaak het log ververst terwijl de weergave open is. */
const REFRESH_MS = 2000;

/**
 * De weergave Command log: elke aanroep van git door de app, ook die van het achtergrondwerk, met
 * het volledige commando, de map, de duur en de exitcode. Bij een mislukte aanroep staan de eerste
 * regels van wat git zei erbij. Zo zie je welk commando bij een knop hoort, en welk commando faalde.
 */
@Component({
  selector: 'app-command-log-page',
  imports: [DatePipe, ErrorBanner, Icon, PluralPipe],
  templateUrl: './command-log-page.html',
  styleUrl: './command-log-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommandLogPage {

  protected readonly store = inject(CommandLogStore);
  private readonly clipboard = inject(Clipboard);

  protected readonly errorMessage = errorText(this.store.error);
  /** De regel die uitgeklapt is, op ID. */
  protected readonly expanded = signal<number | null>(null);

  constructor() {

    void this.store.load();
    const timer = setInterval(() => void this.store.load(), REFRESH_MS);
    inject(DestroyRef).onDestroy(() => clearInterval(timer));
  }

  protected onQuery(event: Event): void {

    this.store.query.set((event.target as HTMLInputElement).value);
  }

  protected toggle(entry: CommandEntry): void {

    this.expanded.update((current) => (current === entry.id ? null : entry.id));
  }

  protected copy(entry: CommandEntry): void {

    this.clipboard.copy(entry.command);
  }

  protected duration(entry: CommandEntry): string {

    return entry.durationMs >= 1000 ? `${(entry.durationMs / 1000).toFixed(1)} s` : `${entry.durationMs} ms`;
  }
}
