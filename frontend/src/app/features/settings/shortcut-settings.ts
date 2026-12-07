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

/** Welke commando's de lijst toont. */
export type ShortcutView = 'all' | 'keys' | 'changed';

/**
 * Bij Instellingen (canvas D39): de commando's per groep in twee kolommen, één regel per commando met zijn toetsen als
 * toetskapjes. Klik op een regel om toetsen te kiezen; wissen en terugzetten verschijnen pas als je de regel aanwijst.
 */
@Component({
  selector: 'app-shortcut-settings',
  imports: [Icon, InputText],
  templateUrl: './shortcut-settings.html',
  styleUrl: './shortcut-settings.scss',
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
  protected readonly view = signal<ShortcutView>('all');
  protected readonly counts = computed(() => {
    const rows = this.rows();

    return { all: rows.length, keys: rows.filter((row) => row.shortcut !== '').length, changed: rows.filter((row) => row.custom).length };
  });

  /** De rijen die bij het zoekveld passen, onder hun kopje. Een commando past op een deel van zijn naam, of op zijn toets. */
  protected readonly groups = computed<ShortcutGroup[]>(() => {
    const text = this.query().trim().toLowerCase();
    const keys = squash(text);
    const result: ShortcutGroup[] = [];

    const view = this.view();

    for (const row of this.rows()) {
      if ((view === 'keys' && row.shortcut === '') || (view === 'changed' && !row.custom)) {
        continue;
      }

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

  /** De toetsen van een sneltoets als losse kapjes: "Ctrl+Shift+F" wordt Ctrl, Shift, F. */
  protected keysOf(label: string): string[] {

    return label === '' ? [] : label.split('+');
  }

  /** Andere toetsen proberen na een botsing: de vraag weg, en opnieuw opnemen. */
  protected retry(id: string): void {

    this.start(id);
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
