import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AssistantStore } from '../../core/state/assistant-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { CommandClass } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AssistantPanel } from './assistant-panel';

describe('AssistantPanel', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(open = true): Promise<HTMLElement> {

    if (open) {
      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    }

    const fixture = TestBed.createComponent(AssistantPanel);

    await fixture.whenStable();
    await vi.waitFor(() => expect(TestBed.inject(AssistantStore).status()).not.toBeNull());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('verwijst zonder sleutel naar Instellingen', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();

    expect(root.querySelector('a[href="/settings"]')?.textContent).toContain('Go to Settings');
    expect(root.querySelector<HTMLTextAreaElement>('textarea')?.disabled).toBe(true);
  });

  it('werkt zonder Claude-sleutel als een andere aanbieder het zware werk doet, en noemt die', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false, heavy: { provider: 'mistral', model: 'mistral-large-latest' } }));

    const root = await render();

    expect(root.querySelector('a[href="/settings"]')).toBeNull();
    expect(root.querySelector('.panel-header__title')?.textContent).toContain('AI assistance');
    expect(root.querySelector('.panel-header__model')?.textContent).toContain('Mistral');
    expect(root.querySelector('.panel-header__model')?.textContent).toContain('mistral-large-latest');
    expect(root.querySelector<HTMLTextAreaElement>('textarea')?.placeholder).toBe('Ask Mistral something about this repository');
  });

  it('toont een fout van de aanbieder met wat er moet gebeuren', async () => {
    const root = await render();

    await TestBed.inject(AssistantStore).ask('Wat is er mis?');
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'error', problem: 'cloud', detail: 'Mistral: billing: 402 You need a subscription' });

    await vi.waitFor(() => expect(root.querySelector('.problem')?.textContent).toContain('no API plan or budget'));
  });

  it('stelt een vraag met Enter en toont het antwoord', async () => {
    const root = await render();
    const input = root.querySelector('textarea') as HTMLTextAreaElement;

    input.value = 'Wat is er mis?';
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    await vi.waitFor(() => expect(backend.askAssistant).toHaveBeenCalledWith('gesprek-1', 'Wat is er mis?'));

    backend.emitAssistantEvent({
      conversation: 'gesprek-1',
      type: 'command',
      command: { tool: '', args: ['log', '--oneline'], purpose: 'Historie bekijken', class: CommandClass.ClassRead, refused: '', exitCode: 0, output: 'abc eerste' },
    });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'text', text: 'Gebruik `git stash`.' });

    await vi.waitFor(() => expect(root.querySelector('.answer code')?.textContent).toBe('git stash'));
    expect(root.querySelector('.question')?.textContent).toBe('Wat is er mis?');
    expect(root.querySelector('.command__line')?.textContent).toBe('git log --oneline');
    expect(root.querySelector('.command__output')?.textContent).toBe('abc eerste');
    expect(button(root, 'Stop')).toBeDefined();
  });

  it('laat een plan uitvoeren met een opmerking', async () => {
    const root = await render();

    await TestBed.inject(AssistantStore).ask('Los het op');
    backend.emitAssistantEvent({
      conversation: 'gesprek-1',
      type: 'plan',
      plan: {
        id: 'plan-1',
        summary: 'Opbergen en pushen.',
        notice: 'Claude read text written by others (issues, comments or CI output) in this conversation.',
        steps: [
          { args: ['stash'], explanation: 'Opbergen', class: CommandClass.ClassChange, reason: '', tool: '', input: '', title: '', details: [], pending: '', outward: false },
          { args: ['push'], explanation: 'Pushen', class: CommandClass.ClassDanger, reason: 'Gaat naar de remote.', tool: '', input: '', title: '', details: [], pending: '', outward: false },
          {
            args: [], explanation: 'Een agent erop zetten', class: CommandClass.ClassChange, reason: '', tool: 'start_agent', input: '{}',
            title: 'Start an agent', details: ['Task:', 'Voeg een test toe.'], pending: '', outward: false,
          },
        ],
      },
    });

    await vi.waitFor(() => expect(root.querySelector('.card')).not.toBeNull());
    expect([...root.querySelectorAll('.steps__command')].map((step) => step.textContent)).toEqual(['git stash', 'git push', 'Start an agent']);
    expect([...root.querySelectorAll('.steps__detail')].map((detail) => detail.textContent)).toEqual(['Task:', 'Voeg een test toe.']);
    expect(root.querySelector('.card__notice')?.textContent).toContain('written by others');
    expect(root.querySelector('.steps__danger')?.textContent).toContain('Gaat naar de remote.');
    // Wachten op een beslissing is geen "bezig".
    expect(root.querySelector('.working')).toBeNull();

    const note = root.querySelector('.card__note') as HTMLInputElement;

    note.value = 'maar niet pushen';
    button(root, 'Run')?.click();

    await vi.waitFor(() => expect(backend.decideAssistant).toHaveBeenCalledWith('gesprek-1', 'plan-1', true, 'maar niet pushen'));
    await vi.waitFor(() => expect(root.querySelector('.card__state')?.textContent).toBe('Approved'));
  });

  it('draait na bevestiging terug naar het herstelpunt', async () => {
    const root = await render();

    await TestBed.inject(AssistantStore).ask('Los het op');
    backend.emitAssistantEvent({
      conversation: 'gesprek-1',
      type: 'restorePoint',
      restorePoint: { id: 'herstel-1', at: new Date(), note: '', head: '', branch: 'main', branches: {}, worktree: '', incomplete: true, untracked: '', skipped: [] },
    });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'done' });

    await vi.waitFor(() => expect(root.querySelector('.restore__hint')?.textContent).toContain('Without the working tree'));
    button(root, 'Restore')?.click();

    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Go back to the restore point?'));
    [...document.querySelectorAll<HTMLButtonElement>('.confirm button')].find((b) => b.textContent?.trim() === 'Restore')?.click();

    await vi.waitFor(() => expect(backend.restore).toHaveBeenCalledWith(REPOSITORY.root, 'herstel-1'));
    await vi.waitFor(() => expect(root.querySelector('.restore__done')?.textContent).toBe('Restored'));
  });

  it('meldt een probleem met de API in gewone woorden', async () => {
    const root = await render();

    await TestBed.inject(AssistantStore).ask('Hoi');
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'error', problem: 'rateLimit', detail: 'rate_limit_error' });

    await vi.waitFor(() => expect(root.querySelector('.problem')?.textContent).toContain('limit'));
    expect(button(root, 'Ask')).toBeDefined();
  });
});
