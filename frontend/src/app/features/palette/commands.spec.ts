import { Dialog } from '@angular/cdk/dialog';
import { Overlay } from '@angular/cdk/overlay';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, file, gitFlowSettings, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { submodule } from '../../testing/fake-submodules';
import { TopBarMenus } from '../shell/top-bar-menus';
import { openPalette } from './command-palette';
import { Command, Commands, filterCommands } from './commands';
import { parseShortcut, Shortcuts } from './shortcuts';

describe('Commands', () => {
  let backend: FakeBackend;
  let commands: Commands;
  let router: Router;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.status.mockResolvedValue({ ...status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]), upstream: 'origin/main' });
    backend.branches.mockResolvedValue(branchList());
    // Zonder git flow: de commando's ervan matchen anders op zoektermen als "feat" die deze tests voor branches gebruiken.
    backend.gitFlowConfig.mockResolvedValue(gitFlowSettings({ configured: false }));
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

  it('biedt Publish to… aan bij een repository zonder remote', () => {
    const publish = commands.list().find((command) => command.id === 'repository.publish');

    expect(publish?.label).toBe('Publish to…');
    expect(publish?.disabled).toBeFalsy();
  });

  it('biedt zonder git-flow-configuratie alleen aan om het op te zetten', async () => {
    commands.prepare();
    await vi.waitFor(() => expect(commands.list().some((c) => c.id === 'gitflow.init')).toBe(true));

    expect(commands.list().filter((c) => c.id.startsWith('gitflow.')).map((c) => c.label)).toEqual(['Git flow: set up…']);
  });

  it('biedt met git-flow-configuratie het starten van feature, release en hotfix aan, en Finish alleen op een git-flow-branch', async () => {
    backend.gitFlowConfig.mockResolvedValue(gitFlowSettings());
    commands.prepare();
    await vi.waitFor(() => expect(commands.list().some((c) => c.id === 'gitflow.feature')).toBe(true));

    const flow = commands.list().filter((c) => c.id.startsWith('gitflow.'));

    expect(flow.map((c) => c.label)).toEqual(['Git flow: start feature…', 'Git flow: start release…', 'Git flow: start hotfix…']);
    expect(flow.map((c) => c.detail)).toEqual([
      'Makes a branch from develop and switches to it',
      'Makes a branch from develop and switches to it',
      'Makes a branch from main and switches to it',
    ]);
  });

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
    const navigate = vi.spyOn(router, 'navigateByUrl');

    expect(commands.handleKey(key({ key: '2' }))).toBe(true);
    expect(navigate).toHaveBeenCalledWith('/history');

    expect(commands.handleKey(key({ key: 'F', shiftKey: true }))).toBe(true);
    await vi.waitFor(() => expect(backend.fetch).toHaveBeenCalled());

    const input = document.createElement('input');

    expect(commands.handleKey(key({ key: '3' }, input))).toBe(false);
    expect(commands.handleKey(key({ key: 'x' }))).toBe(false);
    expect(commands.handleKey(new KeyboardEvent('keydown', { key: '2' }))).toBe(false);
  });

  it('voert onder een dialoog geen sneltoets uit, maar houdt de toets wel vast', () => {
    const navigate = vi.spyOn(router, 'navigateByUrl');

    openPalette(TestBed.inject(Dialog), TestBed.inject(Overlay));

    expect(commands.handleKey(key({ key: '2' }))).toBe(true);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('volgt een toets die de gebruiker zelf koos, ook in het label van de palette', () => {
    const shortcuts = TestBed.inject(Shortcuts);

    shortcuts.set('view.history', parseShortcut('Ctrl+9')!);
    shortcuts.clear('view.changes');

    const navigate = vi.spyOn(router, 'navigateByUrl');

    expect(commands.handleKey(key({ key: '9' }))).toBe(true);
    expect(navigate).toHaveBeenCalledWith('/history');
    expect(commands.handleKey(key({ key: '1' }))).toBe(false);
    expect(commands.shortcutOf('view.history')).toBe('Ctrl+9');
    expect(commands.list().find((command) => command.id === 'view.history')?.shortcut).toBe('Ctrl+9');
    expect(commands.list().find((command) => command.id === 'view.changes')?.shortcut).toBeUndefined();
  });

  it('opent de pull-downs van de top bar met Ctrl+B en Ctrl+O', () => {
    const menus = TestBed.inject(TopBarMenus);

    expect(commands.handleKey(key({ key: 'b' }))).toBe(true);
    expect(menus.branch()).toBe(1);
    expect(commands.handleKey(key({ key: 'o' }))).toBe(true);
    expect(menus.repository()).toBe(1);
    expect(commands.list().find((c) => c.id === 'branch.menu')?.shortcut).toBe('Ctrl+B');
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

    input.value = 'go to branches';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelector('.palette__item--active .palette__label')?.textContent).toBe('Go to Branches'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/branches'));
    await vi.waitFor(() => expect(document.querySelector('.palette')).toBeNull());
  });

  describe('De palette', () => {

    function open(): HTMLInputElement {

      openPalette(TestBed.inject(Dialog), TestBed.inject(Overlay));

      const input = document.querySelector<HTMLInputElement>('.palette__input');

      if (input === null) {
        throw new Error('geen palette');
      }

      return input;
    }

    function type(input: HTMLInputElement, text: string): void {

      input.value = text;
      input.dispatchEvent(new Event('input'));
    }

    function texts(selector: string): string[] {

      return [...document.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
    }

    beforeEach(() => localStorage.clear());

    afterEach(() => localStorage.clear());

    it('toont leeg wat nu van je vraagt, de weergaven als knoppen, en daarna wat je het laatst koos', async () => {
      backend.status.mockResolvedValue({ ...status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]), upstream: 'origin/main', ahead: 2 });
      await TestBed.inject(ChangesStore).refresh();
      vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

      let input = open();

      await vi.waitFor(() => expect(texts('.palette__caps')[0]).toBe('Now · from your work'));
      expect(texts('.palette__group:first-child .palette__label')[0]).toBe('Push 2 commits');
      expect(texts('.palette__group:first-child .palette__sub')[0]).toBe('main is 2 commits ahead of origin/main');
      expect(texts('.palette__group:nth-child(2) .palette__label')).toEqual([
        'Go to Dossiers',
        'Go to Changes',
        'Go to History',
        'Go to Branches',
        'Go to Stashes',
        'Go to Worktrees',
        'Go to Lost & found',
        'Search in files…',
      ]);
      expect(texts('.palette__group:nth-child(2) .palette__sub')[1]).toBe('Every changed file, staged line by line');
      // Onderaan wat de gekozen regel doet.
      expect(texts('.palette__what')).toEqual(['Push 2 commits main is 2 commits ahead of origin/main']);

      type(input, 'remotes');
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
      await vi.waitFor(() => expect(document.querySelector('.palette')).toBeNull());
      document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));

      input = open();
      await vi.waitFor(() => expect(texts('.palette__caps')).toContain('Recent · what you used last'));
      expect(JSON.parse(localStorage.getItem('palette-recent') ?? '[]')).toEqual(['repository.remotes']);
      expect(input).toBeDefined();
    });

    it('groepeert de treffers per soort met de geraakte letters opgelicht, en Tab kiest een soort', async () => {
      commands.prepare();
      await vi.waitFor(() => expect(commands.list().some((c) => c.label === 'Switch to feature')).toBe(true));

      const input = open();

      type(input, 'feat');
      await vi.waitFor(() => expect(texts('.palette__caps')).toEqual(['Branches · 1']));
      expect(texts('.palette__hit')).toEqual(['feat']);
      expect(texts('.palette__scope')).toEqual(['All 1', 'Commands 0', 'Branches 1', 'Repositories 0']);

      type(input, 'f');
      await vi.waitFor(() => expect(texts('.palette__caps')[0]).toMatch(/^Commands/));
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab' }));
      await vi.waitFor(() => expect(document.querySelector('.palette__scope[aria-checked="true"]')?.textContent).toContain('Commands'));
      expect(texts('.palette__caps').every((caps) => caps.startsWith('Commands'))).toBe(true);
    });

    it('zegt waarom een commando nu niet kan, en voert het niet uit', async () => {
      backend.status.mockResolvedValue(status([]));
      await TestBed.inject(ChangesStore).refresh();

      const input = open();

      type(input, 'stage all');
      await vi.waitFor(() => expect(texts('.palette__item--disabled .palette__sub')).toEqual(['Nothing to stage: every change is staged']));
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
      expect(document.querySelector('.palette')).not.toBeNull();
      expect(texts('.palette__what')[0]).toContain('cannot run now');
    });

    it('biedt bij niets gevonden wat erop lijkt, en zoeken in de bestanden of History', async () => {
      const navigate = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
      const input = open();

      type(input, 'fecth');
      await vi.waitFor(() => expect(texts('.palette__nothing strong')).toEqual(['Nothing called "fecth"']));
      expect(texts('.palette__item .palette__label')).toEqual(['Fetch', 'Search the files for "fecth"', 'Search History for "fecth"']);

      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }));
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
      await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/search'));
    });
  });
});
