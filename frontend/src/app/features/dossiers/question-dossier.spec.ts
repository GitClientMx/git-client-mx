import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AgentState, PromptState } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { lastSuccessText } from '../../testing/toasts';
import { QuestionDossier } from './question-dossier';

const PATH = `${REPOSITORY.root}\\.claude\\worktrees\\api-docs`;
const QUESTION = 'Should errors follow RFC 9457, or keep { error }?';

describe('QuestionDossier', () => {
  let backend: FakeBackend;
  let copied: string[];

  beforeEach(async () => {
    backend = createFakeBackend();
    copied = [];
    backend.worktrees.mockResolvedValue(
      worktreeList([
        worktree(),
        agentWorktree('api-docs', {
          status: { state: AgentState.AgentWaiting, message: QUESTION, options: ['Use RFC 9457', 'Keep { error }'], plan: [], step: 0, checks: [], at: new Date() },
        }),
      ]),
    );
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideFakeBackend(backend), { provide: Clipboard, useValue: { copy: (text: string) => copied.push(text) > 0 } }],
    });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(path = PATH): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(QuestionDossier);

    fixture.componentRef.setInput('worktree', path);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  it('toont de vraag met de voorgestelde antwoorden, wat er gevraagd werd en waar het antwoord heen gaat', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.question__text')?.textContent).toBe(QUESTION));

    expect(root.querySelector('h1')?.textContent).toContain('api-docs needs an answer');
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Asks you');
    expect(text(root, '.answer')).toEqual(['Use RFC 9457', 'Keep { error }', 'Something else']);
    await vi.waitFor(() => expect(root.querySelector('.asked')?.textContent).toContain('Add rate limiting to the login'));
    expect(text(root, 'app-evidence-card .heading')).toEqual(['Not running in this app', '1 commit so far']);
    expect(text(root, '.decision .button')).toEqual(['Stop the agent…', 'Review 1 commit', 'Open in Worktrees', 'Copy answer']);
    // De commits die er al zijn, lees je in het review-dossier: een vraag en een review sluiten elkaar niet uit.
    expect(decodeURIComponent(root.querySelector('.decision a[href*="/dossiers/review"]')?.getAttribute('href') ?? '')).toBe(`/dossiers/review?worktree=${PATH}`);
    // Het plan ontbreekt zolang de agent er geen meldde; Stop the agent… kan niet voor een agent buiten de app.
    expect(root.querySelector('.plan')).toBeNull();
    expect(root.querySelector<HTMLButtonElement>('.decision__quiet')?.disabled).toBe(true);
  });

  it('toont het plan van de agent als volgorde, met de stap waar hij op wacht', async () => {
    backend.worktrees.mockResolvedValue(
      worktreeList([
        worktree(),
        agentWorktree('api-docs', {
          status: {
            state: AgentState.AgentWaiting,
            message: QUESTION,
            options: [],
            plan: ['Read the handlers', 'Choose the error format', 'Update the docs'],
            step: 2,
            checks: [],
            at: new Date(),
          },
        }),
      ]),
    );

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.plan__step')).toHaveLength(3));
    expect(root.querySelector('.plan__step--done')?.textContent).toContain('Read the handlers');
    expect(root.querySelector('.plan__step--current')?.textContent).toContain('Choose the error format');
    expect(root.querySelector('.plan__step--current')?.textContent).toContain('waits here');
    expect(root.querySelector('.plan__step--current')?.getAttribute('aria-current')).toBe('step');
  });

  it('stopt de agent na een bevestiging die zegt dat ongecommit werk blijft staan', async () => {
    backend.terminals.mockResolvedValue([{ id: 't1', title: 'api-docs', path: PATH, running: true, exitCode: -1, prompt: PromptState.$zero, command: '', url: '', shell: false }]);

    const root = await render();
    const stop = (): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('.decision__quiet');
    const dialogButton = (label: string): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((button) => button.textContent?.trim() === label);

    await vi.waitFor(() => expect(stop()?.disabled).toBe(false));
    stop()?.click();

    await vi.waitFor(() => expect(dialogButton('Stop the agent')).toBeDefined());
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Work it has not committed stays in its worktree');
    expect(backend.closeTerminal).not.toHaveBeenCalled();

    dialogButton('Stop the agent')?.click();

    await vi.waitFor(() => expect(backend.closeTerminal).toHaveBeenCalledWith('t1'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('uncommitted work is still in the worktree'));
  });

  it('kopieert het gekozen antwoord als de agent niet in de app draait', async () => {
    backend.answerAgent.mockResolvedValue({ sent: false, terminal: '', prompt: 'You asked: …\nThe user answered:\nKeep { error }' });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.answer input[type="radio"]').length).toBe(3));
    root.querySelectorAll<HTMLInputElement>('.answer input[type="radio"]')[1].click();
    root.querySelector<HTMLButtonElement>('.decision .button--primary')?.click();

    await vi.waitFor(() => expect(backend.answerAgent).toHaveBeenCalledWith(REPOSITORY.root, PATH, 'Keep { error }'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Copied your answer'));
    expect(copied).toEqual(['You asked: …\nThe user answered:\nKeep { error }']);
  });

  it('verstuurt een eigen antwoord, en kan niets versturen zolang het leeg is', async () => {
    const root = await render();
    const send = (): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('.decision .button--primary');

    await vi.waitFor(() => expect(root.querySelector('.answer__text')).not.toBeNull());

    const own = root.querySelector<HTMLTextAreaElement>('.answer__text')!;

    own.value = '';
    own.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(send()?.disabled).toBe(true));

    own.value = 'Use RFC 9457 only for new endpoints';
    own.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(send()?.disabled).toBe(false));
    send()?.click();

    await vi.waitFor(() => expect(backend.answerAgent).toHaveBeenCalledWith(REPOSITORY.root, PATH, 'Use RFC 9457 only for new endpoints'));
  });

  it('zegt het als de agent niet meer wacht', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('api-docs')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.gone')?.textContent).toContain('api-docs is not waiting for you.'));
  });
});
