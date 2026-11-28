import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { assistantStatus, createFakeBackend, endpointStatus, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { SettingsPage } from './settings-page';

describe('SettingsPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(SettingsPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim()).not.toBe('Loading…'));
    await fixture.whenStable();

    return root;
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

  it('zet het endpoint aan op een andere poort', async () => {
    const root = await render();
    const save = button(root.querySelector('.endpoint') as HTMLElement, 'Save');

    expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim()).toBe('Off');
    expect(save?.disabled).toBe(true);

    root.querySelector<HTMLInputElement>('.endpoint__toggle input')?.click();
    setValue(root.querySelector<HTMLInputElement>('.endpoint__input'), '40000');
    await vi.waitFor(() => expect(save?.disabled).toBe(false));
    save?.click();

    await vi.waitFor(() => expect(backend.saveMcp).toHaveBeenCalledWith(true, 40000));
    await vi.waitFor(() => expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent?.trim()).toBe('Listening on http://127.0.0.1:40000/mcp'));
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

    expect(root.querySelector('[aria-labelledby="mcp-title"] .state')?.textContent).toContain('The port is in use');
  });

  it('zet een groep acties aan', async () => {
    const root = await render();
    const commit = [...root.querySelectorAll<HTMLLabelElement>('.actions__option')].find((label) => label.textContent?.includes('Commit'));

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
      forge: false,
      bisect: false,
    }));
  });

  it('kopieert de configuratie en vernieuwt het token pas na bevestiging', async () => {
    const root = await render();

    button(root, 'Copy command for Claude Code')?.click();
    await vi.waitFor(() => expect(backend.copyMcpConfig).toHaveBeenCalledWith('claudeCode'));
    await vi.waitFor(() => expect(root.textContent).toContain('is on the clipboard'));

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
      { at: new Date('2026-11-13T21:00:00Z'), client: 'claude-code', tool: 'push', repository: 'demo', title: 'Push van main', outcome: 'refused', detail: '', count: 1 },
    ]);
    backend.emitMcpActivity({ at: new Date('2026-11-13T21:00:00Z'), tool: 'push', client: 'claude-code', failed: true });

    await vi.waitFor(() => expect(root.querySelector('.audit__outcome')?.textContent).toBe('Denied'));
    expect(root.querySelector('.audit__action')?.textContent).toBe('Push van main');
  });

  it('toont een fout, en zegt het in de servermodus als kopiëren niet kan', async () => {
    backend.mcpStatus.mockResolvedValue(endpointStatus({ canCopy: false }));
    backend.saveMcpActions.mockRejectedValueOnce(new AppError('internal', 'schijf vol'));

    const root = await render();

    expect(root.textContent).toContain('In server mode, the configuration cannot be copied to the clipboard.');
    root.querySelector<HTMLInputElement>('.actions__option input')?.click();

    await vi.waitFor(() => expect(root.querySelector('.settings__error')?.textContent).toContain('schijf vol'));
  });
  it('controleert en bewaart de sleutel van Claude', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();
    const section = root.querySelector('[aria-labelledby="assistant-title"]') as HTMLElement;

    await vi.waitFor(() => expect(section.querySelector('.state')?.textContent?.trim()).toBe('No key yet.'));
    setValue(section.querySelector('input[type="password"]'), 'sk-ant-abc');
    await TestBed.inject(ApplicationRef).whenStable();
    button(section, 'Save')?.click();

    await vi.waitFor(() => expect(section.querySelector('.state')?.textContent?.trim()).toBe('Key checked and saved.'));
    expect(backend.saveAssistantKey).toHaveBeenCalledWith('sk-ant-abc');
    expect(section.querySelector<HTMLInputElement>('input[type="password"]')?.value).toBe('');
    expect(button(section, 'Delete key')).toBeDefined();
  });

  it('zegt waarom Anthropic de sleutel niet accepteerde', async () => {
    backend.saveAssistantKey.mockRejectedValue(new AppError('assistant_key_rejected', 'offline: dial tcp'));

    const root = await render();
    const section = root.querySelector('[aria-labelledby="assistant-title"]') as HTMLElement;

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
});
