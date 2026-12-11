import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { QueueFinding, QueueItem, QueueSmell, QueueState, SmellKind } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { elapsedText } from '../sync/sync-steps';
import { checksOf, failureLines, isFailureLine, lookText, QueueCheck, verdictOf } from './queue-card';
import { behindText, smellHint, smellLabel, smellLocation, smellVerdict, timingsText, verdictText } from './merge-queue-text';
import { WorktreeActions } from './worktree-actions';
import { openPackageCheck } from './package-check-dialog';
import { openVulnerabilityCheck } from './vulnerability-dialog';
import { timeAgo } from '../../shared/format';
import { toggled } from '../../shared/toggled';

/** Het teken in de tegel van het oordeel. */
const VERDICT_MARK = { ok: '✓', bad: '✕', run: '◔', idle: '…' } as const;

/** Het teken voor een controle. */
const CHECK_MARK = { ok: '✓', warn: '!', bad: '✕', idle: '–', claude: '✦' } as const;

/**
 * De merge-wachtrij boven de lijst met worktrees (canvas D23): per branch een kaart die eerst zegt hoe het ging (Ready to
 * merge, Tests failed, Conflicts, Testing…, Waiting) in een kop en één zin, met een gekleurde rand. Daaronder één regel
 * per controle: de proef-merge, de tests, de tekenen dat de lat lager ligt, en Claude's review. Het lange testcommando
 * en de uitvoer staan pas in beeld als je erom vraagt; bij een mislukte test staan de foutregels er meteen.
 *
 * De knop die bij de stand past is blauw: Merge, of Send to agent. Note…, Reject… en Remove staan in ⋯.
 */
@Component({
  selector: 'app-merge-queue',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, Icon],
  templateUrl: './merge-queue.html',
  styleUrl: './merge-queue.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeQueue {

  protected readonly queue = inject(MergeQueueStore);
  protected readonly actions = inject(WorktreeActions);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  protected readonly states = QueueState;
  protected readonly smellHint = smellHint;
  protected readonly smellLabel = smellLabel;
  protected readonly smellLocation = smellLocation;
  protected readonly smellVerdict = smellVerdict;
  protected readonly verdictText = verdictText;
  protected readonly lookText = lookText;
  protected readonly behindText = behindText;
  protected readonly isFailureLine = isFailureLine;
  protected readonly verdictMark = VERDICT_MARK;
  protected readonly checkMark = CHECK_MARK;
  /** Zoveel smells toont een kaart; de rest op verzoek. */
  protected readonly shownSmells = 5;

  /** Per kaart het oordeel en de controles; opnieuw als de rij verandert. */
  protected readonly cards = computed(() => {
    const items = this.queue.items();
    const base = this.queue.base() || 'HEAD';

    return items.map((item) => ({ item, verdict: verdictOf(item, base, items), checks: checksOf(item, base) }));
  });

  /** Welke controles open staan, per kaart; zonder keuze de controles die zelf open gaan (zie `isOpen`). */
  private readonly toggled = signal<ReadonlyMap<string, boolean>>(new Map());
  /** De kaarten waarvan alle smells open staan. */
  protected readonly allSmells = signal<ReadonlySet<string>>(new Set());

  /** Nu, elke seconde bijgewerkt zolang er een branch test. */
  private readonly now = signal(Date.now());
  private readonly testing = computed(() => this.queue.items().some((item) => item.state === QueueState.QueueTesting));

  constructor() {

    // De klok loopt alleen tijdens het testen.
    effect((onCleanup) => {
      if (this.testing()) {
        this.now.set(Date.now());

        const timer = setInterval(() => this.now.set(Date.now()), 1000);

        onCleanup(() => clearInterval(timer));
      }
    });
  }

  /** Hoe lang de testronde van een branch al loopt, zoals "42 s" of "1:12". */
  protected elapsed(item: QueueItem): string {

    return elapsedText(this.now() - new Date(item.startedAt).getTime());
  }

  private key(item: QueueItem, check: QueueCheck['id']): string {

    return `${item.path}\n${check}`;
  }

  /**
   * Of de details onder een controle open staan. Vanzelf open: de tekenen van een lagere lat bij een branch die klaar is,
   * en de foutregels van een mislukte test. De uitvoer van geslaagde tests alleen op verzoek.
   */
  protected isOpen(item: QueueItem, check: QueueCheck): boolean {

    const chosen = this.toggled().get(this.key(item, check.id));

    if (chosen !== undefined) {
      return chosen;
    }

    return (check.id === 'smells' && check.mark === 'warn') || (check.id === 'tests' && check.mark === 'bad') || (check.id === 'review' && check.mark === 'warn');
  }

  protected toggle(item: QueueItem, check: QueueCheck): void {

    const key = this.key(item, check.id);
    const open = this.isOpen(item, check);

    this.toggled.update((map) => new Map(map).set(key, !open));
  }

  /** Of een controle details heeft om te openen. */
  protected hasDetail(item: QueueItem, check: QueueCheck): boolean {

    switch (check.id) {
      case 'tests':
        return item.test !== null;
      case 'smells':
        return item.smells.length > 0;
      case 'review':
        return this.findings(item).length > 0;
      default:
        return false;
    }
  }

  /** Wat er op de knop van een controle staat. */
  protected toggleText(item: QueueItem, check: QueueCheck): string {

    if (this.isOpen(item, check)) {
      return 'Hide';
    }

    return check.id === 'tests' ? 'Output' : 'Show';
  }

  /** Bij een mislukte test eerst de foutregels; met "Full output" de hele uitvoer. */
  protected readonly fullOutput = signal<ReadonlySet<string>>(new Set());

  protected toggleFull(item: QueueItem): void {

    this.fullOutput.update((paths) => toggled(paths, item.path));
  }

  protected failureLines(item: QueueItem): string[] {

    return failureLines(item.test?.output ?? '');
  }

  protected toggleSmells(item: QueueItem): void {

    this.allSmells.update((paths) => toggled(paths, item.path));
  }

  /** De smells die de kaart toont: de eerste paar, of alle als de gebruiker erom vroeg. */
  protected smellsOf(item: QueueItem): QueueSmell[] {

    return this.allSmells().has(item.path) ? item.smells : item.smells.slice(0, this.shownSmells);
  }

  /** Of de branch pakketten toevoegt die op te zoeken zijn. */
  protected hasNewPackages(item: QueueItem): boolean {

    return item.smells.some((smell) => smell.kind === SmellKind.SmellDependency || smell.kind === SmellKind.SmellIndirectDependency);
  }

  /** Toont eerst wat er verstuurd zou worden; zie `PackageCheckDialog`. */
  protected checkPackages(item: QueueItem): void {

    const root = this.repositories.repository()?.root;

    if (root !== undefined) {
      void openPackageCheck(this.dialog, { root, path: item.path, branch: item.branch });
    }
  }

  /** Vergelijkt met de lokale database; zie `VulnerabilityDialog`. */
  protected checkVulnerabilities(item: QueueItem): void {

    const root = this.repositories.repository()?.root;

    if (root !== undefined) {
      void openVulnerabilityCheck(this.dialog, { root, path: item.path, branch: item.branch });
    }
  }

  /** Wat Claude vond dat meer is dan een opmerking, hoogstens drie; de rest staat in het getal. */
  protected findings(item: QueueItem): QueueFinding[] {

    return (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info').slice(0, 3);
  }

  /** Onderaan rechts, klein: hoe lang de branch in de rij staat, de ronde, en hoe vaak de opdracht vanzelf ging. */
  protected readonly timingsText = timingsText;

  protected footText(item: QueueItem): string {

    const parts = [`queued ${timeAgo(new Date(item.queuedAt))}`];

    if (item.rounds > 1) {
      parts.push(`round ${item.rounds}`);
    }

    return parts.join(' · ');
  }

  /** Of Note… in het menu staat: als er iets te herstellen is. */
  protected canNote(item: QueueItem): boolean {

    return item.feedback !== '' || item.state === QueueState.QueueConflict || item.state === QueueState.QueueFailed;
  }

  protected canRetry(item: QueueItem): boolean {

    return item.state === QueueState.QueueConflict || item.state === QueueState.QueueFailed;
  }
}

