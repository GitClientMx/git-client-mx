import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError } from '../../core/wails/app-error';
import { BisectPhase, BisectVerdict, OperationKind } from '../../core/wails/backend';
import { bisectRun, bisectState, bisectStep } from '../../testing/bisect-fixture';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { lastErrorToast } from '../../testing/toasts';
import { OperationBar } from '../operation/operation-bar';

const CURRENT = '5'.repeat(40);

describe('BisectBar', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    // Een bisect is een bewerking zoals een merge: de status meldt hem, ook uit de terminal.
    backend.status.mockResolvedValue(status([], undefined, runningOperation({ kind: OperationKind.OperationBisect, theirs: '', commit: CURRENT, subject: 'commit 5' })));
    backend.bisectState.mockResolvedValue(bisectState());
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([])] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** De operatiebalk, zoals de app hem boven elke weergave toont. */
  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(OperationBar);

    await vi.waitFor(() => expect(backend.bisectState).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function text(root: HTMLElement, selector: string): string | undefined {

    return root.querySelector(selector)?.textContent?.trim();
  }

  it('toont de commit die getest wordt, met de stappen die nog over zijn, in plaats van de knoppen van een merge', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__title')).toBe('Bisect: test 5555555 commit 5'));
    expect(text(root, '.bisect__state')).toBe('About 3 steps left · 1 good, 1 bad, 1 skipped');
    expect(['Good', 'Bad', 'Skip', 'Run test command', 'Stop bisect'].map((label) => button(root, label)?.disabled)).toEqual([false, false, false, false, false]);
    expect(button(root, 'Continue')).toBeUndefined();
    expect(button(root, 'Abort')).toBeUndefined();
  });

  it('markeert de commit die getest wordt als good, bad of skip', async () => {
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Good')).toBeDefined());

    for (const [label, verdict] of [['Good', BisectVerdict.BisectGood], ['Bad', BisectVerdict.BisectBad], ['Skip', BisectVerdict.BisectSkip]] as const) {
      button(root, label)?.click();
      await vi.waitFor(() => expect(backend.markBisect).toHaveBeenLastCalledWith(REPOSITORY.root, verdict, CURRENT));
      await vi.waitFor(() => expect(button(root, label)?.disabled).toBe(false));
    }

    // Daarna de nieuwe stand: de status en de bisect opnieuw.
    await vi.waitFor(() => expect(backend.bisectState.mock.calls.length).toBeGreaterThan(3));
  });

  it('gebruikt de eigen termen van een bisect uit de terminal', async () => {
    backend.bisectState.mockResolvedValue(bisectState({ termBad: 'broken', termGood: 'fixed' }));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Fixed')).toBeDefined());
    expect(button(root, 'Broken')).toBeDefined();
    expect(text(root, '.bisect__state')).toContain('1 fixed, 1 broken');
  });

  it('draait het testcommando, en zonder testcommando vraagt hij er eerst om', async () => {
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Run test command')).toBeDefined());
    button(root, 'Run test command')?.click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());
    // Waar het commando vandaan komt en wat de exitcodes betekenen.
    expect(document.querySelector('.dialog')?.textContent).toContain('125 skips it');
    expect(document.querySelector('.dialog')?.textContent).toContain('Worktrees');

    const input = document.querySelector<HTMLTextAreaElement>('#prompt-input');

    if (input !== null) {
      input.value = 'go test ./...';
      input.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => expect(button(document.body, 'Save and run')?.disabled).toBe(false));
    button(document.body, 'Save and run')?.click();
    await vi.waitFor(() => expect(backend.runBisect).toHaveBeenCalledWith(REPOSITORY.root));
    expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'go test ./...');
  });

  it('laat de automatische bisect ook toe bij --no-checkout, en zegt dat hij in een kopie test', async () => {
    backend.bisectState.mockResolvedValue(bisectState({ noCheckout: true, testCommand: 'task test' }));
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Run test command')).toBeDefined());

    const run = button(root, 'Run test command');

    expect(run?.disabled).toBe(false);
    expect(run?.title).toContain('runs in a temporary copy of each commit');
    run?.click();
    await vi.waitFor(() => expect(backend.runBisect).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('draait een bekend testcommando meteen', async () => {
    backend.bisectState.mockResolvedValue(bisectState({ testCommand: 'npm test' }));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Run test command')?.title).toContain('"npm test"'));
    button(root, 'Run test command')?.click();

    await vi.waitFor(() => expect(backend.runBisect).toHaveBeenCalledWith(REPOSITORY.root));
    expect(backend.setTestCommand).not.toHaveBeenCalled();
    expect(document.querySelector('#prompt-input')).toBeNull();
  });

  it('toont de stappen van de automatische bisect met hun uitvoer, en breekt hem af', async () => {
    backend.bisectState.mockResolvedValue(bisectState({ testCommand: 'npm test', run: bisectRun() }));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__title')).toBe('Testing 5555555 commit 5'));
    expect(text(root, '.bisect__detail')).toBe('Running npm test');
    expect(button(root, 'Good')).toBeUndefined();
    expect(text(root, '.step__verdict')).toBe('Running…');

    // Voortgang komt als event: de stap is klaar, de volgende loopt.
    backend.emitBisectRun(REPOSITORY.root, bisectRun({
      steps: [bisectStep({ output: 'all tests passed\n' }), bisectStep({ commit: '7'.repeat(40), subject: 'commit 7', verdict: BisectVerdict.$zero, exitCode: -1 })],
    }));
    TestBed.tick();

    // De titel volgt de stap die loopt, ook voordat de stand van git opnieuw geladen is.
    expect(text(root, '.bisect__title')).toBe('Testing 7777777 commit 7');
    // Een nieuw oordeel: de markeringen in Historie komen opnieuw uit git.
    await vi.waitFor(() => expect(backend.bisectState.mock.calls.length).toBeGreaterThan(1));

    const steps = [...root.querySelectorAll('.step')];

    expect(steps.map((step) => step.querySelector('.step__verdict')?.textContent?.trim())).toEqual(['Running…', 'Good']);
    expect(steps[1]?.querySelector('.step__output')?.textContent).toBe('all tests passed\n');
    expect(steps[1]?.querySelector('.step__meta')?.textContent).toBe('exit 0 · 1.2 s');

    button(root, 'Cancel run')?.click();
    await vi.waitFor(() => expect(backend.cancelBisectRun).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('legt uit waarom de automatische bisect stopte', async () => {
    const problem = 'The test command ended with exit code 9009.';

    backend.bisectState.mockResolvedValue(bisectState({ run: bisectRun({ running: false, problem, steps: [bisectStep({ verdict: BisectVerdict.$zero, exitCode: 9009 })] }) }));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__problem')).toBe(problem));
    expect(text(root, '.step__verdict')).toBe('Not marked');
    // Verder met de hand kan gewoon.
    expect(button(root, 'Good')?.disabled).toBe(false);
  });

  it('toont aan het eind de eerste foute commit, met een klik naar zijn details', async () => {
    const firstBad = '7'.repeat(40);

    backend.bisectState.mockResolvedValue(bisectState({ phase: BisectPhase.BisectFound, firstBad: { hash: firstBad, subject: 'commit 7' } }));
    const showCommit = vi.spyOn(TestBed.inject(FileNavigation), 'showCommit').mockResolvedValue();

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__title')).toBe('First bad commit: 7777777 commit 7'));
    expect(button(root, 'Good')).toBeUndefined();
    button(root, 'Show commit')?.click();

    expect(showCommit).toHaveBeenCalledWith(firstBad);
  });

  it('noemt de kandidaten als alleen overgeslagen commits over zijn', async () => {
    backend.bisectState.mockResolvedValue(bisectState({
      phase: BisectPhase.BisectOnlySkipped,
      candidates: [{ hash: '9'.repeat(40), subject: 'commit 9' }, { hash: '8'.repeat(40), subject: 'commit 8' }],
    }));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__title')).toBe('Only skipped commits are left'));
    expect([...root.querySelectorAll('.bisect__candidates button')].map((b) => b.textContent?.trim())).toEqual(['9999999', '8888888']);
  });

  it('vraagt bij het begin om de andere kant', async () => {
    backend.bisectState.mockResolvedValue(bisectState({ phase: BisectPhase.BisectNeedsGood, good: [], skipped: [], current: { hash: '', subject: '' } }));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.bisect__title')).toBe('Bisect: mark a good commit'));
    expect(text(root, '.bisect__detail')).toContain('right-click a commit without the problem and choose Mark as good');
    expect(button(root, 'Run test command')).toBeUndefined();
  });

  it('zet het logboek van de bisect op het klembord', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    backend.bisectLog.mockResolvedValue('git bisect start\n# good: [abc] commit 1\n');
    await vi.waitFor(() => expect(button(root, 'Copy log')).toBeDefined());
    button(root, 'Copy log')?.click();

    await vi.waitFor(() => expect(copy).toHaveBeenCalledWith('git bisect start\n# good: [abc] commit 1\n'));
    expect(backend.bisectLog).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('vraagt voor het stoppen, en gaat dan terug naar waar de bisect begon', async () => {
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Stop bisect')).toBeDefined());
    button(root, 'Stop bisect')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm')?.textContent).toContain('Git goes back to main.'));
    expect(backend.stopBisect).not.toHaveBeenCalled();

    button(document.querySelector('.confirm') ?? document, 'Stop bisect')?.click();
    await vi.waitFor(() => expect(backend.stopBisect).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('toont waarom markeren niet kon', async () => {
    backend.markBisect.mockRejectedValue(new AppError('local_changes', 'bisect checks out other commits: commit or stash your changes first'));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Bad')).toBeDefined());
    button(root, 'Bad')?.click();

    await vi.waitFor(() => expect(lastErrorToast()?.detail).toBe('bisect checks out other commits: commit or stash your changes first'));
    expect(root.querySelector('[role="alert"]')).toBeNull();

    // Dismiss in de statusbalk vergeet de fout, zoals Close in de balk vroeger.
    TestBed.inject(ToastStore).dismiss(lastErrorToast()?.id ?? -1);
    await vi.waitFor(() => expect(lastErrorToast()).toBeUndefined());
  });
});
