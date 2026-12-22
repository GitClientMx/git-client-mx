import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { RoundState, SnapshotReason } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { agentRound } from '../../testing/fake-round';
import { snapshot } from '../../testing/fake-snapshot';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { PromptTimeline } from './prompt-timeline';

describe('PromptTimeline', () => {
  let backend: FakeBackend;

  const agent = agentWorktree('one');
  const first = snapshot('aaaaaaa', { reason: SnapshotReason.SnapshotPrompt, worktree: agent.path, current: false, prompt: 'Add a footer', fileCount: 2, time: new Date('2026-11-20T09:00:00Z') });
  const second = snapshot('bbbbbbb', { reason: SnapshotReason.SnapshotPrompt, worktree: agent.path, current: false, prompt: 'Now make it blue', fileCount: 0, time: new Date('2026-11-20T09:30:00Z') });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.snapshots.mockResolvedValue([
      second,
      // Een snapshot van een andere agent, en een gewone van dezelfde: geen punt van deze tijdlijn.
      snapshot('ccccccc', { reason: SnapshotReason.SnapshotPrompt, worktree: '/other/worktree', current: false, prompt: 'Not mine' }),
      snapshot('ddddddd', { reason: SnapshotReason.SnapshotInterval, worktree: agent.path, current: false }),
      first,
    ]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(PromptTimeline);

    fixture.componentRef.setInput('worktree', agent);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.timeline__point')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function confirmButton(): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'Rewind');
  }

  function rewindButton(root: HTMLElement, index: number): HTMLButtonElement {

    return root.querySelectorAll<HTMLButtonElement>('.timeline__point button')[index];
  }

  it('toont alleen de opdrachten aan deze agent, de nieuwste eerst', async () => {
    const root = await render();

    const prompts = Array.from(root.querySelectorAll('.timeline__prompt')).map((element) => element.textContent?.trim());

    expect(prompts).toEqual(['Now make it blue', 'Add a footer']);
    expect(root.querySelectorAll('.timeline__files')[0].textContent).toContain('clean');
    expect(root.querySelectorAll('.timeline__files')[1].textContent).toContain('2 files');
  });

  it('zegt per opdracht hoe de tests daarna afliepen', async () => {
    backend.agentRounds.mockResolvedValue([
      agentRound('2', { point: second.hash, state: RoundState.RoundFailed, exitCode: 1 }),
      agentRound('1', { point: first.hash }),
    ]);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.timeline__result--bad')).toHaveLength(1));
    const results = Array.from(root.querySelectorAll('.timeline__result')).map((element) => element.textContent?.trim());

    expect(results).toEqual(['tests failed (exit code 1)', 'touched tests passed']);
  });

  it('is er niet zonder opdrachten', async () => {
    backend.snapshots.mockResolvedValue([snapshot('ddddddd', { worktree: agent.path, current: false })]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(PromptTimeline);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.snapshots).toHaveBeenCalled());
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('.timeline')).toBeNull();
  });

  it('spoelt terug na bevestiging', async () => {
    const root = await render();

    rewindButton(root, 1).click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Rewind to before this prompt?'));
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Add a footer');
    expect(backend.rewindSnapshot).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(confirmButton()).toBeDefined());
    confirmButton()?.click();

    await vi.waitFor(() => expect(backend.rewindSnapshot).toHaveBeenCalledWith(REPOSITORY.root, agent.path, first.hash));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Nothing to rewind'));
  });

  it('zegt in gewone woorden waarom terugspoelen niet kan', async () => {
    backend.rewindSnapshot.mockRejectedValue(new AppError('rewind_head_moved', ''));
    const root = await render();

    rewindButton(root, 0).click();
    await vi.waitFor(() => expect(confirmButton()).toBeDefined());
    confirmButton()?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('branch has moved'));
  });
});
