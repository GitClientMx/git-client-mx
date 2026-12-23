import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, linkedSignal, output, signal, untracked } from '@angular/core';

import { AgentRoundStore, folderKey } from '../../core/state/agent-round-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { ToastStore } from '../../core/state/toast-store';
import { FileScope, WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, CommitFile, MergeDossier, Snapshot, SnapshotReason, WorktreeInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { plural, shortHash } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { ChangedFiles } from './changed-files';
import { RoundDetail } from './round-detail';
import { RoundTestCommandActions } from './round-test-command';
import { brokenAt, numbered, roundResult, roundsName, roundTone, roundWork, SHOWN_ENTRIES, timelineEntries, timelineSummary } from './round-text';

/** De regels erbij en eraf van een paar bestanden samen. */
function linesText(files: readonly CommitFile[]): string {

  const added = files.reduce((sum, file) => sum + (file.lines?.added ?? 0), 0);
  const deleted = files.reduce((sum, file) => sum + (file.lines?.deleted ?? 0), 0);

  return `+${added} −${deleted}`;
}

/** Met een hoofdletter, als begin van een eigen stukje tekst. */
function capital(text: string): string {

  return text.charAt(0).toUpperCase() + text.slice(1);
}

/**
 * Wat er in een worktree gebeurde, van nu terug naar de opdracht: bovenaan wat er nu ligt, met de diff erbij, en daaronder elke
 * beurt van de agent. Een beurt is een ronde met zijn testuitslag (ROADMAP 115 en 116), of alleen de opdracht als de app toen niet
 * testte; bij allebei kan je terug naar vlak voor de opdracht (ROADMAP 41). Is de laatste uitslag rood, dan staat die ronde open.
 */
@Component({
  selector: 'app-agent-timeline',
  imports: [ChangedFiles, DatePipe, Icon, RoundDetail],
  templateUrl: './agent-timeline.html',
  styleUrl: './agent-timeline.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentTimeline {

  readonly worktree = input.required<WorktreeInfo>();
  /** De opdracht waar het mee begon; leeg als de app die niet kent. */
  readonly asked = input('');
  /** Het merge-dossier, voor de commits; null zolang het laadt. */
  readonly dossier = input<MergeDossier | null>(null);

  /** De volledige diff openen, met de lijst van bestanden ernaast. */
  readonly openDiff = output();
  readonly useAsTemplate = output();

  protected readonly store = inject(WorktreeStore);
  protected readonly snapshots = inject(SnapshotStore);
  private readonly agentRounds = inject(AgentRoundStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);
  private readonly roundCommand = inject(RoundTestCommandActions);

  protected readonly short = shortHash;
  protected readonly rewindHint = 'Put the files of this worktree back as they were before this prompt. Commits stay.';
  protected readonly filesErrorMessage = errorText(this.store.filesError);

  /** Of de app in deze repository na elke beurt test; null tot het bekend is. */
  protected readonly enabled = signal<boolean | null>(null);

  /**
   * Het pad van de worktree, als tekst: de lijst van worktrees komt bij elke poll met nieuwe objecten terug, en alleen een ander
   * pad mag de keuzes en het laden opnieuw beginnen.
   */
  private readonly path = computed(() => this.worktree().path);
  private readonly isAgent = computed(() => this.worktree().agent);
  protected readonly all = linkedSignal<string, boolean>({ source: this.path, computation: () => false });

  protected readonly rounds = computed(() => numbered(this.agentRounds.rounds(this.path())));
  protected readonly broken = computed(() => brokenAt(this.agentRounds.rounds(this.path())));
  protected readonly summary = computed(() => timelineSummary(this.rounds()));

  /** De snapshots van voor een opdracht aan deze agent. */
  private readonly points = computed(() => {
    const folder = folderKey(this.path());

    return this.snapshots
      .snapshots()
      .filter((snapshot) => snapshot.reason === SnapshotReason.SnapshotPrompt && folderKey(snapshot.worktree) === folder);
  });

  private readonly entries = computed(() =>
    (this.isAgent() ? timelineEntries(this.rounds(), this.points()) : []).map((entry) => {
      const latest = entry.rounds.at(-1) ?? null;
      const files = entry.point?.fileCount ?? 0;

      return {
        ...entry,
        latest,
        name: latest === null ? 'Prompt' : roundsName(entry.rounds),
        tone: latest === null ? 'muted' : roundTone(latest.round),
        result: latest === null ? '' : capital(roundResult(latest.round)),
        work: latest === null ? `Prompt · ${files === 0 ? 'no uncommitted files' : plural(files, 'uncommitted file')} before it` : roundWork(latest.round),
      };
    }),
  );
  protected readonly shown = computed(() => (this.all() ? this.entries() : this.entries().slice(0, SHOWN_ENTRIES)));
  protected readonly older = computed(() => this.entries().length - this.shown().length);

  private readonly brokenId = computed(() => this.broken()?.failed.round.id ?? null);
  /** De ronde die openstaat, op het id van een van zijn rondes; begint bij de rode ronde waar het op vastzit. */
  private readonly chosen = linkedSignal<string, string | null>({
    source: () => `${this.path()}\n${this.brokenId()}`,
    computation: () => this.brokenId(),
  });
  protected readonly openEntry = computed(() => this.entries().find((entry) => entry.rounds.some(({ round }) => round.id === this.chosen())) ?? null);
  /** De diff in "Now" staat vanzelf open, behalve als er een rode ronde is: dan gaat die voor, tot je zelf een bestand kiest. */
  private readonly diffShown = linkedSignal<string, boolean>({
    source: () => `${this.path()}\n${this.brokenId()}`,
    computation: () => this.brokenId() === null,
  });

  protected readonly hasFiles = computed(() => (this.store.uncommitted()?.length ?? 0) + (this.store.files()?.length ?? 0) > 0);
  protected readonly commits = computed(() => this.dossier()?.commits ?? []);
  protected readonly moreCommits = computed(() => this.dossier()?.more ?? 0);

  /** De kop van "Now": wat er ligt, en hoeveel. */
  protected readonly now = computed(() => {
    const uncommitted = this.store.uncommitted();
    const files = this.store.files();
    const { ahead } = this.worktree();

    if (uncommitted === null || files === null) {
      return this.store.filesError() === null ? { title: 'Now', sub: 'Loading…' } : { title: 'Now', sub: 'The changes could not be read.' };
    }

    const committed = files.length > 0 ? `${plural(ahead, 'commit')}, ${plural(files.length, 'file')}, ${linesText(files)}` : '';

    if (uncommitted.length > 0) {
      return {
        title: `Now: ${plural(uncommitted.length, 'uncommitted file')}`,
        sub: `${linesText(uncommitted)} since the last commit${committed === '' ? '' : ` · committed: ${committed}`}`,
      };
    }

    if (committed !== '') {
      return { title: `Now: ${plural(ahead, 'commit')}, ${plural(files.length, 'file')}`, sub: `${linesText(files)} · nothing left uncommitted` };
    }

    return { title: 'Now: no changes', sub: 'Files appear here as soon as one is changed.' };
  });

  constructor() {

    effect(() => {
      const path = this.path();

      if (!this.isAgent()) {
        return;
      }

      untracked(() => {
        this.snapshots.activate();
        void this.agentRounds.load(path);
        void this.loadEnabled();
      });
    });
  }

  /** Of een stap van vandaag is: dan is de tijd genoeg. */
  protected today(time: Date): boolean {

    return time.toDateString() === new Date().toDateString();
  }

  /** Het pad van het open bestand in een van de twee lijsten, of null. */
  protected openIn(scope: FileScope): string | null {

    return this.diffShown() && this.store.selectedScope() === scope ? (this.store.selectedFile()?.path ?? null) : null;
  }

  protected toggleFile(file: CommitFile, scope: FileScope): void {

    if (this.openIn(scope) === file.path) {
      this.store.closeFile();

      return;
    }

    this.diffShown.set(true);
    this.store.selectFile(file, scope);
  }

  protected toggleEntry(id: string): void {

    this.chosen.set(this.openEntry()?.id === id ? null : id);
  }

  protected async toggleTests(on: boolean): Promise<void> {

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

  /** Opent de dialoog voor het testcommando van de rondes in deze repository. */
  protected async editCommand(): Promise<void> {

    const root = this.root();

    if (root !== null) {
      await this.roundCommand.edit(root);
    }
  }

  protected async testNow(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    try {
      await this.backend.testRound(root, this.worktree().path);
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    }
  }

  protected async rewind(point: Snapshot): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Rewind to before this prompt?',
      message:
        `"${point.prompt || 'this prompt'}"\n\n` +
        'The files of this worktree go back to how they were just before it: what the agent changed since then is undone, and what it added is removed. ' +
        'Commits stay as they are. Your current state is saved as a snapshot first, and Undo brings it back.\n\n' +
        'Interrupt the agent first (Esc in its terminal): it may still be writing files.',
      confirm: 'Yes',
      cancel: 'No',
      danger: true,
    });

    if (ok) {
      await this.snapshots.rewind(point);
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
}
