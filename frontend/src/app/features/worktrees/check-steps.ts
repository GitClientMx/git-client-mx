import { ChangeDetectionStrategy, Component, Injectable, computed, inject, input, signal } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { AgentState, Backend, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { InputText } from '../../shared/ui/field-events';
import { AgentDelivery } from '../../shared/ui/agent-delivery';

/** Wat de gebruiker van een stap vond. */
interface Verdict {
  ok: boolean;
  note: string;
}

/**
 * De oordelen per worktree en stap. Buiten de component, zodat wisselen van agent ze niet wist;
 * alleen in het geheugen, zoals de meldingen van agents zelf.
 */
@Injectable({ providedIn: 'root' })
export class CheckVerdicts {

  private readonly verdicts = signal<ReadonlyMap<string, Verdict>>(new Map());

  get(path: string, step: string): Verdict | undefined {

    return this.verdicts().get(`${path}\n${step}`);
  }

  set(path: string, step: string, verdict: Verdict | null): void {

    this.verdicts.update((current) => {
      const next = new Map(current);

      if (verdict === null) {
        next.delete(`${path}\n${step}`);
      } else {
        next.set(`${path}\n${step}`, verdict);
      }

      return next;
    });
  }
}

/**
 * Zo controleer je het zelf (ROADMAP 98): de stappen die de agent bij *done* meegaf. Afvinken of
 * afkeuren; wat niet klopt, gaat met je opmerking terug naar de agent.
 */
@Component({
  selector: 'app-check-steps',
  imports: [Icon, InputText],
  template: `
    @if (steps().length > 0) {
      <section class="checks" aria-label="Check it yourself">
        <h3 class="checks__title">Check it yourself</h3>
        <ol class="checks__list">
          @for (row of steps(); track row.step) {
            <li class="checks__item">
              <span class="checks__step selectable">{{ row.step }}</span>
              <span class="button-row">
                <button
                  type="button"
                  class="button button--small"
                  [class.button--primary]="row.verdict?.ok === true"
                  [attr.aria-pressed]="row.verdict?.ok === true"
                  [attr.aria-label]="'Works: ' + row.step"
                  (click)="judge(row.step, true)"
                >
                  <app-icon name="check" [size]="12" />
                  Works
                </button>
                <button
                  type="button"
                  class="button button--small"
                  [class.button--primary]="row.verdict?.ok === false"
                  [attr.aria-pressed]="row.verdict?.ok === false"
                  [attr.aria-label]="'Fails: ' + row.step"
                  (click)="judge(row.step, false)"
                >
                  <app-icon name="close" [size]="12" />
                  Fails
                </button>
              </span>
              @if (row.verdict?.ok === false) {
                <input
                  class="field__input"
                  type="text"
                  placeholder="What did you see?"
                  [attr.aria-label]="'What did you see: ' + row.step"
                  [value]="row.verdict.note"
                  (appInput)="note(row.step, $event)"
                />
              }
            </li>
          }
        </ol>
        @if (failed().length > 0) {
          <button type="button" class="button button--small button--primary" [disabled]="sending()" (click)="send()">
            <app-icon name="send" [size]="14" />
            Send back {{ plural(failed().length, 'step') }}
          </button>
        }
      </section>
    }
  `,
  styles: `
    .checks {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      padding: var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-card);

      &__title {
        margin: 0;
        font-size: inherit;
      }

      &__list {
        display: flex;
        flex-direction: column;
        gap: var(--space-3);
        margin: 0;
        padding-left: var(--space-4);
      }

      &__item .button-row,
      &__item input {
        margin-top: var(--space-2);
      }

      &__step {
        display: block;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CheckSteps {

  private readonly agentDelivery = inject(AgentDelivery);
  private readonly verdicts = inject(CheckVerdicts);
  private readonly backend = inject(Backend);
  private readonly agents = inject(AgentModelStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly plural = plural;
  protected readonly sending = signal(false);

  /** Alleen bij *done*: zolang de agent werkt, is er niets te proberen. */
  protected readonly steps = computed(() => {

    const { path, status } = this.worktree();

    if (status?.state !== AgentState.AgentDone) {
      return [];
    }

    return status.checks.map((step) => ({ step, verdict: this.verdicts.get(path, step) }));
  });

  protected readonly failed = computed(() => this.steps().filter((row) => row.verdict?.ok === false));

  /** Nog eens op dezelfde knop haalt het oordeel weg. */
  protected judge(step: string, ok: boolean): void {

    const { path } = this.worktree();
    const current = this.verdicts.get(path, step);

    this.verdicts.set(path, step, current?.ok === ok ? null : { ok, note: current?.note ?? '' });
  }

  protected note(step: string, value: string): void {

    this.verdicts.set(this.worktree().path, step, { ok: false, note: value });
  }

  protected async send(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const { path } = this.worktree();
    const failed = this.failed().map((row) => ({ step: row.step, note: row.verdict?.note ?? '' }));

    if (root === undefined || failed.length === 0) {
      return;
    }

    this.sending.set(true);

    try {
      const delivery = await this.backend.sendChecks(root, path, failed);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent ${plural(failed.length, 'step')} to ${this.agents.nameAt(path)}.`,
        what: 'the task',
        copied: `Copied the failed checks: paste them into the ${this.agents.nameAt(path)} session of this branch.`,
      });

      // Na een reparatie moet de stap opnieuw geprobeerd worden.
      for (const { step } of failed) {
        this.verdicts.set(path, step, null);
      }
    } catch (error) {
      this.toasts.failure(toAppError(error));
    } finally {
      this.sending.set(false);
    }
  }
}
