import { Injectable, computed, effect, signal } from '@angular/core';

/** Een sneltoets: de toets (`event.key`, kleine letters) met Shift erbij of niet. Ctrl (op een Mac Cmd) hoort er altijd bij. */
export interface Shortcut {
  key: string;
  shift: boolean;
  /** Zoals de gebruiker hem ziet, bijvoorbeeld "Ctrl+Shift+F". */
  label: string;
}

/** De sneltoetsen die de app meebrengt, per commando-id; `palette` is de command palette zelf. */
export const DEFAULT_SHORTCUTS: Readonly<Record<string, string>> = {
  palette: 'Ctrl+K',
  'view.changes': 'Ctrl+1',
  'view.history': 'Ctrl+2',
  'view.branches': 'Ctrl+3',
  'view.stashes': 'Ctrl+4',
  'view.worktrees': 'Ctrl+5',
  'view.lostFound': 'Ctrl+6',
  'view.settings': 'Ctrl+,',
  'view.commandLog': 'Ctrl+J',
  'view.search': 'Ctrl+Shift+S',
  'branch.menu': 'Ctrl+B',
  'repository.menu': 'Ctrl+O',
  'sync.fetch': 'Ctrl+Shift+F',
  'sync.pull': 'Ctrl+Shift+L',
  'sync.push': 'Ctrl+Shift+P',
  'claude.toggle': 'Ctrl+Shift+A',
  'undo.last': 'Ctrl+Shift+Z',
  'repository.next': 'Ctrl+PageDown',
  'repository.previous': 'Ctrl+PageUp',
};

/**
 * Hoe de lijst bij Instellingen de commando's met een standaardtoets noemt, ook als er geen repository open is en de palette
 * ze niet kent. Zo kan een botsing altijd bij naam genoemd worden. De groep staat erbij voor het sorteren.
 */
export const DEFAULT_NAMES: Readonly<Record<string, { label: string; group: string }>> = {
  palette: { label: 'Open the command palette', group: 'Palette' },
  'view.changes': { label: 'Go to Changes', group: 'View' },
  'view.history': { label: 'Go to History', group: 'View' },
  'view.branches': { label: 'Go to Branches', group: 'View' },
  'view.stashes': { label: 'Go to Stashes', group: 'View' },
  'view.worktrees': { label: 'Go to Worktrees', group: 'View' },
  'view.lostFound': { label: 'Go to Lost & found', group: 'View' },
  'view.settings': { label: 'Go to Settings', group: 'View' },
  'view.commandLog': { label: 'Show Command log', group: 'View' },
  'view.search': { label: 'Search in files…', group: 'View' },
  'branch.menu': { label: 'Switch branch…', group: 'Branches' },
  'repository.menu': { label: 'Switch repository…', group: 'Repository' },
  'sync.fetch': { label: 'Fetch', group: 'Sync' },
  'sync.pull': { label: 'Pull', group: 'Sync' },
  'sync.push': { label: 'Push', group: 'Sync' },
  'claude.toggle': { label: 'Open or close the Claude panel', group: 'Claude' },
  'undo.last': { label: 'Undo the last action', group: 'Undo' },
  'repository.next': { label: 'Next repository', group: 'Repository' },
  'repository.previous': { label: 'Previous repository', group: 'Repository' },
};

/** Toetsen die in elke tekst of in het systeem al iets doen; zonder Shift zijn ze niet te kiezen. */
const RESERVED_KEYS = new Set(['c', 'v', 'x', 'a', 'z', 'y']);

/** Toetsen die alleen een modifier zijn: die wachten op de toets zelf. */
const MODIFIER_KEYS = new Set(['control', 'shift', 'alt', 'meta', 'altgraph', 'os']);

const STORAGE_KEY = 'shortcuts';

/** Bouwt een sneltoets uit een toets en Shift; de naam van de toets zoals hij in het label staat. */
function build(key: string, shift: boolean): Shortcut {

  const lower = key.toLowerCase();
  const name = lower === ' ' ? 'Space' : key.length === 1 ? key.toUpperCase() : key;

  return { key: lower, shift, label: `Ctrl+${shift ? 'Shift+' : ''}${name}` };
}

/** Leest een label als "Ctrl+Shift+F" terug; `null` als het er geen is. */
export function parseShortcut(label: string): Shortcut | null {

  const match = /^Ctrl\+(Shift\+)?(.+)$/.exec(label);

  if (match === null) {
    return null;
  }

  const key = match[2] === 'Space' ? ' ' : match[2];

  return build(key, match[1] !== undefined);
}

/**
 * Wat een toetsaanslag als sneltoets is: de sneltoets, een zin die zegt waarom hij niet kan, of `null` als het alleen een
 * modifier is en de gebruiker de toets zelf nog moet indrukken.
 */
export function captureShortcut(event: KeyboardEvent): Shortcut | string | null {

  if (MODIFIER_KEYS.has(event.key.toLowerCase())) {
    return null;
  }

  if (!(event.ctrlKey || event.metaKey)) {
    return 'Hold Ctrl (Cmd on a Mac) while you press the key';
  }

  if (event.altKey) {
    return 'Alt is not supported; use Ctrl, and Shift if you need it';
  }

  if (!event.shiftKey && RESERVED_KEYS.has(event.key.toLowerCase())) {
    return `Ctrl+${event.key.toUpperCase()} is used by the system and by text fields; add Shift or pick another key`;
  }

  return build(event.key, event.shiftKey);
}

/**
 * De sneltoetsen van de app: de standaardtoetsen met wat de gebruiker veranderde, onthouden per machine. Een commando dat de
 * gebruiker leegmaakte heeft geen toets meer, ook al had het er een.
 */
@Injectable({ providedIn: 'root' })
export class Shortcuts {

  /** Per commando-id het label dat de gebruiker koos; een lege tekst betekent: geen toets. */
  readonly overrides = signal<Record<string, string>>(readOverrides());

  /** De toetsen die nu gelden, per commando-id. */
  readonly bindings = computed<Record<string, Shortcut>>(() => {
    const result: Record<string, Shortcut> = {};
    const labels = { ...DEFAULT_SHORTCUTS, ...this.overrides() };

    for (const [id, label] of Object.entries(labels)) {
      const parsed = label === '' ? null : parseShortcut(label);

      if (parsed !== null) {
        result[id] = parsed;
      }
    }

    return result;
  });

  constructor() {

    effect(() => writeOverrides(this.overrides()));
  }

  /** De sneltoets van een commando, of `undefined` als het er geen heeft. */
  of(id: string): Shortcut | undefined {

    return this.bindings()[id];
  }

  /** Of de toets van dit commando anders is dan de standaard. */
  isCustom(id: string): boolean {

    return id in this.overrides();
  }

  /** Het commando dat deze toets al heeft, behalve `id` zelf. */
  conflict(id: string, shortcut: Shortcut): string | undefined {

    return Object.entries(this.bindings()).find(([other, bound]) => other !== id && bound.label === shortcut.label)?.[0];
  }

  /** Geeft het commando deze toets. De aanroeper heeft op een botsing gecontroleerd met `conflict`. */
  set(id: string, shortcut: Shortcut): void {

    this.change(id, shortcut.label);
  }

  /** Haalt de toets van het commando weg. */
  clear(id: string): void {

    this.change(id, '');
  }

  /** Geeft het commando zijn standaardtoets terug. */
  restore(id: string): void {

    this.overrides.update((overrides) => without(overrides, id));
  }

  /** Alle commando's weer op hun standaardtoets. */
  reset(): void {

    this.overrides.set({});
  }

  /** Neemt de toets over van het commando dat hem had: dat blijft zonder toets achter. */
  takeOver(id: string, shortcut: Shortcut, from: string): void {

    this.overrides.update((overrides) => ({ ...overrides, [from]: '', [id]: shortcut.label }));
  }

  private change(id: string, label: string): void {

    // Gelijk aan de standaard: dan is er niets om te onthouden.
    const same = (DEFAULT_SHORTCUTS[id] ?? '') === label;

    this.overrides.update((overrides) => (same ? without(overrides, id) : { ...overrides, [id]: label }));
  }
}

function without(overrides: Record<string, string>, id: string): Record<string, string> {

  return Object.fromEntries(Object.entries(overrides).filter(([name]) => name !== id));
}

function readOverrides(): Record<string, string> {

  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}');

    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
      return {};
    }

    return Object.fromEntries(Object.entries(parsed).filter((entry): entry is [string, string] => typeof entry[1] === 'string'));
  } catch {
    return {};
  }
}

function writeOverrides(overrides: Record<string, string>): void {

  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(overrides));
  } catch {
    // Zonder opslag gelden de keuzes alleen deze sessie.
  }
}
