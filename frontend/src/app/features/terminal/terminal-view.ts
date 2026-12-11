import { Clipboard } from '@angular/cdk/clipboard';
import { Component, DOCUMENT, DestroyRef, ElementRef, afterNextRender, effect, inject, input, untracked } from '@angular/core';
import { FitAddon } from '@xterm/addon-fit';
import { ITheme, Terminal as Xterm } from '@xterm/xterm';

import { TerminalStore } from '../../core/state/terminal-store';
import { ThemeService } from '../../core/theme/theme.service';
import { Terminal } from '../../core/wails/backend';

/**
 * De ANSI-kleuren per thema. Achtergrond, tekst en selectie komen uit de tokens van de app; deze
 * zestien niet, want de app heeft ze nergens anders nodig. De standaard van xterm.js is voor een
 * donkere achtergrond: geel en wit zijn op wit onleesbaar.
 */
const ANSI_LIGHT: ITheme = {
  black: '#1f2328', red: '#c9372c', green: '#1a7f37', yellow: '#9a6700', blue: '#2f6fde', magenta: '#8250df', cyan: '#1b7c83', white: '#6e7781',
  brightBlack: '#57606a', brightRed: '#a40e26', brightGreen: '#116329', brightYellow: '#7d4e00', brightBlue: '#0550ae', brightMagenta: '#6639ba', brightCyan: '#0e6b72', brightWhite: '#8c959f',
};
const ANSI_DARK: ITheme = {
  black: '#484f58', red: '#f0705f', green: '#4cc36e', yellow: '#d9a53a', blue: '#5a8ff0', magenta: '#c297ff', cyan: '#39c5cf', white: '#c9d1d9',
  brightBlack: '#6e7681', brightRed: '#ffa198', brightGreen: '#7ee2a0', brightYellow: '#f2cc60', brightBlue: '#9cc0ff', brightMagenta: '#d2a8ff', brightCyan: '#56d4dd', brightWhite: '#f0f6fc',
};

/** Wat er onder de uitvoer komt als het proces stopt: een commando is geen Claude Code. */
export function exitMessage(terminal: Pick<Terminal, 'command' | 'exitCode' | 'shell'>): string {

  const what = terminal.shell ? 'Terminal closed' : terminal.command === '' ? 'Claude Code stopped' : 'Command finished';
  const code = terminal.exitCode === 0 ? '' : ` (exit code ${terminal.exitCode})`;

  return `${what}${code}. Close the tab to remove it.`;
}

/**
 * Eén terminal met xterm.js: toont de uitvoer van Claude Code en stuurt wat de gebruiker typt
 * terug. De view blijft bestaan zolang de terminal er is, ook als het paneel een andere tab
 * toont of ingeklapt is; dan is hij alleen verborgen.
 */
@Component({
  selector: 'app-terminal-view',
  template: '',
  styleUrl: './terminal-view.scss',
})
export class TerminalView {

  readonly terminal = input.required<Terminal>();
  /** Of deze terminal nu te zien is: dan past hij zich aan de maat aan en krijgt hij de focus. */
  readonly visible = input(false);

  private readonly store = inject(TerminalStore);
  private readonly theme = inject(ThemeService);
  private readonly clipboard = inject(Clipboard);
  private readonly document = inject(DOCUMENT);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  private xterm: Xterm | null = null;
  private fit: FitAddon | null = null;
  private exitShown = false;
  private lastSize = '';
  private frame = 0;
  /** Of de terminal de focus nog moet krijgen; een later frame mag dat niet vergeten. */
  private focusWanted = false;

  constructor() {

    const destroyRef = inject(DestroyRef);

    afterNextRender(() => this.create(destroyRef));

    // Het thema kan wisselen in de app, en bij `system` ook in Windows.
    const media = this.document.defaultView?.matchMedia('(prefers-color-scheme: dark)');
    const onMedia = (): void => this.applyTheme();

    media?.addEventListener('change', onMedia);
    destroyRef.onDestroy(() => media?.removeEventListener('change', onMedia));

    effect(() => {
      this.theme.theme();
      // Het thema-effect zet data-theme pas na dit effect; daarom een frame later.
      requestAnimationFrame(() => this.applyTheme());
    });

    effect(() => {
      // Ook een klik op de tab die al actief is: dan verandert `visible` niet.
      this.store.focusRequest();

      if (this.visible()) {
        untracked(() => this.scheduleFit(true));
      }
    });

    effect(() => {
      const terminal = this.terminal();

      if (!terminal.running) {
        untracked(() => this.showExit(terminal));
      }
    });
  }

  private create(destroyRef: DestroyRef): void {

    const style = getComputedStyle(this.document.documentElement);
    const xterm = new Xterm({
      cursorBlink: true,
      fontFamily: style.getPropertyValue('--font-mono').trim() || 'monospace',
      fontSize: parseInt(style.getPropertyValue('--font-size-md'), 10) || 13,
      scrollback: 5000,
      theme: this.xtermTheme(),
    });
    const fit = new FitAddon();

    xterm.loadAddon(fit);
    xterm.open(this.host.nativeElement);
    xterm.attachCustomKeyEventHandler((event) => this.key(event));
    this.xterm = xterm;
    this.fit = fit;

    const input = xterm.onData((data) => this.store.write(this.terminal().id, data));
    const detach = this.store.attach(this.terminal().id, (data) => xterm.write(data));
    const observer = new ResizeObserver(() => this.scheduleFit(false));

    observer.observe(this.host.nativeElement);

    if (!this.terminal().running) {
      this.showExit(this.terminal());
    }

    this.scheduleFit(this.visible());

    destroyRef.onDestroy(() => {
      cancelAnimationFrame(this.frame);
      observer.disconnect();
      detach();
      input.dispose();
      xterm.dispose();
      this.xterm = null;
    });
  }

  /**
   * Sneltoetsen zoals in Windows Terminal: Ctrl+C kopieert als er iets geselecteerd is (anders
   * gaat hij naar Claude Code, die er mee stopt), Ctrl+V plakt via de webview.
   */
  private key(event: KeyboardEvent): boolean {

    if (event.type !== 'keydown' || !event.ctrlKey || event.altKey || this.xterm === null) {
      return true;
    }

    const key = event.key.toLowerCase();

    if (key === 'v') {
      // Niet naar xterm: dan doet de webview zijn eigen plakken, en geeft xterm de tekst door.
      return false;
    }

    if (key === 'c' && this.xterm.hasSelection()) {
      this.clipboard.copy(this.xterm.getSelection());
      this.xterm.clearSelection();
      event.preventDefault();

      return false;
    }

    return true;
  }

  /** Past de terminal in een frame aan de maat van het paneel aan, en meldt een nieuwe maat aan Go. */
  private scheduleFit(focus: boolean): void {

    // De ResizeObserver vervangt een wachtend frame; de wens om te focussen blijft dan staan.
    this.focusWanted ||= focus;
    cancelAnimationFrame(this.frame);
    this.frame = requestAnimationFrame(() => {
      const element = this.host.nativeElement;

      // Verborgen (een andere tab, of het paneel ingeklapt): dan is er geen maat om op te passen.
      if (this.xterm === null || this.fit === null || element.offsetWidth === 0 || element.offsetHeight === 0) {
        return;
      }

      this.fit.fit();

      const size = `${this.xterm.cols}x${this.xterm.rows}`;

      if (size !== this.lastSize) {
        this.lastSize = size;
        this.store.resize(this.terminal().id, this.xterm.cols, this.xterm.rows);
      }

      if (this.focusWanted) {
        this.focusWanted = false;
        this.xterm.focus();
      }
    });
  }

  private showExit(terminal: Terminal): void {

    if (this.xterm === null || this.exitShown) {
      return;
    }

    this.exitShown = true;

    // Grijs, op een eigen regel; de tab kan dan dicht.
    this.xterm.write(`\r\n\x1b[2m[${exitMessage(terminal)}]\x1b[0m\r\n`);
  }

  private applyTheme(): void {

    if (this.xterm !== null) {
      this.xterm.options.theme = this.xtermTheme();
    }
  }

  /** De kleuren van xterm.js uit de tokens van de app; `color-scheme` zegt of het donker is. */
  private xtermTheme(): ITheme {

    const style = getComputedStyle(this.document.documentElement);
    const token = (name: string): string => style.getPropertyValue(`--color-${name}`).trim();
    const dark = style.colorScheme === 'dark';

    return {
      ...(dark ? ANSI_DARK : ANSI_LIGHT),
      background: token('bg'),
      foreground: token('text'),
      cursor: token('text'),
      cursorAccent: token('bg'),
      selectionBackground: token('bg-selected'),
    };
  }
}
