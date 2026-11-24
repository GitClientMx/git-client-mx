import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { Overlay } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';

import { Icon, IconName } from '../../shared/ui/icon';
import { Command, CommandSection, Commands, filterCommands, sectionOf } from './commands';

/** Welke soort de palette toont: alles, of alleen commando's, branches of repositories. Tab wisselt. */
export type PaletteScope = 'all' | CommandSection;

const SCOPES: { scope: PaletteScope; label: string }[] = [
  { scope: 'all', label: 'All' },
  { scope: 'commands', label: 'Commands' },
  { scope: 'branches', label: 'Branches' },
  { scope: 'repositories', label: 'Repositories' },
];

/** Een groep in de lijst, met de regels erin. `chips` staat als een rij knoppen (Go to). */
interface PaletteGroup {
  id: string;
  title: string;
  note: string;
  chips: boolean;
  items: { command: Command; index: number }[];
}

/** Het icoon in het tegeltje van een commando: naar wat het is. */
const ICONS: [string, IconName][] = [
  ['sync.push', 'push'],
  ['now.push', 'push'],
  ['sync.pull', 'pull'],
  ['now.pull', 'pull'],
  ['sync.fetch', 'refresh'],
  ['view.history', 'history'],
  ['search.history', 'history'],
  ['view.changes', 'changes'],
  ['changes.', 'changes'],
  ['view.branches', 'branch'],
  ['branch.', 'branch'],
  ['view.stashes', 'stash'],
  ['view.worktrees', 'worktree'],
  ['worktree.', 'worktree'],
  ['view.search', 'search'],
  ['search.', 'search'],
  ['view.compare', 'compare'],
  ['view.lostFound', 'lifebuoy'],
  ['view.commandLog', 'terminal'],
  ['view.settings', 'settings'],
  ['settings.', 'settings'],
  ['claude.', 'sparkles'],
  ['undo.', 'undo'],
  ['repository.', 'repository'],
  ['now.', 'inbox'],
];

/**
 * De command palette (Ctrl+K, canvas D21). Leeg toont hij wat nu van je vraagt, de weergaven als een rij knoppen en wat
 * je het laatst koos; typen groepeert de treffers per soort, met de geraakte letters opgelicht. Elke regel zegt wat hij
 * doet, of waarom hij nu niet kan; onderaan staat het voor de gekozen regel. Een combobox met een lijst, zoals in een
 * editor: pijltjes kiezen, Enter voert uit, Tab wisselt de soort, Escape of klikken ernaast sluit hem.
 */
@Component({
  selector: 'app-command-palette',
  imports: [Icon],
  templateUrl: './command-palette.html',
  styleUrl: './command-palette.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommandPalette {

  private readonly commands = inject(Commands);
  private readonly ref = inject<DialogRef<Command | null>>(DialogRef);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('input');

  protected readonly scopes = SCOPES;
  protected readonly query = signal('');
  protected readonly scope = signal<PaletteScope>('all');
  protected readonly active = signal(0);

  /** De treffers per soort, voor de aantallen in de wissel. */
  private readonly matches = computed(() => filterCommands(this.commands.list(), this.query()));
  protected readonly counts = computed(() => {
    const counts: Record<PaletteScope, number> = { all: this.matches().length, commands: 0, branches: 0, repositories: 0 };

    for (const command of this.matches()) {
      counts[sectionOf(command)]++;
    }

    return counts;
  });

  /** Of de palette leeg begint: niets getypt en geen soort gekozen. */
  protected readonly start = computed(() => this.query().trim() === '' && this.scope() === 'all');

  /** Wat niet past, met een uitweg: commando's die erop lijken, en zoeken in de bestanden of in History. */
  protected readonly fallbacks = computed(() => (this.matches().length === 0 ? this.commands.fallbacks(this.query()) : []));

  protected readonly groups = computed<PaletteGroup[]>(() => {
    let index = 0;
    const group = (id: string, title: string, note: string, commands: readonly Command[], chips = false): PaletteGroup => ({
      id,
      title,
      note,
      chips,
      items: commands.map((command) => ({ command, index: index++ })),
    });

    if (this.start()) {
      return [
        group('now', 'Now', 'from your work', this.commands.now()),
        group('views', 'Go to', '', this.commands.views(), true),
        group('recent', 'Recent', 'what you used last', this.commands.recent()),
      ].filter((entry) => entry.items.length > 0);
    }

    if (this.matches().length === 0) {
      return [group('fallbacks', 'Did you mean', '', this.fallbacks())].filter((entry) => entry.items.length > 0);
    }

    const sections: { section: CommandSection; title: string }[] = [
      { section: 'commands', title: 'Commands' },
      { section: 'branches', title: 'Branches' },
      { section: 'repositories', title: 'Repositories' },
    ];

    return sections
      .filter((entry) => this.scope() === 'all' || this.scope() === entry.section)
      .map((entry) => {
        const list = this.matches().filter((command) => sectionOf(command) === entry.section);

        return group(entry.section, entry.title, String(list.length), list);
      })
      .filter((entry) => entry.items.length > 0);
  });

  /** Alle regels achter elkaar, in de volgorde van de pijltjes. */
  protected readonly flat = computed(() => this.groups().flatMap((entry) => entry.items.map((item) => item.command)));
  protected readonly current = computed(() => this.flat()[this.active()] ?? null);
  protected readonly activeId = computed(() => (this.flat().length > 0 ? `palette-${this.active()}` : null));

  constructor() {

    this.commands.prepare();

    // Een nieuwe zoekopdracht of soort begint weer bovenaan.
    effect(() => {
      this.query();
      this.scope();
      untracked(() => this.active.set(0));
    });
  }

  protected onInput(event: Event): void {

    this.query.set((event.target as HTMLInputElement).value);
  }

  protected setScope(scope: PaletteScope): void {

    this.scope.set(scope);
    this.input().nativeElement.focus();
  }

  protected onKeydown(event: KeyboardEvent): void {

    const count = this.flat().length;

    switch (event.key) {
      case 'ArrowDown':
        this.move(count === 0 ? 0 : (this.active() + 1) % count);
        break;
      case 'ArrowUp':
        this.move(count === 0 ? 0 : (this.active() - 1 + count) % count);
        break;
      case 'Tab': {
        const at = SCOPES.findIndex((entry) => entry.scope === this.scope());

        this.scope.set(SCOPES[(at + (event.shiftKey ? SCOPES.length - 1 : 1)) % SCOPES.length].scope);
        break;
      }
      case 'Enter': {
        const command = this.current();

        if (command !== null) {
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
      this.commands.remember(command);
      this.ref.close(command);
    }
  }

  protected iconOf(command: Command): IconName {

    return ICONS.find(([prefix]) => command.id === prefix || (prefix.endsWith('.') && command.id.startsWith(prefix)))?.[1] ?? 'command';
  }

  /** De regel onder de naam: waarom het niet kan, of wat het doet. */
  protected subOf(command: Command): string {

    return command.disabled ? (command.reason ?? '') : (command.detail ?? '');
  }

  /** De toetsen van een sneltoets apart, voor een `kbd` per toets. */
  protected keysOf(command: Command): string[] {

    return command.shortcut?.split('+') ?? [];
  }

  /** De naam in stukken, met wat de getypte woorden raakten apart om op te lichten. */
  protected parts(label: string): { text: string; hit: boolean }[] {

    const words = this.query().toLowerCase().split(/\s+/).filter((word) => word !== '');
    const lower = label.toLowerCase();
    const marked = new Array<boolean>(label.length).fill(false);

    for (const word of words) {
      const at = lower.indexOf(word);

      if (at >= 0) {
        marked.fill(true, at, at + word.length);
      }
    }

    const parts: { text: string; hit: boolean }[] = [];

    for (let i = 0; i < label.length; i++) {
      const last = parts.at(-1);

      if (last !== undefined && last.hit === marked[i]) {
        last.text += label[i];
      } else {
        parts.push({ text: label[i], hit: marked[i] });
      }
    }

    return parts;
  }

  protected move(index: number): void {

    this.active.set(index);
    this.host.nativeElement.querySelector(`#palette-${index}`)?.scrollIntoView?.({ block: 'nearest' });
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
