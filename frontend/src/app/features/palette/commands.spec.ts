import { Dialog } from '@angular/cdk/dialog';
import { Overlay } from '@angular/cdk/overlay';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { submodule } from '../../testing/fake-submodules';
import { openPalette } from './command-palette';
import { Command, Commands, filterCommands } from './commands';

describe('Commands', () => {
  let backend: FakeBackend;
  let commands: Commands;
  let router: Router;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue({ ...status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]), upstream: 'origin/main' });
    backend.branches.mockResolvedValue(branchList());
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', children: [] }]), provideFakeBackend(backend)] });
    commands = TestBed.inject(Commands);
    router = TestBed.inject(Router);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function key(init: KeyboardEventInit, target: EventTarget = document.body): KeyboardEvent {

    const event = new KeyboardEvent('keydown', { ctrlKey: true, bubbles: true, ...init });

    Object.defineProperty(event, 'target', { value: target });

    return event;
  }

  it('zoekt op woorden in naam en groep, wat ermee begint eerst', () => {
    const list: Command[] = [
      { id: 'a', label: 'Go to History', group: 'View', run: () => undefined },
      { id: 'b', label: 'History of this file', group: 'File', run: () => undefined },
      { id: 'c', label: 'Fetch', group: 'Sync', run: () => undefined },
    ];

    expect(filterCommands(list, 'histo').map((c) => c.id)).toEqual(['b', 'a']);
    expect(filterCommands(list, 'sync fet').map((c) => c.id)).toEqual(['c']);
    expect(filterCommands(list, '')).toHaveLength(3);
  });

  it('kent de sneltoetsen, maar laat een tekstveld met rust', async () => {
    const navigate = vi.spyOn(router, 'navigate');

    // History is iets om op te zoeken: het opent in het zijpaneel Look up.
    expect(commands.handleKey(key({ key: '2' }))).toBe(true);
    expect(navigate).toHaveBeenCalledWith([{ outlets: { lookup: 'history' } }], { queryParamsHandling: 'preserve' });

    expect(commands.handleKey(key({ key: 'F', shiftKey: true }))).toBe(true);
    await vi.waitFor(() => expect(backend.fetch).toHaveBeenCalled());

    const input = document.createElement('input');

    expect(commands.handleKey(key({ key: '3' }, input))).toBe(false);
    expect(commands.handleKey(key({ key: 'x' }))).toBe(false);
    expect(commands.handleKey(new KeyboardEvent('keydown', { key: '2' }))).toBe(false);
  });

  it('heeft commando’s voor de branches en de laatste actie, met sneltoetsen', async () => {
    commands.prepare();

    await vi.waitFor(() => expect(commands.list().some((c) => c.label === 'Switch to feature')).toBe(true));
    expect(commands.list().some((c) => c.label === 'Switch to main')).toBe(false);
    expect(commands.list().find((c) => c.id === 'sync.pull')?.shortcut).toBe('Ctrl+Shift+L');
    expect(commands.list().find((c) => c.id === 'changes.stageAll')?.disabled).toBe(false);
  });

  it('heeft geen commando’s voor submodules of LFS zolang de repository ze niet gebruikt', () => {
    const ids = commands.list().map((c) => c.id);

    expect(ids.some((id) => id.startsWith('submodules.') || id.startsWith('lfs.'))).toBe(false);
  });

  it('heeft commando’s voor submodules en LFS als de repository ze gebruikt', async () => {
    backend.submodules.mockResolvedValue([submodule(), submodule({ path: 'lib/b', gitmodulesUrl: 'https://example.com/b.git' })]);
    backend.lfsStatus.mockResolvedValue({ used: true, installed: true, version: 'git-lfs/3.7.1' });
    await TestBed.inject(SubmoduleStore).refresh();
    await TestBed.inject(SubmoduleStore).checkLfs();
    vi.spyOn(router, 'navigateByUrl');

    const ids = commands.list().map((c) => c.id);

    expect(ids).toEqual(expect.arrayContaining(['submodules.update', 'submodules.sync', 'lfs.pull', 'lfs.push', 'lfs.lock']));

    await commands.list().find((c) => c.id === 'submodules.sync')?.run();
    expect(backend.syncSubmodules).toHaveBeenCalledWith(REPOSITORY.root, []);

    await commands.list().find((c) => c.id === 'lfs.push')?.run();
    expect(backend.lfsPush).toHaveBeenCalledWith(REPOSITORY.root);

    await commands.list().find((c) => c.id === 'lfs.pull')?.run();
    expect(backend.lfsPull).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('kloont vanuit de palette en gaat naar de nieuwe repository', async () => {
    const navigate = vi.spyOn(router, 'navigateByUrl');

    expect(commands.list().find((c) => c.id === 'repository.new')?.label).toBe('New repository…');

    void commands.list().find((c) => c.id === 'repository.clone')?.run();

    const form = await vi.waitFor(() => {
      const found = document.querySelector<HTMLFormElement>('.clone');

      expect(found).not.toBeNull();

      return found as HTMLFormElement;
    });
    const [url, location] = [...form.querySelectorAll('input')];

    url.value = 'https://example.invalid/owner/repo.git';
    url.dispatchEvent(new Event('input'));
    location.value = 'C:\\code';
    location.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(form.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false));
    form.requestSubmit();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/dossiers'));
    expect(backend.cloneRepository).toHaveBeenCalledWith('https://example.invalid/owner/repo.git', 'C:\\code', 'repo', { submodules: true, blobless: false, depth: 0 });
    expect(backend.openRepository).toHaveBeenLastCalledWith('C:\\code\\repo');
  });

  it('opent Compare met de huidige branch als basis', async () => {
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const command = commands.list().find((c) => c.id === 'view.compare');

    expect(command?.label).toBe('Compare branches, tags or commits…');
    await command?.run();

    expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'main', b: null, diff: null } });
  });

  it('opent de gezondheidscontrole van de open repository', async () => {
    void commands.list().find((c) => c.id === 'repository.health')?.run();

    await vi.waitFor(() => expect(document.querySelector('.health')).not.toBeNull());
    expect(backend.checkHealth).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('opent de palette en voert het gekozen commando uit', async () => {
    const navigate = vi.spyOn(router, 'navigateByUrl');

    openPalette(TestBed.inject(Dialog), TestBed.inject(Overlay));

    const input = await vi.waitFor(() => {
      const found = document.querySelector<HTMLInputElement>('.palette__input');

      expect(found).not.toBeNull();

      return found as HTMLInputElement;
    });

    input.value = 'go to changes';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelector('.palette__item--active .palette__label')?.textContent).toBe('Go to Changes'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
    await vi.waitFor(() => expect(document.querySelector('.palette')).toBeNull());
  });
});
