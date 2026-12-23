import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { Group } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { GroupsPage } from './groups-page';

const WORK: Group = {
  name: 'Work',
  folders: [
    { path: REPOSITORY.root, name: 'demo', status: 'ok' },
    { path: 'C:\\projects\\gone', name: 'gone', status: 'missing' },
  ],
};

describe('GroupsPage', () => {
  let backend: FakeBackend;
  let navigate: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.groups.mockResolvedValue([WORK]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
  });

  afterEach(() => {
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(GroupsPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.group')).not.toBeNull());

    return root;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((candidate) => candidate.textContent?.trim() === label);
  }

  async function confirmPrompt(label: string, value: string): Promise<void> {

    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());

    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }

    const submit = (): HTMLButtonElement | undefined => button(document.querySelector('.dialog') ?? document, label);

    await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
    submit()?.click();
  }

  it('toont de groepen met hun mappen, en meldt een map die niet meer bestaat zonder hem weg te halen', async () => {
    const root = await render();

    expect(root.querySelector('.group__name')?.textContent).toBe('Work');
    expect([...root.querySelectorAll('.folder__name')].map((name) => name.textContent)).toEqual(['demo', 'gone']);
    expect(root.querySelectorAll('.folder--problem')).toHaveLength(1);
    expect(root.querySelector('.folder__problem')?.textContent).toContain('no longer exists');
    expect(backend.removeGroupFolder).not.toHaveBeenCalled();
  });

  it('zegt dat er nog geen groepen zijn, met een knop om er een te maken', async () => {
    backend.groups.mockResolvedValue([]);

    const fixture = TestBed.createComponent(GroupsPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.empty__title')?.textContent).toBe('No groups yet'));
  });

  /** Een keuze in het menu ⋯ van de gekozen groep. */
  async function fromMore(root: HTMLElement, label: string): Promise<HTMLButtonElement> {

    root.querySelector<HTMLButtonElement>('[aria-label="More for Work"]')?.click();

    return vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((item) => item.textContent?.trim() === label);

      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
  }

  it('toont per repository zijn stand, en per groep één regel en één zin', async () => {
    const root = await render();

    await vi.waitFor(() => expect([...root.querySelectorAll('.folder .chip')].map((chip) => chip.textContent?.trim())).toEqual(['main', 'clean', 'in sync']));
    expect(backend.acrossLocal).toHaveBeenCalledWith('Work', REPOSITORY.root);
    expect(backend.acrossRepository).not.toHaveBeenCalled();
    expect(root.querySelector('.pick__line')?.textContent?.trim()).toBe('1 folder is gone');
    expect(root.querySelector('.group__sentence')?.textContent?.trim()).toBe('2 repositories. 1 folder is gone.');
  });

  it('maakt een groep met een naam uit de dialoog', async () => {
    const root = await render();

    button(root, 'New group')?.click();
    await confirmPrompt('Create', 'Home');

    await vi.waitFor(() => expect(backend.createGroup).toHaveBeenCalledWith('Home'));
  });

  it('hernoemt een groep', async () => {
    const root = await render();

    (await fromMore(root, 'Rename…')).click();
    await confirmPrompt('Rename', 'Office');

    await vi.waitFor(() => expect(backend.renameGroup).toHaveBeenCalledWith('Work', 'Office'));
  });

  it('verwijdert een groep pas na bevestiging', async () => {
    const root = await render();

    (await fromMore(root, 'Delete…')).click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Delete Work?'));
    expect(backend.deleteGroup).not.toHaveBeenCalled();

    [...document.querySelectorAll<HTMLButtonElement>('.confirm button')].find((candidate) => candidate.textContent?.trim() === 'Delete group')?.click();

    await vi.waitFor(() => expect(backend.deleteGroup).toHaveBeenCalledWith('Work'));
  });

  it('annuleert het verwijderen van een groep zonder iets te doen', async () => {
    const root = await render();

    (await fromMore(root, 'Delete…')).click();
    const cancel = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.confirm button')].find((candidate) => candidate.textContent?.trim() === 'Cancel');
      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
    cancel.click();

    await vi.waitFor(() => expect(document.querySelector('#confirm-title')).toBeNull());
    expect(backend.deleteGroup).not.toHaveBeenCalled();
  });

  it('voegt een repository toe en haalt er een weg', async () => {
    backend.chooseDirectory.mockResolvedValue('C:\\projects\\other');

    const root = await render();

    button(root, 'Add repository')?.click();
    await vi.waitFor(() => expect(backend.addGroupFolder).toHaveBeenCalledWith('Work', 'C:\\projects\\other'));

    root.querySelector<HTMLButtonElement>('[aria-label="Remove gone from Work"]')?.click();
    await vi.waitFor(() => expect(backend.removeGroupFolder).toHaveBeenCalledWith('Work', 'C:\\projects\\gone'));
  });

  it('opent de groep als tabs en zegt welke map niet openging', async () => {
    const root = await render();

    button(root, 'Open as tabs')?.click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
    expect(backend.openRepository).toHaveBeenCalledTimes(1);
    expect(lastErrorText()).toContain('gone');
  });

  it('haalt de groep op met voortgang en een samenvatting per repository', async () => {
    const root = await render();
    let finish: () => void = () => undefined;

    backend.fetchGroup.mockReturnValue({
      result: new Promise((resolve) => {
        finish = () => resolve({
          group: 'Work',
          results: [
            { path: REPOSITORY.root, name: 'demo', state: 'done', detail: '', offline: [] },
            { path: 'C:\\projects\\gone', name: 'gone', state: 'skipped', detail: 'the folder is gone', offline: [] },
          ],
          fetched: 1,
          failed: 0,
          skipped: 1,
        });
      }),
      cancel: vi.fn(),
    });

    button(root, 'Fetch all')?.click();
    await vi.waitFor(() => expect(button(root, 'Stop fetching')).toBeDefined());

    backend.emitGroupFetch({ group: 'Work', path: REPOSITORY.root, name: 'demo', state: 'done', detail: 'no answer from upstream', done: 1, total: 2 });
    await vi.waitFor(() => expect(root.querySelector('.fetch')?.textContent).toContain('1 of 2 done'));
    await vi.waitFor(() => expect(root.querySelector('.folder__fetch--done')?.textContent).toBe('Fetched'));

    backend.emitGroupFetch({ group: 'Work', path: 'C:\\projects\\gone', name: 'gone', state: 'skipped', detail: 'the folder is gone', done: 2, total: 2 });
    finish();

    await vi.waitFor(() => expect(root.querySelector('.fetch')?.textContent).toContain('1 fetched · 1 skipped'));
    expect(root.querySelector('.folder__fetch--skipped')?.textContent).toBe('Skipped');
    // Bij de verdwenen map zegt de rij al waarom; de reden staat er niet nog eens.
    expect([...root.querySelectorAll('.folder__detail')].map((detail) => detail.textContent)).toEqual(['no answer from upstream']);
  });

  it('toont een mislukking in één repository naast de rest, met de hele uitvoer van git onder het pad', async () => {
    const root = await render();
    const detail = "fatal: 'C:/remotes/nergens.git' does not appear to be a git repository\nfatal: Could not read from remote repository.";

    backend.fetchGroup.mockReturnValue({
      result: Promise.resolve({
        group: 'Work',
        results: [
          { path: REPOSITORY.root, name: 'demo', state: 'failed', detail, offline: [] },
          { path: 'C:\\projects\\gone', name: 'gone', state: 'done', detail: '', offline: [] },
        ],
        fetched: 1,
        failed: 1,
        skipped: 0,
      }),
      cancel: vi.fn(),
    });

    button(root, 'Fetch all')?.click();
    backend.emitGroupFetch({ group: 'Work', path: REPOSITORY.root, name: 'demo', state: 'failed', detail, done: 1, total: 2 });

    await vi.waitFor(() => expect(root.querySelector('.fetch')?.textContent).toContain('1 fetched · 1 failed'));
    expect(root.querySelector('.folder__fetch--failed')?.textContent).toBe('Failed');
    expect(root.querySelector('.folder__text .folder__detail')?.textContent).toBe(detail);
  });

  it('opent Across repositories voor de groep en voor de open tabs', async () => {
    const go = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    button(root, 'Across repositories')?.click();
    button(root, 'Across open tabs')?.click();

    expect(go).toHaveBeenNthCalledWith(1, ['/across'], { queryParams: { group: 'Work' } });
    expect(go).toHaveBeenNthCalledWith(2, ['/across']);
  });
});
