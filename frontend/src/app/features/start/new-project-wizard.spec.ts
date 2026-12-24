import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { Operation, ProjectResult, ScaffoldState } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { createProjectAndOpen } from './new-project-wizard';
import { rememberLocation } from './new-repository';

describe('NewProjectWizard', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    rememberLocation('C:\\code');
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function open(): Promise<{ opened: Promise<boolean> }> {

    const opened = createProjectAndOpen(TestBed.inject(Dialog), TestBed.inject(RepositoryStore));

    await vi.waitFor(() => expect(wizard()).not.toBeNull());
    await settle();

    return { opened };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function wizard(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.wizard');
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...(wizard()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.replace(/\s+/g, ' ').trim().startsWith(label));
  }

  async function click(label: string): Promise<void> {

    const target = button(label);

    expect(target, label).toBeDefined();
    target?.click();
    await settle();
  }

  async function type(selector: string, text: string): Promise<void> {

    const field = wizard()?.querySelector<HTMLInputElement>(selector);

    expect(field, selector).not.toBeNull();
    field!.value = text;
    field!.dispatchEvent(new Event('input'));
    await settle();
  }

  function text(): string {

    return wizard()?.textContent?.replace(/\s+/g, ' ') ?? '';
  }

  /** Van Goal tot Review met een API in FastAPI met de naam `name`. */
  async function toReview(name: string): Promise<void> {

    await click('API or service');
    await click('Next');
    await click('FastAPI');
    await vi.waitFor(() => expect(backend.checkTools).toHaveBeenCalledWith(['uv'], false));
    await settle();
    await click('Next');
    await click('Next');
    await type('.wizard__grid input', name);
    await vi.waitFor(() => expect(backend.planProject).toHaveBeenCalled());
    await vi.waitFor(() => expect(button('Next')?.disabled).toBe(false));
    await click('Next');
  }

  it('leidt van doel naar plan en maakt het project met de gekozen keuzes', async () => {
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\code\\orders', name: 'orders' });

    const { opened } = await open();

    await toReview('orders');

    expect(text()).toContain('uv init --name orders');
    expect(text()).toContain('git init -b main');

    await click('Create');

    expect(backend.createProject).toHaveBeenCalledWith(
      expect.objectContaining({ recipe: 'fastapi', name: 'orders', parent: 'C:\\code', extras: ['readme', 'ci'], forge: 'forgejo', gitignore: true }),
    );
    await vi.waitFor(() => expect(text()).toContain('orders is ready'));

    await click('Open repository');

    expect(await opened).toBe(true);
    expect(backend.openRepository).toHaveBeenCalledWith('C:\\code\\orders');
  });

  it('toont alleen recepten bij het doel, en een Dockerfile alleen waar het past', async () => {
    await open();

    await click('Desktop app');
    await click('Next');

    expect(text()).toContain('Wails 3');
    expect(text()).not.toContain('FastAPI');

    await click('Next');

    expect(text()).toContain('Front end');
    expect(text()).not.toContain('Dockerfile');
  });

  it('stelt uit een omschrijving een doel en een stack voor', async () => {
    await open();

    await type('#new-project-description', 'A REST API in Python for orders');
    await click('Suggest a stack');

    expect(text()).toContain('Suggested: API or service with FastAPI.');

    await click('Next');

    expect(wizard()?.querySelector('[aria-checked="true"]')?.textContent).toContain('FastAPI');
  });

  it('noemt een programma dat ontbreekt en laat dan niet maken', async () => {
    backend.checkTools.mockResolvedValue([{ id: 'uv', found: false, version: '' }]);

    await open();
    await toReview('orders');

    expect(text()).toContain('Install what is missing first');
    expect(button('Create')?.disabled).toBe(true);
  });

  it('weigert een naam met hoofdletters bij een recept dat een pakketnaam maakt', async () => {
    await open();

    await click('API or service');
    await click('Next');
    await click('FastAPI');
    await click('Next');
    await click('Next');
    await type('.wizard__grid input', 'Orders');

    expect(text()).toContain('must be in lower case');
    expect(button('Next')?.disabled).toBe(true);
  });

  it('toont de voortgang en de uitvoer van de generator', async () => {
    let finish: (result: ProjectResult) => void = () => undefined;
    const cancel = vi.fn();
    const running: Operation<ProjectResult> = { result: new Promise((resolve) => (finish = resolve)), cancel };

    backend.createProject.mockReturnValue(running);

    await open();
    await toReview('orders');
    await click('Create');

    backend.emitScaffoldProgress({ dest: 'C:\\code\\orders', step: 0, state: ScaffoldState.ScaffoldRunning, output: '', detail: '' });
    backend.emitScaffoldProgress({ dest: 'C:\\code\\orders', step: 0, state: ScaffoldState.ScaffoldOutput, output: 'Initialized project `orders`', detail: '' });
    backend.emitScaffoldProgress({ dest: 'C:\\elsewhere', step: 1, state: ScaffoldState.ScaffoldDone, output: '', detail: '' });
    await settle();

    expect(text()).toContain('Creating orders');
    expect(text()).toContain('Running…');
    expect(text()).toContain('Initialized project `orders`');
    expect(wizard()?.querySelectorAll('[data-state="done"]').length).toBe(0);

    await click('Cancel creating');

    expect(cancel).toHaveBeenCalled();

    finish({ dest: 'C:\\code\\orders', warnings: ['The first build and test failed (exit code 1).'], kept: [] });
    await vi.waitFor(() => expect(text()).toContain('The first build and test failed'));
  });

  it('zegt dat de map weg is als de generator faalt', async () => {
    backend.createProject.mockReturnValue(operation({ dest: '', warnings: [], kept: [] }, new AppError('generator_failed', 'uv init ended with exit code 2\n\nerror: bad name')));

    await open();
    await toReview('orders');
    await click('Create');

    await vi.waitFor(() => expect(text()).toContain('the app removed the folder it made'));
    expect(text()).toContain('error: bad name');

    await click('Back to review');

    expect(text()).toContain('This is what will run');
  });

  it('opent na het maken Publish als de gebruiker dat koos', async () => {
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\code\\orders', name: 'orders' });

    const { opened } = await open();

    await click('API or service');
    await click('Next');
    await click('Next');
    await click('Next');
    await type('.wizard__grid input', 'orders');
    wizard()?.querySelectorAll<HTMLInputElement>('input[type="checkbox"]').forEach((box) => {

      if (box.closest('label')?.textContent?.includes('Publish')) {
        box.click();
      }
    });
    await settle();
    await vi.waitFor(() => expect(button('Next')?.disabled).toBe(false));
    await click('Next');
    await click('Create');
    await vi.waitFor(() => expect(button('Open and publish')).toBeDefined());
    // Niet op opened wachten: createProjectAndOpen eindigt pas als de Publish-dialoog weer dicht is.
    button('Open and publish')?.click();

    await vi.waitFor(() => expect(document.getElementById('publish-title')).not.toBeNull());
    expect(backend.openRepository).toHaveBeenCalledWith('C:\\code\\orders');
    void opened;
  });

  it('begint met een sjabloon-repository en onthoudt die', async () => {
    localStorage.removeItem('gitmx.projectTemplates');

    await open();

    await click('Something else');
    await click('Next');
    await vi.waitFor(() => expect(button('From a template repository')).toBeDefined());
    await click('From a template repository');

    expect(button('Next')?.disabled).toBe(true);

    await type('#new-project-source', 'ext::sh -c calc');

    expect(text()).toContain('Use an https://, ssh:// or git@ address');

    await type('#new-project-source', 'https://codeberg.org/team/template.git');
    await click('Next');

    expect(text()).not.toContain('CI pipeline');

    await click('Next');
    await type('.wizard__grid input', 'shop');
    await vi.waitFor(() => expect(button('Next')?.disabled).toBe(false));
    await click('Next');
    await click('Create');

    expect(backend.createProject).toHaveBeenCalledWith(expect.objectContaining({ recipe: 'template', source: 'https://codeberg.org/team/template.git', extras: ['readme'] }));
    await vi.waitFor(() => expect(localStorage.getItem('gitmx.projectTemplates')).toContain('codeberg.org/team/template.git'));
  });
});
