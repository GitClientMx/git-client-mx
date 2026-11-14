import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { Overlay } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';

import { Command, Commands, filterCommands } from './commands';

/**
 * De command palette: typ om te zoeken, pijltjes om te kiezen, Enter om uit te voeren. Escape of
 * klikken ernaast sluit hem. Een combobox met een lijst, zoals in een editor.
 */
@Component({
  selector: 'app-command-palette',
  template: `
    <div class="palette">
      <input
        #input
        class="palette__input"
        type="text"
        role="combobox"
        aria-label="Commando zoeken"
        aria-controls="palette-list"
        aria-autocomplete="list"
        [attr.aria-expanded]="true"
        [attr.aria-activedescendant]="activeId()"
        placeholder="Typ een commando, branch of repository"
        autocomplete="off"
        spellcheck="false"
        cdkFocusInitial
        [value]="query()"
        (input)="onInput($event)"
        (keydown)="onKeydown($event)"
      />
      <ul id="palette-list" class="palette__list" role="listbox" aria-label="Commando's">
        @for (command of results(); track command.id; let i = $index) {
          <li
            class="palette__item"
            role="option"
            [id]="'palette-' + i"
            [class.palette__item--active]="i === active()"
            [class.palette__item--disabled]="command.disabled"
            [attr.aria-selected]="i === active()"
            [attr.aria-disabled]="command.disabled ? true : null"
            tabindex="-1"
            (mousemove)="active.set(i)"
            (click)="run(command)"
            (keydown.enter)="run(command)"
          >
            <span class="palette__label">{{ command.label }}</span>
            <span class="palette__group">{{ command.group }}</span>
            @if (command.shortcut) {
              <kbd class="palette__shortcut">{{ command.shortcut }}</kbd>
            }
          </li>
        } @empty {
          <li class="palette__empty">Geen commando gevonden.</li>
        }
      </ul>
    </div>
  `,
  styles: `
    .palette {
      display: flex;
      flex-direction: column;
      width: 560px;
      max-width: calc(100vw - 32px);
      max-height: min(480px, calc(100vh - 120px));
      overflow: hidden;
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 12px 40px rgb(0 0 0 / 35%);
    }

    .palette__input {
      padding: var(--space-3);
      border: none;
      border-bottom: 1px solid var(--color-border);
      outline: none;
      background: transparent;
      color: var(--color-text);
      font: inherit;
      font-size: var(--font-size-lg);
    }

    .palette__list {
      margin: 0;
      padding: var(--space-1);
      overflow-y: auto;
      list-style: none;
    }

    .palette__item {
      display: flex;
      align-items: baseline;
      gap: var(--space-2);
      padding: var(--space-1) var(--space-2);
      border-radius: var(--radius-sm);
      cursor: pointer;

      &--active {
        background: var(--color-bg-selected);
      }

      &--disabled {
        cursor: default;
        opacity: 0.5;
      }
    }

    .palette__label {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .palette__group,
    .palette__empty {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .palette__empty {
      padding: var(--space-2);
    }

    .palette__shortcut {
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      color: var(--color-text-muted);
      font-family: var(--font-mono);
      font-size: 11px;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommandPalette {

  private readonly commands = inject(Commands);
  private readonly ref = inject<DialogRef<Command | null>>(DialogRef);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('input');

  protected readonly query = signal('');
  protected readonly active = signal(0);
  protected readonly results = computed(() => filterCommands(this.commands.list(), this.query()));
  protected readonly activeId = computed(() => (this.results().length > 0 ? `palette-${this.active()}` : null));

  constructor() {

    this.commands.prepare();

    // Een nieuwe zoekopdracht begint weer bovenaan.
    effect(() => {
      this.query();
      untracked(() => this.active.set(0));
    });
  }

  protected onInput(event: Event): void {

    this.query.set((event.target as HTMLInputElement).value);
  }

  protected onKeydown(event: KeyboardEvent): void {

    const count = this.results().length;

    switch (event.key) {
      case 'ArrowDown':
        this.move(count === 0 ? 0 : (this.active() + 1) % count);
        break;
      case 'ArrowUp':
        this.move(count === 0 ? 0 : (this.active() - 1 + count) % count);
        break;
      case 'Enter': {
        const command = this.results()[this.active()];

        if (command !== undefined) {
          this.run(command);
        }

        break;
      }
      default:
        return;
    }

    event.preventDefault();
  }

  protected run(command: Command): void {

    if (!command.disabled) {
      this.ref.close(command);
    }
  }

  private move(index: number): void {

    this.active.set(index);
    this.host.nativeElement.querySelector(`#palette-${index}`)?.scrollIntoView({ block: 'nearest' });
    this.input().nativeElement.focus();
  }
}

/** Opent de command palette, bovenin het venster, en voert het gekozen commando uit nadat hij dicht is. */
export function openPalette(dialog: Dialog, overlay: Overlay): void {

  // Niet twee keer tegelijk.
  if (dialog.openDialogs.some((open) => open.componentInstance instanceof CommandPalette)) {
    return;
  }

  const ref = dialog.open<Command | null>(CommandPalette, {
    ariaLabel: 'Command palette',
    restoreFocus: true,
    positionStrategy: overlay.position().global().centerHorizontally().top('12vh'),
  });

  ref.closed.subscribe((command) => {
    if (command) {
      void command.run();
    }
  });
}
