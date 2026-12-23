import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, RoundTestSetup } from '../../core/wails/backend';
import { prompt } from '../../shared/ui/prompt-dialog';
import { distroChoices } from './merge-queue-text';

/** Wat een ronde draait zonder eigen commando, voor de hint van de dialoog. */
export function roundDefaultText(setup: RoundTestSetup): string {

  if (setup.queueCommand === '') {
    return 'Empty: the tests that touch the change, and nothing when there are none (the merge queue has no test command).';
  }

  const queueWsl = setup.queueWSL ? ', also though the merge queue tests in WSL' : '';

  return `Empty: the tests that touch the change, and otherwise the test command of the merge queue, "${setup.queueCommand}", on this computer${queueWsl}.`;
}

/**
 * Het eigen testcommando voor de rondes (ROADMAP 115 en 116): wat Test after each turn en Test now in de worktree van de agent
 * draaien, in plaats van de geraakte tests en het commando van de merge-wachtrij. Op deze computer of in WSL; nooit vanzelf in
 * WSL omdat de wachtrij daar test, want een ronde deelt node_modules met de agent.
 */
@Injectable({ providedIn: 'root' })
export class RoundTestCommandActions {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  private readonly queue = inject(MergeQueueStore);

  /** Vraagt het commando voor de repository van `root` en bewaart het. Zegt of er iets bewaard is. */
  async edit(root: string): Promise<boolean> {

    let setup: RoundTestSetup;

    try {
      setup = await this.backend.roundTestCommand(root);
    } catch (error) {
      this.toasts.error(toAppError(error).message);

      return false;
    }

    const available = setup.wslSupported ? await this.queue.wslDistributions() : null;
    // Alleen aanbieden als WSL er is; staat het al aan, dan blijft het vinkje om het uit te zetten.
    const wsl = available !== null && ((available.error === '' && available.distributions.length > 0) || setup.wsl) ? available : null;
    let wslHint = '';

    if (wsl !== null) {
      wslHint = 'Run in WSL runs it on Linux, in a login shell in the worktree itself. '
        + 'A round shares node_modules with the agent, so an install in WSL replaces its Windows packages with Linux ones. '
        + (wsl.error === '' ? '' : `WSL is not available now: ${wsl.error}. `);
    }

    const result = await prompt(this.dialog, {
      title: 'Test command for rounds',
      label: 'Command',
      value: setup.command,
      confirm: 'Save',
      command: true,
      optional: true,
      hint: 'Runs after each turn of an agent and with Test now, in the worktree of the agent, before the tests that touch the change '
        + 'and the test command of the merge queue. "npm ci" is left out when the worktree has node_modules. '
        + wslHint
        + 'It is stored in the app, not in the repository, and does not change the merge queue. '
        + roundDefaultText(setup),
      checkbox: wsl === null ? undefined : { label: 'Run in WSL', value: setup.wsl },
      select: wsl === null ? undefined : {
        label: 'WSL distribution',
        options: distroChoices(wsl.distributions, setup.distro),
        value: setup.distro,
        whenChecked: true,
      },
    });

    if (result === null) {
      return false;
    }

    const inWsl = wsl !== null && result.checked;

    try {
      await this.backend.setRoundTestCommand(root, result.value, inWsl, inWsl ? result.selected : '');
    } catch (error) {
      this.toasts.error(toAppError(error).message);

      return false;
    }

    this.toasts.success(result.value.trim() === '' ? 'Rounds run the default tests again.' : 'Saved the test command for rounds.');

    return true;
  }
}
