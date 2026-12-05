import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { CdkDrag, CdkDragDrop, CdkDragHandle, CdkDropList } from '@angular/cdk/drag-drop';
import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, computed, inject, signal, viewChildren } from '@angular/core';

import { RebaseAction, RebasePlan, RebaseRequest } from '../../core/wails/backend';
import { listText, plural, shortHash } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import {
  ACTIONS,
  GroupMessages,
  TodoGroup,
  TodoItem,
  groupMessage,
  heldBranches,
  initialTodo,
  movableBranches,
  moveItem,
  quoted,
  rewrittenPushed,
  todoChanged,
  todoGroups,
  todoProblems,
  todoSummary,
  toRequest,
} from './rebase-todo';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';

/**
 * De editor van een interactieve rebase (ROADMAP 35): de commits van de gekozen commit tot HEAD,
 * de oudste boven, zoals in de todo-lijst van git. Per commit pick, reword, edit, squash, fixup of
 * drop; slepen (of de pijltjes op de greep) verandert de volgorde. Eronder wat er gaat gebeuren.
 *
 * Gepushte commits blijven staan zolang de regels bovenaan ongewijzigd zijn. Herschrijft de lijst
 * er een, dan staat er een waarschuwing en kan de rebase pas starten na een vinkje dat de
 * gebruiker de branch daarna geforceerd pusht.
 */
@Component({
  selector: 'app-rebase-editor',
  imports: [CdkDropList, CdkDrag, CdkDragHandle, Icon, InputText, ChangedText, ChangedChecked],
  templateUrl: './rebase-editor.html',
  styleUrl: './rebase-editor.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RebaseEditor {

  protected readonly plan = inject<RebasePlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<RebaseRequest | null>>(DialogRef);
  private readonly injector = inject(Injector);

  private readonly handles = viewChildren<ElementRef<HTMLButtonElement>>('handle');

  protected readonly actions = ACTIONS;
  protected readonly reword = RebaseAction.RebaseReword;
  protected readonly squash = RebaseAction.RebaseSquash;
  protected readonly fixup = RebaseAction.RebaseFixup;
  protected readonly drop = RebaseAction.RebaseDrop;

  protected readonly items = signal<TodoItem[]>(initialTodo(this.plan));
  /** De berichten die de gebruiker voor samengevoegde commits typte, per hash van de bovenste. */
  protected readonly messages = signal<GroupMessages>({});
  protected readonly allowPushed = signal(false);
  /** Of de andere branches op deze commits meeverschuiven (--update-refs); standaard niet. */
  protected readonly updateRefs = signal(false);
  private readonly movable = movableBranches(this.plan);
  protected readonly movableText = this.movable.length === 0 ? '' : listText(this.movable);
  private readonly held = heldBranches(this.plan);
  protected readonly heldText = this.held.length === 0 ? '' : listText(this.held);
  /** Wat een schermlezer hoort na verplaatsen met het toetsenbord. */
  protected readonly announcement = signal('');

  protected readonly groups = computed(() => todoGroups(this.items()));
  /** De groepen met een squash, op de plaats van hun laatste regel: daar komt het bericht van het geheel. */
  protected readonly squashEnds = computed(() => {
    const ends = new Map<number, TodoGroup>();

    for (const group of this.groups()) {
      if (group.squashed) {
        ends.set(group.members[group.members.length - 1], group);
      }
    }

    return ends;
  });
  /** De regels die in een groep met squash bovenaan staan: hun reword-bericht telt dan niet. */
  private readonly squashedHeads = computed(() => new Set(this.groups().filter((group) => group.squashed).map((group) => group.head)));

  protected readonly problems = computed(() => todoProblems(this.items(), this.messages()));
  protected readonly summary = computed(() => todoSummary(this.plan, this.items()));
  protected readonly changed = computed(() => todoChanged(this.plan, this.items()));
  protected readonly pushed = computed(() => rewrittenPushed(this.plan, this.items()));
  protected readonly remote = computed(() => this.plan.upstream || 'a remote');
  protected readonly canStart = computed(() => this.changed() && this.problems().length === 0 && (this.pushed().length === 0 || this.allowPushed()));
  protected readonly pushedText = computed(() => {
    const count = this.pushed().length;

    return count === 1 ? `1 of these commits is already on ${this.remote()}` : `${count} of these commits are already on ${this.remote()}`;
  });
  protected readonly range = `${plural(this.plan.commits.length, 'commit')} from ${shortHash(this.plan.commits[0]?.hash ?? '')} to HEAD`;

  protected short(hash: string): string {

    return shortHash(hash);
  }

  protected quoted = quoted;

  /** Of het reword-bericht van regel `index` meedoet: niet als een squash eronder het hele bericht bepaalt. */
  protected showsReword(item: TodoItem, index: number): boolean {

    return item.action === RebaseAction.RebaseReword && !this.squashedHeads().has(index);
  }

  protected groupMessage(group: TodoGroup): string {

    return groupMessage(this.items(), group, this.messages());
  }

  protected setAction(index: number, value: string): void {

    const action = value as RebaseAction;

    this.items.update((items) => items.map((item, i) => (i === index ? { ...item, action } : item)));
  }

  protected setMessage(index: number, message: string): void {

    this.items.update((items) => items.map((item, i) => (i === index ? { ...item, message } : item)));
  }

  protected setGroupMessage(group: TodoGroup, message: string): void {

    const hash = this.items()[group.head].commit.hash;

    this.messages.update((messages) => ({ ...messages, [hash]: message }));
  }

  protected setUpdateRefs(checked: boolean): void {

    this.updateRefs.set(checked);
  }

  protected setAllowPushed(checked: boolean): void {

    this.allowPushed.set(checked);
  }

  protected dropped(event: CdkDragDrop<TodoItem[]>): void {

    this.move(event.previousIndex, event.currentIndex, false);
  }

  /** Pijl omhoog en omlaag op de greep verplaatsen de regel; Home en End naar boven en onder. */
  protected moveByKey(event: KeyboardEvent, index: number): void {

    const last = this.items().length - 1;
    const targets: Partial<Record<string, number>> = { ArrowUp: index - 1, ArrowDown: index + 1, Home: 0, End: last };
    const target = targets[event.key];

    if (target === undefined) {
      return;
    }

    event.preventDefault();

    if (target >= 0 && target <= last && target !== index) {
      this.move(index, target, true);
    }
  }

  private move(from: number, to: number, keyboard: boolean): void {

    if (from === to) {
      return;
    }

    const item = this.items()[from];

    this.items.update((items) => moveItem(items, from, to));
    this.announcement.set(`${quoted(item.commit)} moved to position ${to + 1} of ${this.items().length}.`);

    if (keyboard) {
      // Bij verplaatsen haalt Angular het element uit de lijst en zet het terug; dan is de focus weg.
      afterNextRender(() => this.handles()[to]?.nativeElement.focus(), { injector: this.injector });
    }
  }

  protected start(): void {

    if (this.canStart()) {
      const moveBranches = this.updateRefs() ? this.movable : [];

      this.ref.close(toRequest(this.plan, this.items(), this.messages(), this.allowPushed(), moveBranches));
    }
  }
}

/**
 * Opent de editor van een interactieve rebase.
 *
 * @returns de aanvraag voor de backend, of `null` bij annuleren.
 */
export async function askRebase(dialog: Dialog, plan: RebasePlan): Promise<RebaseRequest | null> {

  return (await openDialog<RebaseRequest | null, RebasePlan>(dialog, RebaseEditor, { data: plan, ariaLabelledBy: 'rebase-title' })) ?? null;
}
