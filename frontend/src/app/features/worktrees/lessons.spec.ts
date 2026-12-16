import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { OWN_RULE_COMMIT_MESSAGE, RULES_COMMIT_MESSAGE } from '../../core/state/lesson-store';
import { ChangeKind, LessonEvent, QueueState } from '../../core/wails/backend';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  file,
  lessonList,
  mergeQueueList,
  provideFakeBackend,
  queueItem,
  REPOSITORY,
  status,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { fromMenu, openBoard } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

function lessonEvent(id: string, overrides: Partial<LessonEvent> = {}): LessonEvent {

  return { id, kind: 'rejected', at: new Date(2026, 10, 21), branch: `agent/${id}`, note: `Note ${id}`, files: [], smells: ['skipped-test'], ...overrides };
}

describe('Regels op de worktrees-pagina', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 1 })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function texts(scope: ParentNode, selector: string): string[] {

    return [...scope.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  async function typeIn(text: string): Promise<void> {

    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLTextAreaElement>('#prompt-input') as HTMLTextAreaElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
  }

  /** Bevestigt de invoerdialoog zodra de knop aan staat, en wacht tot hij dicht is. */
  async function confirmPrompt(label: string): Promise<void> {

    const dialog = document.querySelector('.prompt') as HTMLElement;

    await vi.waitFor(() => expect(button(dialog, label)?.disabled).toBe(false));
    button(dialog, label)?.click();
    await vi.waitFor(() => expect(document.querySelector('.prompt')).toBeNull());
  }

  it('opent met ?show=lessons meteen het bord Rules', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')]));
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);

    fixture.componentRef.setInput('show', 'lessons');
    await fixture.whenStable();

    await vi.waitFor(() => expect((fixture.nativeElement as HTMLElement).querySelector('app-lessons')).not.toBeNull());
  });

  it('toont niets zolang er geen gebeurtenissen zijn', async () => {
    const root = await render();

    expect(root.querySelector('app-lessons')).toBeNull();
  });

  it('wijst een branch af met een reden, en zonder reden', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('one', { state: QueueState.QueueReady })], 'task test'));

    const root = await render();

    await openBoard(root, 'Merge queue');
    // Afwijzen staat in het menu ⋯ van de kaart.
    (await fromMenu(root, 'More for one', 'Reject…')).click();
    await typeIn('Skipped a test');
    await confirmPrompt('Reject');
    await vi.waitFor(() => expect(backend.rejectMerge).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('one').path, 'Skipped a test'));

    // Leeg bevestigen mag: de gebeurtenis heeft dan alleen de bestanden en smells.
    (await fromMenu(root, 'More for one', 'Reject…')).click();
    await vi.waitFor(() => expect(document.querySelector('.prompt')).not.toBeNull());
    await confirmPrompt('Reject');
    await vi.waitFor(() => expect(backend.rejectMerge).toHaveBeenLastCalledWith(REPOSITORY.root, agentWorktree('one').path, ''));
  });

  it('noteert een correctie bij een herstelronde, alleen op een kaart met iets te herstellen', async () => {
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([queueItem('one', { state: QueueState.QueueReady }), queueItem('two', { state: QueueState.QueueFailed, feedback: 'Fix it' })], 'task test'),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(root.querySelectorAll('.card')).toHaveLength(2));

    const [ready, failed] = [...root.querySelectorAll<HTMLElement>('.card')];

    // In het menu ⋯: bij een kaart die klaar is staat Note… er niet in, bij een mislukte wel.
    const items = (): (string | undefined)[] => [...document.querySelectorAll('.cdk-overlay-container .menu__item')].map((item) => item.textContent?.trim());

    await fromMenu(ready, 'More for one', 'Reject…');
    expect(items()).not.toContain('Note…');
    ready.querySelector<HTMLButtonElement>('[aria-label="More for one"]')?.click();
    await vi.waitFor(() => expect(items()).toEqual([]));
    (await fromMenu(failed, 'More for two', 'Note…')).click();
    await typeIn('Used fmt.Println again');

    await confirmPrompt('Note');
    await vi.waitFor(() => expect(backend.noteQueueRound).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('two').path, 'Used fmt.Println again'));
  });

  /** Wacht tot de regeldialoog er staat, met zijn knoppen. */
  async function ruleDialog(): Promise<HTMLElement> {

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(button(document.querySelector('.rule-dialog') ?? document.createElement('div'), 'Add and commit')).toBeDefined();
    });

    return document.querySelector('.rule-dialog') as HTMLElement;
  }

  function ruleField(dialog: HTMLElement): HTMLTextAreaElement {

    return dialog.querySelector('#rule-text') as HTMLTextAreaElement;
  }

  it('toont de regels uit CLAUDE.md en de notities zonder regel', async () => {
    backend.lessons.mockResolvedValue(
      lessonList(
        [lessonEvent('2', { kind: 'failed' }), lessonEvent('1', { kind: 'scope', note: '', smells: [], files: ['go.sum'] })],
        [],
        [{ text: 'Use tabs.', added: new Date(2026, 11, 14) }, { text: 'By hand.', added: new Date('0001-01-01T00:00:00Z') }],
      ),
    );

    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(root.querySelector('app-lessons')).not.toBeNull());

    expect(root.querySelector('.lessons__lead')?.textContent).toContain('2 rules in CLAUDE.md. 2 notes without a rule.');
    expect(texts(root, '.rule__text')).toEqual(['Use tabs.', 'By hand.']);
    expect(texts(root, '.rule__date')).toEqual(['added 14 Dec']);
    expect(texts(root, '.note__kind')).toEqual(['Tests failed twice', 'Outside the request']);
    expect(texts(root, '.note__text')).toEqual(['Note 2', 'Changed files outside the request: go.sum']);

    button(root, 'Forget')?.click();
    await vi.waitFor(() => expect(backend.removeLesson).toHaveBeenCalledWith(REPOSITORY.root, '2'));
  });

  it('maakt van een notitie een regel, en commit alleen CLAUDE.md', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1', { note: 'Never skip a test.' })]));

    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(button(root, 'Make a rule…')).toBeDefined());
    button(root, 'Make a rule…')?.click();

    const dialog = await ruleDialog();

    expect(ruleField(dialog).value).toBe('Never skip a test.');
    button(dialog, 'Add and commit')?.click();

    await vi.waitFor(() => expect(backend.adoptRule).toHaveBeenCalledWith(REPOSITORY.root, 'Never skip a test.', 'Never skip a test.', '1'));
    expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: '--- a/CLAUDE.md', file: '' }, { threeWay: false, commit: false });
    expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['CLAUDE.md']);
    expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, RULES_COMMIT_MESSAGE, false);
    expect(backend.applyPatch.mock.invocationCallOrder[0]).toBeLessThan(backend.adoptRule.mock.invocationCallOrder[0]);
  });

  it('geeft bij een notitie zonder eigen woorden haar id mee, zodat ze van het bord gaat', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('7', { kind: 'scope', note: '', files: ['go.sum'] })]));

    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(button(root, 'Make a rule…')).toBeDefined());
    button(root, 'Make a rule…')?.click();

    const dialog = await ruleDialog();

    ruleField(dialog).value = 'Leave go.sum alone.';
    ruleField(dialog).dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(dialog, 'Add to CLAUDE.md')?.disabled).toBe(false));
    button(dialog, 'Add to CLAUDE.md')?.click();

    await vi.waitFor(() =>
      expect(backend.adoptRule).toHaveBeenCalledWith(REPOSITORY.root, 'Leave go.sum alone.', 'Changed files outside the request: go.sum', '7'));
  });

  it('voegt op een leeg bord met de hand een regel toe', async () => {
    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(button(root, 'Add a rule…')).toBeDefined());
    button(root, 'Add a rule…')?.click();

    const dialog = await ruleDialog();

    // Zonder notitie en zonder tekst valt er niets te formuleren.
    expect(dialog.querySelector('.rule-dialog__note')).toBeNull();
    expect(button(dialog, 'Phrase with Claude')?.disabled).toBe(true);
    ruleField(dialog).value = 'Write the test first.';
    ruleField(dialog).dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(dialog, 'Phrase with Claude')?.disabled).toBe(false));
    button(dialog, 'Add and commit')?.click();

    await vi.waitFor(() => expect(backend.adoptRule).toHaveBeenCalledWith(REPOSITORY.root, 'Write the test first.', '', ''));
    expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, OWN_RULE_COMMIT_MESSAGE, false);
  });

  it('commit niet als er al iets anders gestaged is, en onthoudt niets als het toevoegen mislukt', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')]));
    backend.status.mockResolvedValue(status([file('src/a.ts', { staged: ChangeKind.ChangeModified })]));

    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(button(root, 'Make a rule…')).toBeDefined());
    button(root, 'Make a rule…')?.click();
    button(await ruleDialog(), 'Add and commit')?.click();

    await vi.waitFor(() => expect(backend.adoptRule).toHaveBeenCalled());
    expect(backend.commit).not.toHaveBeenCalled();

    backend.adoptRule.mockClear();
    backend.applyPatch.mockRejectedValue(new Error('the file changed'));
    await vi.waitFor(() => expect(button(root, 'Make a rule…')?.disabled).toBe(false));
    button(root, 'Make a rule…')?.click();
    button(await ruleDialog(), 'Add to CLAUDE.md')?.click();

    await vi.waitFor(() => expect(backend.applyPatch).toHaveBeenCalledTimes(2));
    expect(backend.adoptRule).not.toHaveBeenCalled();
  });

  it('laat Claude de regel formuleren, en zegt het als er niets te leren valt', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1', { kind: 'failed', note: 'The tests failed twice:\nboom' })]));

    const root = await render();

    await openBoard(root, 'Rules');
    await vi.waitFor(() => expect(button(root, 'Make a rule…')).toBeDefined());
    button(root, 'Make a rule…')?.click();

    const dialog = await ruleDialog();

    // Een testuitslag van meer regels staat niet in het veld; die is geen regel.
    expect(ruleField(dialog).value).toBe('');
    expect(button(dialog, 'Add and commit')?.disabled).toBe(true);

    button(dialog, 'Phrase with Claude')?.click();
    await vi.waitFor(() => expect(dialog.textContent).toContain('Claude sees no general rule'));
    expect(backend.suggestRules).toHaveBeenCalledWith(REPOSITORY.root, 'The tests failed twice:\nboom');

    backend.suggestRules.mockResolvedValueOnce({ file: 'CLAUDE.md', rule: 'Run the tests.', diff: '' });
    button(dialog, 'Phrase with Claude')?.click();
    await vi.waitFor(() => expect(ruleField(dialog).value).toBe('Run the tests.'));

    button(dialog, 'Cancel')?.click();
    expect(backend.applyPatch).not.toHaveBeenCalled();
  });

  it('opent na Reject met het vinkje meteen de regeldialoog', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('one', { state: QueueState.QueueReady })], 'task test'));

    const root = await render();

    await openBoard(root, 'Merge queue');
    (await fromMenu(root, 'More for one', 'Reject…')).click();
    await typeIn('Skipped a test');
    document.querySelector<HTMLInputElement>('.prompt input[type="checkbox"]')?.click();
    await confirmPrompt('Reject');

    expect(ruleField(await ruleDialog()).value).toBe('Skipped a test');
  });

  it('biedt Make a rule aan op een kaart die twee keer faalde', async () => {
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([queueItem('one', { state: QueueState.QueueFailed, failures: 2, feedback: 'Fix it' })], 'task test'),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    (await fromMenu(root, 'More for one', 'Make a rule…')).click();

    expect((await ruleDialog()).textContent).toContain('Fix it');
  });
});
