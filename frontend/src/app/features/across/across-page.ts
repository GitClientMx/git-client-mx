import { ChangeDetectionStrategy, Component, computed, inject, signal, viewChild } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { START_VIEW } from '../../core/start-view';
import { AcrossRow, AcrossStore } from '../../core/state/across-store';
import { GroupStore } from '../../core/state/group-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { errorText } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { letterOf, toneOf } from '../shell/repository-choices';
import { ciText, localText, problemText, reasonText } from './across-text';
import { AcrossRemotes } from './across-remotes';
import { ciTone, countsOf, hasItems, totalsOf, wantsYou } from './across-view';

/** De lijst in de tab Repository waar een klik heen gaat. */
type Place = 'issues' | 'requests' | 'runs';

/**
 * Across repositories (canvas D26): eerst de totalen over alle repositories (wacht op je review, jouw requests, aan jou
 * toegewezen, commits om te pushen), dan één regel per repository in kolommen: de lokale stand, de CI van de hoofdbranch en de
 * aantallen. Een nul is een vaag streepje, onbekend een vraagteken; een regel met iets voor jou valt op en klapt open met de
 * requests en issues zelf. Wie "jij" bent, bepaalt het token van de host van elke repository. De pagina vraagt de forges alleen
 * bij het openen en bij Refresh; een klik opent de repository in de tab Repository op de juiste lijst.
 */
@Component({
  selector: 'app-across-page',
  imports: [AcrossRemotes, ErrorBanner, Icon],
  templateUrl: './across-page.html',
  styleUrl: './across-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AcrossPage {

  protected readonly store = inject(AcrossStore);
  protected readonly groups = inject(GroupStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected readonly errorMessage = errorText(this.store.error, true);
  protected readonly localText = localText;
  protected readonly problemText = problemText;
  protected readonly reasonText = reasonText;
  protected readonly ciText = ciText;
  protected readonly ciTone = ciTone;
  protected readonly countsOf = countsOf;
  protected readonly wantsYou = wantsYou;
  protected readonly hasItems = hasItems;
  protected readonly letterOf = letterOf;
  protected readonly toneOf = toneOf;
  protected readonly plural = plural;

  protected readonly totals = computed(() => totalsOf(this.store.rows()));
  /** Het overzicht, of de remotes van alle repositories (canvas D35); `?show=remotes` opent die. */
  protected readonly show = signal<'overview' | 'remotes'>(this.route.snapshot.queryParamMap.get('show') === 'remotes' ? 'remotes' : 'overview');
  private readonly remotes = viewChild(AcrossRemotes);
  /** De regels die de gebruiker open- of dichtklapte; zonder keuze staat een regel met iets voor jou open. */
  private readonly toggled = signal<ReadonlyMap<string, boolean>>(new Map());

  constructor() {

    void this.groups.load();
    void this.store.show(this.route.snapshot.queryParamMap.get('group') ?? '');
  }

  protected choose(group: string): void {

    void this.router.navigate([], { queryParams: group === '' ? {} : { group }, replaceUrl: true });
    void this.store.show(group);
  }

  protected refresh(): void {

    void this.store.refresh();
    this.remotes()?.refresh();
  }

  protected setShow(show: 'overview' | 'remotes'): void {

    this.show.set(show);
    void this.router.navigate([], { queryParams: { show: show === 'remotes' ? 'remotes' : null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected isOpen(row: AcrossRow): boolean {

    return hasItems(row) && (this.toggled().get(row.path) ?? true);
  }

  protected toggle(row: AcrossRow): void {

    if (hasItems(row)) {
      const open = this.isOpen(row);

      this.toggled.update((map) => new Map(map).set(row.path, !open));
    }
  }

  /** Een aantal in een kolom: een streepje voor nul, een vraagteken als de forge het niet weet. */
  protected countText(row: AcrossRow, kind: 'review' | 'mine' | 'issues'): string {

    const counts = countsOf(row);

    if (counts === null) {
      return row.loading ? '' : '?';
    }

    return counts[kind] === 0 ? '–' : String(counts[kind]);
  }

  /** Opent de repository in een tab, op de standaardweergave. */
  protected async open(row: AcrossRow): Promise<void> {

    if (await this.repositories.open(row.path)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  /** Opent de repository bij de lokale stand: de wijzigingen. */
  protected async openChanges(row: AcrossRow): Promise<void> {

    if (await this.repositories.open(row.path)) {
      await this.router.navigateByUrl('/changes');
    }
  }

  /** Opent de repository in de tab Repository, op de lijst en het ding waar de klik over ging (`issue:7`, `request:12`, `run:<sha>`). */
  protected async openAt(row: AcrossRow, view: Place, choose: string): Promise<void> {

    if (await this.repositories.open(row.path)) {
      await this.router.navigate(['/repository'], { queryParams: { view, choose } });
    }
  }
}
