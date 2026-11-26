import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { rememberLocation } from './new-repository';
import { createAndOpen } from './new-repository-dialog';

describe('NewRepositoryDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de dialoog; het resultaat zit in een object, anders wacht `await` tot hij sluit. */
  async function open(): Promise<{ opened: Promise<boolean> }> {

    const opened = createAndOpen(TestBed.inject(Dialog), TestBed.inject(RepositoryStore));

    await vi.waitFor(() => expect(dialog()).not.toBeNull());
    await settle();

    return { opened };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function dialog<T extends HTMLElement = HTMLElement>(): T | null {

    return document.querySelector<T>('.new-repository');
  }

  function inputs(): HTMLInputElement[] {

    return [...(dialog()?.querySelectorAll<HTMLInputElement>('input') ?? [])];
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.trim() === label);
  }

  async function type(index: number, text: string): Promise<void> {

    const field = inputs()[index];

    field.value = text;
    field.dispatchEvent(new Event('input'));
    await settle();
  }

  function text(): string {

    return dialog()?.textContent?.replace(/\s+/g, ' ') ?? '';
  }

  it('zet de eerste branch uit de config klaar, maakt de repository en opent hem als tab', async () => {
    backend.defaultBranch.mockResolvedValue('trunk');
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\code\\nieuw', name: 'nieuw' });
    rememberLocation('C:\\code');

    const { opened } = await open();

    await vi.waitFor(() => expect(inputs()[2].value).toBe('trunk'));

    await type(1, 'nieuw');

    expect(text()).toContain('Runs git init in C:\\code\\nieuw');

    dialog<HTMLFormElement>()?.requestSubmit();

    await expect(opened).resolves.toBe(true);
    expect(backend.initRepository).toHaveBeenCalledWith('C:\\code', 'nieuw', 'trunk', { gitignore: '', license: '', holder: '', year: 0 });
    expect(backend.openRepository).toHaveBeenCalledWith('C:\\code\\nieuw');
  });

  it('maakt een .gitignore en een licentie met de naam uit git en het jaar van dit jaar', async () => {
    rememberLocation('C:\\code');

    await open();
    await type(1, 'app');

    function choose(index: number, value: string): Promise<void> {

      const select = dialog()?.querySelectorAll<HTMLSelectElement>('select')[index];

      select!.value = value;
      select!.dispatchEvent(new Event('change'));

      return settle();
    }

    await vi.waitFor(() => expect(dialog()?.querySelectorAll('select')[0].options.length).toBe(3));
    await choose(0, 'Go');
    await choose(1, 'MIT');

    expect(inputs()[3].value).toBe('Ann Example');

    await type(3, '');

    expect(text()).toContain('Fill in the name of the copyright holder.');
    expect(button('Create')?.disabled).toBe(true);

    await type(3, 'Ann');
    dialog<HTMLFormElement>()?.requestSubmit();

    const year = new Date().getFullYear();

    await vi.waitFor(() => expect(backend.initRepository).toHaveBeenCalledWith('C:\\code', 'app', 'main', { gitignore: 'Go', license: 'MIT', holder: 'Ann', year }));
  });

  it('gebruikt een zelf gekozen map en branch', async () => {
    backend.chooseDirectory.mockResolvedValue('D:\\projecten');

    await open();

    // Zonder map en naam valt er niets te maken.
    expect(button('Create')?.disabled).toBe(true);

    button('Choose…')?.click();
    await vi.waitFor(() => expect(inputs()[0].value).toBe('D:\\projecten'));
    await type(1, 'app');
    await type(2, 'ontwikkel');

    dialog<HTMLFormElement>()?.requestSubmit();

    await vi.waitFor(() => expect(backend.initRepository).toHaveBeenCalledWith('D:\\projecten', 'app', 'ontwikkel', { gitignore: '', license: '', holder: '', year: 0 }));
  });

  it('maakt niets met een ongeldige naam of branch', async () => {
    rememberLocation('C:\\code');

    await open();
    await type(1, 'a|b');

    expect(text()).toContain('Use a folder name without');
    expect(button('Create')?.disabled).toBe(true);

    await type(1, 'app');
    await type(2, 'mijn branch');

    expect(text()).toContain('A branch name cannot contain spaces.');
    expect(button('Create')?.disabled).toBe(true);

    await type(2, '');

    expect(button('Create')?.disabled).toBe(true);
    expect(backend.initRepository).not.toHaveBeenCalled();
  });

  it('meldt een map die al een repository is, en laat de dialoog open', async () => {
    backend.initRepository.mockRejectedValue(new AppError('already_repository', 'C:\\code\\app'));
    rememberLocation('C:\\code');

    await open();
    await type(1, 'app');
    dialog<HTMLFormElement>()?.requestSubmit();

    await vi.waitFor(() => expect(text()).toContain('This folder already is a git repository. Open it instead.'));
    expect(backend.openRepository).not.toHaveBeenCalled();
    expect(button('Create')?.disabled).toBe(false);
  });
});
