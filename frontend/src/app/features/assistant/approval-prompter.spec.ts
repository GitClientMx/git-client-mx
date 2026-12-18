import { TestBed } from '@angular/core/testing';

import { PromptPreview } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { ApprovalPrompter } from './approval-prompter';

const PREVIEW: PromptPreview = {
  prompt: {
    id: 'a1',
    function: 'conversation',
    label: 'assistant chat, round 1',
    model: 'claude-opus-5-5',
    provider: 'claude',
    destination: 'api.anthropic.com',
    remote: false,
    system: 'Instructions.',
    parts: [
      { id: 'context', label: 'What the app knows', text: 'status\nclean', optional: true, redactions: 0, others: false },
      { id: 'question', label: 'Question', text: 'Why?', optional: false, redactions: 0, others: false },
    ],
  },
  confirm: true,
};

describe('ApprovalPrompter', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    TestBed.inject(ApprovalPrompter);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.sent button')].find((b) => b.textContent?.trim() === label);
  }

  function ask(id: string, model = 'claude-opus-5-5'): void {

    backend.emitAssistantEvent({ conversation: 'c1', type: 'approval', text: id, approval: { ...PREVIEW, prompt: { ...PREVIEW.prompt, id, model } } });
  }

  it('toont de preview en stuurt wat overblijft terug, zonder het vinkje voor de instelling', async () => {
    ask('a1');

    await vi.waitFor(() => expect(button('Send to Claude')).toBeDefined());
    expect(document.querySelector('.sent')?.textContent).toContain('Nothing is sent until you choose Send');
    expect(document.querySelector('.sent input[type="checkbox"][aria-label="Send line 1"]')).toBeNull();

    button('Send to Claude')?.click();

    await vi.waitFor(() => expect(backend.resolveApproval).toHaveBeenCalledWith('a1', true, []));
  });

  it('stuurt de doorgestreepte regels en stukken mee', async () => {
    ask('a1');

    await vi.waitFor(() => expect(button('Send to Claude')).toBeDefined());

    const details = document.querySelector<HTMLDetailsElement>('.sent__lines');

    expect(details?.querySelector('summary')?.textContent).toContain('Strike single lines');
    details!.open = true;
    details!.dispatchEvent(new Event('toggle'));

    await vi.waitFor(() => expect(document.querySelectorAll('.sent__line').length).toBe(2));

    document.querySelector<HTMLInputElement>('input[aria-label="Send line 2"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('.sent__line--struck')).not.toBeNull());
    expect(document.querySelector('.sent__lines summary')?.textContent).toContain('1 struck');

    button('Send to Claude')?.click();

    await vi.waitFor(() => expect(backend.resolveApproval).toHaveBeenCalledWith('a1', true, ['context#1']));
  });

  it('stuurt niets bij Cancel', async () => {
    ask('a1');

    await vi.waitFor(() => expect(button('Cancel')).toBeDefined());
    button('Cancel')?.click();

    await vi.waitFor(() => expect(backend.resolveApproval).toHaveBeenCalledWith('a1', false, []));
  });

  it('toont previews na elkaar en sluit een verlopen preview zonder antwoord', async () => {
    ask('a1');
    ask('a2', 'claude-sonnet-5-5');

    await vi.waitFor(() => expect(button('Send to Claude')).toBeDefined());
    backend.emitAssistantEvent({ conversation: 'c1', type: 'approvalEnd', text: 'a1' });

    // De tweede komt na de eerste, en alleen de tweede krijgt een antwoord.
    await vi.waitFor(() => expect(document.querySelector('.sent')?.textContent).toContain('claude-sonnet-5-5'));
    expect(document.querySelectorAll('.sent').length).toBe(1);
    button('Send to Claude')?.click();

    await vi.waitFor(() => expect(backend.resolveApproval).toHaveBeenCalledWith('a2', true, []));
    expect(backend.resolveApproval).toHaveBeenCalledTimes(1);
  });
});
