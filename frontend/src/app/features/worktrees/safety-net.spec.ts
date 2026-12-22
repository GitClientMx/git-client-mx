import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { AgentLaunchActions } from './agent-launch-actions';
import { SafetyNet, SafetyNetOfferCard } from './safety-net';

function button(root: HTMLElement, text: string): HTMLButtonElement | undefined {

  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
}

describe('SafetyNetOfferCard', () => {
  let backend: FakeBackend;

  const offer = { needed: true, ecosystems: ['Go'], task: 'Lay a test safety net for this repository.' };

  beforeEach(() => {
    backend = createFakeBackend();
    backend.safetyNet.mockResolvedValue(offer);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(WorktreeStore).load(true);

    const fixture = TestBed.createComponent(SafetyNetOfferCard);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(backend.safetyNet).toHaveBeenCalledWith(REPOSITORY.root));
    await fixture.whenStable();

    return root;
  }

  it('biedt een testvangnet aan en opent New agent met de opdracht', async () => {
    const launch = vi.spyOn(TestBed.inject(AgentLaunchActions), 'newAgent').mockResolvedValue(undefined);
    const root = await render();

    expect(root.textContent).toContain('This Go repository has no tests');
    button(root, 'Lay a safety net')?.click();

    expect(launch).toHaveBeenCalledWith(null, { name: 'safety-net', task: offer.task, safetyNet: true });
  });

  it('blijft weg met tests, na Not now, en als er al een testvangnet-agent is', async () => {
    let root = await render();

    button(root, 'Not now')?.click();
    await vi.waitFor(() => expect(root.querySelector('.net')).toBeNull());

    TestBed.resetTestingModule();
    backend = createFakeBackend();
    backend.safetyNet.mockResolvedValue(offer);
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('safety-net', { safetyNet: 'tests' })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    root = await render();

    expect(root.querySelector('.net')).toBeNull();
  });

  it('blijft weg na Not now, ook na een commit', async () => {
    const root = await render();

    button(root, 'Not now')?.click();
    await vi.waitFor(() => expect(root.querySelector('.net')).toBeNull());
    backend.safetyNet.mockClear();

    TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
    TestBed.tick();
    await Promise.resolve();
    TestBed.tick();

    expect(root.querySelector('.net')).toBeNull();
    expect(backend.safetyNet).not.toHaveBeenCalled();
  });
});

describe('SafetyNet', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.safetyNetCommand.mockResolvedValue({ command: 'go test -coverprofile=coverage.out ./...', from: ['go.mod'], reports: ['coverage.out'] });
    backend.coverageReports.mockResolvedValue(['other/lcov.info']);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(safetyNet: string): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(SafetyNet);

    fixture.componentRef.setInput('worktree', agentWorktree('net', { safetyNet }));
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('leest het testcommando niet opnieuw als de worktree alleen een nieuw object is', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(SafetyNet);
    const net = agentWorktree('net', { safetyNet: 'tests' });

    fixture.componentRef.setInput('worktree', net);
    await vi.waitFor(() => expect(backend.safetyNetCommand).toHaveBeenCalled());
    await fixture.whenStable();
    backend.safetyNetCommand.mockClear();

    fixture.componentRef.setInput('worktree', { ...net });
    await fixture.whenStable();
    expect(backend.safetyNetCommand).not.toHaveBeenCalled();

    fixture.componentRef.setInput('worktree', { ...net, head: 'f'.repeat(40) });
    await vi.waitFor(() => expect(backend.safetyNetCommand).toHaveBeenCalled());
  });

  it('staat app-code toe op verzoek', async () => {
    const root = await render('tests');

    expect(root.textContent).toContain('may change only tests');
    button(root, 'Allow app code')?.click();

    await vi.waitFor(() => expect(backend.allowAppCode).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('net').path));
  });

  it('neemt het gevonden testcommando en zijn dekkingsrapport over in de merge queue', async () => {
    const root = await render('allowed');

    expect(root.textContent).toContain('You allowed this agent to change app code');
    await vi.waitFor(() => expect(root.textContent).toContain('go test -coverprofile=coverage.out ./...'));
    expect(root.textContent).toContain('coverage.out');
    await vi.waitFor(() => expect(button(root, 'Use for the merge queue')).toBeDefined());
    button(root, 'Use for the merge queue')?.click();

    await vi.waitFor(() => expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'go test -coverprofile=coverage.out ./...'));
    await vi.waitFor(() => expect(backend.setCoverageReports).toHaveBeenCalledWith(REPOSITORY.root, ['other/lcov.info', 'coverage.out']));
  });

  it('is er niet bij een gewone agent', async () => {
    const root = await render('');

    expect(root.querySelector('.net')).toBeNull();
    expect(backend.safetyNetCommand).not.toHaveBeenCalled();
  });
});

describe('AgentLaunchActions.start met een testvangnet', () => {
  it('geeft safetyNet door aan de backend', async () => {
    const backend = createFakeBackend();

    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    await TestBed.inject(AgentLaunchActions).start({
      name: 'safety-net', task: 'Lay a net', attempts: 1, start: 'none', askFirst: false, cli: 'claude', model: '', safetyNet: true,
    });

    expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ name: 'safety-net', safetyNet: true }));
  });
});
