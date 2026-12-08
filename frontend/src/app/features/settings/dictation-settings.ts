import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { DictationStore } from '../../core/state/dictation-store';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Bij Instellingen, tab General: wat dicteren op deze computer heeft staan, en het weer weghalen. */
@Component({
  selector: 'app-dictation-settings',
  template: `
    <p class="hint">{{ summary() }}</p>
    <button type="button" class="button button--small" [disabled]="!removable()" (click)="remove()">Remove speech recognition</button>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-2);
    }

    .hint {
      margin: 0;
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DictationSettings {

  private readonly store = inject(DictationStore);
  private readonly dialog = inject(Dialog);

  private readonly models = computed(() => {
    const status = this.store.status();

    return [
      ...(status?.fastInstalled ? ['fast (190 MB)'] : []),
      ...(status?.accurateInstalled ? ['accurate (574 MB)'] : []),
    ];
  });
  protected readonly summary = computed(() => {
    const models = this.models();

    return models.length === 0
      ? 'Nothing is downloaded. The microphone button asks to download it the first time you use it.'
      : `Downloaded: whisper with the model ${models.join(' and ')}.`;
  });
  protected readonly removable = computed(() => this.models().length > 0 && this.store.state() === 'idle');

  protected async remove(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Remove speech recognition?',
      message: 'Whisper and the downloaded models are deleted from this computer. Dictating again downloads them again.',
      confirm: 'Remove',
      danger: true,
    });

    if (ok) {
      await this.store.remove();
    }
  }
}
