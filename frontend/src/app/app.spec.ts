import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { App, GUIDE_URL } from './app';
import { routes } from './app.routes';
import { RepositoryStore } from './core/state/repository-store';
import { SyncStore } from './core/state/sync-store';
import { AppError } from './core/wails/app-error';
import { ChangeKind, UndoKind } from './core/wails/backend';
import { describeError } from './core/wails/error-messages';
import { createFakeBackend, FakeBackend, file, operation, provideFakeBackend, REPOSITORY, stash, status } from './testing/fake-backend';

describe('App', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter(routes), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(App);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  async function renderOpen(): Promise<HTMLElement> {

    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified }), file('b.txt', { staged: ChangeKind.ChangeAdded })]));

    const root = await render();

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(root.querySelector('.tabs__link[href="/dossiers"] .tabs__count')?.textContent).toBe('1'));

    return root;
  }

  function trigger(root: HTMLElement, label: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('.trigger')].find((b) => b.querySelector('.trigger__label')?.textContent === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  function button(scope: ParentNode, label: string): HTMLElement | undefined {

    return [...scope.querySelectorAll<HTMLElement>('button, [role="menuitem"]')].find((b) => b.textContent?.trim().startsWith(label));
  }

  it('laadt de weergaven die niet in de eerste bundel zitten bij het eerste bezoek', async () => {
    const root = await renderOpen();
    const router = TestBed.inject(Router);

    // Een fout pad vangt TypeScript al; hier gaat het erom dat elke weergave via de echte route,
    // met guard en parameters, ook laadt en verschijnt.
    for (const [url, selector] of [
      ['/branches', 'app-branches-page'],
      ['/stashes', 'app-stashes-page'],
      ['/worktrees', 'app-worktrees-page'],
      ['/blame?path=a.txt', 'app-blame-page'],
      ['/settings', 'app-settings-page'],
    ]) {
      expect(await router.navigateByUrl(url)).toBe(true);
      await vi.waitFor(() => expect(root.querySelector(selector)).not.toBeNull());
    }
  });

  it('toont de git-versie en nog geen repository, zonder tabs', async () => {
    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git 2.54.0.windows.1');
    expect(trigger(root, 'Repository').textContent).toContain('No repository');
    expect(trigger(root, 'Repository').disabled).toBe(false);
    expect(root.querySelector('.tabs')).toBeNull();
    expect(root.querySelector('app-branch-menu')).toBeNull();
  });

  it('toont het adres van de remote in de statusbalk als er een repository open is', async () => {
    backend.remoteUrl.mockResolvedValue('https://github.com/team/repo.git');

    const root = await renderOpen();

    await vi.waitFor(() => expect(root.querySelector('.statusbar__item--remote')?.textContent).toBe('https://github.com/team/repo.git'));
    expect(backend.remoteUrl).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('toont geen adres in de statusbalk zonder remote', async () => {
    const root = await renderOpen();

    expect(root.querySelector('.statusbar__item--remote')).toBeNull();
  });

  it('kan niet openen zonder git', async () => {
    backend.gitInfo.mockRejectedValue(new AppError('git_not_found', ''));

    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git not found');
    expect(trigger(root, 'Repository').disabled).toBe(true);
  });

  it('toont Dossiers en Look up als tabs, de pagina waar je bent ernaast, en de branch, als er een repository open is', async () => {
    const root = await renderOpen();
    const tabs = (): (string | undefined)[] => [...root.querySelectorAll('.tabs__link')].map((a) => a.textContent?.trim().replace(/\s+/g, ' '));

    await vi.waitFor(() => expect(tabs()).toEqual(['Dossiers 1', 'Look up']));
    expect(trigger(root, 'Repository').textContent).toContain('demo');
    expect(trigger(root, 'Branch').textContent).toContain('main');

    await TestBed.inject(Router).navigateByUrl('/changes');
    await vi.waitFor(() => expect(tabs()).toEqual(['Dossiers 1', 'Changes 2', 'Look up']));
  });

  it('opent Look up als zijpaneel over de werkbak, en Esc brengt je terug', async () => {
    backend.stashes.mockResolvedValue([stash()]);

    const root = await renderOpen();
    const router = TestBed.inject(Router);

    await router.navigateByUrl('/dossiers');
    await vi.waitFor(() => expect(root.querySelector('app-dossiers-page')).not.toBeNull());
    button(root, 'Look up')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-lookup-index')).not.toBeNull());
    expect(router.url).toBe('/dossiers(lookup:look-up)');
    expect(button(root, 'Look up')?.classList).toContain('tabs__link--active');
    expect(root.querySelector('.sheet__title')?.textContent).toBe('Look up');
    expect(root.querySelector('app-lookup-index')?.textContent).toContain('Parked work');

    button(root.querySelector('app-lookup-sheet')!, 'History')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-lookup-sheet app-history-page')).not.toBeNull());
    expect(root.querySelector('.sheet__title')?.textContent).toBe('History');
    // Het dossier eronder blijft staan.
    expect(root.querySelector('app-dossiers-page')).not.toBeNull();

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));

    await vi.waitFor(() => expect(root.querySelector('app-lookup-sheet .sheet')).toBeNull());
    expect(router.url).toBe('/dossiers');
    expect(root.querySelector('app-dossiers-page')).not.toBeNull();
  });

  it('zet een weergave uit Look up over naar een gewone pagina', async () => {
    const root = await renderOpen();
    const router = TestBed.inject(Router);

    await router.navigateByUrl('/dossiers(lookup:branches)');
    await vi.waitFor(() => expect(root.querySelector('app-lookup-sheet app-branches-page')).not.toBeNull());
    button(root, 'Open as page')?.click();

    await vi.waitFor(() => expect(router.url).toBe('/branches'));
    await vi.waitFor(() => expect(root.querySelector('app-lookup-sheet .sheet')).toBeNull());
    expect([...root.querySelectorAll('.tabs__link')].map((a) => a.textContent?.trim().replace(/\s+/g, ' '))).toEqual(['Dossiers 1', 'Branches', 'Look up']);
  });

  it('opent een recente repository uit het repository-menu', async () => {
    backend.recentRepositories.mockResolvedValue([
      { path: 'C:\\projects\\ander', name: 'ander', openedAt: new Date('2026-11-13T12:00:00Z'), exists: true },
      { path: 'C:\\projects\\weg', name: 'weg', openedAt: new Date('2026-11-12T12:00:00Z'), exists: false },
    ]);
    const root = await render();

    trigger(root, 'Repository').click();
    await vi.waitFor(() => expect(button(document, 'ander')).toBeDefined());
    expect(button(document, 'Open repository')).toBeDefined();
    expect(button(document, 'weg')?.textContent).toContain('Folder not found');
    expect(button(document, 'weg')?.hasAttribute('disabled')).toBe(true);
    button(document, 'ander')?.click();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('C:\\projects\\ander'));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/dossiers'));
  });

  it('wisselt van branch via het zoekveld in het branch-menu', async () => {
    const root = await renderOpen();

    trigger(root, 'Branch').click();

    const search = await vi.waitFor(() => {
      const input = document.querySelector<HTMLInputElement>('.branch-panel__search');

      expect(input).not.toBeNull();

      return input as HTMLInputElement;
    });

    // main en feature, en onder origin de remote branch origin/main.
    await vi.waitFor(() => expect(document.querySelectorAll('.branch-panel__option')).toHaveLength(3));
    search.value = 'feat';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelectorAll('.branch-panel__option')).toHaveLength(1));
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));

    await vi.waitFor(() => expect(backend.switchBranch).toHaveBeenCalledWith(REPOSITORY.root, 'feature'));
    await vi.waitFor(() => expect(document.querySelector('.branch-panel')).toBeNull());
  });

  it('wisselt het thema met de knop in de top bar', async () => {
    const root = await render();
    const theme = root.querySelector<HTMLButtonElement>('.topbar button[aria-label^="Theme"]');
    const before = theme?.getAttribute('aria-label');

    theme?.click();
    await vi.waitFor(() => expect(theme?.getAttribute('aria-label')).not.toBe(before));
    expect(theme?.getAttribute('aria-label')).toMatch(/^Theme: /);
  });
  it('opent de handleiding in de browser met de knop links in de top bar', async () => {
    const root = await render();
    const topbar = root.querySelector('.topbar');
    const guide = topbar?.querySelector<HTMLButtonElement>('button[aria-label="User guide"]');

    expect(topbar?.firstElementChild).toBe(guide);

    guide?.click();
    await vi.waitFor(() => expect(backend.openUrl).toHaveBeenCalledWith(GUIDE_URL));
  });

  it('opent en sluit het paneel van Claude met de knop in de top bar', async () => {
    const root = await render();
    const claude = root.querySelector<HTMLButtonElement>('.topbar button[aria-label="Claude"]');

    claude?.click();
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel')).not.toBeNull());
    expect(claude?.getAttribute('aria-pressed')).toBe('true');

    claude?.click();
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel')).toBeNull());
  });

  it('laat Claude een mislukte push oplossen', async () => {
    backend.push.mockReturnValue(operation(undefined, new AppError('push_rejected', 'rejected: fetch first')));

    const root = await renderOpen();

    await TestBed.inject(SyncStore).push();
    await vi.waitFor(() => expect(button(root, 'Let Claude fix this')).toBeDefined());
    button(root, 'Let Claude fix this')?.click();

    await vi.waitFor(() =>
      expect(backend.startAssistant).toHaveBeenCalledWith(REPOSITORY.root, { title: describeError(new AppError('push_rejected', '')), code: 'push_rejected', detail: 'rejected: fetch first' }),
    );
    expect(backend.askAssistant).toHaveBeenCalledWith('gesprek-1', expect.stringContaining('Find out what is going on'));
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel .question')).not.toBeNull());
  });
  it('biedt aan een nieuwe actie ongedaan te maken, en heeft een menu met de laatste acties', async () => {
    const root = await renderOpen();
    const commit = { id: 'c1', kind: UndoKind.UndoCommit, title: 'Commit "Eerste"', at: new Date(), blocked: '' };

    backend.undoList.mockResolvedValue([commit, { ...commit, id: 'c0', title: 'Commit "Ouder"', blocked: 'head_moved' }]);
    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(root.querySelector('app-undo-bar')?.textContent).toContain('Commit "Eerste".'));
    button(root.querySelector('app-undo-bar') as HTMLElement, 'Undo')?.click();
    await vi.waitFor(() => expect(backend.undo).toHaveBeenCalledWith(REPOSITORY.root, 'c1'));
    await vi.waitFor(() => expect(root.querySelector('app-undo-bar')?.textContent).toContain('Undone: Commit "Eerste".'));

    root.querySelector<HTMLButtonElement>('.topbar button[aria-label="Undo"]')?.click();
    await vi.waitFor(() => expect(document.querySelectorAll('.cdk-overlay-container .menu__item')).toHaveLength(2));

    const older = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')][1];

    expect(older.disabled).toBe(true);
    expect(older.textContent).toContain('another commit was made');
  });

  it('opent de map uit de commandoregel bij het starten als tab', async () => {
    backend.takeLaunchPath.mockResolvedValueOnce('/work/uit-de-terminal');
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));

    await render();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('/work/uit-de-terminal'));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/dossiers'));
  });

  it('opent een map uit de commandoregel terwijl de app al draait, één keer', async () => {
    let launched: () => void = () => undefined;

    backend.onLaunchOpen.mockImplementation((handler) => {
      launched = handler;

      return () => undefined;
    });
    await render();
    backend.openRepository.mockClear();
    backend.takeLaunchPath.mockResolvedValueOnce('/work/tweede').mockResolvedValue('');

    launched();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('/work/tweede'));

    launched();
    await vi.waitFor(() => expect(backend.takeLaunchPath).toHaveBeenCalledTimes(3));
    expect(backend.openRepository).toHaveBeenCalledTimes(1);
  });

  it('opent niets als er geen map uit de commandoregel is', async () => {
    await render();
    await vi.waitFor(() => expect(backend.takeLaunchPath).toHaveBeenCalled());

    expect(backend.openRepository).not.toHaveBeenCalled();
  });
});
