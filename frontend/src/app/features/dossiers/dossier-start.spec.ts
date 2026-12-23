import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askFirstTask } from '../worktrees/ask-first';
import { DossierStart } from './dossier-start';

describe('DossierStart', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.removeItem('agent-ask-first');
    localStorage.removeItem('agent-model');
    localStorage.removeItem('agent-cli');
    localStorage.removeItem('agent-model:vibe');
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(DossierStart);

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

  it('start een agent uit het vak, met een naam met de datum', async () => {
    const now = new Date();
    const day = `${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`;

    const root = await render();
    const task = root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement;

    expect(button(root, 'Start agent')?.disabled).toBe(true);
    // Eén labelkolom: Run en Branch, elk met de velden ernaast.
    expect([...root.querySelectorAll('.compose__label')].map((label) => label.textContent?.trim())).toEqual(['Run', 'Branch']);

    type(task, 'Fix the crash on an empty repository');
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('.compose__name-input')?.value).toBe(`task-${day}`));

    const runs = root.querySelector<HTMLSelectElement>('.options__select') as HTMLSelectElement;

    runs.value = 'none';
    runs.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(button(root, 'Start agent')?.disabled).toBe(false));
    button(root, 'Start agent')?.click();

    await vi.waitFor(() =>
      expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: `task-${day}`, base: '', attempts: 1, task: 'Fix the crash on an empty repository', cli: 'claude', model: '' }),
    );
    await vi.waitFor(() => expect(task.value).toBe(''));
    expect(backend.startTaskInApp).not.toHaveBeenCalled();
  });

  it('start met het model dat de gebruiker het laatst koos, ook in New agent', async () => {
    localStorage.setItem('agent-model', 'haiku');

    const root = await render();
    const model = root.querySelector<HTMLSelectElement>('.options__select--model') as HTMLSelectElement;

    expect(model.value).toBe('haiku');

    model.value = 'opus';
    model.dispatchEvent(new Event('change'));
    expect(localStorage.getItem('agent-model')).toBe('opus');

    type(root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, 'Fix the crash on an empty repository');
    await vi.waitFor(() => expect(button(root, 'Start agent')?.disabled).toBe(false));
    button(root, 'Start agent')?.click();

    await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ model: 'opus' })));
  });

  it('laat een eigen naam staan en zegt wat er mis mee is', async () => {
    const root = await render();

    type(root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, 'Write the docs for the parser');
    type(root.querySelector<HTMLInputElement>('.compose__name-input') as HTMLInputElement, 'bad name!');

    await vi.waitFor(() => expect(root.querySelector('.compose__error')?.textContent).toContain('Use letters, digits'));
    expect(button(root, 'Start agent')?.disabled).toBe(true);
  });

  it('splitst een spec in taken, zet er een in het vak en houdt de lijst na het starten', async () => {
    const root = await render();
    const task = root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement;

    type(task, '# Spec: Dark mode\n\n## Acceptance criteria\n- A switch is in Settings');
    await vi.waitFor(() => expect(button(root, 'Split into tasks…')).toBeDefined());
    button(root, 'Split into tasks…')?.click();
    await vi.waitFor(() => expect(button(root, 'Use as task')).toBeDefined());
    expect(backend.createAgents).not.toHaveBeenCalled();

    button(root, 'Use as task')?.click();
    await vi.waitFor(() => expect(task.value).toContain('Add a switch.'));
    await vi.waitFor(() => expect(button(root, 'Start agent')?.disabled).toBe(false));
    button(root, 'Start agent')?.click();

    await vi.waitFor(() => expect(task.value).toBe(''));
    expect(button(root, 'Use as task')).toBeDefined();
    expect(root.textContent).toContain('Put in the box');
  });

  it('bewaart het vak als de weergave wisselt', async () => {
    const first = TestBed.createComponent(DossierStart);

    await first.whenStable();
    type((first.nativeElement as HTMLElement).querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, '# Spec: Min');
    await first.whenStable();
    first.destroy();

    const root = await render();

    expect(root.querySelector<HTMLTextAreaElement>('.compose__task')?.value).toBe('# Spec: Min');
  });

  it('zet een opdracht in de taakrij voor later', async () => {
    const now = new Date();
    const day = `${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`;

    backend.addTask.mockResolvedValue({ id: 't1', title: 'docs-parser', task: 'Write the docs for the parser', attempts: 1, created: new Date(), startAt: '', error: '' });

    const root = await render();

    type(root.querySelector<HTMLTextAreaElement>('.compose__task') as HTMLTextAreaElement, 'Write the docs for the parser');
    await vi.waitFor(() => expect(button(root, 'Queue for later')?.disabled).toBe(false));
    button(root, 'Queue for later')?.click();

    // "Ask me questions first" staat standaard aan en gaat mee de taakrij in.
    const queued = askFirstTask('Write the docs for the parser', true);

    await vi.waitFor(() => expect(backend.addTask).toHaveBeenCalledWith(REPOSITORY.root, { title: `task-${day}`, task: queued, attempts: 1, startAt: '' }));
  });

  it('toont je activiteit van het laatste jaar, en telt opnieuw niet zonder reden', async () => {
    const today = new Date();
    const key = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;

    backend.contributions.mockResolvedValue({ days: { [key]: 4 }, total: 4, email: 'me@example.test' });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.graph__summary')?.textContent).toBe('4 commits by you in the last 12 months'));
    expect(root.querySelectorAll('.graph__grid .graph__day')).toHaveLength(53 * 7);
    expect(root.querySelector('.graph__grid .graph__day--4')?.getAttribute('title')).toMatch(/^4 commits on /);
    expect(backend.contributions).toHaveBeenCalledWith(REPOSITORY.root);
  });
});
