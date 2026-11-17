import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { openIdentityDialog } from './identity-dialog';

/**
 * De knop bij de fout "git weet je naam en e-mailadres niet": opent de dialoog om ze in te vullen.
 */
@Component({
  selector: 'app-identity-fix',
  template: `
    @if (visible()) {
      <button type="button" class="button button--small button--primary" (click)="open()">Set name and email</button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IdentityFix {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);

  readonly error = input<AppError | null>(null);
  /** Naam en adres zijn bewaard: de commit kan opnieuw. */
  readonly saved = output();

  protected readonly visible = computed(() => this.error()?.code === 'no_identity');

  protected async open(): Promise<void> {

    const repository = this.repositories.repository();
    const root = repository?.root ?? '';
    let current = { name: '', email: '' };

    try {
      current = (await this.backend.identity(root)).effective;
    } catch {
      // Dan beginnen de velden leeg.
    }

    const ok = await openIdentityDialog(this.dialog, { root, repositoryName: repository?.name ?? '', ...current });

    if (ok) {
      this.saved.emit();
    }
  }
}
