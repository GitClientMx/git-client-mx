import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, ConfigLine } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedText, InputText } from '../../shared/ui/field-events';

/** De scopes in de volgorde waarin git ze leest: wat later komt, wint. */
const SCOPES = ['system', 'global', 'local', 'worktree', 'command'] as const;

/**
 * Of een regel bij het filter past: de tekst staat in de sleutel, de waarde of het bestand (zonder hoofdletters), en
 * een scope kan de lijst beperken.
 */
export function matchesConfig(line: ConfigLine, text: string, scope: string): boolean {

  if (scope !== '' && line.scope !== scope) {
    return false;
  }

  const needle = text.trim().toLowerCase();

  return needle === '' || [line.key, line.value, line.file].some((part) => part.toLowerCase().includes(needle));
}

/**
 * De config van de repository met herkomst (ROADMAP 48): per regel sleutel, waarde, scope en bestand, met een filter.
 * Alleen lezen. Geheimen (een wachtwoord in een URL, een token, een Authorization-header) komen er al uit voor ze de
 * frontend bereiken. Een regel die een programma kan starten, zoals core.editor of een alias, draagt een label.
 */
@Component({
  selector: 'app-config-dialog',
  imports: [InputText, ChangedText],
  template: `
    <div class="dialog config">
      <h2 id="config-title" class="dialog__title">Git config</h2>
      <p id="config-message" class="dialog__message">
        Every setting git reads for this repository, in the order git reads it: a later line wins over an earlier one with the same key.
        Read-only; passwords and tokens are hidden.
      </p>

      <div class="config__filters">
        <input
          type="search"
          class="field__input config__text"
          placeholder="Filter by key, value or file"
          aria-label="Filter the settings"
          [value]="text()"
          (appInput)="text.set($event)"
        />
        <select class="field__input" aria-label="Scope" [value]="scope()" (appChange)="scope.set($event)">
          <option value="">All scopes</option>
          @for (item of scopes; track item) {
            <option [value]="item">{{ item }}</option>
          }
        </select>
      </div>

      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      } @else if (lines() === null) {
        <p role="status">Reading the config…</p>
      } @else {
        <p class="dialog__hint" role="status">{{ shown().length }} of {{ lines()?.length }} settings</p>
        <ul class="config__list" aria-label="Settings">
          @for (line of shown(); track $index) {
            <li class="config__line" [class.config__line--overridden]="line.overridden">
              <div class="config__head">
                <code class="config__key selectable">{{ line.key }}</code>
                <span class="config__scope" [attr.data-scope]="line.scope">{{ line.scope }}</span>
                @if (line.risky) {
                  <span class="config__flag" title="This setting can start a program">starts a program</span>
                }
                @if (line.overridden) {
                  <span class="config__flag" title="A later line with the same key wins">overridden</span>
                }
              </div>
              <div class="config__value selectable" [class.config__value--hidden]="line.hidden">
                @if (line.hasValue) {
                  {{ line.value }}
                } @else {
                  <span class="config__none">(no value, which means on)</span>
                }
              </div>
              <div class="config__file selectable" [title]="line.origin">{{ line.file !== '' ? line.file : line.origin }}</div>
            </li>
          } @empty {
            <li class="config__empty">No setting matches.</li>
          }
        </ul>
      }

      <div class="dialog__actions">
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .config {
      width: 720px;
    }

    .config__filters {
      display: flex;
      gap: var(--space-2);
    }

    .config__text {
      flex: 1;
    }

    .config__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-height: 50vh;
      margin: 0;
      overflow-y: auto;
      padding: 0;
      list-style: none;
    }

    .config__line {
      padding: var(--space-1) 0;
      border-bottom: 1px solid var(--color-border);
    }

    .config__line--overridden {
      opacity: 0.6;
    }

    .config__head {
      display: flex;
      align-items: baseline;
      flex-wrap: wrap;
      gap: var(--space-2);
    }

    .config__key {
      font-weight: 600;
    }

    .config__scope,
    .config__flag {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .config__flag {
      color: var(--color-warning, var(--color-text-muted));
    }

    .config__value {
      overflow-wrap: anywhere;
      white-space: pre-wrap;
    }

    .config__value--hidden,
    .config__none {
      color: var(--color-text-muted);
      font-style: italic;
    }

    .config__file {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      overflow-wrap: anywhere;
    }

    .config__empty {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConfigDialog {

  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly scopes = SCOPES;
  protected readonly lines = signal<ConfigLine[] | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly text = signal('');
  protected readonly scope = signal('');
  protected readonly shown = computed(() => (this.lines() ?? []).filter((line) => matchesConfig(line, this.text(), this.scope())));
  protected readonly describe = describeErrorDetailed;

  constructor() {

    void this.load();
  }

  private async load(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      this.lines.set([]);

      return;
    }

    try {
      this.lines.set((await this.backend.listConfig(root)).lines);
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }
}

/** Opent de config van de repository in de tab. */
export async function showConfig(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, ConfigDialog, { ariaLabelledBy: 'config-title', ariaDescribedBy: 'config-message' });
}
