import { TestBed } from '@angular/core/testing';

import { RoundTestSetup } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { roundDefaultText, RoundTestCommandActions } from './round-test-command';

describe('roundDefaultText', () => {
  const setup: RoundTestSetup = { command: '', wsl: false, distro: '', queueCommand: '', queueWSL: false, wslSupported: false };

  it('noemt het commando van de wachtrij, op deze computer', () => {
    expect(roundDefaultText({ ...setup, queueCommand: 'npm ci && npm test' }))
      .toBe('Empty: the tests that touch the change, and otherwise the test command of the merge queue, "npm ci && npm test", on this computer.');
  });

  it('zegt dat een ronde de wachtrij niet naar WSL volgt', () => {
    expect(roundDefaultText({ ...setup, queueCommand: 'go test ./...', queueWSL: true })).toContain('on this computer, also though the merge queue tests in WSL');
  });

  it('zegt het zonder commando van de wachtrij', () => {
    expect(roundDefaultText(setup)).toContain('the merge queue has no test command');
  });
});

describe('RoundTestCommandActions', () => {
  const ROOT = 'C:/repo';
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  function dialog(): Promise<HTMLElement> {

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.prompt');

      expect(found ?? null).not.toBeNull();

      return found as HTMLElement;
    });
  }

  function button(root: ParentNode, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
  }

  function type(root: ParentNode, value: string): void {

    const field = root.querySelector<HTMLInputElement | HTMLTextAreaElement>('.field__input') as HTMLInputElement;

    field.value = value;
    field.dispatchEvent(new Event('input'));
  }

  it('bewaart een commando op deze computer, zonder WSL aan te bieden als de app dat niet kan', async () => {
    const saved = TestBed.inject(RoundTestCommandActions).edit(ROOT);
    const shown = await dialog();

    expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
    expect(backend.wslDistributions).not.toHaveBeenCalled();
    type(shown, '  npm test  ');
    button(shown, 'Save')?.click();

    expect(await saved).toBe(true);
    expect(backend.setRoundTestCommand).toHaveBeenCalledWith(ROOT, 'npm test', false, '');
    expect(backend.setTestCommand).not.toHaveBeenCalled();
  });

  it('maakt het commando leeg', async () => {
    backend.roundTestCommand.mockResolvedValue({ command: 'npm test', wsl: true, distro: 'Debian', queueCommand: '', queueWSL: false, wslSupported: true });
    backend.wslDistributions.mockResolvedValue(['Debian']);

    const saved = TestBed.inject(RoundTestCommandActions).edit(ROOT);
    const shown = await dialog();

    type(shown, '');
    button(shown, 'Save')?.click();

    expect(await saved).toBe(true);
    expect(backend.setRoundTestCommand).toHaveBeenCalledWith(ROOT, '', true, 'Debian');
  });

  it('laat het in WSL draaien als WSL er is, met de waarschuwing over node_modules', async () => {
    backend.roundTestCommand.mockResolvedValue({ command: '', wsl: false, distro: '', queueCommand: 'CI=1 npm test', queueWSL: true, wslSupported: true });
    backend.wslDistributions.mockResolvedValue(['Ubuntu-24.04']);

    const saved = TestBed.inject(RoundTestCommandActions).edit(ROOT);
    const shown = await dialog();
    const checkbox = await vi.waitFor(() => shown.querySelector<HTMLInputElement>('input[type="checkbox"]') as HTMLInputElement);
    const select = shown.querySelector<HTMLSelectElement>('#prompt-select') as HTMLSelectElement;

    // Standaard op deze computer, ook al test de wachtrij in WSL.
    expect(checkbox.checked).toBe(false);
    expect(shown.querySelector('p.dialog__hint')?.textContent).toContain('A round shares node_modules with the agent');
    type(shown, 'CI=1 npm test');
    checkbox.click();
    await vi.waitFor(() => expect(select.disabled).toBe(false));
    select.value = 'Ubuntu-24.04';
    select.dispatchEvent(new Event('change'));
    button(shown, 'Save')?.click();

    expect(await saved).toBe(true);
    expect(backend.setRoundTestCommand).toHaveBeenCalledWith(ROOT, 'CI=1 npm test', true, 'Ubuntu-24.04');
  });

  it('biedt WSL niet aan als het er niet is', async () => {
    backend.roundTestCommand.mockResolvedValue({ command: '', wsl: false, distro: '', queueCommand: '', queueWSL: false, wslSupported: true });
    backend.wslDistributions.mockResolvedValue([]);

    void TestBed.inject(RoundTestCommandActions).edit(ROOT);
    const shown = await dialog();

    expect(shown.querySelector('input[type="checkbox"]')).toBeNull();
    button(shown, 'Cancel')?.click();
  });

  it('bewaart niets bij annuleren', async () => {
    const saved = TestBed.inject(RoundTestCommandActions).edit(ROOT);

    button(await dialog(), 'Cancel')?.click();

    expect(await saved).toBe(false);
    expect(backend.setRoundTestCommand).not.toHaveBeenCalled();
  });
});
