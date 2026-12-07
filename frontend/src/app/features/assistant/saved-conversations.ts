import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { Backend, ConversationSummary, SavedConversation } from '../../core/wails/backend';
import { ToastStore } from '../../core/state/toast-store';
import { confirm } from '../../shared/ui/confirm-dialog';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';

/**
 * De bewaarde gesprekken met Claude: zoeken, teruglezen en wissen. Ze staan alleen op deze computer; verdergaan met
 * een bewaard gesprek kan niet.
 */
@Component({
  selector: 'app-saved-conversations',
  imports: [DatePipe, Icon, InputText],
  templateUrl: './saved-conversations.html',
  styleUrl: './saved-conversations.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SavedConversations {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);

  protected readonly query = signal('');
  protected readonly found = signal<ConversationSummary[] | null>(null);
  protected readonly opened = signal<SavedConversation | null>(null);

  /** Van elke zoekopdracht telt alleen het antwoord op de laatste. */
  private searches = 0;

  constructor() {

    void this.search('');
  }

  protected async search(query: string): Promise<void> {

    const number = ++this.searches;

    this.query.set(query);

    try {
      const found = await this.backend.savedConversations(query);

      if (number === this.searches) {
        this.found.set(found);
      }
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  protected async open(id: string): Promise<void> {

    try {
      this.opened.set(await this.backend.savedConversation(id));
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  protected back(): void {

    this.opened.set(null);
  }

  protected async remove(id: string): Promise<void> {

    try {
      await this.backend.deleteSavedConversation(id);
      this.opened.set(null);
      await this.search(this.query());
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  protected async removeAll(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete all saved conversations?',
      message: 'Every saved conversation with Claude, of all repositories, is removed from this computer.',
      confirm: 'Delete all',
      danger: true,
    });

    if (!ok) {
      return;
    }

    try {
      await this.backend.deleteSavedConversations();
      await this.search(this.query());
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  /** De naam van de map: genoeg om repositories uit elkaar te houden. */
  protected folder(path: string): string {

    return path.split(/[\\/]/).filter((part) => part !== '').at(-1) ?? path;
  }
}
