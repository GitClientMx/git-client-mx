import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { WorktreeSetup } from '../../core/wails/backend';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';

export type ShotRoute = NonNullable<WorktreeSetup['routes']>[number];
export type ShotStep = NonNullable<ShotRoute['steps']>[number];

/** Wat de dialoog nodig heeft: de bewaarde routes en het bestand waarin ze komen te staan. */
export interface RoutesData {
  routes: ShotRoute[];
  file: string;
}

/** Een route tijdens het bewerken: met altijd een lijst stappen. */
interface Draft {
  page: string;
  steps: ShotStep[];
}

const ACTIONS: readonly { readonly id: string; readonly label: string; readonly target: string }[] = [
  { id: 'goto', label: 'Go to', target: '/settings' },
  { id: 'click', label: 'Click', target: 'button[type=submit]' },
  { id: 'fill', label: 'Fill in', target: '#email' },
  { id: 'wait', label: 'Wait for', target: '.dashboard' },
];

/**
 * De routes van het schermbewijs en wat er voor de foto op gedaan wordt (ROADMAP 102). Go controleert de waarden. De
 * dialoog zegt waar ze staan: onversleuteld, dus alleen testgegevens.
 */
@Component({
  selector: 'app-routes-dialog',
  imports: [InputText, ChangedText],
  template: `
    <form class="dialog dialog--wide routes" (submit)="save($event)">
      <h2 id="routes-title" class="dialog__title">Routes and steps</h2>
      <p id="routes-message" class="dialog__message">
        Each route is pictured before and after. Its steps run first, only when you take screenshots, and stay on your app on this computer.
      </p>
      <p class="routes__warning">
        What you fill in is stored as plain text, not encrypted, in
        @if (data.file) {
          <span class="mono selectable">{{ data.file }}</span>.
        } @else {
          the settings file of this app.
        }
        The app of the agent's branch receives it too. Use test accounts only, never a real password.
      </p>

      @for (route of routes(); track $index; let r = $index) {
        <fieldset class="routes__route">
          <legend>Route {{ r + 1 }}</legend>
          <div class="routes__row">
            <input
              class="field__input mono routes__grow"
              autocomplete="off"
              spellcheck="false"
              placeholder="/login (empty: the address from setup)"
              [attr.aria-label]="'Page of route ' + (r + 1)"
              [value]="route.page"
              (appInput)="setPage(r, $event)"
            />
            <button type="button" class="button button--small" (click)="removeRoute(r)">Remove route</button>
          </div>
          @for (step of route.steps; track $index; let s = $index) {
            <div class="routes__row">
              <select class="field__input" [attr.aria-label]="'Step ' + (s + 1) + ' of route ' + (r + 1)" (appChange)="setStep(r, s, { action: $event })">
                @for (action of actions; track action.id) {
                  <option [value]="action.id" [selected]="step.action === action.id">{{ action.label }}</option>
                }
              </select>
              <input
                class="field__input mono routes__grow"
                autocomplete="off"
                spellcheck="false"
                [attr.aria-label]="step.action === 'goto' ? 'Path' : 'CSS selector'"
                [placeholder]="placeholder(step.action)"
                [value]="step.target"
                (appInput)="setStep(r, s, { target: $event })"
              />
              @if (step.action === 'fill') {
                <input
                  class="field__input mono routes__grow"
                  autocomplete="off"
                  spellcheck="false"
                  aria-label="Test value"
                  placeholder="test value"
                  [value]="step.value ?? ''"
                  (appInput)="setStep(r, s, { value: $event })"
                />
              }
              <button type="button" class="button button--small" [attr.aria-label]="'Remove step ' + (s + 1)" (click)="removeStep(r, s)">Remove</button>
            </div>
          }
          <button type="button" class="button button--small routes__add" (click)="addStep(r)">Add step</button>
        </fieldset>
      }
      <button type="button" class="button button--small routes__add" [disabled]="routes().length >= 10" (click)="addRoute()">Add route</button>

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary">Save</button>
      </div>
    </form>
  `,
  styles: `
    .routes {
      width: min(760px, 95vw);
      overflow: auto;

      &__warning {
        margin: 0;
        color: var(--color-warning);
        overflow-wrap: anywhere;
      }

      &__route {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        flex-shrink: 0;
        margin: 0;
        border: 1px solid var(--color-border);
      }

      &__row {
        display: flex;
        gap: var(--space-2);
      }

      &__grow {
        flex: 1;
        min-width: 0;
      }

      &__add {
        align-self: flex-start;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoutesDialog {

  protected readonly data = inject<RoutesData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<ShotRoute[] | null>>(DialogRef);

  protected readonly actions = ACTIONS;
  protected readonly routes = signal<Draft[]>(this.data.routes.map((route) => ({ page: route.page, steps: [...(route.steps ?? [])] })));

  protected placeholder(action: string): string {

    return ACTIONS.find((known) => known.id === action)?.target ?? '';
  }

  protected addRoute(): void {

    this.routes.update((routes) => [...routes, { page: '', steps: [] }]);
  }

  protected removeRoute(index: number): void {

    this.routes.update((routes) => routes.filter((_, at) => at !== index));
  }

  protected setPage(index: number, page: string): void {

    this.change(index, (route) => ({ ...route, page }));
  }

  protected addStep(index: number): void {

    this.change(index, (route) => ({ ...route, steps: [...route.steps, { action: 'click', target: '' }] }));
  }

  protected removeStep(index: number, step: number): void {

    this.change(index, (route) => ({ ...route, steps: route.steps.filter((_, at) => at !== step) }));
  }

  protected setStep(index: number, step: number, change: Partial<ShotStep>): void {

    this.change(index, (route) => ({ ...route, steps: route.steps.map((current, at) => (at === step ? { ...current, ...change } : current)) }));
  }

  protected save(event: Event): void {

    event.preventDefault();
    this.ref.close(this.routes());
  }

  private change(index: number, edit: (route: Draft) => Draft): void {

    this.routes.update((routes) => routes.map((route, at) => (at === index ? edit(route) : route)));
  }
}

/**
 * Vraagt de routes en stappen.
 *
 * @returns de nieuwe lijst, of `null` bij annuleren.
 */
export async function askRoutes(dialog: Dialog, data: RoutesData): Promise<ShotRoute[] | null> {

  return (await openDialog<ShotRoute[] | null, RoutesData>(dialog, RoutesDialog, {
    data,
    role: 'dialog',
    ariaLabelledBy: 'routes-title',
    ariaDescribedBy: 'routes-message',
  })) ?? null;
}
