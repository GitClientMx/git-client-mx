import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { GitFlowStore } from '../../core/state/gitflow-store';
import { GitFlowSettings } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { askGitFlow } from './gitflow-dialog';
import { FlowBranch, FlowKind, conflictText, finishText, flowBranchOf, prefixOf, startText } from './gitflow-text';

/**
 * Start, rond af en zet git-flow op, met de vragen eromheen. De acties zelf (branch maken, wisselen, mergen, taggen)
 * zijn die van de rest van de app, met hun snapshot en hun regel in Ongedaan maken; deze klasse zegt alleen vooraf
 * precies welke branches en welke tag het raakt.
 */
@Injectable({ providedIn: 'root' })
export class GitFlowActions {

  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly flow = inject(GitFlowStore);
  private readonly branches = inject(BranchStore);

  /** Vraagt om een naam en start een branch van dit soort, na een bevestiging die zegt waarvandaan. */
  async start(kind: FlowKind): Promise<void> {

    const settings = await this.configuredSettings();

    if (settings === null) {
      return;
    }

    const asked = await prompt(this.dialog, {
      title: `Start ${kind}`,
      label: kind === 'release' || kind === 'hotfix' ? 'Version' : 'Name',
      confirm: 'Continue',
      hint: `The branch is called ${prefixOf(kind, settings)}<name>. Letters, digits and . _ - / only.`,
    });

    if (asked === null) {
      return;
    }

    const name = asked.value.trim();
    const text = startText(kind, name, settings);
    const ok = await confirm(this.dialog, { title: text.title, message: text.message, confirm: text.confirm });

    if (ok) {
      await this.flow.start(kind, name);
    }
  }

  /** Rondt een git-flow-branch af, na een bevestiging met de merges en de tag; met een vinkje om de branch daarna te verwijderen. */
  async finish(branch: string): Promise<void> {

    const settings = await this.configuredSettings();
    const flow = flowBranchOf(branch, settings);

    if (settings === null || flow === null) {
      return;
    }

    const text = finishText(flow, branch, settings);
    const checkbox = { label: `Delete ${branch} afterwards`, value: true };
    const ok = await confirm(this.dialog, { title: text.title, message: text.message, confirm: text.confirm, checkbox });

    if (!ok) {
      return;
    }

    const result = await this.flow.finish(branch, checkbox.value);

    if (result !== null && result.conflict) {
      await this.stoppedAtConflict(flow, result.done, result.remaining);
    }
  }

  /** Vraagt in de dialoog hoe git flow opgezet wordt (de voorgestelde branches en voorvoegsels, aan te passen), en schrijft dat. */
  async initialize(): Promise<void> {

    const settings = await this.flow.load();

    if (settings === null || settings.configured) {
      return;
    }

    // De dialoog stelt de waarden van de backend voor, en laat ze aanpassen voordat ze in de config komen (canvas D27).
    const chosen = await askGitFlow(this.dialog, settings, this.branches.local().map((branch) => branch.name));

    if (chosen !== null) {
      await this.flow.initialize(chosen);
    }
  }

  /** De configuratie van de repository; zonder configuratie (of met een ongeldige) `null`, en bij een ontbrekende vraagt het om Initialize. */
  private async configuredSettings(): Promise<GitFlowSettings | null> {

    const settings = await this.flow.load();

    if (settings !== null && !settings.configured) {
      await this.initialize();

      return this.flow.configured() ? this.flow.settings() : null;
    }

    return settings;
  }

  /** Zegt wat er al gedaan is, en brengt de gebruiker naar de gewone conflictafhandeling. */
  private async stoppedAtConflict(flow: FlowBranch, done: string[], remaining: string[]): Promise<void> {

    const toChanges = await confirm(this.dialog, {
      title: `Finishing ${flow.kind} ${flow.name} stopped at a conflict`,
      message: conflictText(done, remaining),
      confirm: 'Go to Changes',
    });

    if (toChanges) {
      await this.router.navigateByUrl('/changes');
    }
  }
}
