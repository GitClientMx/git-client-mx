import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { AgentCleanup, Terminal } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { blockedReason, cleanupLosses, worktreePlace } from './close-agent-question';

/** Wat de dialoog krijgt: de terminal van de agent, en wat er op te ruimen valt (`null`: niets). */
export interface CloseAgentData {
  terminal: Terminal;
  plan: AgentCleanup | null;
}

/** Wat de gebruiker koos: de worktree houden of opruimen. */
export type CloseAgentChoice = 'keep' | 'remove';

/**
 * De vraag bij het sluiten van de tab van een agent (canvas D45): twee kaarten, de worktree houden (standaard) of opruimen,
 * met in de opruimkaart wat er meegaat. Kan opruimen nu niet, dan staat de kaart grijs met de reden. De knop zegt wat er
 * gebeurt.
 */
@Component({
  selector: 'app-close-agent-dialog',
  imports: [Icon],
  templateUrl: './close-agent-dialog.html',
  styleUrl: './close-agent-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CloseAgentDialog {

  protected readonly data = inject<CloseAgentData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<CloseAgentChoice | null>>(DialogRef);
  protected readonly plural = plural;

  protected readonly terminal = this.data.terminal;
  protected readonly plan = this.data.plan;
  protected readonly blocked = this.plan === null ? null : blockedReason(this.plan);
  protected readonly losses = this.plan === null ? [] : cleanupLosses(this.plan);
  protected readonly place = this.plan === null ? '' : worktreePlace(this.plan);
  /** Houden is de standaard: opruimen kiest de gebruiker zelf. */
  protected readonly choice = signal<CloseAgentChoice>('keep');

  protected readonly removeLabel = this.plan?.branch ? `Remove the worktree and delete ${this.plan.branch}` : 'Remove the worktree';
  protected readonly keepText = this.plan?.branch
    ? `${this.plan.branch} and its files stay. You can continue later, review it, or merge it.`
    : 'The worktree and its files stay. You can continue later.';

  protected buttonLabel(): string {

    const remove = this.choice() === 'remove';

    if (this.terminal.running) {
      return this.plan === null || this.blocked !== null ? 'Stop and close' : remove ? 'Stop and remove' : 'Stop and keep';
    }

    return remove ? 'Close and remove' : 'Close tab';
  }

  /** Rood bij opruimen, en bij het stoppen van een agent zonder keuze voor de worktree. */
  protected danger(): boolean {

    return this.choice() === 'remove' || (this.terminal.running && (this.plan === null || this.blocked !== null));
  }

  protected confirm(): void {

    this.ref.close(this.plan !== null && this.blocked === null ? this.choice() : 'keep');
  }
}

/**
 * Vraagt of de tab van een agent dicht mag, en of zijn worktree mee weg moet.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askCloseAgent(dialog: Dialog, terminal: Terminal, plan: AgentCleanup | null): Promise<CloseAgentChoice | null> {

  return (await openDialog<CloseAgentChoice | null, CloseAgentData>(dialog, CloseAgentDialog, {
    data: { terminal, plan },
    role: 'alertdialog',
    ariaLabelledBy: 'close-agent-title',
    ariaDescribedBy: 'close-agent-message',
  })) ?? null;
}
