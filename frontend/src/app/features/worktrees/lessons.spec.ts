import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { LessonCandidate, LessonEvent, QueueState } from '../../core/wails/backend';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  lessonList,
  mergeQueueList,
  provideFakeBackend,
  queueItem,
  REPOSITORY,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { fromMenu, openBoard } from '../../testing/worktrees-page';
import { WorktreesPage } from './worktrees-page';

function lessonEvent(id: string, overrides: Partial<LessonEvent> = {}): LessonEvent {

  return { id, kind: 'rejected', at: new Date(2026, 10, 21), branch: `agent/${id}`, note: `Note ${id}`, files: [], smells: ['skipped-test'], ...overrides };
}

const SMELL_GROUP: LessonCandidate = { key: 'smell:skipped-test', kind: 'smell', label: 'skipped-test', eventIds: ['3', '2', '1'], count: 3, enough: true };
const FILE_GROUP: LessonCandidate = { key: 'file:a.go', kind: 'file', label: 'a.go', eventIds: ['2', '1'], count: 2, enough: false };

describe('Leerlus op de worktrees-pagina', () => {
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

  it('toont de kandidaat-regels en de gebeurtenissen, en filtert op een kandidaat', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2', { kind: 'repair' }), lessonEvent('1', { smells: [] })], [SMELL_GROUP, FILE_GROUP]));

    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(root.querySelector('app-lessons')).not.toBeNull());
    expect(texts(root, '.lessons__candidate')).toEqual(['Same sign: skipped test3 timesenough for a rule', 'Same file: a.go2 times']);
    expect(texts(root, '.lessons__kind')).toEqual(['Rejected', 'Correction', 'Rejected']);
    expect(root.querySelector('.lessons__note')?.textContent).toBe('Note 3');
    expect(button(root, 'Suggest rules…')?.disabled).toBe(false);

    // Een kandidaat aanklikken laat alleen zijn gebeurtenissen zien.
    root.querySelectorAll<HTMLButtonElement>('.lessons__candidate')[1].click();
    await vi.waitFor(() => expect(texts(root, '.lessons__kind')).toEqual(['Correction', 'Rejected']));

    // Vergeten.
    button(root, 'Forget')?.click();
    await vi.waitFor(() => expect(backend.removeLesson).toHaveBeenCalledWith(REPOSITORY.root, '2'));
  });

  it('zet Suggest rules uit zolang geen groep drie gebeurtenissen heeft', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('2'), lessonEvent('1')], [FILE_GROUP]));

    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(root.querySelector('app-lessons')).not.toBeNull());
    expect(button(root, 'Suggest rules…')?.disabled).toBe(true);
  });

  it('toont het voorstel van Claude als diff, en kopieert hem zonder iets te schrijven', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2'), lessonEvent('1')], [SMELL_GROUP]));
    backend.suggestRules.mockResolvedValue({
      file: 'CLAUDE.md',
      rules: [{ rule: 'Never skip a test to make it pass.', sources: ['1', '2', '3'] }],
      diff: '--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -0,0 +1 @@\n+- Never skip a test to make it pass.\n',
    });

    const clipboard = TestBed.inject(Clipboard);
    const copy = vi.spyOn(clipboard, 'copy').mockReturnValue(true);
    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(button(root, 'Suggest rules…')?.disabled).toBe(false));
    button(root, 'Suggest rules…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.lessons__diff')).not.toBeNull());

    expect(backend.suggestRules).toHaveBeenCalledWith(REPOSITORY.root);
    expect(root.querySelector('.lessons__suggestion')?.textContent).toContain('Never skip a test to make it pass. from 3 notes');
    expect(root.querySelector('.lessons__diff')?.textContent).toContain('+- Never skip a test');
    expect(root.querySelector('.lessons__suggestion')?.textContent).toContain('does not change CLAUDE.md');

    button(root, 'Copy diff')?.click();
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('+++ b/CLAUDE.md'));

    button(root, 'Close')?.click();
    await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).toBeNull());
  });
});
