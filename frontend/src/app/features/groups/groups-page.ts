import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { START_VIEW } from '../../core/start-view';
import { GroupFetchView, GroupStore } from '../../core/state/group-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AcrossRepository, Backend, Group, GroupFolder } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { plural } from '../../shared/format';
import { letterOf, toneOf } from '../shell/repository-choices';
import { groupLine, groupSentence, stateChips } from './group-view';
import { fetchLabel, fetchSummary, folderProblem } from './groups-text';

/**
 * Groepen van repositories (canvas D26): links de groepen, elk met één regel hoe zijn repositories erbij staan; rechts de gekozen
 * groep als dossier, met één zin, de acties op één rij (Open as tabs, Fetch all, Across repositories) en elke repository met
 * labels voor zijn stand. Rename en Delete staan in ⋯. De stand komt van `acrossLocal`: alleen git, er gaat niets naar een forge.
 *
 * Een map die niet meer bestaat, wordt gemeld en blijft staan tot de gebruiker hem zelf weghaalt.
 */
@Component({
  selector: 'app-groups-page',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, ErrorBanner, Icon],
  templateUrl: './groups-page.html',
  styleUrl: './groups-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GroupsPage {

  protected readonly store = inject(GroupStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  protected readonly errorMessage = errorText(this.store.error, true);
  protected readonly fetchLabel = fetchLabel;
  protected readonly folderProblem = folderProblem;
  protected readonly fetchSummary = fetchSummary;
  protected readonly stateChips = stateChips;
  protected readonly letterOf = letterOf;
  protected readonly toneOf = toneOf;

  /** De naam van de gekozen groep; zonder keuze de eerste. */
  private readonly chosenName = signal<string | null>(null);
  protected readonly chosen = computed(() => {
    const groups = this.store.groups();
    const name = this.chosenName()?.toLowerCase();

    return groups.find((group) => group.name.toLowerCase() === name) ?? groups[0] ?? null;
  });

  /** De lokale stand per map, zodra die binnen is. */
  private readonly statesState = signal<ReadonlyMap<string, AcrossRepository>>(new Map());
  protected readonly states = this.statesState.asReadonly();

  protected readonly lineOf = (group: Group): string => groupLine(group, this.statesState());
  protected readonly sentence = computed(() => {
    const group = this.chosen();

    return group === null ? '' : groupSentence(group, this.statesState());
  });

  constructor() {

    void this.store.load();

    // Zodra de groepen er zijn of veranderen, en na het ophalen: de stand van elke map opnieuw.
    effect(() => {
      const groups = this.store.groups();
      const running = this.store.fetch()?.running === true;

      if (!running) {
        untracked(() => void this.readStates(groups));
      }
    });
  }

  /** Leest de lokale stand van alle mappen van alle groepen; een map die in meer groepen staat, één keer. */
  private async readStates(groups: readonly Group[]): Promise<void> {

    const seen = new Set<string>();
    const asks: Promise<void>[] = [];

    for (const group of groups) {
      for (const folder of group.folders) {
        const key = folder.path.toLowerCase();

        if (folder.status !== 'ok' || seen.has(key)) {
          continue;
        }

        seen.add(key);
        asks.push(
          this.backend.acrossLocal(group.name, folder.path).then(
            (state) => this.statesState.update((states) => new Map(states).set(folder.path, state)),
            () => undefined,
          ),
        );
      }
    }

    await Promise.all(asks);
  }

  protected choose(group: Group): void {

    this.chosenName.set(group.name);
  }

  protected stateOf(folder: GroupFolder): AcrossRepository | null {

    return this.statesState().get(folder.path) ?? null;
  }

  protected async create(): Promise<void> {

    const answer = await prompt(this.dialog, { title: 'New group', label: 'Name', confirm: 'Create' });

    if (answer !== null && (await this.store.create(answer.value))) {
      this.chosenName.set(answer.value);
    }
  }

  protected async rename(group: Group): Promise<void> {

    const answer = await prompt(this.dialog, { title: `Rename ${group.name}`, label: 'New name', value: group.name, confirm: 'Rename' });

    if (answer !== null && (await this.store.rename(group.name, answer.value))) {
      this.chosenName.set(answer.value);
    }
  }

  protected async remove(group: Group): Promise<void> {

    const sure = await confirm(this.dialog, {
      title: `Delete ${group.name}?`,
      message: 'The group is removed. The repositories in it stay where they are, and tabs that are open stay open.',
      confirm: 'Delete group',
      danger: true,
    });

    if (sure) {
      await this.store.remove(group.name);
      this.chosenName.set(null);
    }
  }

  protected async addFolder(group: Group): Promise<void> {

    await this.store.addFolder(group.name);
  }

  protected async removeFolder(event: Event, group: Group, folder: GroupFolder): Promise<void> {

    event.stopPropagation();
    await this.store.removeFolder(group.name, folder.path);
  }

  /** Opent één repository van de groep als tab. */
  protected async openFolder(folder: GroupFolder): Promise<void> {

    if (folder.status === 'ok' && (await this.repositories.open(folder.path))) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async openAll(group: Group): Promise<void> {

    const result = await this.store.openAll(group.name);

    // Een toast, want zodra er één opengaat, gaat de app naar die repository en is deze pagina weg.
    if (result.skipped.length > 0) {
      const names = result.skipped.map((folder) => folder.name).join(', ');

      this.toasts.error(`${plural(result.skipped.length, 'folder')} of ${group.name} could not be opened: ${names}. Repository groups shows why.`);
    }

    if (result.opened > 0) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async fetch(group: Group): Promise<void> {

    await this.store.fetchGroup(group.name);
  }

  protected across(group: Group): void {

    void this.router.navigate(['/across'], { queryParams: { group: group.name } });
  }

  protected acrossTabs(): void {

    void this.router.navigate(['/across']);
  }

  /** Of de voortgang van het ophalen bij deze groep hoort. */
  protected fetchOf(group: Group): GroupFetchView | null {

    const view = this.store.fetch();

    return view !== null && view.group.toLowerCase() === group.name.toLowerCase() ? view : null;
  }
}
