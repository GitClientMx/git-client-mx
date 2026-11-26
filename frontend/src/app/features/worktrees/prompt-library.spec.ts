import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { PromptRecord } from '../../core/wails/backend';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  promptLibrary,
  provideFakeBackend,
  REPOSITORY,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { outcomeOf, outcomeText, promptFields, promptParts } from './prompt-library-text';
import { WorktreesPage } from './worktrees-page';

function record(id: string, overrides: Partial<PromptRecord> = {}): PromptRecord {

  return {
    id,
    branch: `agent/${id}`,
    path: `${REPOSITORY.root}\\.claude\\worktrees\\${id}`,
    task: `Task ${id} for the parser`,
    label: '',
    model: 'claude-opus-4',
    created: new Date(2026, 10, 21),
    outcome: 'open',
    rounds: 0,
    finished: new Date(0),
    base: '',
    outside: false,
    ...overrides,
  };
}

describe('Teksten van de promptbibliotheek', () => {
  it('noemt de uitkomst in woorden', () => {
    expect(outcomeText(record('a', { outcome: 'merged' }))).toBe('Merged without a repair round');
    expect(outcomeText(record('a', { outcome: 'merged', rounds: 1 }))).toBe('Merged after 1 round');
    expect(outcomeText(record('a', { outcome: 'merged', rounds: 3 }))).toBe('Merged after 3 rounds');
    expect(outcomeText(record('a', { outcome: 'rejected' }))).toBe('Rejected');
    expect(outcomeText(record('a'))).toBe('Open');
    expect(outcomeOf(record('a', { outcome: 'merged', rounds: 2 }))).toBe('repaired');
    expect(outcomeOf(record('a', { outcome: 'merged', outside: true }))).toBe('outside');
    expect(outcomeText(record('a', { outcome: 'merged', outside: true }))).toBe('Merged outside the queue');
  });

  it('markeert de plaatsvelden en telt ze één keer', () => {
    expect(promptParts('Fix {bug} in {file}, then {bug} again')).toEqual([
      { text: 'Fix ', field: false },
      { text: '{bug}', field: true },
      { text: ' in ', field: false },
      { text: '{file}', field: true },
      { text: ', then ', field: false },
      { text: '{bug}', field: true },
      { text: ' again', field: false },
    ]);
    expect(promptFields('Fix {bug} in {file}, then {bug} again')).toEqual(['{bug}', '{file}']);
    expect(promptFields('No fields, only {} and { a\nb }')).toEqual([]);
  });
});

describe('Promptbibliotheek op de worktrees-pagina', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 1 })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const { RepositoryStore } = await import('../../core/state/repository-store');

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await fixture.whenStable();

    // De bibliotheek is een bord rond de agents: links kiezen, rechts staat hij.
    await vi.waitFor(() => expect([...root.querySelectorAll('.boards__item')].some((b) => b.textContent?.includes('Prompt library'))).toBe(true));
    [...root.querySelectorAll<HTMLButtonElement>('.boards__item')].find((b) => b.textContent?.includes('Prompt library'))?.click();
    await fixture.whenStable();

    return root;
  }

  function texts(scope: ParentNode, selector: string): string[] {

    return [...scope.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  it('toont niets zolang er geen opdrachten zijn', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.board-empty')?.textContent).toContain('Every task you give an agent here ends up in this library'));
    expect(root.querySelector('app-prompt-library')).toBeNull();
  });

  it('zegt te weinig gegevens onder de drempel en doet geen uitspraak over de beste opdracht', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('b', { outcome: 'merged', rounds: 2 }), record('a', { outcome: 'merged' })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library')).not.toBeNull());
    expect(root.querySelector('.prompt-library')?.textContent).toContain('Too little data');
    expect(root.querySelector('.prompt-library')?.textContent).toContain('2 of 5 finished');
    expect(texts(root, '.prompt-library__outcome')).toEqual(['Merged after 2 rounds', 'Merged without a repair round']);
    expect(root.querySelector('.prompt-library')?.textContent).not.toMatch(/best/i);
  });

  it('telt per uitkomst, filtert, en zegt na de drempel niets meer over te weinig gegevens', async () => {
    backend.promptLibrary.mockResolvedValue(
      promptLibrary([
        record('6', { outcome: 'rejected' }),
        record('5', { outcome: 'merged', rounds: 1 }),
        record('4', { outcome: 'merged' }),
        record('3', { outcome: 'merged' }),
        record('2', { outcome: 'merged', model: '' }),
        record('1'),
      ]),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library')).not.toBeNull());
    expect(texts(root, '.prompt-library__filter')).toEqual(['All 6', 'No repair round 3', 'With rounds 1', 'Outside the queue 0', 'Rejected 1', 'Open 1']);
    expect(root.querySelector('.prompt-library')?.textContent).not.toContain('Too little data');
    expect(root.querySelectorAll('.prompt-library__item')).toHaveLength(6);
    expect(texts(root, '.prompt-library__meta')[4]).toContain('model unknown');

    root.querySelectorAll<HTMLButtonElement>('.prompt-library__filter')[4].click();
    await vi.waitFor(() => expect(root.querySelectorAll('.prompt-library__item')).toHaveLength(1));
    expect(texts(root, '.prompt-library__outcome')).toEqual(['Rejected']);
  });

  it('zet een opdracht als sjabloon in New agent en markeert de velden', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a', { task: 'Fix {bug} in {file} and add a test' })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library')).not.toBeNull());
    expect(texts(root, '.prompt-library__field')).toEqual(['{bug}', '{file}']);

    root.querySelector<HTMLButtonElement>('.prompt-library__action')?.click();
    await vi.waitFor(() => expect(document.querySelector('form.new-agent')).not.toBeNull());

    const form = document.querySelector('form.new-agent') as HTMLFormElement;

    await vi.waitFor(() => expect((form.querySelector('textarea') as HTMLTextAreaElement).value).toBe('Fix {bug} in {file} and add a test'));
    expect(form.textContent).toContain('Fill in before you create the agent: {bug}, {file}');
  });

  it('toont het overzicht per label, met te weinig gegevens onder de drempel en zonder uitspraak over het beste', async () => {
    backend.promptLibrary.mockResolvedValue(
      promptLibrary([record('a', { label: 'refactor', outcome: 'merged' })], {
        labels: [
          {
            label: 'refactor',
            total: 6,
            open: 0,
            clean: 4,
            repaired: 1,
            rejected: 1,
            outside: 0,
            finished: 6,
            enough: true,
            models: [
              { model: 'opus', finished: 5, clean: 4, enough: true },
              { model: 'sonnet', finished: 1, clean: 0, enough: false },
            ],
          },
          { label: 'docs', total: 2, open: 0, clean: 2, repaired: 0, rejected: 0, outside: 0, finished: 2, enough: false, models: [] },
        ],
      }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library__kinds')).not.toBeNull());
    expect(texts(root, '.prompt-library__label')).toEqual(['refactor', 'docs']);
    expect(texts(root, '.prompt-library__kind > .prompt-library__hint')).toEqual([
      '6 tasks, 4 of 6 finished landed without a repair round',
      '2 tasks, too little data (2 of 5 finished)',
    ]);
    expect(texts(root, '.prompt-library__models li')).toEqual(['opus: 4 of 5 without a repair round', 'sonnet: too little data (1 of 5 finished)']);
    expect(root.querySelector('.prompt-library__kinds')?.textContent).not.toMatch(/best/i);
  });

  it('bewaart een label dat in de bibliotheek wordt getypt, in kleine letters', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library__label-input')).not.toBeNull());

    const input = root.querySelector('.prompt-library__label-input') as HTMLInputElement;

    input.value = '  Bug Fix ';
    input.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(backend.setPromptLabel).toHaveBeenCalledWith(REPOSITORY.root, 'a', 'bug fix'));
  });

  it('toont een branch die buiten de wachtrij landde apart, en telt hem niet als zonder herstelronde', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a', { outcome: 'merged', outside: true }), record('b', { outcome: 'merged' })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library')).not.toBeNull());
    expect(texts(root, '.prompt-library__outcome')).toContain('Merged outside the queue');
    expect(texts(root, '.prompt-library__filter').join('|')).toContain('Outside the queue 1');
  });

  it('bewaart de drempel die in het veld wordt getypt', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library__number')).not.toBeNull());

    const input = root.querySelector('.prompt-library__number') as HTMLInputElement;

    input.value = '3';
    input.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(backend.setPromptMinSample).toHaveBeenCalledWith(REPOSITORY.root, 3));

    input.value = '';
    input.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(backend.setPromptMinSample).toHaveBeenCalledWith(REPOSITORY.root, 0));
  });

  it('zet een branch van buiten de app in de bibliotheek, met een label in kleine letters', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library__add')).not.toBeNull());

    const [branch, kind] = Array.from(root.querySelectorAll<HTMLInputElement>('.prompt-library__add input'));

    branch.value = ' by-hand ';
    kind.value = ' Refactor ';
    root.querySelector<HTMLButtonElement>('.prompt-library__add button')?.click();
    await vi.waitFor(() => expect(backend.addPromptBranch).toHaveBeenCalledWith(REPOSITORY.root, 'by-hand', 'refactor'));
    await vi.waitFor(() => expect(branch.value).toBe(''));
  });

  it('vergeet een opdracht', async () => {
    backend.promptLibrary.mockResolvedValue(promptLibrary([record('a')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.prompt-library')).not.toBeNull());

    const forget = [...root.querySelectorAll<HTMLButtonElement>('.prompt-library__action')].find((b) => b.textContent?.trim() === 'Forget');

    forget?.click();
    await vi.waitFor(() => expect(backend.removePrompt).toHaveBeenCalledWith(REPOSITORY.root, 'a'));
  });
});
