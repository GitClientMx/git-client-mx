import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SystemStore } from '../../core/state/system-store';
import { describeError } from '../../core/wails/error-messages';

/**
 * Het startscherm: een repository openen, en zien of git bruikbaar is.
 */
@Component({
  selector: 'app-start-page',
  templateUrl: './start-page.html',
  styleUrl: './start-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StartPage {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  private readonly router = inject(Router);

  protected readonly gitProblem = computed(() => {
    const error = this.system.error();

    if (error !== null) {
      return describeError(error);
    }

    const info = this.system.gitInfo();

    if (info !== null && !info.supported) {
      return `Git ${info.version} is te oud; deze app heeft minstens ${info.minimum} nodig.`;
    }

    return null;
  });

  protected readonly openProblem = computed(() => {
    const error = this.repository.error();

    return error === null ? null : describeError(error);
  });

  protected async open(): Promise<void> {

    if (await this.repository.chooseAndOpen()) {
      await this.router.navigate(['/changes']);
    }
  }
}
