import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { RoundState } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { agentRound } from '../../testing/fake-round';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { BuildStrip } from './build-strip';

describe('BuildStrip', () => {
  let backend: FakeBackend;

  const agent = agentWorktree('one');
  const green = agentRound('20261222T100000.000Z', { prompt: 'Add a cart', commits: [{ hash: 'c'.repeat(40), subject: 'Add the cart' }] });
  const red = agentRound('20261222T103000.000Z', {
    prompt: 'Now add discounts', state: RoundState.RoundFailed, exitCode: 1, output: 'FAIL TestDiscount', started: new Date('2026-12-22T10:30:00Z'),
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.agentRounds.mockResolvedValue([red, green]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(BuildStrip);

    fixture.componentRef.setInput('worktree', agent);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.strip__round')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(root: ParentNode, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(text));
  }

  it('toont de rondes van oud naar nieuw, met de nieuwste gekozen', async () => {
    const root = await render();
    const rounds = [...root.querySelectorAll('.strip__round')];

    expect(rounds.map((r) => r.querySelector('.strip__prompt')?.textContent?.trim())).toEqual(['Add a cart', 'Now add discounts']);
    expect(rounds[0].classList).toContain('strip__round--ok');
    expect(rounds[1].classList).toContain('strip__round--bad');
    expect(rounds[1].getAttribute('aria-pressed')).toBe('true');
    expect(root.querySelector('.strip__detail')?.textContent).toContain('FAIL TestDiscount');
  });

  it('zegt welke ronde brak en wat de laatste groene was', async () => {
    const root = await render();

    expect(root.querySelector('.strip__broken')?.textContent).toContain('Round 2 broke the tests.');
    expect(root.querySelector('.strip__broken')?.textContent).toContain('round 1');
  });

  it('toont de commits van een gekozen ronde', async () => {
    const root = await render();

    (root.querySelectorAll<HTMLButtonElement>('.strip__round')[0]).click();
    await vi.waitFor(() => expect(root.querySelector('.strip__commit')?.textContent).toContain('Add the cart'));
    expect(root.querySelector('.strip__commit')?.textContent).toContain('ccccccc');
  });

  it('gaat na bevestiging terug naar de laatste groene ronde', async () => {
    const root = await render();

    button(root.querySelector('.strip__broken') ?? root, 'Back to last green')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Back to round 1?'));
    expect(backend.backToGreen).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(button(document, 'Go back')).toBeDefined());
    button(document, 'Go back')?.click();

    await vi.waitFor(() => expect(backend.backToGreen).toHaveBeenCalledWith(REPOSITORY.root, agent.path, green.snapshot));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Back to the last green state'));
  });

  it('zegt in gewone woorden dat gepusht werk blijft', async () => {
    backend.backToGreen.mockRejectedValue(new AppError('green_published', ''));
    const root = await render();

    button(root.querySelector('.strip__broken') ?? root, 'Back to last green')?.click();
    await vi.waitFor(() => expect(button(document, 'Go back')).toBeDefined());
    button(document, 'Go back')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('already on a remote'));
  });

  it('geeft de agent de rode ronde', async () => {
    const root = await render();

    button(root.querySelector('.strip__broken') ?? root, 'Send failures to agent')?.click();

    await vi.waitFor(() => expect(backend.sendRoundFailure).toHaveBeenCalledWith(REPOSITORY.root, agent.path, red.id));
  });

  it('zet testen na elke beurt aan', async () => {
    const root = await render();
    const toggle = root.querySelector<HTMLInputElement>('.strip__toggle input');

    await vi.waitFor(() => expect(toggle?.disabled).toBe(false));
    toggle?.click();

    await vi.waitFor(() => expect(backend.setRoundTests).toHaveBeenCalledWith(REPOSITORY.root, true));
  });

  it('laadt opnieuw als een ronde verandert', async () => {
    await render();
    backend.agentRounds.mockClear();

    backend.emitAgentRound(agent.path);

    await vi.waitFor(() => expect(backend.agentRounds).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
  });

  it('legt uit hoe het begint als er nog geen rondes zijn', async () => {
    backend.agentRounds.mockResolvedValue([]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(BuildStrip);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.agentRounds).toHaveBeenCalled());
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('.strip__empty')?.textContent).toContain('Test after each turn');
  });
});
