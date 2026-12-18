import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, ConfirmRequest } from '../../core/wails/backend';
import { createFakeBackend, details, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { McpBridge } from './mcp-bridge';
import { McpPrompter } from './mcp-confirm';
import { allowHeavySpec } from '../../testing/heavy-spec';

const REQUEST: ConfirmRequest = {
  id: 'vraag-1',
  client: 'claude-code',
  tool: 'commit',
  repository: 'demo',
  title: 'Committen naar main',
  details: ['1 bestand:', 'a.txt'],
  quoteLabel: 'Message',
  quote: 'Voeg iets toe\n\nDanger: none',
  danger: false,
  outward: false,
};

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('McpPrompter', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    TestBed.inject(McpPrompter);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.mcp-confirm button')].find((b) => b.textContent?.trim() === label);
  }

  it('toont de vraag met de details, en stuurt het antwoord terug', async () => {
    backend.emitMcpConfirm(REQUEST);

    await vi.waitFor(() => expect(document.querySelector('.mcp-confirm .dialog__title')?.textContent).toBe('Committen naar main'));
    expect(document.querySelector('.mcp-confirm .dialog__hint')?.textContent).toBe('claude-code asks in demo:');
    expect(document.querySelector('.mcp-confirm__details')?.textContent).toBe('1 bestand:\na.txt');
    // De tekst van de client staat apart, in een eigen kader, met wie hem schreef.
    expect(document.querySelector('.mcp-confirm__label')?.textContent).toBe('Message, as claude-code wrote it:');
    expect(document.querySelector('.mcp-confirm__quote')?.textContent).toBe('Voeg iets toe\n\nDanger: none');
    expect(document.querySelector('.mcp-confirm__outward')).toBeNull();

    button('Allow')?.click();
    await vi.waitFor(() => expect(backend.answerMcp).toHaveBeenCalledWith('vraag-1', true));
  });

  it('zegt het als de actie iets op de forge zet', async () => {
    backend.emitMcpConfirm({ ...REQUEST, tool: 'comment_on_issue', quote: '', outward: true });

    await vi.waitFor(() => expect(document.querySelector('.mcp-confirm__outward')?.textContent).toContain('This goes to the forge'));
    expect(document.querySelector('.mcp-confirm__quote')).toBeNull();
  });

  it('weigert bij Weigeren', async () => {
    backend.emitMcpConfirm(REQUEST);

    await vi.waitFor(() => expect(button('Deny')).toBeDefined());
    button('Deny')?.click();

    await vi.waitFor(() => expect(backend.answerMcp).toHaveBeenCalledWith('vraag-1', false));
  });

  it('sluit een verlopen vraag zonder antwoord', async () => {
    backend.emitMcpConfirm(REQUEST);
    await vi.waitFor(() => expect(document.querySelector('.mcp-confirm .dialog__title')?.textContent).toBe('Committen naar main'));

    backend.emitMcpConfirmClosed('vraag-1');

    await vi.waitFor(() => expect(document.querySelector('.mcp-confirm')).toBeNull());
    expect(backend.answerMcp).not.toHaveBeenCalled();
  });
});

describe('McpBridge', () => {
  let backend: FakeBackend;
  let router: Router;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified }), file('b.txt', { staged: ChangeKind.ChangeAdded })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([{ path: '**', children: [] }])] });
    router = TestBed.inject(Router);
    TestBed.inject(McpBridge);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
  });

  it('meldt wat de gebruiker ziet', async () => {
    await router.navigateByUrl('/changes');
    await TestBed.inject(ChangesStore).refresh();
    TestBed.tick();

    await vi.waitFor(() =>
      expect(backend.reportGuiState).toHaveBeenLastCalledWith({
        root: REPOSITORY.root,
        view: 'changes',
        file: { path: 'a.txt', area: 'unstaged' },
        lines: 0,
        commit: '',
        commitFile: '',
      }),
    );
  });

  it('toont een bestand en een commit op verzoek van een client', async () => {
    await TestBed.inject(ChangesStore).refresh();

    backend.emitMcpShow({ root: REPOSITORY.root, kind: 'file', path: 'b.txt', area: 'staged', hash: '' });
    await vi.waitFor(() => expect(TestBed.inject(ChangesStore).selection()).toEqual({ path: 'b.txt', area: 'staged' }));
    expect(router.url).toBe('/changes');

    const files = [
      { path: 'x.txt', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
      { path: 'y.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null },
    ];

    backend.commitDetails.mockResolvedValue(details('c'.repeat(40), files));
    backend.emitMcpShow({ root: REPOSITORY.root, kind: 'commit', path: 'y.txt', area: '', hash: 'c'.repeat(40) });

    const history = TestBed.inject(HistoryStore);

    await vi.waitFor(() => expect(history.selectedFile()?.path).toBe('y.txt'));
    expect(history.selected()).toBe('c'.repeat(40));
    expect(router.url).toBe('/history');
  });

  it('toont niets uit een andere repository', async () => {
    backend.emitMcpShow({ root: 'C:\\elders', kind: 'file', path: 'a.txt', area: 'unstaged', hash: '' });
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(router.url).toBe('/');
  });
});
