import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, lessonList, promptLibrary, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { DossierStart } from './dossier-start';

describe('DossierStart', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(compact = false): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(DossierStart);

    fixture.componentRef.setInput('compact', compact);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((item) => item.textContent?.trim() === label);
  }

  function type(field: HTMLInputElement | HTMLTextAreaElement, text: string): void {

    field.value = text;
    field.dispatchEvent(new Event('input'));
  }

  it('start een agent uit het vak, met de naam uit de opdracht', async () => {
    const root = await render();
    const task = root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement;

    expect(button(root, 'Start agent')?.disabled).toBe(true);

    type(task, 'Fix the crash on an empty repository');
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('.compose__name-input')?.value).toBe('fix-crash-empty-repository'));

    const runs = root.querySelector<HTMLSelectElement>('.compose__select') as HTMLSelectElement;

    runs.value = 'none';
    runs.dispatchEvent(new Event('change'));
    button(root, 'bugfix')?.click();
    await vi.waitFor(() => expect(button(root, 'Start agent')?.disabled).toBe(false));
    button(root, 'Start agent')?.click();

    await vi.waitFor(() =>
      expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'fix-crash-empty-repository', base: '', attempts: 1, task: 'Fix the crash on an empty repository', label: 'bugfix' }),
    );
    await vi.waitFor(() => expect(task.value).toBe(''));
    expect(backend.startTaskInApp).not.toHaveBeenCalled();
  });

  it('laat een eigen naam staan en zegt wat er mis mee is', async () => {
    const root = await render();

    type(root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, 'Write the docs for the parser');
    type(root.querySelector<HTMLInputElement>('.compose__name-input') as HTMLInputElement, 'bad name!');

    await vi.waitFor(() => expect(root.querySelector('.compose__error')?.textContent).toContain('Use letters, digits'));
    expect(button(root, 'Start agent')?.disabled).toBe(true);
  });

  it('zet een opdracht in de taakrij voor later', async () => {
    backend.addTask.mockResolvedValue({ id: 't1', title: 'docs-parser', task: 'Write the docs for the parser', attempts: 1, created: new Date() });

    const root = await render();

    type(root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, 'Write the docs for the parser');
    await vi.waitFor(() => expect(button(root, 'Queue for later')?.disabled).toBe(false));
    button(root, 'Queue for later')?.click();

    await vi.waitFor(() => expect(backend.addTask).toHaveBeenCalledWith(REPOSITORY.root, { title: 'write-docs-parser', task: 'Write the docs for the parser', attempts: 1 }));
  });

  it('zet een opdracht die werkte in het vak, en opent de lessen vanuit een idee', async () => {
    const record = { id: 'a', branch: 'agent/a', path: '', task: 'Add a failing test first', label: 'test', model: '', created: new Date() };

    backend.promptLibrary.mockResolvedValue(promptLibrary([{ ...record, outcome: 'merged', rounds: 0, finished: new Date(), base: '', outside: false }]));
    backend.lessons.mockResolvedValue(lessonList([], [{ key: 'smell:suppressed', kind: 'smell', label: 'suppressed', eventIds: ['1', '2', '3'], count: 3, enough: true }]));

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.template__task')?.textContent).toBe('Add a failing test first'));
    button(root, 'Use')?.click();
    await vi.waitFor(() => expect(root.querySelector<HTMLTextAreaElement>('.compose__task')?.value).toBe('Add a failing test first'));
    expect(button(root, 'test')?.getAttribute('aria-pressed')).toBe('true');

    await vi.waitFor(() => expect(root.querySelector('.idea__title')?.textContent).toContain('ready for a rule'));
    button(root, 'Open Lessons')?.click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/worktrees'], { queryParams: { show: 'lessons' } }));
  });

  it('is één regel als er iets op je wacht, en klapt open', async () => {
    const root = await render(true);

    expect(root.querySelector('.compose')).toBeNull();
    expect(root.querySelector('.mini')?.textContent).toContain('Start an agent…');

    root.querySelector<HTMLButtonElement>('.mini')?.click();
    await vi.waitFor(() => expect(root.querySelector('.compose')).not.toBeNull());

    button(root, 'Close')?.click();
    await vi.waitFor(() => expect(root.querySelector('.compose')).toBeNull());
  });
});
