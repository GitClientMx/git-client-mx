import { Dialog } from '@angular/cdk/dialog';
import { Component, computed, inject } from '@angular/core';

import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, PromptState, Terminal } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { DictateButton } from '../../shared/ui/dictate-button';
import { Icon } from '../../shared/ui/icon';
import { TerminalView } from './terminal-view';

/**
 * Het paneel onderin het venster met de terminals van de app: een tab per Claude Code die de
 * app zelf draait. Ingeklapt staan alleen de tabs er; de terminals blijven dan bestaan, zodat
 * hun scherm en scrollback niet verloren gaan.
 */
@Component({
  selector: 'app-terminal-panel',
  imports: [DictateButton, Icon, TerminalView],
  templateUrl: './terminal-panel.html',
  styleUrl: './terminal-panel.scss',
  host: { '[class.terminal-panel--closed]': '!store.open()' },
})
export class TerminalPanel {

  protected readonly store = inject(TerminalStore);
  protected readonly prompts = PromptState;
  private readonly dialog = inject(Dialog);
  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  /** Of er een draaiende terminal is om in te spreken: de actieve. */
  protected readonly canSpeak = computed(() => this.store.terminals().some((terminal) => terminal.id === this.store.active() && terminal.running));

  /**
   * Typt wat je inspreekt in de actieve terminal, zonder Enter: je leest het eerst na en drukt zelf
   * op Enter. Een opname die klaar is als de terminal intussen weg is, valt weg.
   */
  protected speak(text: string): void {

    const id = this.store.active();

    if (id !== null && this.canSpeak()) {
      this.store.write(id, text.trim());
    }
  }

  /** Opent het adres van een startcommando in de browser. */
  protected open(url: string): void {

    this.backend.openUrl(url).catch((error: unknown) => this.toasts.failure(toAppError(error)));
  }

  /** Sluit de tab; loopt Claude Code er nog, dan eerst vragen, want die stopt dan. */
  protected async close(terminal: Terminal): Promise<void> {

    // Een commando heeft geen gesprek dat verloren gaat: dat stopt zonder vraag.
    if (terminal.running && terminal.command === '' && !terminal.shell) {
      const ok = await confirm(this.dialog, {
        title: `Stop Claude Code in ${terminal.title}?`,
        message: 'Claude Code stops, together with everything it started, and the conversation in this terminal is gone. '
          + 'With claude --continue you can pick it up again in the worktree.',
        confirm: 'Stop and close',
        danger: true,
      });

      if (!ok) {
        return;
      }
    }

    await this.store.close(terminal.id);
  }
}
