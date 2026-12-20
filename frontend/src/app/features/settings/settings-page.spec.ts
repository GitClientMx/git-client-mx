import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { assistantStatus, createFakeBackend, endpointStatus, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { SettingsPage } from './settings-page';

describe('SettingsPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(section?: string): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(SettingsPage);

    if (section !== undefined) {
      fixture.componentRef.setInput('section', section);
    }

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim()).not.toBe('Loading…'));
    await fixture.whenStable();

    return root;
  }

  function tab(root: ParentNode, name: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('[role="tab"]')].find((item) => item.textContent?.trim() === name) as HTMLButtonElement;
  }

  async function press(item: HTMLElement, key: string): Promise<void> {

    item.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    await TestBed.inject(ApplicationRef).whenStable();
  }

  function selected(root: ParentNode): string | undefined {

    return root.querySelector('[role="tab"][aria-selected="true"]')?.textContent?.trim();
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function setValue(input: HTMLInputElement | null, value: string): void {

    if (input !== null) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
  }

  it('toont de tabbladen in twee groepen, met General open', async () => {
    const root = await render();

    expect([...root.querySelectorAll('.nav__label')].map((item) => item.textContent?.trim())).toEqual(['App', 'Connections']);
    expect([...root.querySelectorAll('[role="tab"]')].map((item) => item.textContent?.trim())).toEqual([
      'General', 'Editor and tools', 'Sync and snapshots', 'Keyboard shortcuts', 'Credentials', 'AI assistance', 'MCP endpoint', 'Audit log',
    ]);
    expect(selected(root)).toBe('General');
    expect(root.querySelector('.header__title')?.textContent).toBe('General');
  });

  it('wisselt van tabblad met de pijltjes omhoog en omlaag, ook over de groepen heen', async () => {
    const root = await render();

    // De focus werkt alleen op een element dat in het document hangt.
    document.body.appendChild(root);

    try {
      await press(tab(root, 'General'), 'ArrowDown');
      expect(selected(root)).toBe('Editor and tools');
      expect(document.activeElement).toBe(tab(root, 'Editor and tools'));

      await press(tab(root, 'Editor and tools'), 'ArrowUp');
      expect(selected(root)).toBe('General');

      await press(tab(root, 'General'), 'ArrowUp');
      expect(selected(root)).toBe('Audit log');

      await press(tab(root, 'Audit log'), 'ArrowDown');
      expect(selected(root)).toBe('General');

      await press(tab(root, 'General'), 'End');
      expect(selected(root)).toBe('Audit log');
    } finally {
      root.remove();
    }
  });

  it('opent met ?section=shortcuts het tabblad Keyboard shortcuts', async () => {
    const root = await render('shortcuts');

    expect(selected(root)).toBe('Keyboard shortcuts');
    expect(root.querySelector<HTMLElement>('#panel-shortcuts')?.hidden).toBe(false);
    expect(root.querySelector<HTMLElement>('#panel-general')?.hidden).toBe(true);
    expect(root.querySelector('#panel-shortcuts .shortcuts__input')).not.toBeNull();
  });

  it('opent met ?section=snapshots en ?section=editor het tabblad waar dat deel staat', async () => {
    expect(selected(await render('snapshots'))).toBe('Sync and snapshots');
    expect(selected(await render('editor'))).toBe('Editor and tools');
  });

  it('zet het endpoint meteen aan met de schakelaar, en bewaart een andere poort met Save', async () => {
    const root = await render();
    const save = button(root.querySelector('.endpoint') as HTMLElement, 'Save');
    const state = (): string | undefined => root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim();

    expect(state()).toBe('Off');
    expect(save?.disabled).toBe(true);

    root.querySelector<HTMLInputElement>('.endpoint [role="switch"]')?.click();

    await vi.waitFor(() => expect(backend.saveMcp).toHaveBeenCalledWith(true, 39218));
    await vi.waitFor(() => expect(state()).toBe('Listening'));
    expect(save?.disabled).toBe(true);

    setValue(root.querySelector<HTMLInputElement>('.endpoint__input'), '40000');
    await vi.waitFor(() => expect(save?.disabled).toBe(false));
    save?.click();

    await vi.waitFor(() => expect(backend.saveMcp).toHaveBeenCalledWith(true, 40000));
    await vi.waitFor(() => expect(root.querySelector('.endpoint__detail')?.textContent?.trim()).toBe('http://127.0.0.1:40000/mcp'));
  });

  it('weigert een poort buiten het bereik', async () => {
    const root = await render();

    setValue(root.querySelector<HTMLInputElement>('.endpoint__input'), '80');

    await vi.waitFor(() => expect(root.querySelector('.endpoint__invalid')).not.toBeNull());
    expect(button(root.querySelector('.endpoint') as HTMLElement, 'Save')?.disabled).toBe(true);
  });

  it('meldt waarom het endpoint niet luistert', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({ enabled: true, running: false, problem: 'portInUse', detail: 'bind: address already in use' }));

    const root = await render();

    expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim()).toBe('Not listening');
    expect(root.querySelector('.endpoint__detail')?.textContent).toContain('The port is in use');
  });

  it('zet list_repositories uit en weer aan, zonder de acties te tellen', async () => {
    const root = await render();
    const repositories = root.querySelector<HTMLInputElement>('[aria-labelledby="reads-title"] input');

    expect(repositories?.checked).toBe(true);
    expect(root.querySelector('#actions-title')?.textContent).toContain('0 of');

    repositories?.click();

    await vi.waitFor(() => expect(backend.saveMcpRepositories).toHaveBeenCalledWith(false));
    expect(backend.saveMcpActions).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('[aria-labelledby="reads-title"] input')?.checked).toBe(false));
  });

  it('zet een groep acties aan', async () => {
    const root = await render();
    const commit = [...root.querySelectorAll<HTMLLabelElement>('#panel-mcp .act')].find((label) => label.querySelector('.act__label')?.textContent?.trim() === 'Commit');

    commit?.querySelector('input')?.click();

    await vi.waitFor(() => expect(backend.saveMcpActions).toHaveBeenCalledWith({
      stage: false,
      commit: true,
      branches: false,
      sync: false,
      stash: false,
      history: false,
      undo: false,
      snapshots: false,
      notes: false,
      issues: false,
      rebase: false,
      merge: false,
      operation: false,
      refs: false,
      forge: false,
      bisect: false,
      agents: false,
    }));
  });

  it('laat per client kiezen waar je bevestigt, en niet in de client bij een client die dat niet kan', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({
      clients: [
        { name: 'claude-ai (via mcp-remote 0.14.3)', seen: true, canAsk: false, approval: 'app', ownToken: false, usesOwnToken: false },
        { name: 'claude-code', seen: true, canAsk: true, approval: 'app', ownToken: false, usesOwnToken: false },
      ],
    }));
    const root = await render();
    const rows = [...root.querySelectorAll<HTMLElement>('[aria-labelledby="approve-title"] .approve')];
    const desktop = rows.find((row) => row.textContent?.includes('claude-ai'));
    const code = rows.find((row) => row.textContent?.includes('claude-code'));
    const option = (row: HTMLElement | undefined, value: string) => row?.querySelector<HTMLOptionElement>(`option[value="${value}"]`);

    expect(code?.querySelector('.approve__hint')?.textContent?.trim()).toBe('A window in this app asks you. This program could also show the question itself.');
    expect(desktop?.querySelector('.approve__hint')?.textContent?.trim()).toBe('A window in this app asks you. This program cannot show the question of this app.');
    expect(option(desktop, 'ask')?.disabled).toBe(true);
    expect(option(desktop, 'trust')?.disabled).toBe(false);

    const select = desktop?.querySelector('select') as HTMLSelectElement;

    select.value = 'trust';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.setMcpApproval).toHaveBeenCalledWith('claude-ai (via mcp-remote 0.14.3)', 'trust'));
    // Vertrouwd, maar nog zonder eigen token: de app vraagt het nog, en biedt de configuratie met dat token aan.
    await vi.waitFor(() => expect(root.querySelector('.approve__hint')?.textContent).toContain('Until the program connects with its own token'));
    button(root, 'Copy configuration for Claude Desktop')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('claudeDesktop', 'claude-ai (via mcp-remote 0.14.3)'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('the own token of Claude Desktop (chat)'));
  });

  it('zegt wat trust betekent zodra de client zijn eigen token gebruikt', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({
      clients: [{ name: 'claude-code', seen: true, canAsk: true, approval: 'trust', ownToken: true, usesOwnToken: true }],
    }));
    const root = await render();
    const hint = root.querySelector('[aria-labelledby="approve-title"] .approve__hint');

    expect(hint?.textContent).toContain('everything that goes to the forge');
    expect(hint?.classList.contains('approve__hint--warn')).toBe(false);
    expect(button(root, 'Copy command for Claude Code')).toBeDefined();
    expect(button(root, 'Copy configuration for Claude Desktop')).toBeUndefined();
  });

  it('biedt een vertrouwde Gemini CLI, Codex of Vibe alleen zijn eigen configuratie', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({
      clients: [
        { name: 'gemini-cli-mcp-client', seen: true, canAsk: false, approval: 'trust', ownToken: true, usesOwnToken: true },
        { name: 'codex-mcp-client', seen: true, canAsk: false, approval: 'trust', ownToken: true, usesOwnToken: true },
        { name: 'mistral-vibe', seen: true, canAsk: false, approval: 'trust', ownToken: true, usesOwnToken: true },
      ],
    }));
    const root = await render();

    button(root, 'Copy command for Gemini CLI')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('gemini', 'gemini-cli-mcp-client'));
    button(root, 'Copy configuration for Codex')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('codex', 'codex-mcp-client'));
    button(root, 'Copy command for Mistral Vibe')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('vibe', 'mistral-vibe'));
    expect(button(root, 'Copy configuration for Claude Desktop')).toBeUndefined();
  });

  it('zegt dat er nog geen client was', async () => {
    const root = await render();

    expect(root.querySelector('[aria-labelledby="approve-title"]')?.textContent).toContain('No program has connected');
  });

  it('kopieert de configuratie en vernieuwt het token pas na bevestiging', async () => {
    const root = await render();

    button(root, 'Copy command')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('claudeCode', ''));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('is on the clipboard'));

    button(root, 'Renew token')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Renew token?'));
    expect(backend.renewMcpToken).not.toHaveBeenCalled();
    button(document.querySelector('.confirm') ?? document, 'Renew')?.click();

    await vi.waitFor(() => expect(backend.renewMcpToken).toHaveBeenCalled());
  });

  it('toont het auditlog, en ververst na een aanroep', async () => {
    const root = await render();

    expect(root.textContent).toContain('No actions requested yet.');

    backend.mcpAuditLog.mockResolvedValue([
      { at: new Date('2026-11-13T21:00:00Z'), client: 'claude-code', tool: 'push', repository: 'demo', title: 'Push van main', outcome: 'refused', detail: '', quoteLabel: '', quote: '', count: 1 },
    ]);
    backend.emitMcpActivity({ at: new Date('2026-11-13T21:00:00Z'), tool: 'push', client: 'claude-code', failed: true });

    await vi.waitFor(() => expect(root.querySelector('.audit__outcome')?.textContent).toBe('Denied'));
    expect(root.querySelector('.audit__action')?.textContent).toBe('Push van main');
  });

  it('zet met Read only alles uit, en met Allow all na bevestiging alles aan, zonder de groep van de assistent te raken', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({ actions: { ...endpointStatus().actions, commit: true, agents: true } }));

    const root = await render();

    expect(root.querySelector('#actions-title')?.textContent).toContain('1 of 16 on');

    button(root, 'Read only')?.click();

    await vi.waitFor(() => expect(backend.saveMcpActions).toHaveBeenLastCalledWith(expect.objectContaining({ commit: false, stage: false, agents: true })));

    button(root, 'Allow all')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Allow every action?'));
    button(document.querySelector('.confirm') ?? document, 'Allow all')?.click();

    await vi.waitFor(() => expect(backend.saveMcpActions).toHaveBeenLastCalledWith(expect.objectContaining({ commit: true, bisect: true, operation: true, refs: true, issues: true, agents: true })));
  });

  it('zegt per actie hoe vaak hij deze week gevraagd werd, en in amber als hij uit stond', async () => {
    const now = Date.now();

    backend.mcpStatus.mockResolvedValue(endpointStatus({ actions: { ...endpointStatus().actions, stage: true } }));
    backend.mcpAuditLog.mockResolvedValue([
      { at: new Date(now - 60_000), client: 'claude-code', tool: 'stage_files', repository: 'demo', title: 'Stage 2 files', outcome: 'done', detail: '', quoteLabel: '', quote: '', count: 1 },
      { at: new Date(now - 120_000), client: 'claude-code', tool: 'stage_files', repository: 'demo', title: 'Stage 1 file', outcome: 'done', detail: '', quoteLabel: '', quote: '', count: 2 },
      { at: new Date(now - 180_000), client: 'claude-code', tool: 'push', repository: 'demo', title: 'Push main', outcome: 'disabled', detail: '', quoteLabel: '', quote: '', count: 4 },
      { at: new Date(now - 30 * 86_400_000), client: 'claude-code', tool: 'commit', repository: 'demo', title: 'Commit', outcome: 'done', detail: '', quoteLabel: '', quote: '', count: 1 },
    ]);

    const root = await render();
    const use = (label: string): string | undefined =>
      [...root.querySelectorAll('#panel-mcp .act')].find((item) => item.querySelector('.act__label')?.textContent?.trim() === label)?.querySelector('.act__use')?.textContent?.trim();

    await vi.waitFor(() => expect(use('Stage and unstage')).toBe('3× this week'));
    expect(use('Fetch, pull and push')).toBe('asked 4× while off');
    expect(use('Commit')).toBe('—');
    expect(root.querySelector('#tab-audit .nav__count')?.textContent?.trim()).toBe('4 off');
  });

  it('zet vanuit het auditlog de groep aan die steeds werd gevraagd terwijl hij uit stond', async () => {
    backend.mcpAuditLog.mockResolvedValue([
      { at: new Date(), client: 'claude-code', tool: 'push', repository: 'demo', title: 'Push main', outcome: 'disabled', detail: '', quoteLabel: '', quote: '', count: 6 },
    ]);

    const root = await render('audit');

    expect(selected(root)?.startsWith('Audit log')).toBe(true);
    await vi.waitFor(() => expect(root.querySelector('#panel-audit .audit__why')?.textContent).toContain('Fetch, pull and push was off at that moment.'));

    button(root, 'Turn on Fetch, pull and push')?.click();

    await vi.waitFor(() => expect(backend.saveMcpActions).toHaveBeenCalledWith(expect.objectContaining({ sync: true })));
  });

  it('toont een fout, en zegt het in de servermodus als kopiëren niet kan', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({ canCopy: false }));
    backend.saveMcpActions.mockRejectedValueOnce(new AppError('internal', 'schijf vol'));

    const root = await render();

    expect(root.textContent).toContain('In server mode, the configuration cannot be copied to the clipboard.');
    root.querySelector<HTMLInputElement>('#panel-mcp .act input')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('schijf vol'));
  });

  it('controleert en bewaart de sleutel van Claude', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();
    const section = root.querySelector('[aria-labelledby="assistant-title"]') as HTMLElement;

    await vi.waitFor(() => expect(section.querySelector('.pill')?.textContent?.trim()).toBe('No key yet'));
    setValue(section.querySelector('input[type="password"]'), 'sk-ant-abc');
    await TestBed.inject(ApplicationRef).whenStable();
    button(section, 'Save')?.click();

    await vi.waitFor(() => expect(lastSuccessText()).toContain('Checked and saved the key.'));
    expect(backend.saveAssistantKey).toHaveBeenCalledWith('sk-ant-abc');
    await vi.waitFor(() => expect(section.querySelector('.pill')?.textContent?.trim()).toBe('Key connected'));
    expect(section.querySelector('input[type="password"]')).toBeNull();
    expect(section.querySelector('.fields__masked')).not.toBeNull();
    expect(button(section, 'Delete')).toBeDefined();
  });

  it('zegt waarom Anthropic de sleutel niet accepteerde', async () => {
    backend.saveAssistantKey.mockRejectedValue(new AppError('assistant_key_rejected', 'offline: dial tcp'));

    const root = await render();
    const section = root.querySelector('[aria-labelledby="assistant-title"]') as HTMLElement;

    // Er is al een sleutel: Replace zet het lege veld neer.
    await vi.waitFor(() => expect(button(section, 'Replace')).toBeDefined());
    button(section, 'Replace')?.click();
    await TestBed.inject(ApplicationRef).whenStable();
    setValue(section.querySelector('input[type="password"]'), 'sk-ant-abc');
    await TestBed.inject(ApplicationRef).whenStable();
    button(section, 'Save')?.click();

    await vi.waitFor(() => expect(section.querySelector('[role="alert"]')?.textContent).toContain('No connection to api.anthropic.com'));
  });

  it('bewaart het gekozen model', async () => {
    const root = await render();
    const select = root.querySelector('[aria-labelledby="assistant-title"] select') as HTMLSelectElement;

    await vi.waitFor(() => expect(select.value).toBe('claude-opus-5-5'));
    select.value = 'claude-sonnet-5-5';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.saveAssistantModel).toHaveBeenCalledWith('claude-sonnet-5-5'));
  });

  it('zet een hele groep in één keer aan of uit', async () => {
    const root = await render();
    const group = (): HTMLElement => root.querySelector('#panel-claude [role="group"][aria-label="Remote and forge"]') as HTMLElement;

    await vi.waitFor(() => expect(group()).not.toBeNull());
    expect(group().querySelectorAll('input[role="switch"]').length).toBe(3);
    group().querySelector<HTMLButtonElement>('.may-group__head button')?.click();

    await vi.waitFor(() => expect(backend.saveAssistantActions).toHaveBeenCalled());
    const actions = backend.saveAssistantActions.mock.calls.at(-1)?.[0];

    expect([actions?.sync, actions?.issues, actions?.forge]).toEqual([true, true, true]);
  });

  it('zet het starten van agents bij de groep Agents', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('#panel-claude [aria-label="Agents"]')).not.toBeNull());
    expect(root.querySelector('#panel-claude [aria-label="Agents"]')?.textContent).toContain('Start and clean up agents');
  });
});
