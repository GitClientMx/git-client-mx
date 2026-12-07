import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { BlameCommit, Backend, CommitDetails } from '../../core/wails/backend';
import { LineRange } from '../../shared/diff/diff-rows';
import { plural, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { CopyText } from '../../shared/ui/copy-text';
import { originLabel } from '../history/origin-mark';
import { BlameRow, CommitShare, authorShares, authorsText, ageText, commitShares, places, placesText } from './blame-summary';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { TranscriptExcerptView } from '../../shared/transcript-excerpt';

/**
 * De kolom rechts in Blame (canvas D15): zonder keuze wie het bestand schreef (de commits, de auteurs, de leeftijd); met
 * een gekozen regel de commit daarvan als dossier, met wat je ermee kunt en waar zijn regels staan.
 */
@Component({
  selector: 'app-blame-aside',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, Icon, ShortHashPipe, TranscriptExcerptView],
  templateUrl: './blame-aside.html',
  styleUrl: './blame-aside.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BlameAside {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  /** De map van de open repository, voor het uittreksel. */
  protected readonly repository = computed(() => this.repositories.repository()?.root);
  protected readonly navigation = inject(FileNavigation);
  private readonly copier = inject(CopyText);

  /** Het pad van het bestand van de blame. */
  readonly path = input.required<string>();
  readonly rows = input.required<readonly BlameRow[]>();
  readonly selection = input<LineRange | null>(null);
  /** De kleur van de streep per commit, zoals links. */
  readonly colors = input<ReadonlyMap<string, string>>(new Map());

  /** Naar een regel: kiezen en erheen scrollen. */
  readonly jump = output<number>();
  /** De geschiedenis van de gekozen regels. */
  readonly lineHistory = output();
  /** Dezelfde regel in de versie vóór de commit. */
  readonly before = output<BlameRow>();

  protected readonly timeAgo = timeAgo;
  protected readonly plural = plural;

  /** De regel waar de keuze begint: die bepaalt de commit. */
  protected readonly chosen = computed<BlameRow | null>(() => {
    const selection = this.selection();

    return selection === null ? null : (this.rows().find((row) => row.line === selection.start) ?? null);
  });

  protected readonly commit = computed<BlameCommit | null>(() => this.chosen()?.commit ?? null);
  protected readonly shares = computed(() => commitShares(this.rows()));
  protected readonly authors = computed(() => authorShares(this.rows()));
  protected readonly committedLines = computed(() => this.rows().filter((row) => row.commit !== null).length);
  protected readonly authorsText = computed(() => authorsText(this.authors(), this.committedLines()));
  protected readonly ageText = computed(() => ageText(this.rows()));

  /** Hoeveel regels er van een agent kwamen: commits met de vraag van een agent. */
  protected readonly agentLines = computed(() => this.rows().filter((row) => row.commit !== null && row.commit.intent !== '').length);

  /** Per agent hoeveel regels hij schreef, volgens de herkomst van hun commit (nice 71); een mens-aanpassing telt niet mee. */
  protected readonly originText = computed(() => {
    const counts = new Map<string, number>();

    for (const row of this.rows()) {
      const agent = row.commit?.origin?.agent;

      if (agent !== undefined) {
        counts.set(agent, (counts.get(agent) ?? 0) + 1);
      }
    }

    const parts = [...counts].map(([agent, lines]) => `${agent} wrote ${plural(lines, 'line')}`);

    return parts.length === 0 ? '' : `${parts.join(', ')} of the ${this.rows().length}; the rest was written or changed later by a person.`;
  });

  /** "Written by Claude Code (claude-opus-4)" voor de gekozen commit; leeg zonder herkomst. */
  protected readonly originLabel = computed(() => {
    const origin = this.commit()?.origin;

    return origin ? originLabel(origin) : '';
  });

  /** De regels van de gekozen commit in dit bestand. */
  protected readonly share = computed<CommitShare | null>(() => {
    const commit = this.commit();

    return commit === null ? null : (this.shares().find((item) => item.commit.hash === commit.hash) ?? null);
  });

  /** "3 of the 17 lines are from this commit, in 2 places: lines 11–12 and 17." */
  protected readonly inThisFile = computed(() => {
    const share = this.share();

    if (share === null) {
      return '';
    }

    const total = this.rows().length;
    const where = share.places.length === 1 ? placesText(share.places) : `${share.places.length} places: ${placesText(share.places)}`;

    return share.lines === total
      ? `Every line of this file is from this commit.`
      : `${share.lines} of the ${total} lines are from this commit, in ${where}.`;
  });

  /** De regels zonder commit, in stukken. */
  protected readonly uncommitted = computed(() => places(this.rows().filter((row) => row.commit === null).map((row) => row.line)));

  /** "Line 4 is only in your working tree." */
  protected readonly uncommittedText = computed(() => {
    const ranges = this.uncommitted();
    const text = placesText(ranges);
    const single = ranges.length === 1 && ranges[0].start === ranges[0].end;

    return `${text.charAt(0).toUpperCase()}${text.slice(1)} ${single ? 'is' : 'are'} only in your working tree.`;
  });

  /** De details van de gekozen commit: het bericht en de bestanden. */
  protected readonly details = signal<CommitDetails | null>(null);
  private readonly request = new Latest();

  /** "4 files changed, +9 −2"; leeg zonder details. */
  protected readonly changed = computed(() => {
    const details = this.details();

    if (details === null) {
      return '';
    }

    const added = details.files.reduce((sum, file) => sum + (file.lines?.added ?? 0), 0);
    const deleted = details.files.reduce((sum, file) => sum + (file.lines?.deleted ?? 0), 0);

    return `${plural(details.files.length, 'file')} changed, +${added} −${deleted}`;
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const hash = this.commit()?.hash ?? null;

      untracked(() => void this.loadDetails(root, hash));
    });
  }

  protected color(hash: string): string {

    return this.colors().get(hash) ?? 'var(--color-border)';
  }

  protected authorWidth(lines: number): string {

    return `${(100 * lines) / Math.max(1, this.committedLines())}%`;
  }

  protected copyHash(commit: BlameCommit): void {

    this.copier.copy(commit.hash, 'the commit hash');
  }

  /** De vraag van de agent zonder "Request: " ervoor. */
  protected intentText(intent: string): string {

    return intent.replace(/^Request:\s*/, '');
  }

  private async loadDetails(root: string | undefined, hash: string | null): Promise<void> {

    const isCurrent = this.request.next();

    this.details.set(null);

    if (root === undefined || hash === null) {
      return;
    }

    try {
      const details = await this.backend.commitDetails(root, hash);

      if (isCurrent()) {
        this.details.set(details);
      }
    } catch {
      // Zonder details staan het onderwerp en de regels er nog; het kaartje met het bericht blijft weg.
    }
  }
}
