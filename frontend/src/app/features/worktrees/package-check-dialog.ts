import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { Backend, PackageCheckName, PackageCheckPlan, PackageFacts } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { factLines, factTone, nameKey, sentSummary } from './package-check-text';
import { describeCaught } from '../../core/wails/error-messages';

export interface PackageCheckData {
  root: string;
  path: string;
  branch: string;
}

/**
 * De nieuwe pakketten van een branch opzoeken in de publieke registers (104). Bij het openen gaat er niets weg: de
 * dialoog toont per naam naar welke hosts hij zou gaan, en pas na de knop Send gaan de aangevinkte namen één voor één.
 * Sluiten stopt de rest. Niets wordt bewaard en niets houdt de merge tegen.
 */
@Component({
  selector: 'app-package-check-dialog',
  template: `
    <div class="dialog dialog--wide">
      <h2 id="package-check-title" class="dialog__title">New packages in {{ data.branch }}</h2>

      @if (error(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }

      @if (plan(); as plan) {
        @if (plan.names.length === 0) {
          <p class="dialog__message">There are no new package names to look up.</p>
        } @else {
          <p class="dialog__message">
            Looking up sends only the package name, from your computer, to the public registry listed under it. Nothing has been sent until you press Send.
          </p>
          <ul class="packages">
            @for (name of plan.names; track key(name)) {
              <li class="package">
                <label class="dialog__option">
                  <input type="checkbox" [checked]="isChosen(name)" [disabled]="name.withheld !== '' || sent()" (change)="toggle(name)" />
                  <span class="mono selectable">{{ name.name }}</span>
                  <span class="dialog__hint">{{ name.ecosystem }}, {{ name.direct ? 'direct' : 'indirect' }}, {{ name.file }}</span>
                </label>
                @if (name.withheld) {
                  <p class="dialog__hint package__detail">Not sent: {{ name.withheld }}.</p>
                } @else {
                  <p class="dialog__hint package__detail">
                    To {{ name.hosts.join(' and ') }}{{ name.scoped ? '. Scoped names can be private: tick it only if this one is public.' : '' }}
                  </p>
                }
                @if (factsOf(name); as facts) {
                  <ul class="package__facts package__detail" [class]="'package__facts package__detail package__facts--' + tone(facts)">
                    @for (line of lines(facts); track line) {
                      <li>{{ line }}</li>
                    }
                  </ul>
                } @else if (pending() === key(name)) {
                  <p class="dialog__hint package__detail" role="status">Looking up…</p>
                }
              </li>
            }
          </ul>
          @if (plan.omitted > 0) {
            <p class="dialog__hint">{{ plan.omitted }} more new packages are not listed and are not looked up.</p>
          }
          @if (!sent() && summary(); as text) {
            <p class="dialog__hint">{{ text }}</p>
          }
          <p class="dialog__hint">A hint only: it does not block the merge. Known vulnerabilities are a separate check.</p>
        }
      } @else if (!error()) {
        <p class="dialog__message" role="status">Reading the branch…</p>
      }

      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close()">Close</button>
        @if (!sent() && chosenNames().length > 0) {
          <button type="button" class="button button--primary" (click)="send()">Send {{ chosenNames().length }} {{ chosenNames().length === 1 ? 'name' : 'names' }}</button>
        }
      </div>
    </div>
  `,
  styles: `
    .packages {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .package__detail {
      margin: 0 0 0 var(--space-4);
      overflow-wrap: anywhere;
    }

    .package__facts {
      padding: 0;
      list-style: none;

      &--bad {
        color: var(--color-danger);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PackageCheckDialog {

  private readonly backend = inject(Backend);
  protected readonly data = inject<PackageCheckData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly plan = signal<PackageCheckPlan | null>(null);
  protected readonly error = signal('');
  protected readonly sent = signal(false);
  protected readonly pending = signal('');
  private readonly chosen = signal<ReadonlySet<string>>(new Set());
  private readonly facts = signal<ReadonlyMap<string, PackageFacts>>(new Map());
  private closed = false;

  protected readonly chosenNames = computed(() => (this.plan()?.names ?? []).filter((name) => this.chosen().has(nameKey(name))));
  protected readonly summary = computed(() => sentSummary(this.chosenNames()));

  protected readonly key = nameKey;
  protected readonly lines = factLines;
  protected readonly tone = factTone;

  constructor() {

    inject(DestroyRef).onDestroy(() => (this.closed = true));
    void this.load();
  }

  protected isChosen(name: PackageCheckName): boolean {

    return this.chosen().has(nameKey(name));
  }

  protected factsOf(name: PackageCheckName): PackageFacts | undefined {

    return this.facts().get(nameKey(name));
  }

  protected toggle(name: PackageCheckName): void {

    const next = new Set(this.chosen());

    if (!next.delete(nameKey(name))) {
      next.add(nameKey(name));
    }

    this.chosen.set(next);
  }

  /** Het akkoord van de gebruiker: vanaf hier gaan de aangevinkte namen de deur uit. */
  protected async send(): Promise<void> {

    const plan = this.plan();
    const names = this.chosenNames();

    if (plan === null || this.sent()) {
      return;
    }

    this.sent.set(true);

    try {
      for (const name of names) {
        if (this.closed) {
          return;
        }

        this.pending.set(nameKey(name));

        const facts = await this.backend.packageFacts(this.data.path, plan.merge, name.ecosystem, name.name);

        this.facts.update((map) => new Map(map).set(nameKey(name), facts));
      }
    } catch (error) {
      this.error.set(describeCaught(error));
    }

    this.pending.set('');
  }

  private async load(): Promise<void> {

    try {
      const plan = await this.backend.packageCheckPlan(this.data.root, this.data.path);

      this.chosen.set(new Set(plan.names.filter((name) => name.withheld === '' && !name.scoped).map(nameKey)));
      this.plan.set(plan);
    } catch (error) {
      this.error.set(describeCaught(error));
    }
  }
}

/** Opent de dialoog; er gaat pas iets weg na Send. */
export async function openPackageCheck(dialog: Dialog, data: PackageCheckData): Promise<void> {

  await openDialog<void, PackageCheckData>(dialog, PackageCheckDialog, { data, ariaLabelledBy: 'package-check-title' });
}
