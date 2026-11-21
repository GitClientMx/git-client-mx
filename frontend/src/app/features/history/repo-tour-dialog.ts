import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { HOTSPOT_MONTHS } from '../../core/state/hotspot-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, Tour, TourDir } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue, plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { dirLabel, recency } from './tour-format';

/**
 * De Repository tour (ROADMAP 79, eerste stap): een kaart van de mappen uit wat de geschiedenis zegt, zonder Claude. Per map
 * commits, auteurs, wie hem het laatst en het meest aanraakte, de hotspots (van 75) en welke mappen samen veranderen. Elk
 * getal is een knop naar de commits erachter. De tekst is te kopiëren als Markdown. Het is een "map from history": het kan
 * afwijken van hoe de code echt is opgebouwd, en de dialoog zegt dat, met de datum en de commit waarop hij is gemaakt.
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
        <button type="button" class="button" (click)="close()">{{ loading() ? 'Cancel' : 'Close' }}</button>
        <button type="button" class="button" [disabled]="loading()" (click)="load()">Refresh</button>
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
          @if (dir.path === root) {
            {{ label(dir.path) }}
          } @else {
            <button type="button" class="tour__link" title="Show the commits that changed this folder" (click)="openDir(dir.path)">{{ label(dir.path) }}</button>
          }
        </td>
        <td class="tour__number">
          <button type="button" class="tour__link" title="Open the newest commit that changed this folder" (click)="openCommit(dir.samples[0])">{{ dir.commits }}</button>
        </td>
        <td class="tour__number">{{ dir.authors }}</td>
        <td>{{ dir.top.name }} ({{ dir.top.commits }})</td>
        <td [title]="(dir.lastChange | date: 'yyyy-MM-dd') + ' by ' + dir.last.name">{{ ago(dir) }} by {{ dir.last.name }}</td>
        <td>
          @for (file of dir.hotspots; track file.path) {
            <button type="button" class="tour__link mono" [title]="file.risk + ' risk hint, ' + file.commits + ' commits: show its history'" (click)="openDir(file.path)">
              {{ file.path.slice(file.path.lastIndexOf('/') + 1) }}
            </button>
          }
        </td>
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
            <td>
              @for (file of child.hotspots; track file.path) {
                <button type="button" class="tour__link mono" (click)="openDir(file.path)">{{ file.path.slice(file.path.lastIndexOf('/') + 1) }}</button>
              }
            </td>
          </tr>
        }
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
  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly tour = signal<Tour | null>(null);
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
    this.loading.set(true);

    const operation = this.backend.repositoryTour(root, { months: this.selectedMonths(), maxCommits: 0 });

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

  /** Tijdens het lezen stopt dit de telling; anders sluit het de dialoog. */
  protected close(): void {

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
