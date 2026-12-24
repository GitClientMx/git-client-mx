import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SystemStore } from '../../core/state/system-store';
import { RecentRepository } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { cloneSource, letterOf, looksLikeAddress, toneOf } from '../shell/repository-choices';
import { cloneAndOpen } from './clone-dialog';
import { createProjectAndOpen } from './new-project-wizard';
import { createAndOpen } from './new-repository-dialog';
import { missingText, recentList, whenText } from './start-recent';
import { START_VIEW } from '../../core/start-view';
import { InputText } from '../../shared/ui/field-events';
import { CopyText } from '../../shared/ui/copy-text';

/**
 * Het startscherm (canvas D25): één veld dat de recente repositories filtert en van een geplakt adres een kloon maakt,
 * drie manieren om te beginnen (een map openen, klonen, nieuw), en de recente repositories met hun worktrees eronder.
 * Mappen die er niet meer zijn staan samen op één regel, met Forget them. Git staat onderaan als statusregel; ontbreekt
 * hij, dan staat dat bovenaan en wachten de rest.
 *
 * Een rechtsklik op een recente repository opent hem, kopieert het pad of haalt hem uit de lijst.
 */
@Component({
  selector: 'app-start-page',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon, InputText],
  templateUrl: './start-page.html',
  styleUrl: './start-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StartPage {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  protected readonly copyText = inject(CopyText);

  protected readonly letterOf = letterOf;
  protected readonly toneOf = toneOf;

  protected readonly filter = signal('');
  /** Het getypte, als het een adres is om te klonen. */
  protected readonly address = computed(() => (looksLikeAddress(this.filter()) ? this.filter().trim() : null));
  protected readonly clone = computed(() => {
    const address = this.address();

    return address === null ? null : { url: address, ...cloneSource(address) };
  });
  protected readonly list = computed(() => recentList(this.repository.recent(), this.address() === null ? this.filter() : ''));
  protected readonly missingText = computed(() => missingText(this.list().missing));
  protected readonly missingTitle = computed(() => `No longer there: ${this.list().missing.map((item) => item.path).join(', ')}`);
  /** Of er iets is om te kiezen: zonder git, of terwijl er een opent, niet. */
  protected readonly ready = computed(() => this.system.gitUsable() && !this.repository.opening());

  protected readonly gitProblem = computed(() => {
    const error = this.system.error();

    if (error !== null) {
      return describeError(error);
    }

    const info = this.system.gitInfo();

    if (info !== null && !info.supported) {
      return `Git ${info.version} is too old; this app needs at least ${info.minimum}.`;
    }

    return null;
  });

  constructor() {

    void this.repository.loadRecent();
  }

  protected onInput(value: string): void {

    this.filter.set(value);
  }

  /** Enter in het veld: het adres klonen, of de eerste repository die past openen. Escape maakt het veld leeg. */
  protected onKeydown(event: KeyboardEvent): void {

    if (event.key === 'Escape') {
      this.filter.set('');

      return;
    }

    if (event.key !== 'Enter' || !this.ready()) {
      return;
    }

    event.preventDefault();

    const clone = this.clone();
    const first = this.list().groups[0];

    if (clone !== null) {
      void this.cloneFrom(clone.url);
    } else if (first !== undefined && this.filter().trim() !== '') {
      void this.openRecent(first.repository);
    }
  }

  protected async open(): Promise<void> {

    if (await this.repository.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async cloneFrom(url = ''): Promise<void> {

    if (await cloneAndOpen(this.dialog, this.repository, url)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async create(): Promise<void> {

    if (await createAndOpen(this.dialog, this.repository)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async project(): Promise<void> {

    if (await createProjectAndOpen(this.dialog, this.repository)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected groups(): void {

    void this.router.navigateByUrl('/groups');
  }

  protected async openRecent(recent: RecentRepository): Promise<void> {

    if (await this.repository.open(recent.path)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected forget(event: Event, recent: RecentRepository): void {

    event.stopPropagation();
    void this.repository.forgetRecent(recent.path);
  }

  /** Haalt alle mappen die er niet meer zijn uit de lijst. */
  protected async forgetMissing(): Promise<void> {

    for (const item of this.list().missing) {
      await this.repository.forgetRecent(item.path);
    }
  }

  protected when(recent: RecentRepository): string {

    return whenText(new Date(recent.openedAt));
  }
}
