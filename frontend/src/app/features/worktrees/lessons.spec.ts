import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { RULES_COMMIT_MESSAGE } from '../../core/state/lesson-store';
import { ChangeKind, LessonCandidate, LessonEvent, QueueState, RuleEffect } from '../../core/wails/backend';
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

  it('opent met ?show=lessons meteen het bord Lessons', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')], []));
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

  it('toont de kandidaat-regels en de gebeurtenissen, en filtert op een kandidaat', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2', { kind: 'repair' }), lessonEvent('1', { smells: [] })], [SMELL_GROUP, FILE_GROUP]));

    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(root.querySelector('app-lessons')).not.toBeNull());
    expect(root.querySelector('.lessons__lead')?.textContent).toContain('3 times you turned back or corrected an agent. 1 pattern came back often enough');
    expect(texts(root, '.pattern__what')).toEqual(['Skips tests to get a branch through', 'a.go']);
    expect(texts(root, '.pattern__count')).toEqual(['3 notes', '2 notes']);
    expect(texts(root, '.pattern__ready')).toEqual(['✦ ready for a rule']);
    expect(texts(root, '.pattern__sign')).toEqual(['sign: skipped test']);
    expect(texts(root, '.pattern__need')).toEqual(['one more']);
    expect(texts(root, '.note__kind')).toEqual(['Rejected', 'Correction', 'Rejected']);
    expect(root.querySelector('.note__text')?.textContent).toBe('Note 3');
    expect(texts(root, '.note__detail')[0]).toBe('signs: skipped test');
    expect(button(root, 'Suggest rules from 1 pattern…')?.disabled).toBe(false);

    // Een patroon aanklikken laat alleen zijn notities zien, met een filter dat het weer weghaalt.
    root.querySelectorAll<HTMLButtonElement>('.pattern')[1].click();
    await vi.waitFor(() => expect(texts(root, '.note__kind')).toEqual(['Correction', 'Rejected']));
    expect(root.querySelector('.caps__count')?.textContent?.trim()).toBe('2 of 3');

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
    expect(root.querySelector('.lessons__lead')?.textContent).toContain('Nothing came back 3 times yet');
  });

  it('zegt bij een notitie zonder tekst waar hij vandaan komt, en vouwt bestanden na de vijfde in', async () => {
    const files = ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((name): LessonCandidate => ({ ...FILE_GROUP, key: `file:${name}.go`, label: `${name}.go` }));

    backend.lessons.mockResolvedValue(lessonList([lessonEvent('2', { kind: 'smell', note: '', smells: ['suppressed'], files: ['a.go', 'b.go'] }), lessonEvent('1')], files));

    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(root.querySelector('app-lessons')).not.toBeNull());
    expect(texts(root, '.note__kind')[0]).toBe('Merged with signs');
    expect(texts(root, '.note__text')[0]).toBe('No text: you merged it while the queue saw suppressed warning.');
    expect(texts(root, '.note__detail')[0]).toBe('2 files · signs: suppressed warning');
    expect(root.querySelectorAll('.pattern')).toHaveLength(5);

    button(root, '2 more files')?.click();

    await vi.waitFor(() => expect(root.querySelectorAll('.pattern')).toHaveLength(7));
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
    await vi.waitFor(() => expect(button(root, 'Suggest rules from 1 pattern…')?.disabled).toBe(false));
    button(root, 'Suggest rules from 1 pattern…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.lessons__diff')).not.toBeNull());

    expect(backend.suggestRules).toHaveBeenCalledWith(REPOSITORY.root);
    expect(texts(root, '.proposal__rule')).toEqual(['Never skip a test to make it pass. from 3 notes']);
    expect(root.querySelector('.lessons__diff')?.textContent).toContain('+- Never skip a test');
    expect(root.querySelector('.lessons__suggestion')?.textContent).toContain('Nothing changes until you choose.');
    expect(backend.applyPatch).not.toHaveBeenCalled();

    button(root, 'Copy the diff')?.click();
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('+++ b/CLAUDE.md'));

    button(root, 'Close')?.click();
    await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).toBeNull());
  });

  it('zegt waarom Claude geen nieuwe regel vond, zonder iets toe te voegen', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2'), lessonEvent('1')], [SMELL_GROUP]));
    backend.suggestRules.mockResolvedValue({ file: 'CLAUDE.md', rules: [], diff: '' });

    const root = await render();

    await openBoard(root, 'Lessons');
    await vi.waitFor(() => expect(button(root, 'Suggest rules from 1 pattern…')?.disabled).toBe(false));
    button(root, 'Suggest rules from 1 pattern…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).not.toBeNull());

    expect(texts(root, '.lessons__suggestion .lessons__empty')).toEqual([
      'Claude found no new rule. What came back may already be in CLAUDE.md, or the notes behind it have no words to learn from.',
    ]);
    expect(button(root, 'Add to CLAUDE.md')).toBeUndefined();
    expect(button(root, 'Close')).toBeDefined();
  });

  describe('de regels toevoegen', () => {
    const DIFF = '--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -0,0 +1 @@\n+- Never skip a test to make it pass.\n';

    async function propose(): Promise<HTMLElement> {

      backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2'), lessonEvent('1')], [SMELL_GROUP]));
      backend.suggestRules.mockResolvedValue({ file: 'CLAUDE.md', rules: [{ rule: 'Never skip a test to make it pass.', sources: ['1', '2', '3'] }], diff: DIFF });

      const root = await render();

      await openBoard(root, 'Lessons');
      await vi.waitFor(() => expect(button(root, 'Suggest rules from 1 pattern…')?.disabled).toBe(false));
      button(root, 'Suggest rules from 1 pattern…')?.click();
      await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).not.toBeNull());

      return root;
    }

    async function answer(title: string, label: string): Promise<void> {

      await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe(title));
      button(document.querySelector('.confirm') as HTMLElement, label)?.click();
    }

    it('zet ze in CLAUDE.md en commit alleen dat bestand, na bevestiging', async () => {
      const root = await propose();

      button(root, 'Add and commit')?.click();
      await answer('Add 1 rule to CLAUDE.md and commit?', 'Add and commit');

      await vi.waitFor(() => expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, RULES_COMMIT_MESSAGE, false));
      expect(backend.applyPatch).toHaveBeenCalledWith(REPOSITORY.root, { text: DIFF, file: '' }, { threeWay: false, commit: false });
      expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['CLAUDE.md']);
      await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).toBeNull());
    });

    it('legt de regels vast om te meten, pas nadat ze in CLAUDE.md staan', async () => {
      const root = await propose();

      button(root, 'Add to CLAUDE.md')?.click();
      await answer('Add 1 rule to CLAUDE.md?', 'Add to CLAUDE.md');

      await vi.waitFor(() => expect(backend.adoptRules).toHaveBeenCalledWith(REPOSITORY.root, [{ rule: 'Never skip a test to make it pass.', sources: ['1', '2', '3'] }]));
      expect(backend.applyPatch.mock.invocationCallOrder[0]).toBeLessThan(backend.adoptRules.mock.invocationCallOrder[0]);
    });

    it('meet niets als het toevoegen mislukt', async () => {
      backend.applyPatch.mockRejectedValue(new Error('the file changed'));

      const root = await propose();

      button(root, 'Add to CLAUDE.md')?.click();
      await answer('Add 1 rule to CLAUDE.md?', 'Add to CLAUDE.md');

      await vi.waitFor(() => expect(backend.applyPatch).toHaveBeenCalled());
      await vi.waitFor(() => expect(root.querySelector('.lessons__suggestion')).not.toBeNull());
      expect(backend.adoptRules).not.toHaveBeenCalled();
    });

    it('voegt ze alleen toe als er al iets anders gestaged is, want dat zou meegaan', async () => {
      backend.status.mockResolvedValue(status([file('src/a.ts', { staged: ChangeKind.ChangeModified })]));

      const root = await propose();

      button(root, 'Add and commit')?.click();
      await vi.waitFor(() => expect(document.querySelector('.confirm')?.textContent).toContain('1 other file is staged'));
      await answer('Add 1 rule to CLAUDE.md?', 'Add to CLAUDE.md');

      await vi.waitFor(() => expect(backend.applyPatch).toHaveBeenCalled());
      expect(backend.commit).not.toHaveBeenCalled();
    });

    it('doet niets als de bevestiging wordt geannuleerd', async () => {
      const root = await propose();

      button(root, 'Add to CLAUDE.md')?.click();
      await answer('Add 1 rule to CLAUDE.md?', 'Cancel');

      await vi.waitFor(() => expect(document.querySelector('.confirm')).toBeNull());
      expect(backend.applyPatch).not.toHaveBeenCalled();
      expect(backend.adoptRules).not.toHaveBeenCalled();
      expect(root.querySelector('.lessons__suggestion')).not.toBeNull();
    });
  });

  describe('regels die je toevoegde', () => {

    function rule(id: string, overrides: Partial<RuleEffect> = {}): RuleEffect {

      return { id, at: new Date(2026, 10, 21), rule: `Rule ${id}`, patterns: ['smell:skipped-test'], before: 3, after: 0, verdict: 'quiet', ...overrides };
    }

    it('toont per regel of het patroon terugkwam, met de aantallen ervoor en erna', async () => {
      backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')], [], [
        rule('a', { verdict: 'recurring', after: 2 }),
        rule('b', { verdict: 'early' }),
        rule('c'),
        rule('d', { verdict: 'unmeasured', patterns: [], before: 0 }),
      ]));

      const root = await render();

      await openBoard(root, 'Lessons');
      await vi.waitFor(() => expect(root.querySelectorAll('.rule')).toHaveLength(4));

      expect(texts(root, '.rule__verdict')).toEqual(['Came back', 'Too early to say', 'Has not come back', 'Not measurable']);
      expect(texts(root, '.rule__counts')[0]).toBe('3 notes before · 2 since');
      expect(texts(root, '.rule__counts')[3]).toBe('');
      expect(texts(root, '.rule__subject')[0]).toBe('Skips tests to get a branch through');
      expect(texts(root, '.rule__subject')[3]).toContain('nothing to count');
    });

    it('toont geen kop zolang er geen regel is toegevoegd', async () => {
      backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')]));

      const root = await render();

      await openBoard(root, 'Lessons');
      await vi.waitFor(() => expect(root.querySelector('.lessons')).not.toBeNull());

      expect(root.querySelector('.rules')).toBeNull();
    });
  });
});
