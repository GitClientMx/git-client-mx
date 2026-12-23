import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { DiffLoader } from '../../core/state/diff-loader';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { AgentRound, Backend, CommitFile, CompareMode, RoundState, WorktreeInfo } from '../../core/wails/backend';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { plural, shortHash } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { openCompare } from '../compare/compare-link';
import { ChangedFiles } from './changed-files';
import { RoundTestCommandActions } from './round-test-command';
import { Broken, brokenText, NumberedRound, shotBefore, testGroups } from './round-text';

/**
 * Een open ronde in de tijdlijn van een agent (ROADMAP 115 en 116): welke tests falen tegenover de ronde ervoor, wat de agent in
 * die ronde veranderde, de schermfoto's, en de weg terug naar een groene stand.
 */
@Component({
  selector: 'app-round-detail',
  imports: [ChangedFiles, Icon],
  templateUrl: './round-detail.html',
  styleUrl: './round-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoundDetail {

  readonly worktree = input.required<WorktreeInfo>();
  readonly entry = input.required<NumberedRound>();
  /** Alle rondes van de worktree, om mee te vergelijken. */
  readonly rounds = input.required<readonly NumberedRound[]>();
  /** De rode ronde waar het op vastzit, als er een is. */
  readonly broken = input<Broken | null>(null);

  private readonly backend = inject(Backend);
  private readonly snapshots = inject(SnapshotStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly agents = inject(AgentModelStore);
  private readonly preferences = inject(DiffPreferences);
  private readonly roundCommand = inject(RoundTestCommandActions);

  protected readonly plural = plural;
  protected readonly short = shortHash;
  protected readonly failedState = RoundState.RoundFailed;
  protected readonly passedState = RoundState.RoundPassed;
  protected readonly notStartedState = RoundState.RoundNotStarted;

  protected readonly busy = signal(false);
  /** De schermfoto van de ronde, als data-URL. */
  protected readonly shot = signal<string | null>(null);
  /** De schermfoto van `earlier`, als data-URL; null als de foto's niet naast elkaar staan. */
  protected readonly shotEarlier = signal<string | null>(null);

  /** Wat de agent in deze ronde veranderde; null tot het bekend is, of als de app de opdracht niet zag. */
  protected readonly files = signal<readonly CommitFile[] | null>(null);
  protected readonly moreFiles = signal(0);
  protected readonly openFile = signal<CommitFile | null>(null);
  protected readonly pane = new DiffLoader();

  protected readonly groups = computed(() => testGroups(this.entry().round, this.rounds()));
  /** Wat er brak, als dit de ronde is waar het op vastzit. */
  protected readonly brokenLine = computed(() => (this.isBroken() ? brokenText(this.entry(), this.rounds()) : ''));
  /** De groene ronde om naar terug te gaan, bij de ronde die brak. */
  protected readonly green = computed(() => (this.isBroken() ? (this.broken()?.green ?? null) : null));
  /** De ronde waarmee "Before and after" vergelijkt; null zonder twee schermfoto's. */
  protected readonly earlier = computed(() => (this.entry().round.shot ? shotBefore(this.rounds(), this.entry().num) : null));

  private readonly isBroken = computed(() => this.broken()?.failed.round.id === this.entry().round.id);
  private readonly path = computed(() => this.worktree().path);
  /** Het id van de ronde als die een schermfoto heeft: alleen een andere foto haalt hem opnieuw op. */
  private readonly shotId = computed(() => (this.entry().round.shot ? this.entry().round.id : null));
  /** De twee standen waar de ronde tussen ligt, als tekst: alleen andere standen halen de bestanden opnieuw op. */
  private readonly range = computed(() => {
    const { point, snapshot, changed } = this.entry().round;

    return point !== '' && snapshot !== '' && changed ? `${point} ${snapshot}` : null;
  });
  private readonly filesRequest = new Latest();

  constructor() {

    effect(() => {
      const id = this.shotId();
      const path = this.path();

      untracked(() => void this.loadShot(path, id));
    });

    effect(() => {
      const range = this.range();

      untracked(() => void this.loadFiles(range));
    });

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => this.loadDiff());
    });
  }

  /** Opent of sluit de diff van een bestand uit deze ronde. */
  protected toggleFile(file: CommitFile): void {

    this.openFile.set(this.openFile()?.path === file.path ? null : file);
    this.loadDiff();
  }

  /** Wat de agent in deze ronde veranderde, gecommit of niet: de stand van vlak voor zijn opdracht tegenover die erna. */
  protected showDiff(round: AgentRound): void {

    void openCompare(this.router, round.point, round.snapshot, true);
  }

  /** Zet de schermfoto van de ronde ervoor naast die van de gekozen ronde, of haalt hem weg. */
  protected async toggleEarlier(): Promise<void> {

    const root = this.root();
    const earlier = this.earlier();
    const id = this.entry().round.id;

    if (this.shotEarlier() !== null || root === null || earlier === null) {
      this.shotEarlier.set(null);

      return;
    }

    try {
      const image = await this.backend.roundShot(root, this.worktree().path, earlier.round.id);

      if (this.entry().round.id === id) {
        this.shotEarlier.set(image);
      }
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    }
  }

  protected async sendFailure(round: AgentRound): Promise<void> {

    const root = this.root();
    const { path } = this.worktree();

    if (root === null) {
      return;
    }

    this.busy.set(true);

    try {
      const delivery = await this.backend.sendRoundFailure(root, path, round.id);
      const agent = this.agents.nameAt(path);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent the failing tests to ${agent}.`,
        what: 'the failing tests',
        copied: `Copied the failing tests: paste them into the ${agent} session of this branch.`,
      });
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async backTo(entry: NumberedRound): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Back to round ${entry.num}?`,
      message:
        (entry.round.prompt === '' ? '' : `"${entry.round.prompt}"\n\n`) +
        'The files of this worktree go back to how they were when the tests of this round passed. ' +
        'Commits the agent made after it come off the branch, but only if none of them is pushed. ' +
        'Your current state is saved as a snapshot first, and Undo brings it back.\n\n' +
        'Interrupt the agent first (Esc in its terminal): it may still be writing files.',
      confirm: 'Go back',
      danger: true,
    });

    if (ok) {
      this.busy.set(true);
      await this.snapshots.backToGreen(this.worktree().path, entry.round.snapshot);
      this.busy.set(false);
    }
  }

  /** Opent de dialoog voor het testcommando van de rondes: het commando van de merge-wachtrij blijft zo onaangeroerd. */
  protected async editCommand(): Promise<void> {

    const root = this.root();

    if (root !== null) {
      await this.roundCommand.edit(root);
    }
  }

  private root(): string | null {

    return this.repositories.repository()?.root ?? null;
  }

  private async loadFiles(range: string | null): Promise<void> {

    const isCurrent = this.filesRequest.next();
    const root = this.root();

    this.files.set(null);
    this.moreFiles.set(0);
    this.openFile.set(null);
    this.pane.clear();

    if (root === null || range === null) {
      return;
    }

    const [from, to] = range.split(' ');

    try {
      const comparison = await this.backend.compare(root, from, to, CompareMode.CompareDirect);

      if (isCurrent()) {
        this.files.set(comparison.files);
        this.moreFiles.set(comparison.moreFiles);
      }
    } catch {
      // De snapshots kunnen opgeruimd zijn; dan blijft de lijst weg.
    }
  }

  private loadDiff(): void {

    const root = this.root();
    const file = this.openFile();
    const { point, snapshot } = this.entry().round;

    if (root === null || file === null) {
      this.pane.clear();

      return;
    }

    void this.pane.load(async () => ({
      diff: await this.backend.compareDiff(root, point, snapshot, file.path, file.origPath, this.preferences.ignoreWhitespace()),
      images: null,
    }));
  }

  private async loadShot(path: string, id: string | null): Promise<void> {

    this.shot.set(null);
    this.shotEarlier.set(null);

    const root = this.root();

    if (root === null || id === null) {
      return;
    }

    try {
      const image = await this.backend.roundShot(root, path, id);

      if (this.shotId() === id) {
        this.shot.set(image);
      }
    } catch {
      // Zonder foto blijft het vak leeg.
    }
  }
}
