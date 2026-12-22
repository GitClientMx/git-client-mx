import { DestroyRef, Injectable, computed, effect, inject, signal } from '@angular/core';

import { toAppError } from '../wails/app-error';
import { Backend, BackendEvent, PromptState, Terminal, TerminalExit, TerminalPrompt } from '../wails/backend';
import { ToastStore } from './toast-store';
import { readStored, writeStored } from '../../shared/storage';

const HEIGHT_KEY = 'git-client-mx.terminals.height';
const DEFAULT_HEIGHT = 320;
const MIN_HEIGHT = 120;

/**
 * Hoeveel uitvoer de store per terminal bewaart zolang er geen view aan hangt. Meer dan dit is
 * oud scherm van Claude Code: wat telt, staat aan het eind.
 */
const MAX_PENDING = 1 << 20;

/**
 * De terminals onderin het venster: elk een Claude Code die de app zelf draait (zie
 * `TerminalService` in Go). De store luistert vanaf de start naar de uitvoer, want die komt al
 * voordat `startAgentInApp` de terminal teruggeeft, en bewaart hem tot een view aanhaakt.
 */
@Injectable({ providedIn: 'root' })
export class TerminalStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  private readonly terminalsState = signal<Terminal[]>([]);
  private readonly activeState = signal<string | null>(null);
  private readonly openState = signal(true);
  private readonly focusState = signal(0);

  /** De terminals, in de volgorde waarin ze begonnen. */
  readonly terminals = this.terminalsState.asReadonly();
  /**
   * Welke terminals met een setup- of startcommando er zijn en of ze draaien, als tekst. Voor wie opnieuw wil lezen als
   * een startcommando begint of stopt: verandert niet als Claude Code in een andere terminal van werken naar wachten gaat.
   */
  readonly commands = computed(() => this.terminalsState()
    .filter((terminal) => terminal.command !== '')
    .map((terminal) => `${terminal.id}:${terminal.running}`)
    .join('\n'));
  /** De terminal die het paneel toont. */
  readonly active = this.activeState.asReadonly();
  /** Of het paneel uitgeklapt is; ingeklapt staan alleen de tabs er. */
  readonly open = this.openState.asReadonly();
  /** Telt op als de gebruiker een terminal kiest of opent: de zichtbare view neemt dan de focus. */
  readonly focusRequest = this.focusState.asReadonly();
  /** De hoogte van het uitgeklapte paneel; onthouden per machine. */
  readonly height = signal(readHeight());

  /** Waar de uitvoer per terminal heen gaat, als er een view aan hangt. */
  private readonly sinks = new Map<string, (data: Uint8Array) => void>();
  /** Uitvoer die nog op een view wacht. */
  private readonly pending = new Map<string, Uint8Array[]>();
  /** Gesloten terminals: late uitvoer daarvan hoort nergens meer bij. */
  private readonly closed = new Set<string>();

  constructor() {

    const stopOutput = this.backend.onTerminalOutput((id, data) => this.receive(id, data));
    const stopExit = this.backend.on(BackendEvent.TerminalExited, (exit) => this.exited(exit));
    const stopPrompt = this.backend.on(BackendEvent.TerminalPrompt, (change) => this.prompted(change));

    inject(DestroyRef).onDestroy(() => {
      stopOutput();
      stopExit();
      stopPrompt();
    });

    effect(() => {
      const height = this.height();

      writeStored(HEIGHT_KEY, String(height));
    });

    void this.restore();
  }

  /** Neemt een nieuwe terminal op, toont hem en klapt het paneel uit. */
  add(terminal: Terminal): void {

    this.terminalsState.update((list) => (list.some((t) => t.id === terminal.id) ? list : [...list, terminal]));
    this.show(terminal.id);
  }

  /**
   * Toont de setupcommando's die de backend in nieuwe worktrees begon. Hun uitvoer wacht al in de store, want die komt als event
   * binnen. Wat al geslaagd is, hoeft niemand meer te zien. Geeft hun id's.
   */
  async showSetups(): Promise<string[]> {

    let running: Terminal[];

    try {
      running = await this.backend.terminals();
    } catch {
      return [];
    }

    const known = new Set(this.terminalsState().map((t) => t.id));
    const fresh = running.filter((t) => t.command !== '' && (t.running || t.exitCode !== 0) && !known.has(t.id) && !this.closed.has(t.id));

    for (const terminal of fresh) {
      this.add(terminal);
    }

    return fresh.map((t) => t.id);
  }

  /**
   * Wacht tot het setupcommando in elk van de nieuwe worktrees op `paths` klaar is, voordat daar een agent begint. Een tab van een
   * geslaagde setup gaat weer dicht; een mislukte blijft staan om te lezen, en houdt de agent niet tegen.
   */
  async finishSetups(root: string, paths: readonly string[]): Promise<void> {

    const shown = await this.showSetups();

    // Een fout komt terug bij het starten zelf, dat ook op het setupcommando wacht.
    await Promise.allSettled(paths.map((path) => this.backend.waitForSetup(root, path)));

    if (shown.length === 0) {
      return;
    }

    const after = await this.backend.terminals().catch(() => []);
    const done = after.filter((t) => shown.includes(t.id) && !t.running && t.exitCode === 0);

    await Promise.all(done.map((t) => this.close(t.id)));
  }

  /** Opent een gewone shell in de map van de repository `root`: nergens aan gebonden, zonder Claude Code. */
  async openShell(root: string): Promise<void> {

    try {
      this.add(await this.backend.startShellInApp(root));
    } catch (error) {
      this.toasts.failure(toAppError(error));
    }
  }

  /** Opent een gewone shell in `path` van de repository `root` (`''` is de root); bij een bestand in zijn map. */
  async openShellAt(root: string, path: string): Promise<void> {

    try {
      this.add(await this.backend.openTerminalInApp(root, path));
    } catch (error) {
      this.toasts.failure(toAppError(error));
    }
  }

  select(id: string): void {

    this.show(id);
  }

  toggle(): void {

    this.openState.update((open) => !open);
  }

  /** Sluit een terminal; loopt Claude Code er nog, dan stopt die. */
  async close(id: string): Promise<void> {

    try {
      await this.backend.closeTerminal(id);
    } catch (error) {
      const appError = toAppError(error);

      // Weg is weg: ook dan hoort de tab te verdwijnen.
      if (appError.code !== 'not_found') {
        this.toasts.failure(appError);

        return;
      }
    }

    this.forget(id);
  }

  /** Geeft wat de gebruiker typte aan Claude Code. */
  write(id: string, data: string): void {

    this.backend.writeTerminal(id, data).catch(() => {
      // Stopt Claude Code net, dan gaat de invoer nergens heen; de tab laat dat zien.
    });
  }

  resize(id: string, cols: number, rows: number): void {

    this.backend.resizeTerminal(id, cols, rows).catch(() => {
      // Een maat die niet past, of een Claude Code die net stopte: de volgende maat telt weer.
    });
  }

  /**
   * Stuurt de uitvoer van terminal `id` naar `sink`: eerst wat er al was, dan wat erbij komt.
   *
   * @returns een functie die de view weer loskoppelt; nieuwe uitvoer wacht dan weer in de store.
   */
  attach(id: string, sink: (data: Uint8Array) => void): () => void {

    for (const chunk of this.pending.get(id) ?? []) {
      sink(chunk);
    }

    this.pending.delete(id);
    this.sinks.set(id, sink);

    return () => {
      if (this.sinks.get(id) === sink) {
        this.sinks.delete(id);
      }
    };
  }

  /** Na herladen draaien de terminals in Go nog: haal ze op, met hun laatste uitvoer. */
  private async restore(): Promise<void> {

    let terminals: Terminal[];

    try {
      terminals = await this.backend.terminals();
    } catch {
      return;
    }

    for (const terminal of terminals) {
      this.terminalsState.update((list) => (list.some((t) => t.id === terminal.id) ? list : [...list, terminal]));

      try {
        const backlog = await this.backend.terminalBacklog(terminal.id);

        // De backlog bevat ook wat er intussen als event binnenkwam.
        if (!this.sinks.has(terminal.id)) {
          this.pending.set(terminal.id, [backlog]);
        }
      } catch {
        // Zonder backlog begint de terminal leeg; nieuwe uitvoer komt gewoon.
      }
    }

    if (this.activeState() === null && terminals.length > 0) {
      this.activeState.set(terminals[terminals.length - 1].id);
    }
  }

  private receive(id: string, data: Uint8Array): void {

    if (this.closed.has(id)) {
      return;
    }

    const sink = this.sinks.get(id);

    if (sink !== undefined) {
      sink(data);

      return;
    }

    const chunks = this.pending.get(id) ?? [];

    chunks.push(data);
    let size = chunks.reduce((total, chunk) => total + chunk.length, 0);

    while (size > MAX_PENDING && chunks.length > 1) {
      size -= chunks.shift()?.length ?? 0;
    }

    this.pending.set(id, chunks);
  }

  private exited(exit: TerminalExit): void {

    this.terminalsState.update((list) => list.map((t) => (t.id === exit.id ? { ...t, running: false, exitCode: exit.exitCode, prompt: PromptState.PromptUnknown } : t)));
  }

  /** Een hook van Claude Code meldde wat hij doet. */
  private prompted(change: TerminalPrompt): void {

    this.terminalsState.update((list) => list.map((t) => (t.id === change.id && t.running ? { ...t, prompt: change.prompt } : t)));
  }

  private show(id: string): void {

    this.activeState.set(id);
    this.openState.set(true);
    this.focusState.update((count) => count + 1);
  }

  private forget(id: string): void {

    this.closed.add(id);
    this.sinks.delete(id);
    this.pending.delete(id);

    const list = this.terminalsState();
    const index = list.findIndex((t) => t.id === id);
    const rest = list.filter((t) => t.id !== id);

    this.terminalsState.set(rest);

    if (this.activeState() === id) {
      // De buur rechts, anders links: zoals bij tabs in een browser.
      this.activeState.set(rest[Math.min(index, rest.length - 1)]?.id ?? null);
    }
  }
}

function readHeight(): number {

  const stored = Number(readStored(HEIGHT_KEY));

  return Number.isFinite(stored) && stored >= MIN_HEIGHT ? stored : DEFAULT_HEIGHT;
}
