import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { Icon } from '../../shared/ui/icon';
import { Commands } from '../palette/commands';
import { DEFAULT_NAMES, Shortcut, Shortcuts, captureShortcut } from '../palette/shortcuts';
import { InputText } from '../../shared/ui/field-events';

/** Een regel in de lijst: een commando met zijn toets. */
interface ShortcutRow {
  id: string;
  label: string;
  group: string;
  shortcut: string;
  custom: boolean;
}

/** Een kopje met de commando's die erbij horen. */
interface ShortcutGroup {
  name: string;
  rows: ShortcutRow[];
}

/** Een gekozen toets die een ander commando al heeft: wacht op "Use anyway" of "Cancel". */
interface Clash {
  id: string;
  shortcut: Shortcut;
  other: string;
}

/** Commando's die bij elke repository of recente map anders heten: daar zet je geen toets op. */
const DYNAMIC_PREFIXES = ['branch.switch.', 'repository.tab.', 'repository.recent.', 'now.', 'search.'];

/** Zonder spaties en plussen, zodat "ctrl shift f" en "Ctrl+Shift+F" hetzelfde zijn. */
function squash(text: string): string {

  return text.toLowerCase().replace(/[\s+]+/g, '');
}

/** Bij Instellingen: per commando een sneltoets kiezen, wissen of terugzetten. */
@Component({
  selector: 'app-shortcut-settings',
  imports: [Icon, InputText],
  template: `
    <p class="shortcuts__hint">
      Click <strong>Change</strong>, then press the keys you want. A shortcut always uses <kbd>Ctrl</kbd> (<kbd>Cmd</kbd> on a Mac), with
      <kbd>Shift</kbd> if you like. <kbd>Escape</kbd> cancels. Apart from the command palette, shortcuts do nothing while you type in a text field.
    </p>

    <div class="shortcuts__toolbar">
      <span class="shortcuts__search">
        <app-icon name="search" [size]="13" />
        <input
          type="search"
          class="shortcuts__input"
          placeholder="Search commands or keys"
          aria-label="Search commands or keys"
          [value]="query()"
          (appInput)="onSearch($event)"
        />
      </span>
      <button type="button" class="button button--small" [disabled]="!anyCustom()" (click)="shortcuts.reset()">Reset to defaults</button>
    </div>

    @for (group of groups(); track group.name) {
      <section class="shortcuts__group" [attr.aria-label]="group.name">
        <h3 class="shortcuts__heading">{{ group.name }}</h3>

        <ul class="shortcuts__list">
          @for (row of group.rows; track row.id) {
            <li class="shortcuts__row">
              <span class="shortcuts__name">{{ row.label }}</span>

              @if (capturing() === row.id) {
                <button
                  type="button"
                  class="button button--small shortcuts__capture"
                  [attr.aria-label]="'Press the new shortcut for ' + row.label"
                  (keydown)="onKey($event, row.id)"
                  (blur)="stop()"
                >
                  Press the keys…
                </button>
              } @else {
                <kbd class="shortcuts__keys" [class.shortcuts__keys--none]="row.shortcut === ''">{{ row.shortcut === '' ? 'None' : row.shortcut }}</kbd>
                <button type="button" class="button button--small" [attr.aria-label]="'Change the shortcut of ' + row.label" (click)="start(row.id)">Change</button>
                <button type="button" class="button button--small" [disabled]="row.shortcut === ''" [attr.aria-label]="'Remove the shortcut of ' + row.label" (click)="shortcuts.clear(row.id)">
                  Clear
                </button>
                <button type="button" class="button button--small" [disabled]="!row.custom" [attr.aria-label]="'Restore the default of ' + row.label" (click)="shortcuts.restore(row.id)">
                  Default
                </button>
              }

              @if (clash(); as pending) {
                @if (pending.id === row.id) {
                  <p class="shortcuts__warning" role="alert">
                    {{ pending.shortcut.label }} already runs <strong>{{ nameOf(pending.other) }}</strong>. Use it here and that command loses it?
                    <button type="button" class="button button--small" (click)="takeOver()">Use anyway</button>
                    <button type="button" class="button button--small" (click)="clash.set(null)">Cancel</button>
                  </p>
                }
              }

              @if (problem(); as text) {
                @if (capturing() === row.id) {
                  <p class="shortcuts__warning" role="alert">{{ text }}</p>
                }
              }
            </li>
          }
        </ul>
      </section>
    } @empty {
      <p class="shortcuts__empty" role="status">No commands or keys match “{{ query().trim() }}”.</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .shortcuts__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .shortcuts__toolbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: var(--space-2);
    }

    .shortcuts__search {
      display: flex;
      flex: 0 1 320px;
      align-items: center;
      gap: var(--space-2);
      height: 30px;
      padding: 0 10px;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      color: var(--color-text-muted);
    }

    .shortcuts__search:focus-within {
      border-color: var(--color-accent);
    }

    .shortcuts__input {
      flex: 1;
      min-width: 0;
      border: 0;
      outline: none;
      background: transparent;
      color: var(--color-text);
      font: inherit;
      font-size: var(--font-size-sm);
      user-select: text;
    }

    .shortcuts__group {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }

    .shortcuts__heading {
      margin: var(--space-2) 0 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .shortcuts__empty {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .shortcuts__list {
      display: flex;
      flex-direction: column;
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .shortcuts__row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-1) 0;
      border-bottom: 1px solid var(--color-border);
    }

    .shortcuts__name {
      display: flex;
      flex: 1;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-2);
    }

    .shortcuts__keys {
      min-width: 8rem;
      font-family: var(--font-mono);
      text-align: right;
    }

    .shortcuts__keys--none {
      color: var(--color-text-muted);
    }

    .shortcuts__warning {
      flex-basis: 100%;
      margin: 0;
      color: var(--color-warning, var(--color-text));
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ShortcutSettings {

  protected readonly shortcuts = inject(Shortcuts);
  private readonly commands = inject(Commands);

  /** Het commando dat nu op een toets wacht. */
  protected readonly capturing = signal<string | null>(null);
  /** Waarom de laatste toets niet kon. */
  protected readonly problem = signal('');
  protected readonly clash = signal<Clash | null>(null);

  protected readonly rows = computed<ShortcutRow[]>(() => {
    const known = new Map<string, { label: string; group: string }>();

    for (const command of this.commands.list()) {
      if (!DYNAMIC_PREFIXES.some((prefix) => command.id.startsWith(prefix))) {
        known.set(command.id, { label: command.label, group: command.group });
      }
    }

    // De namen van de standaardcommando's gaan voor: sommige labels in de palette wisselen met de stand van zaken.
    for (const [id, name] of Object.entries(DEFAULT_NAMES)) {
      known.set(id, name);
    }

    // Ook een toets op een commando dat nu niet in de palette staat (er is geen repository open) moet te zien zijn.
    return [...known.entries()]
      .map(([id, name]) => ({ id, ...name, shortcut: this.shortcuts.of(id)?.label ?? '', custom: this.shortcuts.isCustom(id) }))
      .sort((a, b) => a.group.localeCompare(b.group) || a.label.localeCompare(b.label));
  });

  /** Wat in het zoekveld staat. */
  protected readonly query = signal('');

  /** De rijen die bij het zoekveld passen, onder hun kopje. Een commando past op een deel van zijn naam, of op zijn toets. */
  protected readonly groups = computed<ShortcutGroup[]>(() => {
    const text = this.query().trim().toLowerCase();
    const keys = squash(text);
    const result: ShortcutGroup[] = [];

    for (const row of this.rows()) {
      if (text !== '' && !row.label.toLowerCase().includes(text) && !(keys !== '' && squash(row.shortcut).includes(keys))) {
        continue;
      }

      // De rijen staan al op groep gesorteerd: een nieuwe groep begint pas als de naam verandert.
      const last = result.at(-1);

      if (last?.name === row.group) {
        last.rows.push(row);
      } else {
        result.push({ name: row.group, rows: [row] });
      }
    }

    return result;
  });

  protected readonly anyCustom = computed(() => Object.keys(this.shortcuts.overrides()).length > 0);

  protected onSearch(value: string): void {

    this.query.set(value);
  }

  protected nameOf(id: string): string {

    return this.rows().find((row) => row.id === id)?.label ?? id;
  }

  protected start(id: string): void {

    this.problem.set('');
    this.clash.set(null);
    this.capturing.set(id);

    // De knop bestaat pas na de volgende render; daarna krijgt hij de focus om de toets te vangen.
    setTimeout(() => document.querySelector<HTMLElement>('.shortcuts__capture')?.focus());
  }

  protected stop(): void {

    this.capturing.set(null);
    this.problem.set('');
  }

  protected onKey(event: KeyboardEvent, id: string): void {

    // Niets mag de toets zelf nog uitvoeren, en de app mag hem niet als sneltoets zien.
    event.preventDefault();
    event.stopPropagation();

    if (event.key === 'Escape') {
      this.stop();

      return;
    }

    const captured = captureShortcut(event);

    if (captured === null) {
      return;
    }

    if (typeof captured === 'string') {
      this.problem.set(captured);

      return;
    }

    const other = this.shortcuts.conflict(id, captured);

    this.stop();

    if (other !== undefined) {
      this.clash.set({ id, shortcut: captured, other });

      return;
    }

    this.clash.set(null);
    this.shortcuts.set(id, captured);
  }

  protected takeOver(): void {

    const pending = this.clash();

    if (pending !== null) {
      this.shortcuts.takeOver(pending.id, pending.shortcut, pending.other);
      this.clash.set(null);
    }
  }
}
