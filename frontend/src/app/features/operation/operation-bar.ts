import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { filter, map } from 'rxjs';

import { OperationStore } from '../../core/state/operation-store';
import { OperationKind, OperationState, Trouble } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { AskClaude } from '../assistant/ask-claude';
import { BisectBar } from '../bisect/bisect-bar';
import { plural, shortHash } from '../../shared/format';

/** Wat er bij een soort bewerking in de balk staat; ook de kop van het conflict-dossier. */
export interface OperationTexts {
  title: string;
  detail: string;
  /** Het woord in "Abort …?", zoals "merge". */
  noun: string;
}

/**
 * De balk boven elke weergave zolang er een merge, rebase, cherry-pick of revert loopt: wat er
 * bezig is, hoeveel conflicten er nog zijn, en doorgaan, overslaan of afbreken. Een bisect heeft
 * een eigen balk (BisectBar): die stopt niet voor conflicten, maar wacht op een oordeel.
 */
@Component({
  selector: 'app-operation-bar',
  imports: [RouterLink, AskClaude, BisectBar, ErrorBanner],
  templateUrl: './operation-bar.html',
  styleUrl: './operation-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OperationBar {

  protected readonly store = inject(OperationStore);
  protected readonly operationQuestion = 'Help me finish this operation. Find out where things stand and propose a plan.';
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map(() => this.router.url),
    ),
    { initialValue: this.router.url },
  );

  protected readonly bisecting = computed(() => this.store.operation()?.kind === OperationKind.OperationBisect);
  /** Het conflict-dossier heeft dezelfde acties onderaan: daar valt de balk weg. */
  protected readonly inDossier = computed(() => this.url().startsWith('/dossiers/conflict'));
  protected readonly texts = computed(() => {
    const operation = this.store.operation();

    return operation === null ? null : operationTexts(operation);
  });
  /**
   * Een merge en `git am` kennen geen overslaan; `git am` kan de app helemaal niet voortzetten. Bij
   * een edit-stap is de commit al toegepast: overslaan zou alleen wijzigingen weggooien.
   */
  protected readonly canSkip = computed(() => {
    const operation = this.store.operation();
    const kind = operation?.kind;

    if (operation?.edit === true) {
      return false;
    }

    return kind === OperationKind.OperationRebase || kind === OperationKind.OperationCherryPick || kind === OperationKind.OperationRevert;
  });
  /** Een interactieve rebase die stopte om een commit aan te passen (een edit-stap). */
  protected readonly editing = computed(() => this.store.operation()?.edit === true);
  protected readonly supported = computed(() => this.store.operation()?.kind !== OperationKind.OperationApply);
  protected readonly continueLabel = computed(() => (this.store.operation()?.kind === OperationKind.OperationMerge ? 'Complete merge' : 'Continue'));
  protected readonly showConflictsLink = computed(() => this.store.conflicts() > 0 && !this.url().startsWith('/changes'));
  /** De bewerking als probleem voor Claude: wat er loopt en hoeveel conflicten er nog zijn. */
  protected readonly trouble = computed<Trouble | null>(() => {
    const texts = this.texts();

    if (texts === null) {
      return null;
    }

    const conflicts = this.store.conflicts();
    const state = conflicts === 0 ? 'No conflicts left.' : `${plural(conflicts, 'file')} with conflicts.`;

    return { title: `${texts.title}. ${state}`, code: 'operation_in_progress', detail: texts.detail };
  });
  protected readonly errorMessage = errorText(this.store.error);

  protected async continue(): Promise<void> {

    if ((await this.store.continue()) === 'conflict') {
      // Bij een rebase kan de volgende commit weer conflicten geven.
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async skip(): Promise<void> {

    const operation = this.store.operation();

    if (operation === null) {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Skip commit?',
      message: `The changes from ${describeCommit(operation)} won't be added to ${operation.branch || 'HEAD'}.`,
      confirm: 'Skip',
      danger: true,
    });

    if (ok && (await this.store.skip()) === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async abort(): Promise<void> {

    const texts = this.texts();

    if (texts === null) {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: `Abort ${texts.noun}?`,
      message: 'Everything goes back to how it was before you started. Anything you already resolved is lost.',
      confirm: 'Abort',
      danger: true,
    });

    if (ok) {
      await this.store.abort();
    }
  }
}

/** De kop, de uitleg en het zelfstandig naamwoord van een lopende bewerking, zoals "Merging feature into main". */
export function operationTexts(operation: OperationState): OperationTexts {

  const step = operation.total > 0 ? `Step ${operation.step} of ${operation.total}: ` : '';

  switch (operation.kind) {
    case OperationKind.OperationMerge:
      return { title: `Merging ${operation.theirs} into ${operation.ours}`, detail: operation.subject, noun: 'merge' };
    case OperationKind.OperationRebase:
      if (operation.edit) {
        return {
          title: `Interactive rebase of ${operation.branch || 'HEAD'}`,
          detail: `${step === '' ? 'Stopped' : `${step}stopped`} at ${describeCommit(operation)}. Stage changes to add them to this commit, then continue.`,
          noun: 'rebase',
        };
      }

      if (operation.interactive) {
        return { title: `Interactive rebase of ${operation.branch || 'HEAD'}`, detail: step + describeCommit(operation), noun: 'rebase' };
      }

      return { title: `Rebasing ${operation.branch || 'HEAD'} onto ${operation.ours}`, detail: step + describeCommit(operation), noun: 'rebase' };
    case OperationKind.OperationCherryPick:
      return { title: `Cherry-picking onto ${operation.branch || 'HEAD'}`, detail: describeCommit(operation), noun: 'cherry-pick' };
    case OperationKind.OperationRevert:
      return { title: `Reverting on ${operation.branch || 'HEAD'}`, detail: describeCommit(operation), noun: 'revert' };
    default:
      return { title: 'git am in progress', detail: 'Finish or abort it in the terminal.', noun: 'git am' };
  }
}

function describeCommit(operation: OperationState): string {

  return [shortHash(operation.commit), operation.subject].filter((part) => part !== '').join(' ');
}
