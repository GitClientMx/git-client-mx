import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, OperationKind } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { ConflictPanel } from '../changes/conflict-panel';
import { FileList } from '../changes/file-list';
import { operationTexts } from '../operation/operation-bar';
import { conflictEvidence, conflictSteps, ConflictSources, sideWishes } from './conflict-evidence';

/**
 * Het conflict-dossier (docs/ONTWERP-DOSSIERS.md, Conflict): een merge, rebase, cherry-pick of
 * revert die op een conflict stopte. Links de bestanden met een conflict en wat elke kant wilde; in
 * het midden het conflict-paneel van Changes (de merge-editor met de voorstellen van Claude, of een
 * kant kiezen voor het hele bestand); rechts het bewijs; onderaan Abort…, Skip en Complete merge of
 * Continue. Dat zijn dezelfde acties als in de operatiebalk, die op deze pagina daarom wegvalt.
 */
@Component({
  selector: 'app-conflict-dossier',
  imports: [ConflictPanel, DossierLayout, EvidenceCard, FileList, Icon, RouterLink],
  templateUrl: './conflict-dossier.html',
  styleUrl: './conflict-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConflictDossier {

  protected readonly changes = inject(ChangesStore);
  protected readonly operations = inject(OperationStore);
  private readonly conflicts = inject(ConflictStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly terminals = inject(TerminalStore);
  private readonly clipboard = inject(Clipboard);

  /** De agent in de worktree van deze tab, of `null` als de conflicten niet in een agent-worktree zitten. */
  protected readonly agent = computed(() => {
    const current = this.worktrees.worktrees().find((worktree) => worktree.current);

    return current?.agent === true ? current : null;
  });
  /** Wat Hand back deed of waarom het niet lukte; leeg zolang er niets gebeurde. */
  protected readonly handBackNotice = signal('');
  protected readonly handingBack = signal(false);

  protected readonly texts = computed(() => {
    const operation = this.operations.operation();

    return operation === null || operation.kind === OperationKind.OperationBisect ? null : operationTexts(operation);
  });
  private readonly sources = computed<ConflictSources | null>(() => {
    const operation = this.operations.operation();

    return operation === null ? null : { operation, conflicted: this.changes.conflicted().map((file) => file.path), staged: this.changes.staged().length };
  });
  protected readonly steps = computed(() => {
    const sources = this.sources();

    return sources === null ? [] : conflictSteps(sources);
  });
  protected readonly evidence = computed(() => {
    const sources = this.sources();

    return sources === null ? [] : conflictEvidence(sources);
  });
  protected readonly left = computed(() => this.changes.conflicted().length);
  protected readonly selected = computed(() => {
    const selection = this.changes.selection();

    return selection?.area === 'conflicted' ? selection.path : null;
  });
  protected readonly wishes = computed(() => {
    const file = this.conflicts.file();

    return file === null ? [] : sideWishes(this.conflicts.intents(), file.oursLabel, file.theirsLabel);
  });
  protected readonly openText = computed(() => (this.left() === 0 ? 'No conflicts left: ready to finish' : `${plural(this.left(), 'file')} left to resolve`));
  protected readonly continueLabel = computed(() => (this.operations.operation()?.kind === OperationKind.OperationMerge ? 'Complete merge' : 'Continue'));
  protected readonly canSkip = computed(() => {
    const operation = this.operations.operation();

    return operation !== null && !operation.edit
      && (operation.kind === OperationKind.OperationRebase || operation.kind === OperationKind.OperationCherryPick || operation.kind === OperationKind.OperationRevert);
  });
  /** `git am` kan de app niet voortzetten; dat gaat in de terminal. */
  protected readonly supported = computed(() => this.operations.operation()?.kind !== OperationKind.OperationApply);

  constructor() {

    void this.changes.refresh();
    inject(DestroyRef).onDestroy(this.worktrees.watch());

    // Het eerste bestand met een conflict meteen kiezen, en het volgende als dat opgelost is.
    effect(() => {
      const conflicted = this.changes.conflicted();
      const selected = this.selected();

      if (conflicted.length > 0 && (selected === null || !conflicted.some((file) => file.path === selected))) {
        untracked(() => this.changes.select({ path: conflicted[0].path, area: 'conflicted' }));
      }
    });
  }

  /**
   * Hand back to <agent>: het conflict gaat als opdracht naar de agent van deze worktree, in zijn terminal als hij in de app draait,
   * anders naar het klembord. Er wordt niets opgelost of afgebroken; de operatie blijft staan voor de agent.
   */
  protected async handBack(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const agent = this.agent();

    if (root === undefined || agent === null || this.handingBack()) {
      return;
    }

    this.handingBack.set(true);

    try {
      const delivery = await this.backend.handBackConflict(root);

      if (delivery.terminal !== '') {
        this.terminals.select(delivery.terminal);
      }

      if (delivery.sent) {
        this.handBackNotice.set(`Sent the conflict to Claude Code in ${agent.name}.`);
      } else if (this.clipboard.copy(delivery.prompt)) {
        this.handBackNotice.set(
          delivery.terminal === ''
            ? `Copied the request for ${agent.name}: paste it into its Claude Code session.`
            : `Claude Code in ${agent.name} did not take the request; it is on the clipboard.`,
        );
      } else {
        this.handBackNotice.set(`Could not copy the request for ${agent.name} to the clipboard.`);
      }
    } catch (error) {
      this.handBackNotice.set(describeError(toAppError(error)));
    } finally {
      this.handingBack.set(false);
    }
  }

  protected choose(path: string): void {

    this.changes.select({ path, area: 'conflicted' });
  }

  /** Complete merge of Continue; stopt een rebase op een volgend conflict, dan blijft de gebruiker hier. */
  protected async finish(): Promise<void> {

    const outcome = await this.operations.continue();

    if (outcome !== 'conflict' && this.operations.operation() === null) {
      await this.router.navigateByUrl('/dossiers');
    }
  }

  protected async skip(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Skip commit?',
      message: 'The changes of the commit where this stopped are not added. Later commits still are.',
      confirm: 'Skip',
      danger: true,
    });

    if (ok) {
      await this.operations.skip();
    }
  }

  protected async abort(): Promise<void> {

    const noun = this.texts()?.noun ?? 'operation';
    const ok = await confirm(this.dialog, {
      title: `Abort ${noun}?`,
      message: 'Everything goes back to how it was before you started. Anything you already resolved is lost.',
      confirm: 'Abort',
      danger: true,
    });

    if (ok) {
      await this.operations.abort();
      await this.router.navigateByUrl('/dossiers');
    }
  }
}
