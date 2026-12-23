import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, CommitFile, RoundState, SnapshotReason } from '../../core/wails/backend';
import { agentWorktree, comparison, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { agentRound } from '../../testing/fake-round';
import { snapshot } from '../../testing/fake-snapshot';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { AgentTimeline } from './agent-timeline';

describe('AgentTimeline', () => {
  let backend: FakeBackend;

  const agent = agentWorktree('one');
  const green = agentRound('20261222T100000.000Z', { prompt: 'Add a cart', commits: [{ hash: 'c'.repeat(40), subject: 'Add the cart' }] });
  const red = agentRound('20261222T103000.000Z', {
    prompt: 'Now add discounts', state: RoundState.RoundFailed, exitCode: 1, output: 'FAIL TestDiscount', started: new Date('2026-12-22T10:30:00Z'),
  });

  const first = snapshot('aaaaaaa', {
    reason: SnapshotReason.SnapshotPrompt, worktree: agent.path, current: false, prompt: 'Add a footer', fileCount: 2, time: new Date('2026-11-20T09:00:00Z'),
  });
  const second = snapshot('bbbbbbb', {
    reason: SnapshotReason.SnapshotPrompt, worktree: agent.path, current: false, prompt: 'Now make it blue', fileCount: 0, time: new Date('2026-11-20T09:30:00Z'),
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.agentRounds.mockResolvedValue([red, green]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  function changed(path: string): CommitFile {

    return { path, origPath: '', change: ChangeKind.ChangeModified, lines: { added: 3, deleted: 1 } };
  }

  /** Alleen opdrachten, zonder rondes; ook een van een andere agent en een gewone snapshot, die hier niet horen. */
  function onlyPrompts(): void {

    backend.agentRounds.mockResolvedValue([]);
    backend.snapshots.mockResolvedValue([
      second,
      snapshot('ccccccc', { reason: SnapshotReason.SnapshotPrompt, worktree: '/other/worktree', current: false, prompt: 'Not mine' }),
      snapshot('ddddddd', { reason: SnapshotReason.SnapshotInterval, worktree: agent.path, current: false }),
      first,
    ]);
  }

  /** De stappen onder "Now". */
  function steps(root: ParentNode): HTMLElement[] {

    return [...root.querySelectorAll<HTMLElement>('.step')];
  }

  function head(step: HTMLElement): HTMLButtonElement {

    return step.querySelector('.entry__head--button') as HTMLButtonElement;
  }

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(AgentTimeline);

    fixture.componentRef.setInput('worktree', agent);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(steps(root)).not.toHaveLength(0));
    await fixture.whenStable();

    return root;
  }

  function button(root: ParentNode, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(text));
  }

  function confirmButton(): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'Yes');
  }

  it('toont de rondes, de nieuwste eerst, met de rode ronde open', async () => {
    const root = await render();

    expect(steps(root).map((step) => step.querySelector('.step__prompt')?.textContent?.trim())).toEqual(['Now add discounts', 'Add a cart']);
    expect(steps(root).map((step) => step.querySelector('.step__result')?.textContent?.trim())).toEqual(['Tests failed (exit code 1)', 'Touched tests passed']);
    expect(steps(root).map((step) => head(step).getAttribute('aria-expanded'))).toEqual(['true', 'false']);
    expect(steps(root)[0].textContent).toContain('FAIL TestDiscount');
    expect(root.querySelector('.head__summary')?.textContent).toBe('2 rounds, last green is round 1');
  });

  it('zegt welke ronde brak en wat de laatste groene was', async () => {
    const root = await render();

    expect(root.querySelector('.detail__line--bad')?.textContent).toContain('Round 2 broke the tests.');
    expect(root.querySelector('.detail__line--bad')?.textContent).toContain('round 1');
  });

  it('heeft één ronde tegelijk open, met zijn commits', async () => {
    const root = await render();

    head(steps(root)[1]).click();
    await vi.waitFor(() => expect(root.querySelector('.detail__commit')?.textContent).toContain('Add the cart'));
    expect(root.querySelector('.detail__commit')?.textContent).toContain('ccccccc');
    expect(root.querySelectorAll('app-round-detail')).toHaveLength(1);
  });

  it('toont de bestanden van een ronde, met de diff eronder', async () => {
    const point = 'p'.repeat(40);

    backend.agentRounds.mockResolvedValue([{ ...red, point }, green]);
    backend.compare.mockResolvedValue(comparison({ files: [changed('src/cart.ts')], moreFiles: 0 }));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.step .files__row')?.textContent).toContain('src/cart.ts'));
    expect(backend.compare).toHaveBeenCalledWith(REPOSITORY.root, point, red.snapshot, 'direct');

    (root.querySelector('.step .files__row') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(root.querySelector('.step app-diff-panel')).not.toBeNull());
    expect(backend.compareDiff).toHaveBeenCalledWith(REPOSITORY.root, point, red.snapshot, 'src/cart.ts', '', false);
  });

  it('zegt eerlijk dat de tests niet konden starten', async () => {
    backend.agentRounds.mockResolvedValue([agentRound('1', { state: RoundState.RoundNotStarted, related: false, problem: 'npx was not found.' })]);
    const root = await render();

    expect(steps(root)[0].querySelector('.step__result--warn')?.textContent).toBe('Tests did not start');
    head(steps(root)[0]).click();
    await vi.waitFor(() => expect(steps(root)[0].textContent).toContain('npx was not found.'));
    expect(button(root, 'Send failures')).toBeUndefined();

    // De knop daar kiest het commando voor rondes, niet dat van de merge-wachtrij.
    button(steps(root)[0], 'Test command')?.click();
    await vi.waitFor(() => expect(document.querySelector('.prompt')?.textContent).toContain('Test command for rounds'));
    expect(backend.roundTestCommand).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.setTestCommand).not.toHaveBeenCalled();
  });

  it('opent het testcommando voor rondes vanuit de kop', async () => {
    backend.roundTestCommand.mockResolvedValue({ command: 'npm test', wsl: false, distro: '', queueCommand: 'make check', queueWSL: false, wslSupported: false });
    const root = await render();

    button(root.querySelector('.head') as HTMLElement, 'Test command')?.click();

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('app-prompt-dialog .field__input')?.value).toBe('npm test'));
    expect(document.querySelector('.prompt')?.textContent).toContain('"make check"');
  });

  it('toont het ongecommitte werk met de diff van het eerste bestand open', async () => {
    backend.agentRounds.mockResolvedValue([green]);
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), { ...agent, changed: 1 }]));
    backend.worktreeUncommitted.mockResolvedValue([changed('src/new.ts')]);
    backend.worktreeFiles.mockResolvedValue([changed('src/old.ts')]);

    const stop = TestBed.inject(WorktreeStore).watch();
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.now .entry__title')?.textContent).toBe('Now: 1 uncommitted file'));
    await vi.waitFor(() => expect(root.querySelectorAll('.now app-diff-panel')).toHaveLength(1));
    expect(root.querySelector('.now .files__row--open')?.textContent).toContain('src/new.ts');
    expect(backend.worktreeUncommittedDiff).toHaveBeenCalledWith(REPOSITORY.root, agent.path, 'src/new.ts', '', false);

    // Nog een klik sluit hem.
    (root.querySelector('.now .files__row--open') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(root.querySelector('.now app-diff-panel')).toBeNull());
    stop();
  });

  it('toont bij rondes zonder test alleen de opdrachten aan deze agent, de nieuwste eerst', async () => {
    onlyPrompts();
    const root = await render();

    expect(steps(root).map((step) => step.querySelector('.step__prompt')?.textContent?.trim())).toEqual(['Now make it blue', 'Add a footer']);
    expect(steps(root)[0].textContent).toContain('no uncommitted files before it');
    expect(steps(root)[1].textContent).toContain('2 uncommitted files before it');
  });

  it('spoelt terug na bevestiging', async () => {
    onlyPrompts();
    const root = await render();

    button(steps(root)[1], 'Rewind')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Rewind to before this prompt?'));
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Add a footer');
    expect(backend.rewindSnapshot).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(confirmButton()).toBeDefined());
    confirmButton()?.click();

    await vi.waitFor(() => expect(backend.rewindSnapshot).toHaveBeenCalledWith(REPOSITORY.root, agent.path, first.hash));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Nothing to rewind'));
  });

  it('spoelt niet terug bij No', async () => {
    onlyPrompts();
    const root = await render();

    button(steps(root)[1], 'Rewind')?.click();
    const no = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'No');
      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
    no.click();

    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')).toBeNull());
    expect(backend.rewindSnapshot).not.toHaveBeenCalled();
  });

  it('zegt in gewone woorden waarom terugspoelen niet kan', async () => {
    onlyPrompts();
    backend.rewindSnapshot.mockRejectedValue(new AppError('rewind_head_moved', ''));
    const root = await render();

    button(steps(root)[0], 'Rewind')?.click();
    await vi.waitFor(() => expect(confirmButton()).toBeDefined());
    confirmButton()?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('branch has moved'));
  });

  it('gaat na bevestiging terug naar de laatste groene ronde', async () => {
    const root = await render();

    button(root, 'Back to last green')?.click();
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

    button(root, 'Back to last green')?.click();
    await vi.waitFor(() => expect(button(document, 'Go back')).toBeDefined());
    button(document, 'Go back')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('already on a remote'));
  });

  it('geeft de agent de rode ronde', async () => {
    const root = await render();

    button(root, 'Send failures to agent')?.click();

    await vi.waitFor(() => expect(backend.sendRoundFailure).toHaveBeenCalledWith(REPOSITORY.root, agent.path, red.id));
  });

  it('zet testen na elke beurt aan', async () => {
    const root = await render();
    const toggle = root.querySelector<HTMLInputElement>('.head__toggle input');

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

  it('houdt de gekozen ronde vast als de lijst van worktrees met nieuwe objecten terugkomt', async () => {
    backend.agentRounds.mockResolvedValue([{ ...red, shot: true }, { ...green, shot: true }]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(AgentTimeline);
    const root = fixture.nativeElement as HTMLElement;
    const open = (): (string | null)[] => steps(root).map((step) => head(step).getAttribute('aria-expanded'));

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(steps(root)).not.toHaveLength(0));
    head(steps(root)[1]).click();
    await vi.waitFor(() => expect(open()).toEqual(['false', 'true']));
    await fixture.whenStable();
    backend.agentRounds.mockClear();
    backend.roundTestsOn.mockClear();
    backend.roundShot.mockClear();

    fixture.componentRef.setInput('worktree', { ...agent, head: 'f'.repeat(40) });
    await fixture.whenStable();

    expect(open()).toEqual(['false', 'true']);
    expect(backend.agentRounds).not.toHaveBeenCalled();
    expect(backend.roundTestsOn).not.toHaveBeenCalled();
    expect(backend.roundShot).not.toHaveBeenCalled();
  });

  it('noemt de nieuw falende tests en opent de diff van de ronde', async () => {
    const against = { ...red, point: 'p'.repeat(40), failed: ['TestOld', 'TestDiscount'], newFailed: ['TestDiscount'], against: green.id };

    backend.agentRounds.mockResolvedValue([against, green]);
    const root = await render();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    expect(root.querySelector('.detail__line--bad')?.textContent).toContain('Round 2 broke 1 test that did not fail in round 1.');
    expect([...root.querySelectorAll('.detail__tests')].map((group) => group.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Newly failing (not failing in round 1)TestDiscount', 'Already failing in round 1TestOld',
    ]);

    button(root, 'Open in Compare')?.click();
    expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: against.point, b: against.snapshot, diff: 'direct' } });
  });

  it('zet de schermfoto van de ronde ervoor ernaast', async () => {
    backend.agentRounds.mockResolvedValue([{ ...red, shot: true }, { ...green, shot: true }]);
    backend.roundShot.mockImplementation((_root, _path, id) => Promise.resolve(`data:image/png;base64,${id === green.id ? 'voor' : 'na'}`));
    const root = await render();
    const images = (): (string | null)[] => [...root.querySelectorAll('.detail__shot img')].map((img) => img.getAttribute('src'));

    await vi.waitFor(() => expect(images()).toEqual(['data:image/png;base64,na']));
    button(root, 'Before and after')?.click();
    await vi.waitFor(() => expect(images()).toEqual(['data:image/png;base64,voor', 'data:image/png;base64,na']));

    button(root, 'Before and after')?.click();
    await vi.waitFor(() => expect(images()).toEqual(['data:image/png;base64,na']));
  });

  it('heeft zonder rondes en opdrachten alleen Now en wat je vroeg', async () => {
    backend.agentRounds.mockResolvedValue([]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(AgentTimeline);
    const root = fixture.nativeElement as HTMLElement;

    fixture.componentRef.setInput('worktree', agent);
    fixture.componentRef.setInput('asked', 'Build a shop');
    await vi.waitFor(() => expect(backend.agentRounds).toHaveBeenCalled());
    await fixture.whenStable();

    expect(steps(root)).toHaveLength(0);
    expect(root.querySelector('.head__summary')?.textContent).toBe('No rounds yet');
    expect(root.querySelector('.asked__text')?.textContent).toBe('Build a shop');
  });
});
