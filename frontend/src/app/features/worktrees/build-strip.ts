import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { AgentRoundStore } from '../../core/state/agent-round-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { AgentRound, Backend, RoundState, WorktreeInfo } from '../../core/wails/backend';
import { shortHash } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { confirm } from '../../shared/ui/confirm-dialog';
import { openCompare } from '../compare/compare-link';
import { brokenAt, brokenText, numbered, NumberedRound, roundResult, roundTone, roundWork, shotBefore, testGroups } from './build-strip-text';

/**
 * De build strip (ROADMAP 116) met de laatste groene stand (115): per beurt van de agent een ronde met zijn opdracht, wat hij
 * committe en hoe de tests daarna afliepen, met een schermfoto als de app van de worktree draaide. Is de laatste ronde rood,
 * dan staat bovenaan wat er brak, met de weg terug naar de laatste groene ronde. Van de gekozen ronde staan de falende tests
 * er tegenover de ronde ervoor, met zijn diff (in Compare) en de schermfoto's van voor en na.
 */
@Component({
  selector: 'app-build-strip',
  imports: [DatePipe],
  templateUrl: './build-strip.html',
  styleUrl: './build-strip.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BuildStrip {

  readonly worktree = input.required<WorktreeInfo>();

  private readonly backend = inject(Backend);
  private readonly store = inject(AgentRoundStore);
  private readonly snapshots = inject(SnapshotStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly agents = inject(AgentModelStore);

  protected readonly result = roundResult;
  protected readonly tone = roundTone;
  protected readonly work = roundWork;
  protected readonly short = shortHash;
  protected readonly running = RoundState.RoundRunning;
  protected readonly failedState = RoundState.RoundFailed;
  protected readonly passedState = RoundState.RoundPassed;

  /** Of de app in deze repository na elke beurt test; null tot het bekend is. */
  protected readonly enabled = signal<boolean | null>(null);
  protected readonly busy = signal(false);
  /**
   * Het pad van de worktree, als tekst: de lijst van worktrees komt bij elke poll met nieuwe objecten terug, ook als deze
   * worktree niet veranderde, en alleen een ander pad mag de keuze en het laden opnieuw beginnen.
   */
  private readonly path = computed(() => this.worktree().path);
  /** De gekozen ronde; null volgt de nieuwste. Begint opnieuw bij een andere worktree. */
  private readonly chosen = linkedSignal<string, string | null>({ source: this.path, computation: () => null });
  /** De schermfoto van de gekozen ronde, als data-URL. */
  protected readonly shot = signal<string | null>(null);
  /** De schermfoto van `earlier`, als data-URL; null als de foto's niet naast elkaar staan. */
  protected readonly shotEarlier = signal<string | null>(null);

  protected readonly rounds = computed(() => numbered(this.store.rounds(this.path())));
  protected readonly broken = computed(() => brokenAt(this.store.rounds(this.path())));

  protected readonly selected = computed<NumberedRound | null>(() => {
    const list = this.rounds();
    const id = this.chosen();

    return list.find(({ round }) => round.id === id) ?? list.at(-1) ?? null;
  });

  protected readonly brokenLine = computed(() => {
    const broken = this.broken();

    return broken === null ? '' : brokenText(broken.failed, this.rounds());
  });

  protected readonly groups = computed(() => {
    const entry = this.selected();

    return entry === null ? [] : testGroups(entry.round, this.rounds());
  });

  /** De ronde waarmee "Before and after" de gekozen ronde vergelijkt; null zonder twee schermfoto's. */
  protected readonly earlier = computed(() => {
    const entry = this.selected();

    return entry === null || !entry.round.shot ? null : shotBefore(this.rounds(), entry.num);
  });

  /** Het id van de gekozen ronde als die een schermfoto heeft: alleen een andere foto haalt hem opnieuw op. */
  private readonly shotId = computed(() => {
    const round = this.selected()?.round;

    return round?.shot ? round.id : null;
  });

  constructor() {

    effect(() => {
      const path = this.path();

      untracked(() => {
        void this.store.load(path);
        void this.loadEnabled();
      });
    });

    effect(() => {
      const id = this.shotId();
      const path = this.path();

      untracked(() => void this.loadShot(path, id));
    });
  }

  protected choose(round: AgentRound): void {

    this.chosen.set(round.id);
  }

  /** Wat de agent in deze ronde veranderde, gecommit of niet: de stand van vlak voor zijn opdracht tegenover die erna. */
  protected showDiff(round: AgentRound): void {

    void openCompare(this.router, round.point, round.snapshot, true);
  }

  /** Zet de schermfoto van de ronde ervoor naast die van de gekozen ronde, of haalt hem weg. */
  protected async toggleEarlier(): Promise<void> {

    const root = this.root();
    const earlier = this.earlier();
    const id = this.selected()?.round.id;

    if (this.shotEarlier() !== null || root === null || earlier === null) {
      this.shotEarlier.set(null);

      return;
    }

    try {
      const image = await this.backend.roundShot(root, this.worktree().path, earlier.round.id);

      if (this.selected()?.round.id === id) {
        this.shotEarlier.set(image);
      }
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    }
  }

  protected async toggle(on: boolean): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    try {
      await this.backend.setRoundTests(root, on);
      this.enabled.set(on);
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    }
  }

  protected async testNow(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    try {
      await this.backend.testRound(root, this.worktree().path);
      this.chosen.set(null);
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

  private root(): string | null {

    return this.repositories.repository()?.root ?? null;
  }

  private async loadEnabled(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    try {
      this.enabled.set(await this.backend.roundTestsOn(root));
    } catch {
      this.enabled.set(false);
    }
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
