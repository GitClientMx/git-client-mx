import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { AppError } from '../../core/wails/app-error';
import { Submodule, SubmoduleState, SyncOperation } from '../../core/wails/backend';
import { folderOfUrl } from './add-submodule-dialog';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { hash, submodule } from '../../testing/fake-submodules';
import { lastErrorText } from '../../testing/toasts';
import { canOpenSubmodule, SubmoduleList, submoduleAction, submoduleDetail, submoduleStateText } from './submodule-list';

describe('submodule-teksten', () => {
  it('zegt waar een submodule staat tegenover wat de repository vastlegt', () => {
    expect(submoduleDetail(submodule())).toBe('At a1b2c3d.');
    expect(submoduleDetail(submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '' }))).toContain('Records a1b2c3d');
    expect(submoduleDetail(submodule({ state: SubmoduleState.SubmoduleDifferent, current: hash('9f8e7d6'), modified: true }))).toBe(
      'At 9f8e7d6, but this repository records a1b2c3d, with changed files.',
    );
    expect(submoduleDetail(submodule({ state: SubmoduleState.SubmoduleModified, modified: true, untracked: true }))).toBe('At a1b2c3d, with changed files and new files.');
    expect(submoduleDetail(submodule({ state: SubmoduleState.SubmoduleMissing, recorded: '', current: '' }))).toContain('.gitmodules');
  });

  it('biedt Initialize of Update alleen aan als er iets te doen is', () => {
    expect(submoduleAction(submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '' }))?.label).toBe('Initialize');
    expect(submoduleAction(submodule({ state: SubmoduleState.SubmoduleDifferent }))?.label).toBe('Update');
    expect(submoduleAction(submodule())).toBeNull();
    expect(submoduleAction(submodule({ state: SubmoduleState.SubmoduleModified }))).toBeNull();
    expect(submoduleAction(submodule({ state: SubmoduleState.SubmoduleConflict }))).toBeNull();
  });

  it('opent alleen een uitgecheckte submodule als tab', () => {
    expect(canOpenSubmodule(submodule())).toBe(true);
    expect(canOpenSubmodule(submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '' }))).toBe(false);
    expect(submoduleStateText(submodule({ state: SubmoduleState.SubmoduleDifferent }))).toBe('Different commit');
  });
});

describe('SubmoduleList', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(modules: Submodule[]): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(SubmoduleList);

    fixture.componentRef.setInput('modules', modules);
    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function row(root: HTMLElement, path: string): HTMLElement {

    const found = root.querySelector<HTMLElement>(`[data-path="${path}"]`);

    if (found === null) {
      throw new Error(`geen submodule ${path}`);
    }

    return found;
  }

  function button(element: HTMLElement, label: string): HTMLButtonElement | undefined {

    return [...element.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('toont per submodule het pad, de toestand en de commits', async () => {
    const root = await render([
      submodule({ path: 'lib/a', state: SubmoduleState.SubmoduleUninitialized, current: '' }),
      submodule({ path: 'lib/b', state: SubmoduleState.SubmoduleDifferent, current: hash('9f8e7d6') }),
      submodule({ path: 'lib/c' }),
    ]);

    expect(row(root, 'lib/a').textContent).toContain('Not initialized');
    expect(button(row(root, 'lib/a'), 'Initialize')).toBeDefined();
    expect(button(row(root, 'lib/a'), 'Open')).toBeUndefined();
    expect(row(root, 'lib/b').textContent).toContain('At 9f8e7d6, but this repository records a1b2c3d');
    expect(button(row(root, 'lib/b'), 'Update')).toBeDefined();
    expect(row(root, 'lib/c').textContent).toContain('Up to date');
    expect(button(row(root, 'lib/c'), 'Update')).toBeUndefined();
  });

  it('initialiseert als synchronisatie, met voortgang in de balk', async () => {
    let finish = (): void => undefined;

    backend.updateSubmodules.mockReturnValue({ result: new Promise<void>((resolve) => (finish = resolve)), cancel: vi.fn() });

    const root = await render([submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '' })]);

    button(row(root, 'sub/lib'), 'Initialize')?.click();

    expect(backend.updateSubmodules).toHaveBeenCalledWith(REPOSITORY.root, ['sub/lib']);
    expect(TestBed.inject(SyncStore).running()).toBe(SyncOperation.SyncSubmodules);
    await vi.waitFor(() => expect(button(row(root, 'sub/lib'), 'Initialize')?.disabled).toBe(true));

    finish();
    await vi.waitFor(() => expect(TestBed.inject(SyncStore).running()).toBeNull());
  });

  it('opent een submodule als eigen tab', async () => {
    const module = submodule();
    const root = await render([module]);

    button(row(root, 'sub/lib'), 'Open')?.click();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(module.root));
  });

  it('haalt niets op van een gevaarlijk adres', async () => {
    const root = await render([submodule({ state: SubmoduleState.SubmoduleUninitialized, current: '', unsafeUrl: 'the address has a transport helper (ext::)' })]);

    expect(button(row(root, 'sub/lib'), 'Initialize')?.disabled).toBe(true);
    expect(row(root, 'sub/lib').textContent).toContain('Not fetched: the address has a transport helper (ext::).');
  });

  it('meldt een adres in .gitmodules dat afwijkt van de config, en zet het over met Sync address', async () => {
    const root = await render([
      submodule({ path: 'lib/a', gitmodulesUrl: 'https://example.com/moved.git' }),
      submodule({ path: 'lib/b' }),
    ]);

    expect(row(root, 'lib/a').textContent).toContain('.gitmodules has a different address (https://example.com/moved.git)');
    expect(button(row(root, 'lib/b'), 'Sync address')).toBeUndefined();

    button(row(root, 'lib/a'), 'Sync address')?.click();

    await vi.waitFor(() => expect(backend.syncSubmodules).toHaveBeenCalledWith(REPOSITORY.root, ['lib/a']));
  });

  it('toont waarom sync mislukte', async () => {
    backend.syncSubmodules.mockRejectedValueOnce(new AppError('unsafe_url', 'sub/lib: the address has a transport helper (ext::)'));

    const root = await render([submodule({ gitmodulesUrl: 'ext::sh -c x' })]);

    button(row(root, 'sub/lib'), 'Sync address')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('ext::'));
  });

  it('wijst op geneste submodules die niet in de lijst staan', async () => {
    const root = await render([submodule({ nested: true })]);

    expect(row(root, 'sub/lib').textContent).toContain('Has submodules of its own that are not listed here');
  });

  it('toont geneste submodules onder hun bovenliggende, ingesprongen, met dezelfde acties', async () => {
    const root = await render([
      submodule({ nested: true }),
      submodule({ name: 'deps/inner', path: 'sub/lib/deps/inner', parent: 'sub/lib', depth: 1, root: 'C:/projects/demo/sub/lib/deps/inner' }),
    ]);

    const nested = row(root, 'sub/lib/deps/inner');

    expect(row(root, 'sub/lib').textContent).not.toContain('not listed here');
    expect(nested.querySelector('.module__path')?.textContent?.trim()).toBe('deps/inner');
    expect(nested.style.getPropertyValue('--depth')).toBe('1');
    expect(nested.querySelector('.module__path')?.getAttribute('title')).toContain('sub/lib/deps/inner');

    // Bijwerken gaat met het pad vanaf de root; de backend zoekt de bovenliggende zelf.
    button(nested, 'Open')?.click();
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('C:/projects/demo/sub/lib/deps/inner'));
  });

  it('heeft de acties ook in het contextmenu', async () => {
    const root = await render([submodule({ state: SubmoduleState.SubmoduleDifferent, current: hash('9f8e7d6') })]);

    row(root, 'sub/lib').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .menu')).not.toBeNull());

    const labels = [...document.querySelectorAll('.cdk-overlay-container .menu__item span')].map((span) => span.textContent?.trim());

    expect(labels).toEqual(['Update', 'Open as tab', 'Copy path', 'Copy address', 'Remove submodule…']);
  });

  async function menuItem(root: HTMLElement, path: string, label: string): Promise<HTMLButtonElement | undefined> {

    row(root, path).dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .menu')).not.toBeNull());

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((item) => item.textContent?.includes(label));
  }

  it('verwijdert pas na bevestiging', async () => {
    const root = await render([submodule()]);

    (await menuItem(root, 'sub/lib', 'Remove submodule'))?.click();
    const confirmButton = () => [...document.querySelectorAll<HTMLButtonElement>('app-confirm-dialog button')].find((b) => b.textContent?.trim() === 'Remove submodule');

    await vi.waitFor(() => expect(confirmButton()).toBeDefined());
    expect(backend.removeSubmodule).not.toHaveBeenCalled();

    confirmButton()?.click();
    await vi.waitFor(() => expect(backend.removeSubmodule).toHaveBeenCalledWith(REPOSITORY.root, 'sub/lib'));
  });

  it('biedt verwijderen niet aan voor een geneste submodule', async () => {
    const root = await render([
      submodule({ nested: true }),
      submodule({ name: 'deps/inner', path: 'sub/lib/deps/inner', parent: 'sub/lib', depth: 1 }),
    ]);

    expect(await menuItem(root, 'sub/lib/deps/inner', 'Remove submodule')).toBeUndefined();
  });
});

describe('folderOfUrl', () => {
  it('neemt het laatste deel van het adres, zonder .git', () => {
    expect(folderOfUrl('https://example.com/team/lib.git')).toBe('lib');
    expect(folderOfUrl('git@example.com:lib.git')).toBe('lib');
    expect(folderOfUrl('C:\\repos\\lib\\')).toBe('lib');
    expect(folderOfUrl('')).toBe('');
  });
});
