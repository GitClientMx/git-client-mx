import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, terminal } from '../../testing/fake-backend';
import { errorToasts, lastErrorToast, messageOf } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { TerminalStore } from './terminal-store';

const decoder = new TextDecoder();

/** Een sink die bijhoudt wat er binnenkwam, als tekst. */
function collect(): { sink: (data: Uint8Array) => void; text: () => string } {

  const chunks: string[] = [];

  return { sink: (data) => chunks.push(decoder.decode(data)), text: () => chunks.join('') };
}

describe('TerminalStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('opent een gewone shell in de map van de repository en toont hem als actieve tab', async () => {
    const store = TestBed.inject(TerminalStore);

    await store.openShell('C:\\repo');

    expect(backend.startShellInApp).toHaveBeenCalledWith('C:\\repo');
    expect(store.terminals()).toHaveLength(1);
    expect(store.terminals()[0]).toMatchObject({ shell: true, path: 'C:\\repo', command: '' });
    expect(store.active()).toBe(store.terminals()[0].id);
    expect(store.open()).toBe(true);
  });

  it('opent een shell in een map van de repository, en meldt een fout als dat niet lukt', async () => {
    const store = TestBed.inject(TerminalStore);

    await store.openShellAt('C:\\repo', 'src/app');

    expect(backend.openTerminalInApp).toHaveBeenCalledWith('C:\\repo', 'src/app');
    expect(store.terminals()).toHaveLength(1);
    expect(store.terminals()[0]).toMatchObject({ shell: true });

    backend.openTerminalInApp.mockRejectedValue(new AppError('not_found', 'src/weg'));
    await store.openShellAt('C:\\repo', 'src/weg');

    expect(store.terminals()).toHaveLength(1);
    expect(errorToasts()).toHaveLength(1);
  });

  it('meldt een fout als de shell niet opent en voegt geen tab toe', async () => {
    const store = TestBed.inject(TerminalStore);

    backend.startShellInApp.mockRejectedValue(new AppError('unsupported', 'terminals are only possible in the desktop app'));
    await store.openShell('C:\\repo');

    expect(store.terminals()).toHaveLength(0);
    expect(errorToasts()).toHaveLength(1);
  });

  it('bewaart uitvoer die komt voordat er een view is, en geeft die bij het aanhaken door', () => {
    const store = TestBed.inject(TerminalStore);

    // De uitvoer komt al voordat startAgentInApp de terminal teruggeeft.
    backend.emitTerminalOutput('terminal-1', 'Welcome ');
    store.add(terminal());
    backend.emitTerminalOutput('terminal-1', 'to Claude Code');

    const view = collect();
    const detach = store.attach('terminal-1', view.sink);

    expect(view.text()).toBe('Welcome to Claude Code');

    backend.emitTerminalOutput('terminal-1', '!');
    expect(view.text()).toBe('Welcome to Claude Code!');

    // Losgekoppeld wacht nieuwe uitvoer weer, tot de volgende view.
    detach();
    backend.emitTerminalOutput('terminal-1', ' more');
    const next = collect();

    store.attach('terminal-1', next.sink);
    expect(next.text()).toBe(' more');
  });

  it('toont een nieuwe terminal en klapt het paneel uit', () => {
    const store = TestBed.inject(TerminalStore);

    store.toggle();
    expect(store.open()).toBe(false);

    store.add(terminal({ id: 'terminal-1' }));
    store.add(terminal({ id: 'terminal-2', title: 'two' }));
    store.add(terminal({ id: 'terminal-2', title: 'two' }));

    expect(store.terminals().map((t) => t.id)).toEqual(['terminal-1', 'terminal-2']);
    expect(store.active()).toBe('terminal-2');
    expect(store.open()).toBe(true);
  });

  it('meldt dat Claude Code stopte, met zijn exitcode', () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal());
    backend.emitTerminalExited({ id: 'terminal-1', exitCode: 2 });

    expect(store.terminals()[0]).toMatchObject({ running: false, exitCode: 2 });
  });

  it('sluit een terminal, kiest de buur, en negeert late uitvoer', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal({ id: 'terminal-1' }));
    store.add(terminal({ id: 'terminal-2' }));
    store.add(terminal({ id: 'terminal-3' }));
    store.select('terminal-2');

    await store.close('terminal-2');

    expect(backend.closeTerminal).toHaveBeenCalledWith('terminal-2');
    expect(store.terminals().map((t) => t.id)).toEqual(['terminal-1', 'terminal-3']);
    expect(store.active()).toBe('terminal-3');

    backend.emitTerminalOutput('terminal-2', 'te laat');
    const view = collect();

    store.attach('terminal-2', view.sink);
    expect(view.text()).toBe('');

    await store.close('terminal-3');
    await store.close('terminal-1');
    expect(store.active()).toBeNull();
  });

  it('houdt de tab bij een fout, behalve als Go de terminal al niet meer kent', async () => {
    const store = TestBed.inject(TerminalStore);

    store.add(terminal());
    backend.closeTerminal.mockRejectedValueOnce(new AppError('internal', 'boom'));
    await store.close('terminal-1');

    expect(store.terminals()).toHaveLength(1);
    expect(lastErrorToast()?.message).toBe(messageOf('internal'));

    backend.closeTerminal.mockRejectedValueOnce(new AppError('not_found', 'terminal-1'));
    await store.close('terminal-1');

    expect(store.terminals()).toHaveLength(0);
    expect(errorToasts()).toHaveLength(1);
  });

  it('stuurt invoer en maat door naar Go', () => {
    const store = TestBed.inject(TerminalStore);

    store.write('terminal-1', '/help\r');
    store.resize('terminal-1', 100, 30);

    expect(backend.writeTerminal).toHaveBeenCalledWith('terminal-1', '/help\r');
    expect(backend.resizeTerminal).toHaveBeenCalledWith('terminal-1', 100, 30);
  });

  it('bouwt na herladen de terminals op uit Go, met hun backlog', async () => {
    backend.terminals.mockResolvedValue([terminal({ id: 'terminal-4' }), terminal({ id: 'terminal-5', running: false, exitCode: 0 })]);
    backend.terminalBacklog.mockImplementation((id) => Promise.resolve(new TextEncoder().encode(`backlog of ${id}`)));

    const store = TestBed.inject(TerminalStore);

    await vi.waitFor(() => expect(store.active()).toBe('terminal-5'));
    expect(store.terminals().map((t) => t.id)).toEqual(['terminal-4', 'terminal-5']);

    const view = collect();

    store.attach('terminal-4', view.sink);
    expect(view.text()).toBe('backlog of terminal-4');
  });

  it('toont een lopende setup, wacht erop en sluit alleen de tab van een geslaagde', async () => {
    const store = TestBed.inject(TerminalStore);
    const one = terminal({ id: 'terminal-7', path: 'C:\\one', command: 'npm ci' });
    const two = terminal({ id: 'terminal-8', path: 'C:\\two', command: 'npm ci' });
    let finish: () => void = () => undefined;

    await vi.waitFor(() => expect(backend.terminals).toHaveBeenCalled());
    backend.terminals.mockResolvedValueOnce([one, two, terminal({ id: 'terminal-9', command: '' })]);
    backend.terminals.mockResolvedValueOnce([{ ...one, running: false, exitCode: 0 }, { ...two, running: false, exitCode: 1 }]);
    backend.waitForSetup.mockImplementation(() => new Promise((resolve) => {
      finish = resolve;
    }));
    backend.waitForSetup.mockResolvedValueOnce(undefined);

    const done = store.finishSetups('C:\\repo', ['C:\\one', 'C:\\two']);

    await vi.waitFor(() => expect(backend.waitForSetup).toHaveBeenCalledTimes(2));
    expect(store.terminals().map((t) => t.id)).toEqual(['terminal-7', 'terminal-8']);
    expect(backend.closeTerminal).not.toHaveBeenCalled();

    finish();
    await done;

    expect(backend.closeTerminal).toHaveBeenCalledExactlyOnceWith('terminal-7');
    expect(store.terminals().map((t) => t.id)).toEqual(['terminal-8']);
  });

  it('onthoudt de hoogte van het paneel', () => {
    const store = TestBed.inject(TerminalStore);

    store.height.set(410);
    TestBed.tick();

    expect(localStorage.getItem('git-client-mx.terminals.height')).toBe('410');
  });
});
