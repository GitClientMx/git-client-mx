import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { BisectStore } from '../../core/state/bisect-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { OperationStore } from '../../core/state/operation-store';
import { BisectPhase, BisectRun, BisectRunStep, BisectState, BisectVerdict } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { plural, shortHash } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { CopyText } from '../../shared/ui/copy-text';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Wat er in de balk staat. */
interface Texts {
  title: string;
  detail: string;
}

/**
 * De operatiebalk tijdens een bisect: welke commit getest wordt en hoeveel stappen er ongeveer nog
 * zijn, met Good, Bad, Skip, Run test command en Stop bisect. Aan het eind de eerste foute commit,
 * met een klik naar zijn details. Onder de balk de stappen van de automatische bisect, met hun
 * uitvoer.
 */
@Component({
  selector: 'app-bisect-bar',
  imports: [ErrorBanner, Icon, ShortHashPipe],
  templateUrl: './bisect-bar.html',
  styleUrl: './bisect-bar.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BisectBar {

  protected readonly store = inject(BisectStore);
  private readonly operations = inject(OperationStore);
  private readonly navigation = inject(FileNavigation);
  private readonly dialog = inject(Dialog);
  private readonly copier = inject(CopyText);

  protected readonly phases = BisectPhase;
  protected readonly verdicts = BisectVerdict;

  protected readonly texts = computed<Texts>(() => {
    const state = this.store.state();

    if (state === null) {
      // Nog niet geladen: wat de status al weet.
      const operation = this.operations.operation();

      return { title: 'Bisect in progress', detail: [shortHash(operation?.commit ?? ''), operation?.subject].filter(Boolean).join(' ') };
    }

    return texts(state, this.store.run());
  });
  /** Hoeveel stappen er ongeveer nog zijn, en wat er al gemarkeerd is. */
  protected readonly progress = computed(() => {
    const state = this.store.state();

    if (state === null) {
      return '';
    }

    const marked = `${state.good.length} ${state.termGood}, ${state.bad === '' ? 0 : 1} ${state.termBad}, ${state.skipped.length} skipped`;

    if (state.phase !== BisectPhase.BisectTesting) {
      return marked;
    }

    return `About ${plural(state.stepsLeft, 'step')} left · ${marked}`;
  });
  protected readonly testing = computed(() => this.store.state()?.phase === BisectPhase.BisectTesting);
  /** De eerste foute commit, zodra die gevonden is. */
  protected readonly firstBad = computed(() => {
    const state = this.store.state();

    return state?.phase === BisectPhase.BisectFound ? state.firstBad.hash : null;
  });
  /** Wat de knop Run test command uitlegt: het commando, of waarom het niet kan. */
  protected readonly runTitle = computed(() => {
    const state = this.store.state();

    if (state?.noCheckout && state.testCommand) {
      return `This bisect does not check commits out, so "${state.testCommand}" runs in a temporary copy of each commit, without .git. Your files are not touched.`;
    }

    return state?.testCommand
      ? `Run "${state.testCommand}" at every step: exit code 0 is good, 125 skip, 1 to 127 bad`
      : 'Set a test command for this repository and run it at every step';
  });
  /** De stappen van de automatische bisect, de nieuwste boven. */
  protected readonly steps = computed(() => [...(this.store.run()?.steps ?? [])].reverse());
  protected readonly errorMessage = errorText(this.store.error);

  protected mark(verdict: BisectVerdict): void {

    const current = this.store.state()?.current.hash;

    if (current) {
      void this.store.mark(verdict, current);
    }
  }

  /** Draait het testcommando; zonder testcommando eerst vragen welk. */
  protected async runTests(): Promise<void> {

    if (this.store.state()?.testCommand) {
      await this.store.runTests();

      return;
    }

    const answer = await prompt(this.dialog, {
      title: 'Test command',
      label: 'Command',
      confirm: 'Save and run',
      command: true,
      hint:
        'Runs in the repository folder at every step of the bisect. Exit code 0 marks the commit good, 125 skips it, and 1 to 127 mark it bad. ' +
        'The merge queue in Worktrees uses the same command; change it there later with "Test command set".',
    });

    if (answer !== null) {
      await this.store.runWith(answer.value);
    }
  }

  protected async stop(): Promise<void> {

    const state = this.store.state();
    const back = state?.start || this.operations.operation()?.branch || 'where it started';
    const ok = await confirm(this.dialog, {
      title: 'Stop bisect?',
      message: state?.phase === BisectPhase.BisectFound
        ? `Git goes back to ${back}. The first bad commit is ${shortHash(state.firstBad.hash)}.`
        : `Git goes back to ${back}. The log of this bisect is kept, so you can replay it later.`,
      confirm: 'Stop bisect',
    });

    if (ok) {
      await this.store.stop();
    }
  }

  /** Zet het logboek (`git bisect log`) op het klembord, om te bewaren of te delen. */
  protected async copyLog(): Promise<void> {

    const log = await this.store.log();

    if (log !== null) {
      this.copier.copy(log, 'the bisect log');
    }
  }

  protected show(hash: string): void {

    void this.navigation.showCommit(hash);
  }

  protected verdictLabel(step: BisectRunStep): string {

    switch (step.verdict) {
      case BisectVerdict.BisectGood:
        return this.store.goodLabel();
      case BisectVerdict.BisectBad:
        return this.store.badLabel();
      case BisectVerdict.BisectSkip:
        return 'Skipped';
      default:
        return step.exitCode === -1 && this.store.running() && step === this.steps()[0] ? 'Running…' : 'Not marked';
    }
  }
}

function texts(state: BisectState, run: BisectRun | null): Texts {

  const short = (hash: string): string => shortHash(hash);

  switch (state.phase) {
    case BisectPhase.BisectNeedsGood:
      return {
        title: `Bisect: mark a ${state.termGood} commit`,
        detail: `${short(state.bad)} is ${state.termBad}. In History, right-click a commit without the problem and choose Mark as ${state.termGood}.`,
      };
    case BisectPhase.BisectNeedsBad:
      return {
        title: `Bisect: mark a ${state.termBad} commit`,
        detail: `In History, right-click a commit with the problem and choose Mark as ${state.termBad}.`,
      };
    case BisectPhase.BisectFound:
      return { title: `First ${state.termBad} commit: ${short(state.firstBad.hash)} ${state.firstBad.subject}`, detail: `Stop the bisect to go back to ${state.start}.` };
    case BisectPhase.BisectOnlySkipped:
      return { title: 'Only skipped commits are left', detail: `The first ${state.termBad} commit is one of these:` };
    default:
      if (run?.running === true) {
        // De stap die loopt, weet het eerst welke commit getest wordt; tussen twee stappen de stand.
        const step = run.steps.at(-1);
        const testing = step !== undefined && step.verdict === BisectVerdict.$zero ? { hash: step.commit, subject: step.subject } : state.current;

        return { title: `Testing ${short(testing.hash)} ${testing.subject}`, detail: `Running ${run.command}` };
      }

      return {
        title: `Bisect: test ${short(state.current.hash)} ${state.current.subject}`,
        detail: 'This commit is checked out. Check whether the problem is there and mark it, or run the test command.',
      };
  }
}
