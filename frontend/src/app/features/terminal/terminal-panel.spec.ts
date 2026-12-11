import { Component, input } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TerminalStore } from '../../core/state/terminal-store';
import { CleanupBlock, PromptState, Terminal } from '../../core/wails/backend';
import { agentCleanup, createFakeBackend, FakeBackend, provideFakeBackend, terminal } from '../../testing/fake-backend';
import { TerminalPanel } from './terminal-panel';
import { TerminalView, exitMessage } from './terminal-view';

/** xterm.js tekent niet in jsdom; de tabs hebben de view niet nodig. */
@Component({ selector: 'app-terminal-view', template: '' })
class StubView {

  readonly terminal = input<Terminal | null>(null);
  readonly visible = input(false);
}

describe('TerminalPanel', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    TestBed.overrideComponent(TerminalPanel, { remove: { imports: [TerminalView] }, add: { imports: [StubView] } });
  });

  function render(): HTMLElement {

    const fixture = TestBed.createComponent(TerminalPanel);

    fixture.autoDetectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van het tabblad: de naam en wat erachter staat, gescheiden door een spatie. */
  const tab = (root: HTMLElement): string =>
    [...root.querySelectorAll('.tab__select > span:not(.tab__state)')].map((element) => element.textContent?.trim() ?? '').join(' ');

  it('toont wat Claude Code doet volgens zijn hooks: wachtend op de gebruiker, of klaar voor een opdracht', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal());

    const root = render();

    // Zonder hooks, of aan het werk: alleen de naam.
    expect(tab(root)).toBe('one');

    backend.emitTerminalPrompt({ id: 'terminal-1', prompt: PromptState.PromptAsking });
    await vi.waitFor(() => expect(tab(root)).toBe('one waiting for you'));
    expect(root.querySelector('.tab__state--asking')).not.toBeNull();

    backend.emitTerminalPrompt({ id: 'terminal-1', prompt: PromptState.PromptIdle });
    await vi.waitFor(() => expect(tab(root)).toBe('one idle'));
    expect(root.querySelector('.tab__state--asking')).toBeNull();

    backend.emitTerminalPrompt({ id: 'terminal-1', prompt: PromptState.PromptWorking });
    await vi.waitFor(() => expect(tab(root)).toBe('one'));
  });

  it('toont na het stoppen alleen dat Claude Code stopte, en negeert latere meldingen', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal({ prompt: PromptState.PromptAsking }));

    const root = render();

    expect(tab(root)).toBe('one waiting for you');

    backend.emitTerminalExited({ id: 'terminal-1', exitCode: 0 });
    await vi.waitFor(() => expect(tab(root)).toBe('one stopped'));

    backend.emitTerminalPrompt({ id: 'terminal-1', prompt: PromptState.PromptAsking });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(tab(root)).toBe('one stopped');
  });

  it('noemt een gestopt commando geen Claude Code', () => {
    expect(exitMessage({ command: '', shell: false, exitCode: 0 })).toBe('Claude Code stopped. Close the tab to remove it.');
    expect(exitMessage({ command: '', shell: true, exitCode: 0 })).toBe('Terminal closed. Close the tab to remove it.');
    expect(exitMessage({ command: 'npm ci', shell: false, exitCode: 0 })).toBe('Command finished. Close the tab to remove it.');
    expect(exitMessage({ command: 'npm ci', shell: false, exitCode: 2 })).toBe('Command finished (exit code 2). Close the tab to remove it.');
  });

  it('negeert een melding voor een terminal die er niet is', () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal());
    backend.emitTerminalPrompt({ id: 'terminal-9', prompt: PromptState.PromptAsking });

    expect(store.terminals().map((t) => t.prompt)).toEqual([PromptState.PromptUnknown]);
  });

  it('opent het adres van een startcommando en sluit hem zonder vraag', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal({ command: 'npm start', url: 'http://localhost:4301' }));

    const root = render();

    await vi.waitFor(() => expect(root.querySelector('[aria-label="Open http://localhost:4301"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('[aria-label="Open http://localhost:4301"]')?.click();
    expect(backend.openUrl).toHaveBeenCalledWith('http://localhost:4301');

    root.querySelector<HTMLButtonElement>('[aria-label="Close one"]')?.click();
    await vi.waitFor(() => expect(backend.closeTerminal).toHaveBeenCalledWith('terminal-1'));
  });

  /** Sluit de tab van de agent en wacht op de vraag. */
  async function askToClose(overrides: Partial<Terminal> = {}): Promise<HTMLElement> {

    TestBed.inject(TerminalStore).add(terminal(overrides));
    render().querySelector<HTMLButtonElement>('[aria-label="Close one"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('app-confirm-dialog')).not.toBeNull());

    return document.querySelector<HTMLElement>('app-confirm-dialog') as HTMLElement;
  }

  const confirmButton = (dialog: HTMLElement): HTMLButtonElement | undefined =>
    [...dialog.querySelectorAll<HTMLButtonElement>('button')].at(-1);

  it('ruimt met het vinkje de worktree en de andere tabs van de agent op', async () => {
    const plan = agentCleanup({ changed: 2, ahead: 1, tabs: ['terminal-2'] });

    backend.agentCleanup.mockResolvedValue(plan);
    TestBed.inject(TerminalStore).add(terminal({ id: 'terminal-2', title: 'run one', command: 'npm start' }));

    const dialog = await askToClose();
    const box = dialog.querySelector<HTMLInputElement>('input[type="checkbox"]');

    expect(box?.checked).toBe(false);
    expect(dialog.textContent).toContain('2 uncommitted files');
    expect(dialog.textContent).toContain('1 commit that is not in main');
    box?.click();
    confirmButton(dialog)?.click();

    await vi.waitFor(() => expect(backend.cleanUpAgent).toHaveBeenCalledWith(plan));
    expect(backend.closeTerminal.mock.calls).toEqual([['terminal-1'], ['terminal-2']]);
  });

  it('laat de worktree staan zonder vinkje, ook als Claude Code al gestopt is', async () => {
    backend.agentCleanup.mockResolvedValue(agentCleanup());

    const dialog = await askToClose({ running: false });

    confirmButton(dialog)?.click();

    await vi.waitFor(() => expect(backend.closeTerminal).toHaveBeenCalledWith('terminal-1'));
    expect(backend.cleanUpAgent).not.toHaveBeenCalled();
  });

  it('zegt waarom de worktree niet weg kan, zonder vinkje', async () => {
    backend.agentCleanup.mockResolvedValue(agentCleanup({ blocked: CleanupBlock.CleanupQueued }));

    const dialog = await askToClose();

    expect(dialog.textContent).toContain('its branch is in the merge queue');
    expect(dialog.querySelector('input[type="checkbox"]')).toBeNull();
  });
});
