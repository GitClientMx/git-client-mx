import { Dialog } from '@angular/cdk/dialog';
import { CdkConnectedOverlay, CdkOverlayOrigin, ConnectedPosition } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { SyncStore } from '../../core/state/sync-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, CompareMode } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { headLabel } from '../../shared/head-label';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { AskClaude } from '../assistant/ask-claude';
import { branchRows } from '../branches/branch-rows';
import { StashRetry } from '../stash/stash-retry';
import { pullWithChoice } from '../sync/pull-strategy-dialog';
import { BranchChoice, SwitchOutlook, branchChoices, switchOutlook } from './branch-choices';
import { TopBarMenus } from './top-bar-menus';

/** Het paneel komt onder de knop, links uitgelijnd; past dat niet, dan erboven. */
const POSITIONS: ConnectedPosition[] = [
  { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top', offsetY: 4 },
  { originX: 'start', originY: 'top', overlayX: 'start', overlayY: 'bottom', offsetY: -4 },
];

/** Zo lang wacht de voorspelling na het kiezen van een regel, zodat snel doorlopen met de pijltjes geen werk geeft. */
const OUTLOOK_DELAY = 150;

/**
 * De branch-knop in de top bar (canvas D22): de huidige branch, en een paneel om snel te wisselen.
 *
 * Bovenaan staat de huidige branch als kaart, met hoe hij tot zijn upstream staat en Push, Pull of Publish. Daaronder
 * één regel per branch, waar hij ook staat (hier en op elke remote), in de groepen van Branches: nog bezig, en
 * ingeklapt de gemergede. Typen filtert, ook op `origin/`; bestaat de getypte naam nog niet, dan is een nieuwe branch
 * de laatste regel. Onderaan zegt een regel wat er met je wijzigingen gebeurt als je naar de gekozen branch wisselt;
 * zou git stoppen, dan kan het via een stash.
 *
 * Het zoekveld is een combobox: pijltjes kiezen een regel, Enter voert hem uit, Ctrl+Enter maakt de getypte branch,
 * Escape sluit. Ctrl+B opent het paneel (zie TopBarMenus).
 */
@Component({
  selector: 'app-branch-menu',
  imports: [CdkConnectedOverlay, CdkOverlayOrigin, RouterLink, Icon, AskClaude, StashRetry],
  templateUrl: './branch-menu.html',
  styleUrls: ['./menu.scss', './panel.scss', './branch-menu.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchMenu {

  protected readonly store = inject(BranchStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);
  protected readonly sync = inject(SyncStore);
  private readonly stash = inject(StashStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  private readonly input = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly positions = POSITIONS;
  protected readonly open = signal(false);
  protected readonly filter = signal('');
  protected readonly active = signal(0);
  protected readonly showMerged = signal(false);
  /** Wat er met je wijzigingen gebeurt bij de gekozen branch; `null` zolang dat niet bekend is. */
  protected readonly outlook = signal<{ ref: string; result: SwitchOutlook } | null>(null);

  protected readonly label = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined ? '' : headLabel(head);
  });
  /** Wisselen kan niet zonder commits, en niet midden in een merge of rebase. */
  protected readonly disabled = computed(() => this.repositories.repository()?.head.unborn !== false || this.operations.operation() !== null);
  private readonly current = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined || head.detached ? 'HEAD' : head.branch;
  });
  private readonly rows = computed(() => branchRows([...this.store.local(), ...this.store.remote()], this.store.remotes()));
  private readonly model = computed(() =>
    branchChoices(this.rows(), this.filter(), this.showMerged(), this.worktrees.worktrees(), this.current()),
  );
  protected readonly groups = computed(() => this.model().groups);
  protected readonly merged = computed(() => this.model().merged);
  protected readonly create = computed(() => this.model().create);
  /** Alle regels in de volgorde van het paneel, met een nieuwe branch als laatste. */
  protected readonly choices = computed(() => {
    const create = this.create();

    return [...this.groups().flatMap((group) => group.choices), ...(create === null ? [] : [create])];
  });
  protected readonly chosen = computed(() => this.choices()[this.active()] ?? null);
  /** Hoeveel branches er zijn naast de huidige, voor "3 of 14" bij het zoekveld. */
  protected readonly total = computed(() => this.rows().filter((row) => !row.current).length);
  protected readonly found = computed(() => this.groups().reduce((count, group) => count + group.choices.length, 0));
  protected readonly errorMessage = errorText(this.store.actionError);

  /** De kaart bovenaan: de huidige branch en hoe hij tot zijn upstream staat. */
  protected readonly head = computed(() => {
    const head = this.repositories.repository()?.head;
    const status = this.changes.status();
    const upstream = status?.upstream ?? '';
    const ahead = status?.ahead ?? 0;
    const behind = status?.behind ?? 0;

    if (head === undefined || head.detached) {
      return { name: this.label(), sub: 'Not on a branch: commits here belong to no branch', action: '' as const, count: 0 };
    }

    if (upstream === '') {
      return { name: head.branch, sub: 'You are here · not on a remote yet', action: 'publish' as const, count: 0 };
    }

    const parts = [
      ahead > 0 ? `${plural(ahead, 'commit')} not on ${upstream} yet` : '',
      behind > 0 ? `${upstream} has ${plural(behind, 'commit')} you don't have` : '',
    ].filter((part) => part !== '');

    return {
      name: head.branch,
      sub: `You are here · ${parts.length === 0 ? `even with ${upstream}` : parts.join(' · ')}`,
      action: ahead > 0 ? ('push' as const) : behind > 0 ? ('pull' as const) : ('' as const),
      count: ahead > 0 ? ahead : behind,
    };
  });

  /** Hoeveel bestanden je nu gewijzigd hebt (die gaan mee bij wisselen). */
  private readonly changedPaths = computed(() => (this.changes.status()?.files ?? []).map((file) => file.path));

  constructor() {

    const menus = inject(TopBarMenus);
    let seen = untracked(menus.branch);

    // Ctrl+B of de palette: het paneel gaat open, als wisselen nu kan.
    effect(() => {
      const count = menus.branch();

      if (count !== seen) {
        seen = count;
        untracked(() => {
          if (!this.open() && !this.disabled()) {
            this.toggle();
          }
        });
      }
    });

    // Bij de gekozen branch: welke bestanden hij anders heeft dan HEAD, om te zeggen wat er met je wijzigingen gebeurt.
    let timer: ReturnType<typeof setTimeout> | undefined;
    let request: AbortController | undefined;

    effect(() => {
      const choice = this.chosen();
      const root = this.repositories.repository()?.root;
      const changed = this.changedPaths();

      clearTimeout(timer);
      request?.abort();

      if (!this.open() || choice === null || root === undefined || (choice.kind !== 'switch' && choice.kind !== 'checkout')) {
        return;
      }

      if (untracked(this.outlook)?.ref !== choice.ref) {
        this.outlook.set(null);
      }

      if (changed.length === 0) {
        this.outlook.set({ ref: choice.ref, result: switchOutlook([], [], true) });

        return;
      }

      const controller = new AbortController();

      request = controller;
      timer = setTimeout(() => {
        this.backend.compare(root, 'HEAD', choice.ref, CompareMode.CompareDirect, controller.signal).then(
          (comparison) => {
            if (!controller.signal.aborted) {
              const differs = comparison.files.flatMap((file) => [file.path, file.origPath]).filter((path) => path !== '');

              this.outlook.set({ ref: choice.ref, result: switchOutlook(changed, differs, comparison.moreFiles === 0) });
            }
          },
          () => {
            // Zonder vergelijking geen voorspelling; wisselen zegt het zelf als git stopt.
          },
        );
      }, OUTLOOK_DELAY);
    });

    inject(DestroyRef).onDestroy(() => {
      clearTimeout(timer);
      request?.abort();
    });
  }

  /** De voorspelling voor de gekozen regel, als die bij die regel hoort. */
  protected readonly chosenOutlook = computed(() => {
    const outlook = this.outlook();

    return outlook !== null && outlook.ref === this.chosen()?.ref ? outlook.result : null;
  });

  protected readonly changedCount = computed(() => this.changedPaths().length);

  protected toggle(): void {

    if (this.open()) {
      this.close();

      return;
    }

    this.filter.set('');
    this.active.set(0);
    this.showMerged.set(false);
    this.outlook.set(null);
    this.store.dismissActionError();
    this.store.activate();
    void this.store.load();
    this.open.set(true);
  }

  protected close(): void {

    this.open.set(false);
  }

  /** Het zoekveld krijgt de focus zodra het paneel er is. */
  protected focusSearch(): void {

    this.input()?.nativeElement.focus();
  }

  protected onInput(event: Event): void {

    this.filter.set((event.target as HTMLInputElement).value);
    this.active.set(0);
  }

  protected onKeydown(event: KeyboardEvent): void {

    const count = this.choices().length;

    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        this.moveTo(count === 0 ? 0 : (this.active() + 1) % count);
        break;
      case 'ArrowUp':
        event.preventDefault();
        this.moveTo(count === 0 ? 0 : (this.active() - 1 + count) % count);
        break;
      case 'Enter': {
        event.preventDefault();

        const choice = event.ctrlKey || event.metaKey ? this.create() : this.chosen();

        if (choice !== null) {
          void this.choose(choice);
        }

        break;
      }
      case 'Escape':
        event.preventDefault();
        this.close();
        break;
    }
  }

  /** Kiest de regel met de pijltjes, en houdt hem in beeld als de lijst langer is dan het paneel. */
  private moveTo(index: number): void {

    this.active.set(index);
    document.getElementById(this.optionId(index))?.scrollIntoView?.({ block: 'nearest' });
  }

  protected indexOf(choice: BranchChoice): number {

    return this.choices().indexOf(choice);
  }

  /** Voert een regel uit: wisselen, uitchecken, de worktree openen of de branch maken. Lukt het niet, dan blijft het paneel open met de melding. */
  protected async choose(choice: BranchChoice): Promise<void> {

    if (choice.kind === 'worktree') {
      this.close();
      await this.router.navigateByUrl('/worktrees');
      this.worktrees.select(choice.worktree);

      return;
    }

    if (await this.run(choice)) {
      this.close();
    }
  }

  private run(choice: BranchChoice): Promise<boolean> {

    switch (choice.kind) {
      case 'checkout':
        return this.store.checkoutRemote(choice.ref);
      case 'create':
        return this.store.create(choice.name, '', true);
      default:
        return this.store.switchTo(choice.ref);
    }
  }

  /** Zou git stoppen om je wijzigingen: berg ze op, wissel, en zet ze terug. */
  protected async stashAndSwitch(choice: BranchChoice): Promise<void> {

    this.stash.offer(`switching to ${choice.name}`, async () => ((await this.run(choice)) ? 'done' : 'failed'));

    if ((await this.stash.retryWithStash()) !== 'failed') {
      this.close();
    }
  }

  protected async push(): Promise<void> {

    this.close();
    await this.sync.push();
  }

  protected async pull(): Promise<void> {

    const status = this.changes.status();

    this.close();
    await pullWithChoice(this.dialog, this.sync, status?.ahead ?? 0, status?.behind ?? 0);
  }

  protected async newBranch(): Promise<void> {

    this.close();

    const result = await prompt(this.dialog, {
      title: 'New branch',
      label: 'Name',
      value: this.create()?.name ?? '',
      confirm: 'Create',
      hint: 'From the current commit. For example feature/login. No spaces.',
      checkbox: { label: 'Switch to the new branch right away', value: true },
    });

    if (result !== null) {
      await this.store.create(result.value, '', result.checked);
    }
  }

  protected ariaLabel(choice: BranchChoice): string {

    switch (choice.kind) {
      case 'checkout':
        return `${choice.ref}, remote branch`;
      case 'worktree':
        return `${choice.name}, in a worktree`;
      case 'create':
        return `New branch ${choice.name}`;
      default:
        return choice.name;
    }
  }

  /** Rechts op de regel: wat Enter doet. */
  protected sideOf(choice: BranchChoice): string {

    switch (choice.kind) {
      case 'checkout':
        return 'Check out';
      case 'worktree':
        return 'Open worktree';
      case 'create':
        return 'Create';
      default:
        return 'Switch';
    }
  }

  /** De eerste bestanden waar git om zou stoppen, als tekst. */
  protected clashText(outlook: SwitchOutlook): string {

    const [first, ...rest] = outlook.clashes;

    return rest.length === 0 ? first : `${first} and ${plural(rest.length, 'more file')}`;
  }

  /** "Your 3 changed files come along", of met één bestand "Your changed file comes along". */
  protected comesAlong(count: number): string {

    return count === 1 ? 'Your changed file comes along' : `Your ${count} changed files come along`;
  }

  protected optionId(index: number): string {

    return `branch-option-${index}`;
  }
}
