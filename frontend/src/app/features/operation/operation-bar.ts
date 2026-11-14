import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { filter, map } from 'rxjs';

import { OperationStore } from '../../core/state/operation-store';
import { OperationKind, OperationState, Trouble } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { AskClaude } from '../assistant/ask-claude';

/** Wat er bij een soort bewerking in de balk staat. */
interface Texts {
  title: string;
  detail: string;
  /** Het woord in "… afbreken?", zoals "Merge". */
  noun: string;
}

/**
 * De balk boven elke weergave zolang er een merge, rebase, cherry-pick of revert loopt: wat er
 * bezig is, hoeveel conflicten er nog zijn, en doorgaan, overslaan of afbreken.
 */
@Component({
  selector: 'app-operation-bar',
  imports: [RouterLink, AskClaude],
  templateUrl: './operation-bar.html',
  styleUrl: './operation-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OperationBar {

  protected readonly store = inject(OperationStore);
  protected readonly operationQuestion = 'Help me deze bewerking af te ronden. Zoek uit hoe het ervoor staat en stel een plan voor.';
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map(() => this.router.url),
    ),
    { initialValue: this.router.url },
  );

  protected readonly texts = computed(() => {
    const operation = this.store.operation();

    return operation === null ? null : texts(operation);
  });
  /** Een merge en `git am` kennen geen overslaan; `git am` kan de app helemaal niet voortzetten. */
  protected readonly canSkip = computed(() => {
    const kind = this.store.operation()?.kind;

    return kind === OperationKind.OperationRebase || kind === OperationKind.OperationCherryPick || kind === OperationKind.OperationRevert;
  });
  protected readonly supported = computed(() => this.store.operation()?.kind !== OperationKind.OperationApply);
  protected readonly continueLabel = computed(() => (this.store.operation()?.kind === OperationKind.OperationMerge ? 'Merge afronden' : 'Doorgaan'));
  protected readonly showConflictsLink = computed(() => this.store.conflicts() > 0 && !this.url().startsWith('/changes'));
  /** De bewerking als probleem voor Claude: wat er loopt en hoeveel conflicten er nog zijn. */
  protected readonly trouble = computed<Trouble | null>(() => {
    const texts = this.texts();

    if (texts === null) {
      return null;
    }

    const conflicts = this.store.conflicts();
    const state = conflicts === 0 ? 'Geen conflicten meer.' : `${conflicts} bestand(en) met een conflict.`;

    return { title: `${texts.title}. ${state}`, code: 'operation_in_progress', detail: texts.detail };
  });
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });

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
      title: 'Commit overslaan?',
      message: `De wijzigingen van ${describeCommit(operation)} komen niet in ${operation.branch || 'HEAD'}.`,
      confirm: 'Overslaan',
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
      title: `${texts.noun} afbreken?`,
      message: 'Alles gaat terug naar hoe het was voordat je begon. Wat je al hebt opgelost, gaat verloren.',
      confirm: 'Afbreken',
      danger: true,
    });

    if (ok) {
      await this.store.abort();
    }
  }
}

function texts(operation: OperationState): Texts {

  const step = operation.total > 0 ? `Stap ${operation.step} van ${operation.total}: ` : '';

  switch (operation.kind) {
    case OperationKind.OperationMerge:
      return { title: `Merge van ${operation.theirs} in ${operation.ours}`, detail: operation.subject, noun: 'Merge' };
    case OperationKind.OperationRebase:
      return { title: `Rebase van ${operation.branch || 'HEAD'} op ${operation.ours}`, detail: step + describeCommit(operation), noun: 'Rebase' };
    case OperationKind.OperationCherryPick:
      return { title: `Cherry-pick naar ${operation.branch || 'HEAD'}`, detail: describeCommit(operation), noun: 'Cherry-pick' };
    case OperationKind.OperationRevert:
      return { title: `Revert op ${operation.branch || 'HEAD'}`, detail: describeCommit(operation), noun: 'Revert' };
    default:
      return { title: 'git am is bezig', detail: 'Rond het af of breek het af in de terminal.', noun: 'git am' };
  }
}

function describeCommit(operation: OperationState): string {

  return [operation.commit.slice(0, 7), operation.subject].filter((part) => part !== '').join(' ');
}
