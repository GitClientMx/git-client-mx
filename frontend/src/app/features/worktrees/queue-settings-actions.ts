import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { ToastStore } from '../../core/state/toast-store';
import { SemanticWarning } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { distroChoices } from './merge-queue-text';
import { listText } from '../../shared/format';
import { CopyText } from '../../shared/ui/copy-text';

/** Het aantal pogingen dat het veld voorstelt, en het hoogste dat Go toelaat (`MaxAutoFeedback`). */
const DEFAULT_AUTO_FEEDBACK = 2;
const MAX_AUTO_FEEDBACK = 10;

/**
 * De instellingen van de merge-wachtrij en de semantische controle in de cockpit: testcommando, WSL, controlecommando,
 * de aan/uit-keuzes van de rij en wat er na een botsing tussen twee agents gebeurt.
 */
@Injectable({ providedIn: 'root' })
export class QueueSettingsActions {

  private readonly copyText = inject(CopyText);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly semantic = inject(SemanticStore);

  /**
   * Biedt één keer aan de tests van deze repository in WSL te draaien, want daar duurt de suite
   * ruim twee minuten tegen veel langer in cmd.exe. Alleen op Windows, met een testcommando, als WSL
   * bruikbaar is en de gebruiker er nog niet over besliste: Ja zet Run in WSL aan, Nee wordt onthouden.
   * Er gebeurt nooit iets zonder klik.
   */
  async offerWsl(): Promise<void> {

    const environment = this.queue.testEnvironment();

    if (!this.queue.wslSupported() || this.queue.testCommand() === '' || environment.wsl || environment.declined) {
      return;
    }

    const wsl = await this.queue.wslDistributions();

    if (wsl.error !== '' || wsl.distributions.length === 0) {
      return;
    }

    const accepted = await confirm(this.dialog, {
      title: 'Run tests in WSL (faster)?',
      message: 'The test command of the merge queue runs in cmd.exe now. In WSL it runs on Linux, which is much faster for most test suites: '
        + 'in a login shell of your default distribution, in a checkout with LF line endings and without your git config.\n\n'
        + 'Cancel keeps cmd.exe and this question will not come back. You can still switch it on under Test command.',
      confirm: 'Run in WSL',
    });

    await this.queue.setTestEnvironment(accepted ? { wsl: true, distro: '', declined: false } : { wsl: false, distro: '', declined: true });
  }

  /**
   * Vraagt het testcommando van de merge-wachtrij voor deze repository. Is er nog geen, dan staat
   * er een voorstel uit de projectbestanden in het veld; opslaan blijft aan de gebruiker. Op
   * Windows kan het ook in WSL draaien, met een keuze voor de distributie; elders is die keuze er niet.
   */
  async editTestCommand(): Promise<void> {

    const current = this.queue.testCommand();
    const environment = this.queue.testEnvironment();
    const wsl = this.queue.wslSupported() ? await this.queue.wslDistributions() : null;
    const suggestion = current === '' ? await this.queue.suggestTestCommand() : null;
    const suggested = suggestion?.command ? `Suggested from ${listText(suggestion.from)}: check it before you save. ` : '';
    let wslHint = '';

    if (wsl !== null) {
      wslHint = 'With Run in WSL it runs on Linux instead of in cmd.exe: in a login shell (sh -l) of the distribution, '
        + 'in a checkout with LF line endings and without your git config. '
        + (wsl.error === '' ? '' : `WSL is not available now: ${wsl.error}. `);
    }

    const result = await prompt(this.dialog, {
      title: 'Test command for the merge queue',
      label: 'Command',
      value: current || suggestion?.command,
      confirm: 'Save',
      command: true,
      optional: true,
      hint: suggested
        + 'Runs in a fresh checkout of every trial merge, like CI, with CI=true: install dependencies first, for example "npm ci && npm test". '
        + wslHint
        + 'It is stored in the app, not in the repository. Leave it empty for no tests.',
      checkbox: wsl === null ? undefined : { label: 'Run in WSL', value: environment.wsl },
      select: wsl === null ? undefined : {
        label: 'WSL distribution',
        options: distroChoices(wsl.distributions, environment.distro),
        value: environment.distro,
        whenChecked: true,
      },
    });

    if (result === null) {
      return;
    }

    // Eerst waar het draait, dan het commando. Beide laten opnieuw beginnen wat klaarstond; een proef
    // die tussendoor startte, telt niet (zie generation in merge_queue.go).
    const chosen = { wsl: wsl !== null && result.checked, distro: wsl !== null && result.checked ? result.selected : '', declined: environment.declined && !(wsl !== null && result.checked) };

    if (chosen.wsl !== environment.wsl || chosen.distro !== environment.distro) {
      if (!(await this.queue.setTestEnvironment(chosen))) {
        return;
      }
    }

    if ((await this.queue.setTestCommand(result.value)) && wsl !== null && !result.checked && result.value.trim() !== '') {
      await this.offerWsl();
    }
  }

  /**
   * Vraagt het controlecommando van de semantische controle (81): wat de app op de achtergrond draait
   * op een proef-merge van twee agent-branches. Alleen bouwen of type-check, geen tests. Leeg zet de
   * controle uit.
   */
  async editBuildCommand(): Promise<void> {

    const current = this.semantic.command();
    const suggestion = current === '' ? await this.semantic.suggestCommand() : '';
    const suggested = suggestion === '' ? '' : 'Suggested from the project files: check it before you save. ';

    const result = await prompt(this.dialog, {
      title: 'Build check for pairs of agents',
      label: 'Command',
      value: current || suggestion,
      confirm: 'Save',
      command: true,
      optional: true,
      checkbox: { label: 'Also run the tests of the merge queue after it (slower)', value: this.semantic.withTests() },
      hint: suggested + 'Runs in the background in a fresh checkout of a trial merge of two open agent branches that merge cleanly, '
        + 'after a commit on one of them, to warn when they cannot build together. Use something fast that only builds or '
        + 'type-checks, for example "go build ./..." or "npx tsc --noEmit". Tests are off by default: they make every pair slow, '
        + 'and the box below adds the test command of the merge queue after it. Install dependencies first if it needs them. '
        + 'It is stored in the app, not in the repository. Leave it empty to switch the check off.',
    });

    if (result !== null) {
      await this.semantic.setCommand(result.value, result.checked);
    }
  }

  /**
   * Send to both agents bij een waarschuwing van de semantische controle: beide krijgen de opdracht
   * de botsing te herstellen, in hun terminal in de app als ze daar draaien. Wat niet verstuurd is,
   * gaat naar het klembord (van de laatste die er niet mee kon).
   */
  async sendSemantic(warning: SemanticWarning): Promise<void> {

    const deliveries = await this.semantic.sendBoth(warning);

    if (deliveries === null) {
      return;
    }

    const unsent = deliveries.filter((delivery) => !delivery.sent);

    if (unsent.length === 0) {
      this.toasts.success(`Sent the build failure to Claude Code in ${warning.first.name} and ${warning.second.name}.`);

      return;
    }

    const prompts = unsent.map((delivery) => delivery.prompt);

    this.copyText.copy(
      prompts.at(-1) ?? '',
      'the request',
      unsent.length === deliveries.length
        ? `Copied the request for ${warning.second.name}: paste it into its Claude Code session. An agent in a terminal of the app gets it directly.`
        : 'One agent did not take the request in its terminal; it is on the clipboard: paste it into its Claude Code session.',
    );
  }

  /** Schakelt de geplande testronde op main door: uit, nachtelijks, wekelijks, uit. */
  async cycleTestRound(): Promise<void> {

    const next: Record<string, string> = { '': 'nightly', nightly: 'weekly', weekly: '' };

    await this.queue.setTestRoundMode(next[this.queue.testRound()] ?? '');
  }

  /** Zet in of uit dat de wachtrij alleen in het nachtvenster met testen begint. Landen blijft handmatig. */
  async toggleNightOnly(): Promise<void> {

    await this.queue.setNightOnly(!this.queue.nightOnly());
  }

  /**
   * Zet in of uit dat een klaar item na een Land niet opnieuw getest wordt, als zijn merge schoon op de nieuwe basis past en
   * zijn bestanden niet overlappen met die van het gelande item. Aanzetten vraagt eerst een bevestiging: het breekt de
   * belofte dat wat landt precies is wat getest is.
   */
  async toggleSkipRetest(): Promise<void> {

    if (this.queue.skipRetest()) {
      await this.queue.setSkipRetest(false);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Skip the retest after a merge?',
      message: 'After a branch lands, the queue normally tests every ready branch again on the new base, so what lands is exactly what was tested. '
        + 'With this on, a ready branch stays ready, marked "not retested", when it merges cleanly on the new base and shares no files with the branch that landed. '
        + 'That is faster, but a clash between the two can slip through: one branch renames something the other calls.',
      confirm: 'Skip the retest',
      danger: true,
    });

    if (ok) {
      await this.queue.setSkipRetest(true);
    }
  }

  /**
   * Zet in of uit dat de wachtrij de volgende branch al test op de proef-merge van de vorige (de merge-trein). Aanzetten vraagt
   * eerst een bevestiging: het kost rekenkracht en geheugen, en een mislukte voorganger gooit de proef erachter weg.
   */
  async toggleSpeculative(): Promise<void> {

    if (this.queue.speculativeDepth() > 1) {
      await this.queue.setSpeculativeDepth(1);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Test the next branch ahead?',
      message: 'The queue normally tests one branch at a time. With this on, the next branch is already tested on top of the one before it, '
        + 'while that one still tests. When the first one lands, the second is ready at once, without another round. '
        + 'Two test rounds then run side by side, so they need twice the processors and memory, and when the first one fails, '
        + 'the second is tested again from scratch. A branch tested on top of another cannot land before that one has. '
        + 'The test command must be able to run twice at the same time: one that uses a single shared container, port or database would break.',
      confirm: 'Test ahead',
    });

    if (ok) {
      await this.queue.setSpeculativeDepth(2);
    }
  }

  /**
   * Zet de smell "possible secret" van de wachtrij aan of uit. Uitzetten vraagt niets: de scan van het dossier en van
   * Changes blijft, en de smell was een waarschuwing, geen blokkade.
   */
  async toggleSecretSmell(): Promise<void> {

    await this.queue.setSecretSmell(!this.queue.secretSmell());
  }

  /**
   * Zet de snelle ronde van de wachtrij aan of uit: eerst de Go-tests die bij de wijziging horen, en pas daarna het volledige
   * testcommando. Faalt de snelle ronde, dan loopt de volledige niet; slaagt hij, dan blijft de volledige ronde de laatste poort.
   */
  async toggleQuickRound(): Promise<void> {

    await this.queue.setQuickRound(!this.queue.quickRound());
  }

  /**
   * Vraagt hoe vaak de wachtrij een fout (een falende test, een conflict, of regels die geen test uitvoert) vanzelf aan de agent
   * doorgeeft, voordat de gebruiker het zelf overneemt. 0 zet het uit.
   */
  async editAutoFeedback(): Promise<void> {

    const current = this.queue.autoFeedback();
    const result = await prompt(this.dialog, {
      title: 'Send errors to the agent automatically',
      label: 'Attempts per branch (0 is off)',
      value: String(current === 0 ? DEFAULT_AUTO_FEEDBACK : current),
      confirm: 'Save',
      hint: 'When the tests fail or the branch conflicts, the queue sends the agent what it found, in its terminal in this app, '
        + 'and tests again when the agent reports done. When the tests pass but leave lines of the coverage report unrun, it sends those lines. '
        + 'After this many attempts it stops and leaves it to you. '
        + 'Not for review findings or lowered checks. 0 turns it off.',
    });

    if (result === null) {
      return;
    }

    const attempts = Number(result.value.trim());

    if (!Number.isInteger(attempts) || attempts < 0 || attempts > MAX_AUTO_FEEDBACK) {
      this.toasts.error(`Enter a whole number from 0 to ${MAX_AUTO_FEEDBACK}.`);

      return;
    }

    await this.queue.setAutoFeedback(attempts);
  }
}
