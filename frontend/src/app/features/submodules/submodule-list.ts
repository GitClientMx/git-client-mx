import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { SubmoduleStore } from '../../core/state/submodule-store';
import { Submodule, SubmoduleState } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { CopyText } from '../../shared/ui/copy-text';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Hoeveel tekens van een commit de lijst toont. */
const SHORT = 7;

/** Wat er met een submodule kan: ophalen of bijwerken naar de vastgelegde commit. */
export interface SubmoduleAction {
  label: 'Initialize' | 'Update';
  title: string;
}

const STATE_TEXT: Record<SubmoduleState, string> = {
  [SubmoduleState.$zero]: '',
  [SubmoduleState.SubmoduleUninitialized]: 'Not initialized',
  [SubmoduleState.SubmoduleClean]: 'Up to date',
  [SubmoduleState.SubmoduleDifferent]: 'Different commit',
  [SubmoduleState.SubmoduleModified]: 'Modified',
  [SubmoduleState.SubmoduleConflict]: 'Conflict',
  [SubmoduleState.SubmoduleMissing]: 'Not in the index',
};

const STATE_TONE: Record<SubmoduleState, string> = {
  [SubmoduleState.$zero]: '',
  [SubmoduleState.SubmoduleUninitialized]: 'tone--renamed',
  [SubmoduleState.SubmoduleClean]: 'tone--added',
  [SubmoduleState.SubmoduleDifferent]: 'tone--modified',
  [SubmoduleState.SubmoduleModified]: 'tone--modified',
  [SubmoduleState.SubmoduleConflict]: 'tone--conflict',
  [SubmoduleState.SubmoduleMissing]: 'tone--deleted',
};

/** De korte toestand van een submodule, zoals "Different commit". */
export function submoduleStateText(module: Submodule): string {

  return STATE_TEXT[module.state];
}

/**
 * De regel onder de naam: waar de submodule staat tegenover wat de repository vastlegt, en wat
 * er in de submodule zelf veranderd is.
 */
export function submoduleDetail(module: Submodule): string {

  const recorded = module.recorded.slice(0, SHORT);
  const own = [module.modified ? 'changed files' : '', module.untracked ? 'new files' : ''].filter((part) => part !== '').join(' and ');
  const withOwn = own === '' ? '' : `, with ${own}`;

  switch (module.state) {
    case SubmoduleState.SubmoduleUninitialized:
      return `Records ${recorded}; the folder is empty until you initialize it.`;
    case SubmoduleState.SubmoduleDifferent:
      return `At ${module.current.slice(0, SHORT)}, but this repository records ${recorded}${withOwn}.`;
    case SubmoduleState.SubmoduleModified:
    case SubmoduleState.SubmoduleClean:
      return `At ${recorded}${withOwn}.`;
    case SubmoduleState.SubmoduleConflict:
      return 'A merge or rebase left a conflict on this submodule; resolve it in the changes list.';
    case SubmoduleState.SubmoduleMissing:
      return 'Listed in .gitmodules, but not added to this repository.';
    default:
      return '';
  }
}

/** Initialize of Update, of `null` als er niets op te halen of bij te werken is. */
export function submoduleAction(module: Submodule): SubmoduleAction | null {

  switch (module.state) {
    case SubmoduleState.SubmoduleUninitialized:
      return { label: 'Initialize', title: `Clone the submodule from ${module.url} and check out the recorded commit` };
    case SubmoduleState.SubmoduleDifferent:
      return {
        label: 'Update',
        title: `Check out the recorded commit ${module.recorded.slice(0, SHORT)} in the submodule. Commits on its branches stay where they are.`,
      };
    default:
      return null;
  }
}

/** Of de submodule uitgecheckt is, en dus als eigen repository te openen. */
export function canOpenSubmodule(module: Submodule): boolean {

  return module.current !== '';
}

/** Of het adres in .gitmodules afwijkt van dat in de config, zodat `submodule sync` nodig is. */
export function urlChanged(module: Submodule): boolean {

  return module.gitmodulesUrl !== '';
}

/**
 * De submodules van de repository, onder de gewijzigde bestanden in Changes: per submodule de
 * toestand, de commit die er staat tegenover de vastgelegde, en Initialize of Update en Open as
 * tab. Een rechtsklik geeft dezelfde acties, plus pad en adres kopiëren. Geneste submodules staan
 * onder hun bovenliggende, ingesprongen: ze verschijnen als die uitgecheckt is, en hebben dezelfde
 * acties (bijwerken gaat vanuit de bovenliggende submodule).
 */
@Component({
  selector: 'app-submodule-list',
  imports: [Icon, CdkContextMenuTrigger, CdkMenu, CdkMenuItem],
  templateUrl: './submodule-list.html',
  styleUrl: './submodule-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SubmoduleList {

  readonly modules = input.required<Submodule[]>();

  private readonly dialog = inject(Dialog);

  protected readonly store = inject(SubmoduleStore);
  protected readonly copyText = inject(CopyText);

  protected readonly stateText = submoduleStateText;
  protected readonly detail = submoduleDetail;
  protected readonly action = submoduleAction;
  protected readonly canOpen = canOpenSubmodule;
  protected readonly urlChanged = urlChanged;

  /** De naam om te tonen: het pad binnen de bovenliggende submodule, want de inspringing zegt de rest. */
  protected label(module: Submodule): string {

    return module.parent === '' ? module.path : module.path.slice(module.parent.length + 1);
  }

  /** Een submodule met submodules van zichzelf, die niet in de lijst staan (te diep, of er zijn er te veel). */
  protected hiddenNested(module: Submodule): boolean {

    return module.nested && !this.modules().some((other) => other.parent === module.path);
  }

  protected tone(module: Submodule): string {

    return STATE_TONE[module.state];
  }

  protected update(module: Submodule): void {

    void this.store.update([module.path]);
  }

  /** Zet het adres uit .gitmodules over naar de config (`git submodule sync`). */
  protected syncUrl(module: Submodule): void {

    void this.store.syncUrls([module.path]);
  }

  /** Verwijderen kan op het eerste niveau; een geneste submodule hoort bij de repository erboven. */
  protected canRemove(module: Submodule): boolean {

    return module.parent === '' && module.state !== SubmoduleState.SubmoduleConflict && module.state !== SubmoduleState.SubmoduleMissing;
  }

  protected async remove(module: Submodule): Promise<void> {

    const confirmed = await confirm(this.dialog, {
      title: `Remove submodule ${module.path}?`,
      message:
        'Its folder and its entry in .gitmodules are removed, ready to commit. Ignored files in the folder are lost.\n' +
        'Its repository stays in .git/modules, with any commits you did not push.',
      confirm: 'Remove submodule',
      danger: true,
    });

    if (confirmed) {
      await this.store.remove(module.path);
    }
  }

  protected open(module: Submodule): void {

    void this.store.open(module);
  }
}
