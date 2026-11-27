import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { START_VIEW } from '../../core/start-view';
import { AcrossRow, AcrossStore } from '../../core/state/across-store';
import { GroupStore } from '../../core/state/group-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { inputValue } from '../../shared/format';
import { ciText, hasForgePart, localText, problemText, reasonText } from './across-text';

/** De lijst in de tab Repository waar een klik heen gaat. */
type Place = 'issues' | 'requests' | 'runs';

/**
 * Across repositories: per repository van een groep (of van de open tabs) de CI van de hoofdbranch, de open pull requests waar om jouw
 * review gevraagd wordt of die van jou zijn, de aan jou toegewezen issues en de lokale stand. Wie "jij" bent, bepaalt het token van
 * de host van elke repository. De pagina vraagt de forges alleen bij het openen en bij Refresh; een klik opent de repository in
 * de tab Repository op de juiste lijst.
 */
@Component({
  selector: 'app-across-page',
  imports: [ErrorBanner, Icon],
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
  protected readonly hasForgePart = hasForgePart;
  protected readonly ciText = ciText;

  constructor() {

    void this.groups.load();
    void this.store.show(this.route.snapshot.queryParamMap.get('group') ?? '');
  }

  protected choose(event: Event): void {

    const group = inputValue(event);

    void this.router.navigate([], { queryParams: group === '' ? {} : { group }, replaceUrl: true });
    void this.store.show(group);
  }

  protected refresh(): void {

    void this.store.refresh();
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
