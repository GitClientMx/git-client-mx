import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { HOTSPOT_MONTHS } from '../../core/state/hotspot-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, Tour, TourCoFile, TourDir, TourMapStatus, TourProposal, TourSummary } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue, plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { showSent } from '../assistant/sent-dialog';
import { dirLabel, recency } from './tour-format';

/**
 * De Repository tour (ROADMAP 79, eerste stap): een kaart van de mappen uit wat de geschiedenis zegt, zonder Claude. Per map
 * commits, auteurs, wie hem het laatst en het meest aanraakte, de hotspots (van 75) en welke mappen samen veranderen. Elk
 * getal is een knop naar de commits erachter. De tekst is te kopiëren als Markdown. Het is een "map from history": het kan
 * afwijken van hoe de code echt is opgebouwd, en de dialoog zegt dat, met de datum en de commit waarop hij is gemaakt.
 *
 * Vervolg: een voorstel als diff op ARCHITECTURE.md (de app schrijft het bestand nooit zelf, net als bij Suggest rules), een
 * melding als de kaart in dat bestand verouderd is, een samenvatting van Claude via de preview (Show what is sent), en per
 * hotspot de bestanden die er vaak mee veranderen.
 */
@Component({
  selector: 'app-repo-tour-dialog',
  imports: [DatePipe, NgTemplateOutlet],
  template: `
    <div class="dialog dialog--wide tour">
      <h2 id="tour-title" class="dialog__title">Repository tour</h2>
      <p id="tour-message" class="dialog__message">
        A map from history: where the changes happened, per folder. It comes from the commits, not from the code, so it can differ from
        how the code is really built. Nothing is sent anywhere.
      </p>
      <div class="tour__bar">
        <label>
          Window
          <select class="toolbar__select" aria-label="Time window" [disabled]="loading()" (change)="setMonths($event)">
            @for (months of monthChoices; track months) {
              <option [value]="months" [selected]="months === selectedMonths()">{{ plural(months, 'month') }}</option>
            }
          </select>
        </label>
      </div>
      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      }
      @if (loading()) {
        <p role="status">Reading the history…</p>
      }
      @if (tour(); as shown) {
        <p class="tour__summary" role="status">
          Made on {{ shown.generatedAt | date: 'yyyy-MM-dd HH:mm' }} at commit
          <button type="button" class="tour__link mono" [title]="shown.headSubject" (click)="openCommit(shown.head)">{{ shown.headShort }}</button>
          ({{ shown.headSubject }}). {{ plural(shown.commits, 'commit') }} in the last {{ plural(shown.months, 'month') }}
          @if (shown.truncated) {
            ; older commits in this window were left out
          }
          @if (shown.bulk > 0) {
            ; {{ plural(shown.bulk, 'bulk commit') }} ignored
          }.
        </p>
        @if (status(); as map) {
          @if (map.hasMap && map.stale) {
            <p class="tour__stale" role="status">
              {{ map.file }} has a map made on {{ map.date }} at commit <span class="mono">{{ map.commit.slice(0, 7) }}</span>,
              @if (map.behind < 0) {
                a commit that is no longer in the history.
              } @else {
                {{ plural(map.behind, 'commit') }} ago.
              }
              It is out of date.
              <button type="button" class="tour__link" [disabled]="busy()" (click)="propose()">Propose an update</button>
            </p>
          }
        }
        @if (summary(); as text) {
          <section class="tour__summary-box" aria-label="Summary by Claude">
            <h3 class="tour__heading">Summary by Claude</h3>
            <p class="selectable">{{ text.overview }}</p>
            <ul class="tour__notes">
              @for (note of text.folders; track note.path) {
                <li>
                  <button type="button" class="tour__link mono" title="Show the commits that changed this folder" (click)="openDir(note.path)">{{ label(note.path) }}</button>
                  <span class="selectable">{{ note.note }}</span>
                </li>
              }
            </ul>
            <p class="tour__summary">Written by Claude from the counts on this map; it can be wrong.</p>
          </section>
        }
        @if (proposal(); as shown) {
          <section class="tour__proposal" [attr.aria-label]="'Proposal for ' + shown.file">
            <h3 class="tour__heading">Proposal for {{ shown.file }}</h3>
            @if (shown.diff === '') {
              <p>{{ shown.file }} already has this map.</p>
            } @else {
              <p class="tour__summary">
                The app does not write {{ shown.file }}. Read the diff and apply it yourself; the map goes between two markers, so a next
                proposal replaces only that part.
              </p>
              <pre class="tour__diff selectable">{{ shown.diff }}</pre>
            }
          </section>
        }
        <table class="tour__table">
          <thead>
            <tr>
              <th scope="col">Folder</th>
              <th scope="col" class="tour__number">Commits</th>
              <th scope="col" class="tour__number">Authors</th>
              <th scope="col">Most commits</th>
              <th scope="col">Last change</th>
              <th scope="col">Hotspots</th>
            </tr>
          </thead>
          <tbody>
            @for (dir of topDirs(); track dir.path) {
              <ng-container *ngTemplateOutlet="row; context: { dir: dir }" />
            }
          </tbody>
        </table>
        @if (pairs().length > 0) {
          <h3 class="tour__heading">Folders that often change together</h3>
          <ul class="tour__pairs">
            @for (pair of pairs(); track pair.a + '|' + pair.b) {
              <li>
                <span class="mono">{{ label(pair.a) }}</span> and <span class="mono">{{ label(pair.b) }}</span>:
                {{ plural(pair.commits, 'commit') }}
                @for (hash of pair.samples; track hash) {
                  <button type="button" class="tour__link mono" title="Open this commit, one of those that changed both" (click)="openCommit(hash)">{{ hash.slice(0, 7) }}</button>
                }
              </li>
            }
          </ul>
        }
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="close()">{{ loading() || busy() ? 'Cancel' : 'Close' }}</button>
        <button type="button" class="button" [disabled]="loading() || busy()" (click)="load()">Refresh</button>
        <button type="button" class="button" [disabled]="tour() === null || busy()" (click)="propose()">Propose for ARCHITECTURE.md</button>
        @if (proposal(); as shown) {
          @if (shown.diff !== '') {
            <button type="button" class="button" (click)="copyDiff()">{{ copiedDiff() ? 'Copied' : 'Copy diff' }}</button>
          }
        }
        <button type="button" class="button" [disabled]="tour() === null || busy()" (click)="summarize(true)">Show what is sent</button>
        <button type="button" class="button" [disabled]="tour() === null || busy()" (click)="summarize(false)">
          {{ summary() === null ? 'Summarize with Claude' : 'Summarize again' }}
        </button>
        <button type="button" class="button button--primary" [disabled]="tour() === null" (click)="copy()">
          {{ copied() ? 'Copied' : 'Copy as Markdown' }}
        </button>
      </div>
    </div>

    <ng-template #row let-dir="dir">
      <tr>
        <td class="mono">
          @if (children(dir.path).length > 0) {
            <button type="button" class="tour__link" [attr.aria-expanded]="isOpen(dir.path)" [title]="'Show the folders inside ' + label(dir.path)" (click)="toggle(dir.path)">
              {{ isOpen(dir.path) ? '▾' : '▸' }}
            </button>
          }
          <button
            type="button"
            class="tour__link"
            [title]="dir.path === root ? 'Show the commits that changed the files in the root' : 'Show the commits that changed this folder'"
            (click)="openDir(dir.path)"
          >
            {{ label(dir.path) }}
          </button>
        </td>
        <td class="tour__number">
          <button type="button" class="tour__link" title="Open the newest commit that changed this folder" (click)="openCommit(dir.samples[0])">{{ dir.commits }}</button>
        </td>
        <td class="tour__number">{{ dir.authors }}</td>
        <td>{{ dir.top.name }} ({{ dir.top.commits }})</td>
        <td [title]="(dir.lastChange | date: 'yyyy-MM-dd') + ' by ' + dir.last.name">{{ ago(dir) }} by {{ dir.last.name }}</td>
        <td><ng-container *ngTemplateOutlet="hotspotList; context: { dir: dir }" /></td>
      </tr>
      @if (isOpen(dir.path)) {
        @for (child of children(dir.path); track child.path) {
          <tr class="tour__child">
            <td class="mono"><button type="button" class="tour__link" title="Show the commits that changed this folder" (click)="openDir(child.path)">{{ label(child.path) }}</button></td>
            <td class="tour__number">
              <button type="button" class="tour__link" title="Open the newest commit that changed this folder" (click)="openCommit(child.samples[0])">{{ child.commits }}</button>
            </td>
            <td class="tour__number">{{ child.authors }}</td>
            <td>{{ child.top.name }} ({{ child.top.commits }})</td>
            <td>{{ ago(child) }} by {{ child.last.name }}</td>
            <td><ng-container *ngTemplateOutlet="hotspotList; context: { dir: child }" /></td>
          </tr>
        }
      }
    </ng-template>

    <ng-template #hotspotList let-dir="dir">
      @for (file of dir.hotspots; track file.path) {
        <div>
          <button type="button" class="tour__link mono" [title]="file.risk + ' risk hint, ' + file.commits + ' commits: show its history'" (click)="openDir(file.path)">
            {{ file.path.slice(file.path.lastIndexOf('/') + 1) }}
          </button>
          <button
            type="button"
            class="tour__link"
            [attr.aria-expanded]="coChange().has(file.path)"
            [attr.aria-label]="'Files that change with ' + file.path"
            title="Show the files that often change in the same commits"
            (click)="toggleCoChange(file.path)"
          >
            {{ coChange().has(file.path) ? '−' : '+' }}
          </button>
          @if (coChange().get(file.path); as partners) {
            <div class="tour__co">
              @if (partners.length === 0) {
                No file changes with it often enough.
              } @else {
                Changes with:
                @for (partner of partners; track partner.path) {
                  <button type="button" class="tour__link mono" [title]="plural(partner.commits, 'commit') + ' together: show its history'" (click)="openDir(partner.path)">
                    {{ partner.path.slice(partner.path.lastIndexOf('/') + 1) }} ({{ partner.commits }})
                  </button>
                }
              }
            </div>
          }
        </div>
      }
    </ng-template>
  `,
  styleUrl: './repo-tour-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepoTourDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);
  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly tour = signal<Tour | null>(null);
  protected readonly status = signal<TourMapStatus | null>(null);
  protected readonly proposal = signal<TourProposal | null>(null);
  protected readonly summary = signal<TourSummary | null>(null);
  /** Per hotspot de bestanden die er vaak mee veranderen, nadat de gebruiker ernaar vroeg. */
  protected readonly coChange = signal<ReadonlyMap<string, TourCoFile[]>>(new Map());
  /** Een voorstel of samenvatting is bezig (naast de telling van de kaart zelf). */
  protected readonly busy = signal(false);
  protected readonly copiedDiff = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loading = signal(false);
  protected readonly copied = signal(false);
  protected readonly selectedMonths = signal(12);
  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  protected readonly monthChoices = HOTSPOT_MONTHS;
  protected readonly root = '.';
  protected readonly plural = plural;
  protected readonly describe = describeError;
  protected readonly label = dirLabel;

  protected readonly topDirs = computed(() => (this.tour()?.dirs ?? []).filter((dir) => dir.depth === 1));
  protected readonly pairs = computed(() => (this.tour()?.pairs ?? []).filter((pair) => pair.depth === 1));

  private current: Operation<Tour> | null = null;
  /** Het voorstel of de samenvatting die nu loopt; Cancel stopt die eerst. */
  private side: Operation<unknown> | null = null;
  /** Het laatst gevraagde venster; een traag antwoord op een eerder telt niet meer. */
  private latest = 0;

  constructor() {

    this.load();
  }

  /** Leest de geschiedenis (opnieuw). De backend onthoudt het resultaat per HEAD en dag, dus herhalen kost niets. */
  protected load(): void {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {

      return;
    }

    const request = ++this.latest;

    this.current?.cancel();
    this.error.set(null);
    this.copied.set(false);
    this.proposal.set(null);
    this.coChange.set(new Map());
    this.loading.set(true);

    const operation = this.backend.repositoryTour(root, { months: this.selectedMonths(), maxCommits: 0 });

    // De melding dat de kaart in ARCHITECTURE.md verouderd is hoort niet bij het venster; een fout daarin laat hem weg.
    void this.backend
      .tourMapStatus(root)
      .then((status) => this.status.set(status))
      .catch(() => this.status.set(null));

    this.current = operation;
    void operation.result
      .then((tour) => {
        if (request === this.latest) {
          this.tour.set(tour);
        }
      })
      .catch((error: unknown) => {
        const failure = toAppError(error);

        // Annuleren is geen fout om te tonen.
        if (request === this.latest && failure.code !== 'cancelled') {
          this.error.set(failure);
        }
      })
      .finally(() => {
        if (request === this.latest) {
          this.loading.set(false);
          this.current = null;
        }
      });
  }

  protected setMonths(event: Event): void {

    this.selectedMonths.set(Number(inputValue(event)));
    this.opened.set(new Set());
    this.load();
  }

  /** De mappen een niveau dieper onder een map van het bovenste niveau. */
  protected children(path: string): TourDir[] {

    return (this.tour()?.dirs ?? []).filter((dir) => dir.parent === path);
  }

  protected isOpen(path: string): boolean {

    return this.opened().has(path);
  }

  protected toggle(path: string): void {

    this.opened.update((set) => {
      const next = new Set(set);

      if (!next.delete(path)) {
        next.add(path);
      }

      return next;
    });
  }

  protected ago(dir: TourDir): string {

    return recency(dir.lastChange, new Date());
  }

  protected copy(): void {

    const tour = this.tour();

    if (tour !== null) {
      this.copied.set(this.clipboard.copy(tour.markdown));
    }
  }

  /** Het voorstel voor ARCHITECTURE.md als diff. De app schrijft niets; de gebruiker neemt de diff zelf over. */
  protected propose(): void {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.busy()) {

      return;
    }

    this.error.set(null);
    this.copiedDiff.set(false);
    this.busy.set(true);

    const operation = this.backend.proposeTourMap(root, { months: this.selectedMonths(), maxCommits: 0 });

    this.side = operation;
    void operation.result
      .then((proposal) => {
        this.proposal.set(proposal);
        this.status.set(proposal.status);
      })
      .catch((error: unknown) => this.fail(error))
      .finally(() => this.idle());
  }

  protected copyDiff(): void {

    const proposal = this.proposal();

    if (proposal !== null) {
      this.copiedDiff.set(this.clipboard.copy(proposal.diff));
    }
  }

  /**
   * Bouwt de preview en stuurt hem. Vraagt de repository om bevestiging, of is `show` gezet (Show what is sent), dan komt eerst
   * het venster met de exacte tekst; sluiten daarvan is niet versturen.
   */
  protected async summarize(show: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.busy()) {

      return;
    }

    this.summary.set(null);
    this.error.set(null);
    this.busy.set(true);

    try {
      const preview = await this.backend.previewTour(root);
      let excluded: string[] = [];

      if (show || preview.confirm) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return;
        }

        excluded = choice.excluded;
      }

      const operation = this.backend.sendTour(root, preview.prompt.id, excluded);

      this.side = operation;
      this.summary.set(await operation.result);
    } catch (error) {
      this.fail(error);
    } finally {
      this.idle();
    }
  }

  /** De bestanden die vaak met een hotspot veranderen, aan of uit; ze worden één keer opgehaald. */
  protected toggleCoChange(path: string): void {

    const root = this.repositories.repository()?.root;

    if (this.coChange().has(path)) {
      this.coChange.update((map) => {
        const next = new Map(map);

        next.delete(path);

        return next;
      });

      return;
    }

    if (root === undefined) {

      return;
    }

    void this.backend
      .fileCoChange(root, path)
      .then((files) => this.coChange.update((map) => new Map(map).set(path, files)))
      .catch((error: unknown) => this.fail(error));
  }

  /** Annuleren is geen fout om te tonen. */
  private fail(error: unknown): void {

    const failure = toAppError(error);

    if (failure.code !== 'cancelled') {
      this.error.set(failure);
    }
  }

  private idle(): void {

    this.side = null;
    this.busy.set(false);
  }

  /** Tijdens het lezen stopt dit de telling, of het voorstel of de samenvatting; anders sluit het de dialoog. */
  protected close(): void {

    if (this.side !== null) {
      this.side.cancel();

      return;
    }

    if (this.current !== null) {
      this.latest++;
      this.current.cancel();
      this.current = null;
      this.loading.set(false);

      return;
    }

    this.ref.close();
  }

  /** De commits van een map of bestand, in Historie. */
  protected openDir(path: string): void {

    this.ref.close();
    void this.navigation.showHistory(path);
  }

  /** Een commit uit de lijst achter een getal, in Historie. */
  protected openCommit(hash: string): void {

    this.ref.close();
    void this.navigation.showCommit(hash);
  }
}

/** Opent de Repository tour. */
export async function showRepoTour(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, RepoTourDialog, { ariaLabelledBy: 'tour-title', ariaDescribedBy: 'tour-message' });
}
