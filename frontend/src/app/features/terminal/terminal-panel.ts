import { Dialog } from '@angular/cdk/dialog';
import { Component, computed, inject } from '@angular/core';

import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { AgentCleanup, Backend, PromptState, Terminal } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { DictateButton } from '../../shared/ui/dictate-button';
import { Icon } from '../../shared/ui/icon';
import { closeAgentQuestion } from './close-agent-question';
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
  private readonly worktrees = inject(WorktreeStore);
  /** De tabs waarvan het sluiten loopt: een tweede klik stelt de vraag niet nog eens. */
  private readonly closing = new Set<string>();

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

  /**
   * Sluit de tab. Bij Claude Code eerst vragen als die nog loopt, want die stopt dan, of als zijn worktree op te ruimen
   * is. Met het vinkje uit die vraag gaan ook de worktree en de branch weg.
   */
  protected async close(terminal: Terminal): Promise<void> {

    if (this.closing.has(terminal.id)) {
      return;
    }

    this.closing.add(terminal.id);

    try {
      await this.askAndClose(terminal);
    } finally {
      this.closing.delete(terminal.id);
    }
  }

  private async askAndClose(terminal: Terminal): Promise<void> {

    // Een commando of shell heeft geen gesprek dat verloren gaat en geen eigen worktree: dat stopt zonder vraag.
    if (terminal.command !== '' || terminal.shell) {
      await this.store.close(terminal.id);

      return;
    }

    const plan = await this.cleanupFor(terminal);

    if (!terminal.running && plan === null) {
      await this.store.close(terminal.id);

      return;
    }

    const question = closeAgentQuestion(terminal, plan);

    if (!(await confirm(this.dialog, question))) {
      return;
    }

    await this.store.close(terminal.id);

    // Bleef de tab, dan loopt Claude Code misschien nog: dan niets weghalen.
    if (plan !== null && question.checkbox?.value === true && !this.has(terminal.id)) {
      await this.cleanUp(plan);
    }
  }

  /** Wat er op te ruimen valt; `null` als er niets is of het niet te bepalen was. */
  private async cleanupFor(terminal: Terminal): Promise<AgentCleanup | null> {

    try {
      const plan = await this.backend.agentCleanup(terminal.id);

      return plan.name === '' ? null : plan;
    } catch (error) {
      this.toasts.failure(toAppError(error));

      return null;
    }
  }

  private async cleanUp(plan: AgentCleanup): Promise<void> {

    for (const id of plan.tabs.filter((tab) => this.has(tab))) {
      await this.store.close(id);
    }

    try {
      await this.backend.cleanUpAgent(plan);

      // Ging er een branch mee, dan meldt de undo-balk dat al, met Undo erbij.
      if (!plan.branch) {
        this.toasts.success(`Removed ${plan.name}.`);
      }
    } catch (error) {
      this.toasts.failure(toAppError(error));
    }

    await this.worktrees.load(true);
  }

  private has(id: string): boolean {

    return this.store.terminals().some((terminal) => terminal.id === id);
  }
}
