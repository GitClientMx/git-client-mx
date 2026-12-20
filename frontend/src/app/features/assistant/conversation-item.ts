import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { AssistantStore, ConversationItem as Item, commandLine, describeProblem } from '../../core/state/assistant-store';
import { CommandClass } from '../../core/wails/backend';
import { Markdown } from '../../shared/markdown/markdown';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';

/**
 * Eén regel van het gesprek met Claude: een vraag, een antwoord, een commando dat hij uitvoerde,
 * een plan of bevestiging om te beantwoorden, of het herstelpunt.
 */
@Component({
  selector: 'app-conversation-item',
  imports: [DatePipe, Markdown, Icon],
  templateUrl: './conversation-item.html',
  styleUrl: './conversation-item.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConversationItem {

  protected readonly store = inject(AssistantStore);
  private readonly dialog = inject(Dialog);

  readonly item = input.required<Item>();

  protected readonly danger = CommandClass.ClassDanger;
  protected readonly commandLine = commandLine;
  protected readonly describeProblem = describeProblem;

  protected decide(approved: boolean, note = ''): void {

    const item = this.item();

    if (item.kind === 'plan' || item.kind === 'confirm') {
      void this.store.decide(item, approved, note);
    }
  }

  protected async restore(): Promise<void> {

    const item = this.item();

    if (item.kind !== 'restorePoint') {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Go back to the restore point?',
      message:
        `The branches, HEAD, the index and the working tree go back to how they were before ${this.store.heavyLabel()} changed anything. A merge or rebase in progress is ` +
        'aborted. Anything already pushed to a remote stays there.',
      confirm: 'Restore',
      danger: true,
    });

    if (ok) {
      await this.store.restore(item);
    }
  }
}
